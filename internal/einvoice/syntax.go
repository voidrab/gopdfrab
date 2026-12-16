package einvoice

import (
	"fmt"
	"regexp"
	"strings"
)

// The syntax binding rules of EN 16931: the CII-SR and CII-DT rules of the
// CEN Schematron for CII, and the UBL-SR, UBL-CR and UBL-DT rules of the one
// for UBL. Each says which elements of the syntax an invoice may use, how
// often, and with which attributes. gen_syntax.go copies them from the
// Schematron into syntax_cii_rules.go and syntax_ubl_rules.go; this file
// runs them as Schematron does.
//
// A Schematron pattern checks each element against its rules in order and
// stops at the first whose context the element matches. Both syntax
// patterns rely on that: an element a specific rule matches is not judged
// by a later, general one. So some rules never fire (CII-SR-039 to 044 and
// CII-DT-010 to 012 have contexts an earlier rule takes); they are kept as
// the Schematron has them, which is how KoSIT's validator reports.

// syntaxTest is the shape of an assertion's test.
type syntaxTest int

const (
	testAbsent    syntaxTest = iota // not(path)
	testAtMostOne                   // count(path) <= 1
	testOne                         // count(path) = 1
	testPresent                     // exists(path)
	testCustom                      // anything else: a function in customSyntaxTests
)

// syntaxAssert is one assertion of a rule, as gen_syntax.go writes it.
type syntaxAssert struct {
	id   string
	sev  Severity
	test syntaxTest
	path string // the test's path, prefixes removed, for every shape but testCustom
	msg  string // the Schematron's message, its identifier removed
}

// syntaxRule is a rule of a pattern: a context and its assertions.
type syntaxRule struct {
	context string
	asserts []syntaxAssert
}

// xnode is an element seen from a rule: the element, its ancestors (the
// root first) and the document's root.
type xnode struct {
	n    *node
	up   []*node
	root *node
}

// compiledRule is a syntaxRule ready to run.
type compiledRule struct {
	match   func(n *node, up []*node) bool
	asserts []compiledAssert
}

type compiledAssert struct {
	syntaxAssert
	path  xpath
	check func(x xnode) bool
}

// compileSyntax turns a pattern's table into rules. It panics on a
// context or a custom test it does not know, which TestSyntaxTablesResolve
// catches before any release.
func compileSyntax(rules []syntaxRule) []compiledRule {
	out := make([]compiledRule, 0, len(rules))
	for _, r := range rules {
		m, err := compileContext(r.context)
		if err != nil {
			panic(err)
		}
		cr := compiledRule{match: m}
		for _, a := range r.asserts {
			ca := compiledAssert{syntaxAssert: a}
			if a.test == testCustom {
				ca.check = customSyntaxTests[a.id]
				if ca.check == nil {
					panic(fmt.Sprintf("einvoice: no test for the syntax rule %s", a.id))
				}
			} else {
				ca.path = parseXPath(a.path)
			}
			cr.asserts = append(cr.asserts, ca)
		}
		out = append(out, cr)
	}
	return out
}

// holds reports whether x keeps the assertion.
func (a compiledAssert) holds(x xnode) bool {
	switch a.test {
	case testAbsent:
		return len(a.path.eval(x)) == 0
	case testAtMostOne:
		return len(a.path.eval(x)) <= 1
	case testOne:
		return len(a.path.eval(x)) == 1
	case testPresent:
		return len(a.path.eval(x)) > 0
	}
	return a.check(x)
}

// runSyntax judges every element of the document by the first rule of
// rules whose context it matches. sev returns the severity a finding of an
// assertion gets, and false to leave the assertion out.
func (j *judge) runSyntax(rules []compiledRule, sev func(syntaxAssert) (Severity, bool)) {
	root := j.c.root
	root.walk(func(n *node, up []*node) {
		for _, r := range rules {
			if !r.match(n, up) {
				continue
			}
			x := xnode{n: n, up: up, root: root}
			for _, a := range r.asserts {
				s, ok := sev(a.syntaxAssert)
				if ok && !a.holds(x) {
					j.add(a.id, s, "%s (%s)", strings.TrimSuffix(a.msg, "."), location(n, up))
				}
			}
			return
		}
	})
}

