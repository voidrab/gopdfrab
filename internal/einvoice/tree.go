// Package einvoice reads the content of a Cross Industry Invoice or a UBL
// invoice: the business terms of EN 16931 (amounts, parties, dates, payment
// details) as ZUGFeRD, Factur-X, XRechnung and Peppol carry them. It judges
// that content against the EN 16931 business rules (Rules) and against the
// text a PDF shows (Match).
//
// The container, how the XML sits in the PDF, is internal/zugferd's.
package einvoice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// node is one element of the XML, by local name: CII's and UBL's
// namespaces are fixed by their roots, so the prefixes carry nothing the
// names don't.
type node struct {
	name  string
	space string // the namespace, for the root: UBL's two roots share a name with nothing else
	attrs map[string]string
	text  string // the text of an element without children, trimmed
	raw   string // that text as written, for rules that read its whitespace
	kids  []*node
}

// errNotXML wraps the reason data is not well-formed XML.
var errNotXML = errors.New("einvoice: the invoice is not well-formed XML")

// maxDepth bounds nesting: no CII path is deeper than about a dozen, and a
// hostile document must not cost a deep recursion.
const maxDepth = 64

// parseTree reads data into a tree of local names. encoding/xml reads no
// DTD and resolves no external entity.
func parseTree(data []byte) (*node, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var stack []*node
	var root *node
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", errNotXML, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= maxDepth {
				return nil, fmt.Errorf("%w: nested deeper than %d elements", errNotXML, maxDepth)
			}
			n := &node{name: alias(t.Name.Local), space: t.Name.Space}
			for _, a := range t.Attr {
				if n.attrs == nil {
					n.attrs = map[string]string{}
				}
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			} else if root == nil {
				root = n
			}
			stack = append(stack, n)
			text.Reset()
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			// The decoder matches every end to its start, so the stack
			// is never empty here.
			n := stack[len(stack)-1]
			if len(n.kids) == 0 {
				n.raw = text.String()
				n.text = strings.TrimSpace(n.raw)
			}
			stack = stack[:len(stack)-1]
			text.Reset()
		}
	}
	if root == nil {
		return nil, fmt.Errorf("%w: no root element", errNotXML)
	}
	return root, nil
}

// aliases maps ZUGFeRD 1.0's element names to their CII D16B equivalents,
// so one set of paths reads both. 1.0 names the header and line groups
// alike (ApplicableSupplyChainTradeSettlement, SpecifiedSupplyChainTradeSettlement):
// each maps to its own D16B name, and the monetary summation, which 1.0
// names the same at both levels, is told apart by its parent in lineSum.
var aliases = map[string]string{
	"HeaderExchangedDocument":                   "ExchangedDocument",
	"SpecifiedSupplyChainTradeTransaction":      "SupplyChainTradeTransaction",
	"ApplicableSupplyChainTradeAgreement":       "ApplicableHeaderTradeAgreement",
	"ApplicableSupplyChainTradeDelivery":        "ApplicableHeaderTradeDelivery",
	"ApplicableSupplyChainTradeSettlement":      "ApplicableHeaderTradeSettlement",
	"SpecifiedSupplyChainTradeAgreement":        "SpecifiedLineTradeAgreement",
	"SpecifiedSupplyChainTradeDelivery":         "SpecifiedLineTradeDelivery",
	"SpecifiedSupplyChainTradeSettlement":       "SpecifiedLineTradeSettlement",
	"SpecifiedTradeSettlementMonetarySummation": "SpecifiedTradeSettlementHeaderMonetarySummation",
	"CrossIndustryDocument":                     "CrossIndustryInvoice",
	"SpecifiedExchangedDocumentContext":         "ExchangedDocumentContext",
}

func alias(name string) string {
	if a, ok := aliases[name]; ok {
		return a
	}
	return name
}

// all returns the descendants at path below n, in document order.
func (n *node) all(path ...string) []*node {
	if n == nil {
		return nil
	}
	if len(path) == 0 {
		return []*node{n}
	}
	var out []*node
	for _, k := range n.kids {
		if k.name == path[0] {
			out = append(out, k.all(path[1:]...)...)
		}
	}
	return out
}

// get returns the first descendant at path, or nil.
func (n *node) get(path ...string) *node {
	if n == nil {
		return nil
	}
	if len(path) == 0 {
		return n
	}
	for _, k := range n.kids {
		if k.name == path[0] {
			if r := k.get(path[1:]...); r != nil {
				return r
			}
		}
	}
	return nil
}

// str returns the text at path, empty when there is none.
func (n *node) str(path ...string) string {
	if g := n.get(path...); g != nil {
		return g.text
	}
	return ""
}

// has reports whether there is an element at path.
func (n *node) has(path ...string) bool { return n.get(path...) != nil }

// walk calls fn on n and each of its descendants in document order, with
// the ancestors of each, the root first.
func (n *node) walk(fn func(n *node, up []*node)) {
	var visit func(n *node, up []*node)
	visit = func(n *node, up []*node) {
		fn(n, up)
		up = append(up, n)
		for _, k := range n.kids {
			visit(k, up)
		}
	}
	if n != nil {
		visit(n, nil)
	}
}

// find returns the first element named name at or below n, or nil.
func (n *node) find(name string) *node {
	var found *node
	n.walk(func(k *node, _ []*node) {
		if found == nil && k.name == name {
			found = k
		}
	})
	return found
}

// attr returns the attribute key of the element at path.
func (n *node) attr(key string, path ...string) string {
	if g := n.get(path...); g != nil {
		return g.attrs[key]
	}
	return ""
}