// location writes where n is as a path of element names, with a position
// where the parent has more than one child of the name.
func location(n *node, up []*node) string {
	var b strings.Builder
	chain := append(append([]*node(nil), up...), n)
	for i, e := range chain {
		b.WriteString("/")
		b.WriteString(e.name)
		if i == 0 {
			continue
		}
		pos, of := 0, 0
		for _, k := range chain[i-1].kids {
			if k.name == e.name {
				of++
				if k == e {
					pos = of
				}
			}
		}
		if of > 1 {
			fmt.Fprintf(&b, "[%d]", pos)
		}
	}
	return b.String()
}

// localName strips a namespace prefix.
func localName(s string) string {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// A context alternative is a chain of steps; a step names an element, or
// matches every element whose name ends with a suffix.
type ctxStep struct {
	name, suffix string
}

func (s ctxStep) matches(n *node) bool {
	if s.suffix != "" {
		return strings.HasSuffix(n.name, s.suffix)
	}
	return n.name == s.name
}

var suffixStep = regexp.MustCompile(`^(?:\w+:)?\*\[ends-with\(name\(\), '(\w+)'\)\]$`)

// compileContext reads a rule context: a union of paths of element names,
// absolute or matching anywhere, whose steps may match by name suffix. The
// contexts with other predicates are in customContexts.
func compileContext(ctx string) (func(*node, []*node) bool, error) {
	if m, ok := customContexts[ctx]; ok {
		return m, nil
	}
	type alt struct {
		abs   bool
		steps []ctxStep
	}
	var alts []alt
	for _, part := range strings.Split(ctx, "|") {
		p := strings.TrimSpace(part)
		a := alt{}
		switch {
		case strings.HasPrefix(p, "//"):
			p = p[2:]
		case strings.HasPrefix(p, "/"):
			a.abs, p = true, p[1:]
		}
		for _, s := range strings.Split(p, "/") {
			if m := suffixStep.FindStringSubmatch(s); m != nil {
				a.steps = append(a.steps, ctxStep{suffix: m[1]})
				continue
			}
			if strings.ContainsAny(s, "[]()*@= ") || s == "" {
				return nil, fmt.Errorf("einvoice: the syntax rule context %q is not one compileContext reads", ctx)
			}
			a.steps = append(a.steps, ctxStep{name: localName(s)})
		}
		alts = append(alts, a)
	}
	return func(n *node, up []*node) bool {
		for _, a := range alts {
			k := len(a.steps)
			if len(up)+1 < k || a.abs && len(up)+1 != k {
				continue
			}
			ok := a.steps[k-1].matches(n)
			for i := 0; ok && i < k-1; i++ {
				ok = a.steps[i].matches(up[len(up)-(k-1)+i])
			}
			if ok {
				return true
			}
		}
		return false
	}, nil
}

// xpath is a path of the tests: steps of element names, a step being a
// name or a union of names, the last step perhaps an attribute; with
// desc, the first step matches at any depth from the root, as //.
type xpath struct {
	desc  bool
	steps [][]string // the names each step allows
	attr  string     // the attribute the path ends with, or ""
}

func parseXPath(s string) xpath {
	var p xpath
	if strings.HasPrefix(s, "//") {
		p.desc, s = true, s[2:]
	}
	for _, st := range strings.Split(s, "/") {
		if strings.HasPrefix(st, "@") {
			p.attr = st[1:]
			continue
		}
		st = strings.Trim(st, "()")
		var names []string
		for _, n := range strings.Split(st, "|") {
			names = append(names, localName(n))
		}
		p.steps = append(p.steps, names)
	}
	return p
}

// eval returns the elements the path selects from x, or with an attribute
// step those of them that carry the attribute.
func (p xpath) eval(x xnode) []*node {
	var cur []*node
	steps := p.steps
	if p.desc {
		x.root.walk(func(n *node, _ []*node) {
			if len(steps) == 0 || nameIn(n.name, steps[0]) {
				cur = append(cur, n)
			}
		})
		if len(steps) > 0 {
			steps = steps[1:]
		}
	} else {
		cur = []*node{x.n}
	}
	for _, names := range steps {
		var next []*node
		for _, n := range cur {
			for _, k := range n.kids {
				if nameIn(k.name, names) {
					next = append(next, k)
				}
			}
		}
		cur = next
	}
	if p.attr == "" {
		return cur
	}
	var out []*node
	for _, n := range cur {
		if _, ok := n.attrs[p.attr]; ok {
			out = append(out, n)
		}
	}
	return out
}

func nameIn(name string, names []string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// sel, has and count evaluate a path of the tests from x.
func (x xnode) sel(path string) []*node { return parseXPath(path).eval(x) }
func (x xnode) has(path string) bool    { return len(x.sel(path)) > 0 }
func (x xnode) count(path string) int   { return len(x.sel(path)) }

// strValue is the XPath string value of an element: its text as written,
// or the text of its descendants.
func strValue(n *node) string {
	if len(n.kids) == 0 {
		return n.raw
	}
	var b strings.Builder
	for _, k := range n.kids {
		b.WriteString(strValue(k))
	}
	return b.String()
}

// anyValue reports whether one of the elements' string values satisfies f,
// as an XPath general comparison does.
func anyValue(ns []*node, f func(string) bool) bool {
	for _, n := range ns {
		if f(strValue(n)) {
			return true
		}
	}
	return false
}

// is returns a test of a string value against v.
func is(v string) func(string) bool { return func(s string) bool { return s == v } }

// xmlSpace trims XML white space, as normalize-space does at the ends.
func xmlSpace(s string) string { return strings.Join(strings.FieldsFunc(s, isXMLSpace), " ") }

func isXMLSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

// xmlFalse and xmlTrue read an xs:boolean as a comparison with false() or
// true() does.
func xmlFalse(s string) bool { t := strings.TrimSpace(s); return t == "false" || t == "0" }
func xmlTrue(s string) bool  { t := strings.TrimSpace(s); return t == "true" || t == "1" }

// The pattern tables, compiled once.
var (
	ciiSyntaxRules = compileSyntax(ciiSyntax)
	ublSyntaxRules = compileSyntax(ublSyntax)
)

// bindsCII reports whether the CII syntax binding of EN 16931 governs an
// invoice of the guideline: every invoice compliant with EN 16931 or a
// CIUS of it, and the XRechnung extension, which KoSIT judges by the full
// binding. Another extension (#conformant#, such as Factur-X EXTENDED)
// may use what the binding forbids.
func bindsCII(guideline string, xr xrMode) bool {
	return xr == xrExtension || !strings.Contains(guideline, "#conformant#")
}

// ciiSyntax judges the CII-SR and CII-DT rules, with the severities of
// KoSIT's validator configuration for an XRechnung: CII-SR-452, 453, 454,
// 465 and 466 are errors, and CII-SR-475 and 476, which BR-TMP-4 and
// BR-TMP-5 replace, are left out (KoSIT reports them as information).
func (j *judge) ciiSyntax() {
	j.runSyntax(ciiSyntaxRules, func(a syntaxAssert) (Severity, bool) {
		if j.xr != notXR {
			switch a.id {
			case "CII-SR-452", "CII-SR-453", "CII-SR-454", "CII-SR-465", "CII-SR-466":
				return Fatal, true
			case "CII-SR-475", "CII-SR-476":
				return a.sev, false
			}
		}
		return a.sev, true
	})
}

// ublSyntax judges the UBL-SR, UBL-CR and UBL-DT rules, with the
// severities of KoSIT's validator configuration for an XRechnung:
// UBL-CR-646 (no sub invoice lines) is an error for an XRechnung invoice
// and for XRechnung CVD, and the XRechnung extension, which allows sub
// invoice lines and prepaid payments, leaves UBL-CR-470 and UBL-CR-646 out
// (KoSIT reports them as information).
func (j *judge) ublSyntax() {
	creditNote := j.c.root.name == "CreditNote"
	j.runSyntax(ublSyntaxRules, func(a syntaxAssert) (Severity, bool) {
		switch {
		case j.xr == xrExtension && (a.id == "UBL-CR-470" || a.id == "UBL-CR-646"):
			return a.sev, false
		case a.id == "UBL-CR-646" && (j.xr == xrCVD || j.xr == xrCIUS && !creditNote):
			return Fatal, true
		}
		return a.sev, true
	})
}
