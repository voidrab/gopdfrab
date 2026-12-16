package einvoice

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Severity says whether a finding breaks a rule or only departs from its
// letter in a way the official validation accepts.
type Severity int

const (
	// Fatal: the invoice breaks a rule whose flag is fatal.
	Fatal Severity = iota
	// Warning: the invoice breaks a rule whose flag is warning (or, for
	// BR-DE-TMP-32, information), or keeps to a rule as the CEN schematron
	// checks it, within that check's tolerance, but not to its exact
	// wording.
	Warning
)

// String returns "fatal" or "warning".
func (s Severity) String() string {
	if s == Warning {
		return "warning"
	}
	return "fatal"
}

// Finding is one rule an invoice breaks.
type Finding struct {
	// Rule is the rule's identifier as EN 16931's CII schematron or
	// KoSIT's XRechnung schematron names it, such as "BR-CO-15",
	// "BR-CL-04" or "BR-DE-15", or "syntax" for an amount that is not a
	// number.
	Rule     string
	Severity Severity
	// Message says in plain English what is wrong, naming the values.
	Message string
}

// RuleSyntax is the Rule of a finding about an amount that is not an
// xs:decimal. The rules that compute with such an amount are skipped.
const RuleSyntax = "syntax"

// Rules judges c against the EN 16931 business rules and code lists, as
// the CEN schematron for its syntax states them, and against the syntax
// binding rules of that schematron (syntax.go): CII-SR and CII-DT for CII,
// UBL-SR, UBL-CR and UBL-DT for UBL. An invoice that only claims
// conformance to an extension of EN 16931 (#conformant#, such as Factur-X
// EXTENDED) may use elements the CII binding forbids; of its rules only the
// five that XRechnung makes errors (CII-SR-452 to 466) are judged for it.
// When the specification identifier (BT-24) names XRechnung it also judges
// the rules of KoSIT's XRechnung schematron (xrechnung.go) and the Peppol
// BIS Billing rules KoSIT merges into it (peppol.go). It returns nil
// when c.Syntax is ZUGFeRD1, to which EN 16931 does not apply, and when c
// keeps every rule. Findings come fatal first, then by rule in natural
// order (BR-2 before BR-10).
//
// Rules judges whatever it is given: a caller holding a MINIMUM or BASIC
// WL invoice, which need not carry lines, should not ask.
func Rules(c *Content) []Finding {
	if c == nil || c.Syntax == ZUGFeRD1 {
		return nil
	}
	j := &judge{c: c, xr: xrechnungMode(c.Guideline)}
	j.syntax()
	for _, r := range invoiceRules {
		if !r.ok(c) {
			j.fatal(r.id, "%s", r.msg(c))
		}
	}
	for _, r := range lineRules {
		for i, l := range c.Lines {
			if msg := r.check(l); msg != "" {
				j.fatal(r.id, "%s %s", lineName(i, l), msg)
			}
		}
	}
	for _, r := range allowanceChargeRules {
		r.judge(j)
	}
	for _, r := range vatBreakdownRules {
		for i, v := range c.VAT {
			if msg := r.check(v); msg != "" {
				j.fatal(r.id, "VAT breakdown %d %s", i+1, msg)
			}
		}
	}
	for _, r := range otherRules {
		r(j)
	}
	j.sums = categorySums(c)
	for _, cat := range vatCategories {
		j.category(cat)
	}
	j.decimals()
	if c.Syntax == UBL {
		j.ublCodeLists()
		j.ublSyntax()
	} else {
		j.codeLists()
		if bindsCII(c.Guideline, j.xr) {
			j.ciiSyntax()
		} else {
			j.syntaxRules()
		}
	}
	if j.xr != notXR {
		j.xrechnung()
		j.peppol()
	}
	sort.SliceStable(j.out, func(a, b int) bool {
		x, y := j.out[a], j.out[b]
		if x.Severity != y.Severity {
			return x.Severity < y.Severity
		}
		return lessRule(x.Rule, y.Rule)
	})
	return j.out
}

// judge collects the findings on one invoice.
type judge struct {
	c    *Content
	xr   xrMode // which XRechnung the invoice claims to be, if any
	out  []Finding
	sums map[string]*catSum
}

func (j *judge) add(rule string, sev Severity, format string, args ...any) {
	j.out = append(j.out, Finding{Rule: rule, Severity: sev, Message: fmt.Sprintf(format, args...)})
}

func (j *judge) fatal(rule, format string, args ...any) { j.add(rule, Fatal, format, args...) }

// unreadable reports whether a holds text that is not a decimal.
func unreadable(a Amount) bool { return !a.Set && strings.TrimSpace(a.Text) != "" }

// present reports whether the element of a was there, readable or not.
func present(a Amount) bool { return strings.TrimSpace(a.Text) != "" }

// usable reports whether every amount is readable or absent, so that a
// rule may compute with them, an absent one counting as zero.
func usable(as ...Amount) bool {
	for _, a := range as {
		if unreadable(a) {
			return false
		}
	}
	return true
}

// syntax reports each amount whose text is not a decimal number.
func (j *judge) syntax() {
	for _, n := range j.amounts() {
		if unreadable(n.a) {
			j.fatal(RuleSyntax, "%s is %q, which is not a decimal number", n.what, n.a.Text)
		}
	}
}

type namedAmount struct {
	a    Amount
	what string
}

// amounts lists every amount of the invoice with its name, in document
// order.
func (j *judge) amounts() []namedAmount {
	c := j.c
	var out []namedAmount
	add := func(a Amount, format string, args ...any) {
		out = append(out, namedAmount{a, fmt.Sprintf(format, args...)})
	}
	for i, l := range c.Lines {
		n := lineName(i, l)
		add(l.Quantity, "the invoiced quantity (BT-129) of %s", n)
		add(l.NetPrice, "the item net price (BT-146) of %s", n)
		add(l.BaseQty, "the item price base quantity (BT-149) of %s", n)
		add(l.GrossPrice, "the item gross price (BT-148) of %s", n)
		add(l.NetAmount, "the net amount (BT-131) of %s", n)
		add(l.VATRate, "the VAT rate (BT-152) of %s", n)
		for k, a := range l.Allowances {
			add(a.Amount, "the amount (BT-136) of allowance %d on %s", k+1, n)
			add(a.BaseAmount, "the base amount (BT-137) of allowance %d on %s", k+1, n)
			add(a.Percent, "the percentage (BT-138) of allowance %d on %s", k+1, n)
		}
		for k, a := range l.Charges {
			add(a.Amount, "the amount (BT-141) of charge %d on %s", k+1, n)
			add(a.BaseAmount, "the base amount (BT-142) of charge %d on %s", k+1, n)
			add(a.Percent, "the percentage (BT-143) of charge %d on %s", k+1, n)
		}
	}
	for i, a := range c.Allowances {
		add(a.Amount, "the amount (BT-92) of document level allowance %d", i+1)
		add(a.BaseAmount, "the base amount (BT-93) of document level allowance %d", i+1)
		add(a.Percent, "the percentage (BT-94) of document level allowance %d", i+1)
		add(a.VATRate, "the VAT rate (BT-96) of document level allowance %d", i+1)
	}
	for i, a := range c.Charges {
		add(a.Amount, "the amount (BT-99) of document level charge %d", i+1)
		add(a.BaseAmount, "the base amount (BT-100) of document level charge %d", i+1)
		add(a.Percent, "the percentage (BT-101) of document level charge %d", i+1)
		add(a.VATRate, "the VAT rate (BT-103) of document level charge %d", i+1)
	}
	for i, v := range c.VAT {
		add(v.Basis, "the taxable amount (BT-116) of VAT breakdown %d", i+1)
		add(v.Tax, "the tax amount (BT-117) of VAT breakdown %d", i+1)
		add(v.Rate, "the VAT rate (BT-119) of VAT breakdown %d", i+1)
	}
	t := c.Totals
	add(t.LineTotal, "the sum of line net amounts (BT-106)")
	add(t.AllowanceTotal, "the sum of allowances (BT-107)")
	add(t.ChargeTotal, "the sum of charges (BT-108)")
	add(t.TaxBasis, "the invoice total without VAT (BT-109)")
	add(t.TaxTotal, "the invoice total VAT (BT-110)")
	add(t.TaxTotalAcct, "the invoice total VAT in accounting currency (BT-111)")
	add(t.GrandTotal, "the invoice total with VAT (BT-112)")
	add(t.Prepaid, "the paid amount (BT-113)")
	add(t.Rounding, "the rounding amount (BT-114)")
	add(t.DuePayable, "the amount due for payment (BT-115)")
	return out
}

// invoiceRules are the rules on terms the invoice has once.
var invoiceRules = []struct {
	id  string
	ok  func(*Content) bool
	msg func(*Content) string
}{
	// BR-01: an invoice has a specification identifier.
	{"BR-01", func(c *Content) bool { return c.Guideline != "" }, missing("the specification identifier (BT-24)")},
	// BR-02: an invoice has an invoice number.
	{"BR-02", func(c *Content) bool { return c.ID != "" }, missing("the invoice number (BT-1)")},
	// BR-03: an invoice has an issue date; CII writes it in format 102.
	{"BR-03", func(c *Content) bool { return c.IssueDate.Text != "" && c.IssueDate.Format == "102" }, func(c *Content) string {
		if c.IssueDate.Text == "" {
			return "the invoice issue date (BT-2) is missing"
		}
		if c.Syntax == UBL {
			return fmt.Sprintf("the invoice issue date (BT-2) %q is not a date (YYYY-MM-DD)", c.IssueDate.Text)
		}
		return fmt.Sprintf("the invoice issue date (BT-2) %q has format %q, not 102 (YYYYMMDD)", c.IssueDate.Text, c.IssueDate.Format)
	}},
	// BR-04: an invoice has a type code.
	{"BR-04", func(c *Content) bool { return c.TypeCode != "" }, missing("the invoice type code (BT-3)")},
	// BR-05: an invoice has a currency code.
	{"BR-05", func(c *Content) bool { return c.Currency != "" }, missing("the invoice currency code (BT-5)")},
	// BR-06: an invoice names the seller.
	{"BR-06", func(c *Content) bool { return c.Seller.Name != "" }, missing("the seller name (BT-27)")},
	// BR-07: an invoice names the buyer.
	{"BR-07", func(c *Content) bool { return c.Buyer.Name != "" }, missing("the buyer name (BT-44)")},
	// BR-08: an invoice has the seller's postal address.
	{"BR-08", func(c *Content) bool { return c.Seller.Address.Given }, missing("the seller postal address (BG-5)")},
	// BR-09: the seller's postal address has a country code.
	{"BR-09", func(c *Content) bool { return c.Seller.Address.Country != "" }, missing("the seller country code (BT-40)")},
	// BR-10: an invoice has the buyer's postal address.
	{"BR-10", func(c *Content) bool { return c.Buyer.Address.Given }, missing("the buyer postal address (BG-8)")},
	// BR-11: the buyer's postal address has a country code.
	{"BR-11", func(c *Content) bool { return c.Buyer.Address.Country != "" }, missing("the buyer country code (BT-55)")},
	// BR-12: an invoice has the sum of invoice line net amounts.
	{"BR-12", func(c *Content) bool { return present(c.Totals.LineTotal) }, missing("the sum of line net amounts (BT-106)")},
	// BR-13: an invoice has the total without VAT.
	{"BR-13", func(c *Content) bool { return present(c.Totals.TaxBasis) }, missing("the invoice total without VAT (BT-109)")},
	// BR-14: an invoice has the total with VAT.
	{"BR-14", func(c *Content) bool { return present(c.Totals.GrandTotal) }, missing("the invoice total with VAT (BT-112)")},
	// BR-15: an invoice has the amount due for payment.
	{"BR-15", func(c *Content) bool { return present(c.Totals.DuePayable) }, missing("the amount due for payment (BT-115)")},
	// BR-16: an invoice has at least one line.
	{"BR-16", func(c *Content) bool { return len(c.Lines) > 0 }, func(*Content) string { return "the invoice has no invoice line (BG-25)" }},
	// BR-CO-18: an invoice has at least one VAT breakdown.
	{"BR-CO-18", func(c *Content) bool { return len(c.VAT) > 0 }, func(*Content) string { return "the invoice has no VAT breakdown (BG-23)" }},
	// BR-CO-26: the seller is identified by an identifier (BT-29), a
	// legal registration identifier (BT-30) or a VAT identifier (BT-31).
	{"BR-CO-26", func(c *Content) bool {
		return len(c.Seller.IDs) > 0 || c.Seller.LegalID != "" || c.Seller.VATID != ""
	}, func(*Content) string {
		return "the seller has neither an identifier (BT-29), a legal registration identifier (BT-30) nor a VAT identifier (BT-31)"
	}},
	// BR-53: with a VAT accounting currency (BT-6), the VAT total in that
	// currency (BT-111) is given.
	{"BR-53", func(c *Content) bool { return c.TaxCurrency == "" || present(c.Totals.TaxTotalAcct) }, func(c *Content) string {
		return fmt.Sprintf("the VAT accounting currency (BT-6) is %s, but the invoice total VAT in that currency (BT-111) is missing", c.TaxCurrency)
	}},
}

func missing(what string) func(*Content) string {
	return func(*Content) string { return what + " is missing" }
}

// lineName names line i for messages.
func lineName(i int, l Line) string {
	if l.ID != "" {
		return fmt.Sprintf("invoice line %q", l.ID)
	}
	return fmt.Sprintf("the invoice line at position %d", i+1)
}

// lineRules are the rules each invoice line keeps. check returns what is
// wrong, to follow the line's name, or "".
var lineRules = []struct {
	id    string
	check func(Line) string
}{
	// BR-21: each line has an identifier.
	{"BR-21", func(l Line) string { return when(l.ID == "", "has no line identifier (BT-126)") }},
	// BR-22: each line has an invoiced quantity.
	{"BR-22", func(l Line) string { return when(!present(l.Quantity), "has no invoiced quantity (BT-129)") }},
	// BR-23: each line has a unit of measure for its quantity.
	{"BR-23", func(l Line) string { return when(l.Unit == "", "has no unit of measure code (BT-130)") }},
	// BR-24: each line has a net amount.
	{"BR-24", func(l Line) string { return when(!present(l.NetAmount), "has no line net amount (BT-131)") }},
	// BR-25: each line names its item.
	{"BR-25", func(l Line) string { return when(l.Name == "", "has no item name (BT-153)") }},
	// BR-26: each line has an item net price.
	{"BR-26", func(l Line) string { return when(!present(l.NetPrice), "has no item net price (BT-146)") }},
	// BR-27: the item net price is not negative.
	{"BR-27", func(l Line) string {
		return when(l.NetPrice.Set && l.NetPrice.Sign() < 0, "has a negative item net price (BT-146) of "+show(l.NetPrice))
	}},
	// BR-28: the item gross price is not negative.
	{"BR-28", func(l Line) string {
		return when(l.GrossPrice.Set && l.GrossPrice.Sign() < 0, "has a negative item gross price (BT-148) of "+show(l.GrossPrice))
	}},
	// BR-CO-04: each line has a VAT category code.
	{"BR-CO-04", func(l Line) string { return when(l.VATCategory == "", "has no VAT category code (BT-151)") }},
}

func when(broken bool, msg string) string {
	if broken {
		return msg
	}
	return ""
}

// acRule is a rule each allowance or charge of one kind keeps.
type acRule struct {
	id    string
	kind  acKind
	check func(AllowanceCharge) string
}

type acKind int

const (
	docAllowance acKind = iota
	docCharge
	lineAllowance
	lineCharge
)

// allowanceChargeRules are the rules on allowances and charges, at
// document level (BG-20, BG-21) and on lines (BG-27, BG-28).
var allowanceChargeRules = []acRule{
	// BR-31: each document level allowance has an amount.
	{"BR-31", docAllowance, needAmount("BT-92")},
	// BR-32: each document level allowance has a VAT category code.
	{"BR-32", docAllowance, needCategory("BT-95")},
	// BR-33: each document level allowance has a reason or a reason code.
	{"BR-33", docAllowance, needReason("BT-97", "BT-98")},
	// BR-36: each document level charge has an amount.
	{"BR-36", docCharge, needAmount("BT-99")},
	// BR-37: each document level charge has a VAT category code.
	{"BR-37", docCharge, needCategory("BT-102")},
	// BR-38: each document level charge has a reason or a reason code.
	{"BR-38", docCharge, needReason("BT-104", "BT-105")},
	// BR-41: each line allowance has an amount.
	{"BR-41", lineAllowance, needAmount("BT-136")},
	// BR-42: each line allowance has a reason or a reason code.
	{"BR-42", lineAllowance, needReason("BT-139", "BT-140")},
	// BR-43: each line charge has an amount.
	{"BR-43", lineCharge, needAmount("BT-141")},
	// BR-44: each line charge has a reason or a reason code.
	{"BR-44", lineCharge, needReason("BT-144", "BT-145")},
	// BR-CO-21 to BR-CO-24 repeat BR-33, BR-38, BR-42 and BR-44, and the
	// CEN schematron reports both.
	{"BR-CO-21", docAllowance, needReason("BT-97", "BT-98")},
	{"BR-CO-22", docCharge, needReason("BT-104", "BT-105")},
	{"BR-CO-23", lineAllowance, needReason("BT-139", "BT-140")},
	{"BR-CO-24", lineCharge, needReason("BT-144", "BT-145")},
}

func needAmount(bt string) func(AllowanceCharge) string {
	return func(a AllowanceCharge) string { return when(!present(a.Amount), "has no amount ("+bt+")") }
}

func needCategory(bt string) func(AllowanceCharge) string {
	return func(a AllowanceCharge) string { return when(a.VATCategory == "", "has no VAT category code ("+bt+")") }
}

func needReason(reason, code string) func(AllowanceCharge) string {
	return func(a AllowanceCharge) string {
		return when(a.Reason == "" && a.ReasonCode == "", "has neither a reason ("+reason+") nor a reason code ("+code+")")
	}
}

func (r acRule) judge(j *judge) {
	each := func(list []AllowanceCharge, name func(k int) string) {
		for k, a := range list {
			if msg := r.check(a); msg != "" {
				j.fatal(r.id, "%s %s", name(k), msg)
			}
		}
	}
	switch r.kind {
	case docAllowance:
		each(j.c.Allowances, func(k int) string { return fmt.Sprintf("document level allowance %d", k+1) })
	case docCharge:
		each(j.c.Charges, func(k int) string { return fmt.Sprintf("document level charge %d", k+1) })
	case lineAllowance, lineCharge:
		for i, l := range j.c.Lines {
			list, what := l.Allowances, "allowance"
			if r.kind == lineCharge {
				list, what = l.Charges, "charge"
			}
			each(list, func(k int) string { return fmt.Sprintf("%s %d on %s", what, k+1, lineName(i, l)) })
		}
	}
}

// vatBreakdownRules are the rules each VAT breakdown (BG-23) keeps.
var vatBreakdownRules = []struct {
	id    string
	check func(VATBreakdown) string
}{
	// BR-45: each VAT breakdown has a taxable amount.
	{"BR-45", func(v VATBreakdown) string { return when(!present(v.Basis), "has no taxable amount (BT-116)") }},
	// BR-46: each VAT breakdown has a tax amount.
	{"BR-46", func(v VATBreakdown) string { return when(!present(v.Tax), "has no tax amount (BT-117)") }},
	// BR-47: each VAT breakdown has a VAT category code.
	{"BR-47", func(v VATBreakdown) string { return when(v.Category == "", "has no VAT category code (BT-118)") }},
	// BR-48: each VAT breakdown has a rate, unless its category is O,
	// not subject to VAT.
	{"BR-48", func(v VATBreakdown) string {
		return when(!present(v.Rate) && v.Category != "O", "has no VAT rate (BT-119), which only category O may omit")
	}},
}

// otherRules are the rules that look across the invoice.
var otherRules = []func(*judge){
	ruleBR18to20and56,
	ruleBR49,
	ruleBR50and61,
	ruleBRCO09,
	ruleBRCO10,
	ruleBRCO11,
	ruleBRCO12,
	ruleBRCO13,
	ruleBRCO14,
	ruleBRCO15,
	ruleBRCO16,
	ruleBRCO17,
	ruleBR17,
	ruleBR29andCO19,
	ruleBR30andCO20,
	ruleBR51,
	ruleBR52,
	ruleBR54,
	ruleBR55,
	ruleBR57,
	ruleBR62and63,
	ruleBR64and65,
	ruleBRCO03,
	ruleBRB,
}

// ruleBR18to20and56: a seller tax representative (BG-11) has a name
// (BR-18), a postal address (BR-19) with a country code (BR-20), and a VAT
// identifier (BR-56).
func ruleBR18to20and56(j *judge) {
	r := j.c.TaxRep
	if !r.Given {
		return
	}
	if r.Name == "" {
		j.fatal("BR-18", "the seller tax representative (BG-11) has no name (BT-62)")
	}
	if !r.Address.Given {
		j.fatal("BR-19", "the seller tax representative (BG-11) has no postal address (BG-12)")
	}
	if r.Address.Country == "" {
		j.fatal("BR-20", "the seller tax representative (BG-11) has no country code (BT-69)")
	}
	if r.VATID == "" {
		j.fatal("BR-56", "the seller tax representative (BG-11) has no VAT identifier (BT-63)")
	}
}

// ruleBR49: each payment instruction (BG-16) has a payment means type
// code (BT-81).
func ruleBR49(j *judge) {
	for i, p := range j.c.Payments {
		if p.TypeCode == "" {
			j.fatal("BR-49", "payment instruction %d has no payment means type code (BT-81)", i+1)
		}
	}
}

// ruleBR50and61: the payee's account (BG-17) of a credit transfer,
// payment means type code 30 or 58, has a payment account identifier
// (BT-84): BR-50 asks for one that is not blank, BR-61 for the element.
// An empty element counts as absent here, so both rules break together;
// without the account the CEN schematron judges neither.
func ruleBR50and61(j *judge) {
	for i, p := range j.c.Payments {
		if (p.TypeCode == "30" || p.TypeCode == "58") && p.AccountGiven && p.IBAN == "" && p.Account == "" {
			for _, rule := range []string{"BR-50", "BR-61"} {
				j.fatal(rule, "payment instruction %d is a credit transfer (BT-81 %s) whose account (BG-17) has no payment account identifier (BT-84)", i+1, p.TypeCode)
			}
		}
	}
}

// ruleBRCO09: the seller's (BT-31), the tax representative's (BT-63) and
// the buyer's (BT-48) VAT identifiers start with a country code.
func ruleBRCO09(j *judge) {
	for _, p := range []struct{ id, what string }{
		{j.c.Seller.VATID, "the seller VAT identifier (BT-31)"},
		{j.c.TaxRep.VATID, "the seller tax representative VAT identifier (BT-63)"},
		{j.c.Buyer.VATID, "the buyer VAT identifier (BT-48)"},
	} {
		if p.id == "" {
			continue
		}
		// The CEN schematron's list is ISO 3166-1 alpha-2 with 1A and XI, as
		// BR-CL-14's; the rule's text also allows EL for Greece.
		if len(p.id) < 2 || !iso3166[p.id[:2]] && p.id[:2] != "EL" {
			j.fatal("BR-CO-09", "%s %q does not start with an ISO 3166-1 alpha-2 country code", p.what, p.id)
		}
	}
}

// ruleBRCO10: the sum of line net amounts (BT-106) is the sum of the
// lines' net amounts (BT-131), rounded to two decimals.
func ruleBRCO10(j *judge) {
	t := j.c.Totals.LineTotal
	if !t.Set {
		return
	}
	var rs []*big.Rat
	for _, l := range j.c.Lines {
		if !usable(l.NetAmount) {
			return
		}
		rs = append(rs, l.NetAmount.Rat())
	}
	if want := round2(sum(rs...)); !equal(t.Rat(), want) {
		j.fatal("BR-CO-10", "the sum of line net amounts (BT-106) is %s, but the line net amounts (BT-131) add up to %s", show(t), num(want))
	}
}

// ruleBRCO11: the sum of allowances (BT-107) is the sum of the document
// level allowance amounts (BT-92).
func ruleBRCO11(j *judge) {
	j.totalOf("BR-CO-11", j.c.Totals.AllowanceTotal, j.c.Allowances, "the sum of allowances (BT-107)", "document level allowance amounts (BT-92)")
}

// ruleBRCO12: the sum of charges (BT-108) is the sum of the document
// level charge amounts (BT-99).
func ruleBRCO12(j *judge) {
	j.totalOf("BR-CO-12", j.c.Totals.ChargeTotal, j.c.Charges, "the sum of charges (BT-108)", "document level charge amounts (BT-99)")
}

// totalOf judges a total against its allowances or charges. Without any,
// the total may be absent; with some, it must be there.
func (j *judge) totalOf(rule string, total Amount, list []AllowanceCharge, what, parts string) {
	if !usable(total) {
		return
	}
	var rs []*big.Rat
	for _, a := range list {
		if !usable(a.Amount) {
			return
		}
		rs = append(rs, a.Amount.Rat())
	}
	if !total.Set {
		if len(list) > 0 {
			j.fatal(rule, "%s is missing, but the invoice has %d %s adding up to %s", what, len(list), parts, num(round2(sum(rs...))))
		}
		return
	}
	if want := round2(sum(rs...)); !equal(total.Rat(), want) {
		j.fatal(rule, "%s is %s, but the %s add up to %s", what, show(total), parts, num(want))
	}
}

// ruleBRCO13: the total without VAT (BT-109) is the sum of line net
// amounts (BT-106) less allowances (BT-107) plus charges (BT-108).
func ruleBRCO13(j *judge) {
	t := j.c.Totals
	if !t.TaxBasis.Set || !t.LineTotal.Set || !usable(t.AllowanceTotal, t.ChargeTotal) {
		return
	}
	want := round2(sum(t.LineTotal.Rat(), new(big.Rat).Neg(t.AllowanceTotal.Rat()), t.ChargeTotal.Rat()))
	if !equal(t.TaxBasis.Rat(), want) {
		j.fatal("BR-CO-13", "the invoice total without VAT (BT-109) is %s, but the line net amounts less allowances plus charges (BT-106 - BT-107 + BT-108) are %s", show(t.TaxBasis), num(want))
	}
}

// ruleBRCO14: the invoice total VAT (BT-110) is the sum of the VAT
// breakdowns' tax amounts (BT-117).
func ruleBRCO14(j *judge) {
	t := j.c.Totals.TaxTotal
	if !t.Set {
		return
	}
	var rs []*big.Rat
	for _, v := range j.c.VAT {
		if !usable(v.Tax) {
			return
		}
		rs = append(rs, v.Tax.Rat())
	}
	if want := round2(sum(rs...)); !equal(t.Rat(), want) {
		j.fatal("BR-CO-14", "the invoice total VAT (BT-110) is %s, but the VAT breakdowns' tax amounts (BT-117) add up to %s", show(t), num(want))
	}
}

// ruleBRCO15: the total with VAT (BT-112) is the total without VAT
// (BT-109) plus the total VAT (BT-110). The schematron reads BT-110 by the
// invoice currency, so without one (BR-05) the rule says nothing.
func ruleBRCO15(j *judge) {
	t := j.c.Totals
	if j.c.Currency == "" || !t.GrandTotal.Set || !t.TaxBasis.Set || !usable(t.TaxTotal) {
		return
	}
	want := round2(sum(t.TaxBasis.Rat(), t.TaxTotal.Rat()))
	if !equal(t.GrandTotal.Rat(), want) {
		j.fatal("BR-CO-15", "the invoice total with VAT (BT-112) is %s, but the total without VAT plus VAT (BT-109 + BT-110) is %s", show(t.GrandTotal), num(want))
	}
}

// ruleBRCO16: the amount due (BT-115) is the total with VAT (BT-112) less
// the paid amount (BT-113) plus the rounding amount (BT-114).
func ruleBRCO16(j *judge) {
	t := j.c.Totals
	if !t.DuePayable.Set || !t.GrandTotal.Set || !usable(t.Prepaid, t.Rounding) {
		return
	}
	want := sum(t.GrandTotal.Rat(), new(big.Rat).Neg(t.Prepaid.Rat()), t.Rounding.Rat())
	if !equal(t.DuePayable.Rat(), want) {
		j.fatal("BR-CO-16", "the amount due for payment (BT-115) is %s, but the total with VAT less paid amount plus rounding (BT-112 - BT-113 + BT-114) is %s", show(t.DuePayable), num(want))
	}
}

// ruleBRCO17: a VAT breakdown's tax amount (BT-117) is its taxable amount
// (BT-116) times its rate (BT-119) / 100, rounded to two decimals. The CEN
// schematron accepts a difference of up to one unit of the currency, and
// for a rate that rounds to zero any tax that rounds to zero; within that
// tolerance a difference is a warning.
func ruleBRCO17(j *judge) {
	for i, v := range j.c.VAT {
		if !v.Basis.Set || !v.Tax.Set || !usable(v.Rate) {
			continue
		}
		rate, tax := v.Rate.Rat(), v.Tax.Rat()
		want := round2(mul(v.Basis.Rat(), rate, big.NewRat(1, 100)))
		if equal(tax, want) {
			continue
		}
		var ok bool
		if xpathRound(rate).Sign() == 0 {
			ok = xpathRound(tax).Sign() == 0
		} else {
			// |BT-117| - 1 <= round(|BT-116| x BT-119 / 100, 2) <= |BT-117| + 1
			lim := round2(mul(abs(v.Basis.Rat()), rate, big.NewRat(1, 100)))
			at := abs(tax)
			ok = sum(at, big.NewRat(-1, 1)).Cmp(lim) <= 0 && sum(at, big.NewRat(1, 1)).Cmp(lim) >= 0
		}
		sev := Fatal
		if ok {
			sev = Warning
		}
		j.add("BR-CO-17", sev, "VAT breakdown %d has the tax amount (BT-117) %s, but its taxable amount %s at %s%% (BT-116 x BT-119 / 100) gives %s",
			i+1, show(v.Tax), show(v.Basis), pct(rate), num(want))
	}
}

// catSum adds up the amounts of one VAT category, or of one category and
// rate: line net amounts, document level charges and allowances.
type catSum struct {
	lines, charges, allowances []*big.Rat
	tainted                    bool // an amount or rate in it is unreadable
}

// taxable is the taxable amount the VAT breakdown rules expect: each sum
// rounded to two decimals, lines plus charges less allowances.
func (s *catSum) taxable() *big.Rat {
	return sum(round2(sum(s.lines...)), round2(sum(s.charges...)), new(big.Rat).Neg(round2(sum(s.allowances...))))
}

// categorySums groups the invoice's amounts by category (key "S") and by
// category and rate (key "S|19").
func categorySums(c *Content) map[string]*catSum {
	m := map[string]*catSum{}
	get := func(k string) *catSum {
		if m[k] == nil {
			m[k] = &catSum{}
		}
		return m[k]
	}
	addTo := func(cat string, rate, amt Amount, pick func(*catSum) *[]*big.Rat) {
		if cat == "" {
			return
		}
		keys := []string{cat}
		if rate.Set {
			keys = append(keys, cat+"|"+rate.Rat().RatString())
		}
		for _, k := range keys {
			s := get(k)
			if unreadable(amt) || unreadable(rate) {
				s.tainted = true
			}
			if amt.Set {
				*pick(s) = append(*pick(s), amt.Rat())
			}
		}
	}
	for _, l := range c.Lines {
		addTo(l.VATCategory, l.VATRate, l.NetAmount, func(s *catSum) *[]*big.Rat { return &s.lines })
	}
	for _, a := range c.Charges {
		addTo(a.VATCategory, a.VATRate, a.Amount, func(s *catSum) *[]*big.Rat { return &s.charges })
	}
	for _, a := range c.Allowances {
		addTo(a.VATCategory, a.VATRate, a.Amount, func(s *catSum) *[]*big.Rat { return &s.allowances })
	}
	return m
}

// vatCategory describes the rules of one VAT category, numbered alike in
// EN 16931: 01 the breakdown, 02 to 04 the parties' identifiers on lines,
// allowances and charges, 05 to 07 their rates, 08 the taxable amount,
// 09 the tax amount and 10 the exemption reason.
type vatCategory struct {
	code   string // BT-118 / BT-151 / BT-95 / BT-102
	prefix string // the rules' prefix, such as "BR-S"
	name   string // the category's name in the rules

	oneBreakdown bool    // 01: exactly one breakdown, rather than at least one
	ids          idRule  // 02 to 04
	lineRate     rateFor // 05
	acRate       rateFor // 06 and 07
	basis        basisBy // 08
	tax          taxIs   // 09
	exemption    bool    // 10: true when an exemption reason is required, false when forbidden
}

type idRule int

const (
	sellerVATOrTaxNo     idRule = iota // seller VAT id, seller tax number or tax representative VAT id
	sellerVAT                          // seller or tax representative VAT id
	sellerVATAndBuyerVAT               // that, and the buyer's VAT id
	sellerAnyAndBuyerAny               // seller VAT id or tax number, and buyer VAT id or legal id
	noVATIDs                           // no seller, tax representative or buyer VAT id
)

type rateFor int

const (
	ratePositive rateFor = iota
	rateZero
	rateNonNegative
	rateAbsent
)

type basisBy int

const (
	basisPerRate        basisBy = iota // per rate, exactly
	basisPerCategoryTol                // per category, within one unit
	basisPerCategory                   // per category, exactly
)

type taxIs int

const (
	taxProduct taxIs = iota // taxable amount times rate, within one unit
	taxZero
	taxUnchecked
)

// vatCategories are the VAT categories of UNTDID 5305 that EN 16931
// gives rules for, in the order of the standard.
var vatCategories = []vatCategory{
	{code: "S", prefix: "BR-S", name: "standard rated", ids: sellerVATOrTaxNo, lineRate: ratePositive, acRate: ratePositive, basis: basisPerRate, tax: taxProduct},
	{code: "Z", prefix: "BR-Z", name: "zero rated", oneBreakdown: true, ids: sellerVATOrTaxNo, lineRate: rateZero, acRate: rateZero, basis: basisPerCategoryTol, tax: taxZero},
	{code: "E", prefix: "BR-E", name: "exempt from VAT", oneBreakdown: true, ids: sellerVATOrTaxNo, lineRate: rateZero, acRate: rateZero, basis: basisPerCategoryTol, tax: taxZero, exemption: true},
	{code: "AE", prefix: "BR-AE", name: "reverse charge", oneBreakdown: true, ids: sellerAnyAndBuyerAny, lineRate: rateZero, acRate: rateZero, basis: basisPerCategoryTol, tax: taxZero, exemption: true},
	{code: "K", prefix: "BR-IC", name: "intra-community supply", oneBreakdown: true, ids: sellerVATAndBuyerVAT, lineRate: rateZero, acRate: rateZero, basis: basisPerCategoryTol, tax: taxZero, exemption: true},
	{code: "G", prefix: "BR-G", name: "export outside the EU", oneBreakdown: true, ids: sellerVAT, lineRate: rateZero, acRate: rateZero, basis: basisPerCategoryTol, tax: taxZero, exemption: true},
	{code: "O", prefix: "BR-O", name: "not subject to VAT", oneBreakdown: true, ids: noVATIDs, lineRate: rateAbsent, acRate: rateAbsent, basis: basisPerCategory, tax: taxZero, exemption: true},
	{code: "L", prefix: "BR-IP", name: "IGIC (Canary Islands)", ids: sellerVATOrTaxNo, lineRate: ratePositive, acRate: rateNonNegative, basis: basisPerRate, tax: taxUnchecked},
	{code: "M", prefix: "BR-IG", name: "IPSI (Ceuta and Melilla)", ids: sellerVATOrTaxNo, lineRate: rateNonNegative, acRate: rateNonNegative, basis: basisPerRate, tax: taxUnchecked},
}

func (v vatCategory) rule(n int) string { return fmt.Sprintf("%s-%02d", v.prefix, n) }

// category judges the rules of one VAT category.
func (j *judge) category(v vatCategory) {
	c := j.c
	var lines []string
	for i, l := range c.Lines {
		if l.VATCategory == v.code {
			lines = append(lines, lineName(i, l))
		}
	}
	allowances := acWith(c.Allowances, v.code)
	charges := acWith(c.Charges, v.code)
	var breakdowns []int
	for i, b := range c.VAT {
		if b.Category == v.code {
			breakdowns = append(breakdowns, i)
		}
	}
	used := len(lines)+len(allowances)+len(charges) > 0

	// 01: a category in use has a VAT breakdown; for the categories
	// without a rate exactly one, and none when the category is unused.
	switch {
	case used && len(breakdowns) == 0:
		j.fatal(v.rule(1), "the invoice has lines, allowances or charges in VAT category %s (%s), but no VAT breakdown (BG-23) for it", v.code, v.name)
	case v.oneBreakdown && used && len(breakdowns) > 1:
		j.fatal(v.rule(1), "the invoice has %d VAT breakdowns (BG-23) in VAT category %s (%s), not one", len(breakdowns), v.code, v.name)
	case v.oneBreakdown && !used && len(breakdowns) > 0:
		j.fatal(v.rule(1), "the invoice has a VAT breakdown (BG-23) in VAT category %s (%s), but no line, allowance or charge in it", v.code, v.name)
	}

	// 02 to 04: the parties are identified for VAT as the category needs.
	if msg := j.idsMissing(v.ids); msg != "" {
		for _, k := range []struct {
			n     int
			what  string
			count int
		}{{2, "an invoice line", len(lines)}, {3, "a document level allowance", len(allowances)}, {4, "a document level charge", len(charges)}} {
			if k.count > 0 {
				j.fatal(v.rule(k.n), "%s is in VAT category %s (%s), but %s", k.what, v.code, v.name, msg)
			}
		}
	}

	// 05 to 07: the rates of lines, allowances and charges.
	for i, l := range c.Lines {
		if l.VATCategory == v.code {
			j.rate(v, 5, v.lineRate, l.VATRate, lineName(i, l), "BT-152")
		}
	}
	for _, k := range allowances {
		j.rate(v, 6, v.acRate, c.Allowances[k].VATRate, fmt.Sprintf("document level allowance %d", k+1), "BT-96")
	}
	for _, k := range charges {
		j.rate(v, 7, v.acRate, c.Charges[k].VATRate, fmt.Sprintf("document level charge %d", k+1), "BT-103")
	}

	for _, i := range breakdowns {
		b := c.VAT[i]
		j.basis(v, i, b)
		j.tax(v, i, b)
		// 10: the exemption reason is required or forbidden.
		has := b.ExemptReason != "" || b.ExemptCode != ""
		switch {
		case v.exemption && !has:
			j.fatal(v.rule(10), "VAT breakdown %d is in VAT category %s (%s) but has neither an exemption reason (BT-120) nor an exemption reason code (BT-121)", i+1, v.code, v.name)
		case !v.exemption && has:
			j.fatal(v.rule(10), "VAT breakdown %d is in VAT category %s (%s) but has an exemption reason (BT-120) or exemption reason code (BT-121)", i+1, v.code, v.name)
		}
		if v.code == "K" {
			j.intraCommunity(i)
		}
	}

	// BR-O-11 to BR-O-14: an invoice not subject to VAT has nothing in
	// another category.
	if v.code == "O" && len(breakdowns) > 0 {
		j.onlyO()
	}
}

func acWith(list []AllowanceCharge, code string) []int {
	var out []int
	for k, a := range list {
		if a.VATCategory == code {
			out = append(out, k)
		}
	}
	return out
}

// idsMissing says which VAT identifiers the rule lacks, or "".
func (j *judge) idsMissing(r idRule) string {
	s, b, t := j.c.Seller, j.c.Buyer, j.c.TaxRep
	switch r {
	case sellerVATOrTaxNo:
		if s.VATID == "" && s.TaxNumber == "" && t.VATID == "" {
			return "the invoice has neither a seller VAT identifier (BT-31), a seller tax registration identifier (BT-32) nor a seller tax representative VAT identifier (BT-63)"
		}
	case sellerVAT:
		if s.VATID == "" && t.VATID == "" {
			return "the invoice has neither a seller VAT identifier (BT-31) nor a seller tax representative VAT identifier (BT-63)"
		}
	case sellerVATAndBuyerVAT:
		if s.VATID == "" && t.VATID == "" {
			return "the invoice has neither a seller VAT identifier (BT-31) nor a seller tax representative VAT identifier (BT-63)"
		}
		if b.VATID == "" {
			return "the invoice has no buyer VAT identifier (BT-48)"
		}
	case sellerAnyAndBuyerAny:
		if s.VATID == "" && s.TaxNumber == "" && t.VATID == "" {
			return "the invoice has neither a seller VAT identifier (BT-31), a seller tax registration identifier (BT-32) nor a seller tax representative VAT identifier (BT-63)"
		}
		if b.VATID == "" && b.LegalID == "" {
			return "the invoice has neither a buyer VAT identifier (BT-48) nor a buyer legal registration identifier (BT-47)"
		}
	case noVATIDs:
		var has []string
		if s.VATID != "" {
			has = append(has, "a seller VAT identifier (BT-31)")
		}
		if t.VATID != "" {
			has = append(has, "a seller tax representative VAT identifier (BT-63)")
		}
		if b.VATID != "" {
			has = append(has, "a buyer VAT identifier (BT-48)")
		}
		if len(has) > 0 {
			return "the invoice has " + strings.Join(has, " and ")
		}
	}
	return ""
}

// rate judges the rate of a line, allowance or charge in category v.
func (j *judge) rate(v vatCategory, n int, want rateFor, r Amount, who, bt string) {
	if unreadable(r) {
		return
	}
	var ok bool
	var need string
	switch want {
	case ratePositive:
		ok, need = r.Set && r.Sign() > 0, "greater than zero"
	case rateZero:
		ok, need = r.Set && r.Sign() == 0, "0"
	case rateNonNegative:
		ok, need = r.Set && r.Sign() >= 0, "0 or greater"
	case rateAbsent:
		if present(r) {
			j.fatal(v.rule(n), "%s is in VAT category %s (%s) but has a VAT rate (%s) of %s%%, which it must not have", who, v.code, v.name, bt, pct(r.Rat()))
		}
		return
	}
	if ok {
		return
	}
	if !r.Set {
		j.fatal(v.rule(n), "%s is in VAT category %s (%s) but has no VAT rate (%s), which must be %s", who, v.code, v.name, bt, need)
		return
	}
	j.fatal(v.rule(n), "%s is in VAT category %s (%s) with a VAT rate (%s) of %s%%, which must be %s", who, v.code, v.name, bt, pct(r.Rat()), need)
}

// basis judges rule 08: a VAT breakdown's taxable amount is the line net
// amounts plus charges less allowances in its category, or in its
// category and rate.
func (j *judge) basis(v vatCategory, i int, b VATBreakdown) {
	if !b.Basis.Set {
		return
	}
	key, scope := v.code, "VAT category "+v.code
	if v.basis == basisPerRate {
		if !b.Rate.Set {
			return
		}
		key = v.code + "|" + b.Rate.Rat().RatString()
		scope = fmt.Sprintf("VAT category %s at %s%%", v.code, pct(b.Rate.Rat()))
	}
	s := j.sums[key]
	if s == nil {
		s = &catSum{}
	}
	// The category's own sum is tainted by an unreadable amount or rate
	// anywhere in it, which might belong to any rate.
	if all := j.sums[v.code]; s.tainted || all != nil && all.tainted {
		return
	}
	want := s.taxable()
	got := b.Basis.Rat()
	if equal(got, want) {
		return
	}
	sev := Fatal
	if v.basis == basisPerCategoryTol {
		// BT-116 - 1 < expected < BT-116 + 1
		if sum(got, big.NewRat(-1, 1)).Cmp(want) < 0 && sum(got, big.NewRat(1, 1)).Cmp(want) > 0 {
			sev = Warning
		}
	}
	j.add(v.rule(8), sev, "VAT breakdown %d has the taxable amount (BT-116) %s, but the line net amounts plus charges less allowances in %s (BT-131 + BT-99 - BT-92) are %s",
		i+1, show(b.Basis), scope, num(want))
}

// tax judges rule 09: a VAT breakdown's tax amount is zero, or for
// category S its taxable amount times its rate.
func (j *judge) tax(v vatCategory, i int, b VATBreakdown) {
	if !b.Tax.Set {
		return
	}
	switch v.tax {
	case taxZero:
		if b.Tax.Sign() != 0 {
			j.fatal(v.rule(9), "VAT breakdown %d is in VAT category %s (%s) but has the tax amount (BT-117) %s, not 0", i+1, v.code, v.name, show(b.Tax))
		}
	case taxProduct:
		if !b.Basis.Set || !b.Rate.Set {
			return
		}
		// |BT-117| - 1 < round(|BT-116| x BT-119 / 100, 2) < |BT-117| + 1;
		// an exact difference within that is BR-CO-17's warning.
		want := round2(mul(abs(b.Basis.Rat()), b.Rate.Rat(), big.NewRat(1, 100)))
		at := abs(b.Tax.Rat())
		if sum(at, big.NewRat(-1, 1)).Cmp(want) < 0 && sum(at, big.NewRat(1, 1)).Cmp(want) > 0 {
			return
		}
		j.fatal(v.rule(9), "VAT breakdown %d has the tax amount (BT-117) %s, more than one unit away from its taxable amount %s at %s%% (BT-116 x BT-119 / 100), which gives %s",
			i+1, show(b.Tax), show(b.Basis), pct(b.Rate.Rat()), num(want))
	}
}

// onlyO judges BR-O-11 to BR-O-14: with a VAT breakdown in category O,
// no other breakdown (11), line (12), allowance (13) or charge (14) is in
// another category.
func (j *judge) onlyO() {
	c := j.c
	other := func(cat string) bool { return cat != "" && cat != "O" }
	var cats []string
	for _, b := range c.VAT {
		if other(b.Category) {
			cats = append(cats, b.Category)
		}
	}
	if len(cats) > 0 {
		j.fatal("BR-O-11", "the invoice has a VAT breakdown in VAT category O (not subject to VAT) and others in VAT categories %s", strings.Join(cats, ", "))
	}
	for i, l := range c.Lines {
		if other(l.VATCategory) {
			j.fatal("BR-O-12", "the invoice has a VAT breakdown in VAT category O (not subject to VAT), but %s is in VAT category %s", lineName(i, l), l.VATCategory)
		}
	}
	for k, a := range c.Allowances {
		if other(a.VATCategory) {
			j.fatal("BR-O-13", "the invoice has a VAT breakdown in VAT category O (not subject to VAT), but document level allowance %d is in VAT category %s", k+1, a.VATCategory)
		}
	}
	for k, a := range c.Charges {
		if other(a.VATCategory) {
			j.fatal("BR-O-14", "the invoice has a VAT breakdown in VAT category O (not subject to VAT), but document level charge %d is in VAT category %s", k+1, a.VATCategory)
		}
	}
}

// decimals judges the BR-DEC rules: amounts carry at most two decimals.
// BR-DEC-13 and BR-DEC-15 judge the value, so 19.000 passes; the others
// count the digits written.
func (j *judge) decimals() {
	c := j.c
	check := func(rule string, a Amount, byValue bool, format string, args ...any) {
		if !a.Set {
			return
		}
		if byValue {
			if equal(a.Rat(), round2(a.Rat())) {
				return
			}
		} else if a.Decimals() <= 2 {
			return
		}
		j.fatal(rule, "%s is %s, with more than two decimals", fmt.Sprintf(format, args...), strings.TrimSpace(a.Text))
	}
	for i, a := range c.Allowances {
		check("BR-DEC-01", a.Amount, false, "the amount (BT-92) of document level allowance %d", i+1)
		check("BR-DEC-02", a.BaseAmount, false, "the base amount (BT-93) of document level allowance %d", i+1)
	}
	for i, a := range c.Charges {
		check("BR-DEC-05", a.Amount, false, "the amount (BT-99) of document level charge %d", i+1)
		check("BR-DEC-06", a.BaseAmount, false, "the base amount (BT-100) of document level charge %d", i+1)
	}
	t := c.Totals
	check("BR-DEC-09", t.LineTotal, false, "the sum of line net amounts (BT-106)")
	check("BR-DEC-10", t.AllowanceTotal, false, "the sum of allowances (BT-107)")
	check("BR-DEC-11", t.ChargeTotal, false, "the sum of charges (BT-108)")
	check("BR-DEC-12", t.TaxBasis, false, "the invoice total without VAT (BT-109)")
	check("BR-DEC-13", t.TaxTotal, true, "the invoice total VAT (BT-110)")
	check("BR-DEC-14", t.GrandTotal, false, "the invoice total with VAT (BT-112)")
	check("BR-DEC-15", t.TaxTotalAcct, true, "the invoice total VAT in accounting currency (BT-111)")
	check("BR-DEC-16", t.Prepaid, false, "the paid amount (BT-113)")
	check("BR-DEC-17", t.Rounding, false, "the rounding amount (BT-114)")
	check("BR-DEC-18", t.DuePayable, false, "the amount due for payment (BT-115)")
	for i, v := range c.VAT {
		check("BR-DEC-19", v.Basis, false, "the taxable amount (BT-116) of VAT breakdown %d", i+1)
		check("BR-DEC-20", v.Tax, false, "the tax amount (BT-117) of VAT breakdown %d", i+1)
	}
	for i, l := range c.Lines {
		n := lineName(i, l)
		check("BR-DEC-23", l.NetAmount, false, "the net amount (BT-131) of %s", n)
		for k, a := range l.Allowances {
			check("BR-DEC-24", a.Amount, false, "the amount (BT-136) of allowance %d on %s", k+1, n)
			check("BR-DEC-25", a.BaseAmount, false, "the base amount (BT-137) of allowance %d on %s", k+1, n)
		}
		for k, a := range l.Charges {
			check("BR-DEC-27", a.Amount, false, "the amount (BT-141) of charge %d on %s", k+1, n)
			check("BR-DEC-28", a.BaseAmount, false, "the base amount (BT-142) of charge %d on %s", k+1, n)
		}
	}
}

// mul multiplies rs.
func mul(rs ...*big.Rat) *big.Rat {
	t := big.NewRat(1, 1)
	for _, r := range rs {
		t.Mul(t, r)
	}
	return t
}

func abs(r *big.Rat) *big.Rat { return new(big.Rat).Abs(r) }

// xpathRound rounds r to an integer as XPath's round does: half up, toward
// positive infinity.
func xpathRound(r *big.Rat) *big.Int {
	h := new(big.Rat).Add(r, big.NewRat(1, 2))
	q := new(big.Int).Div(h.Num(), h.Denom()) // Euclidean: floor for a positive denominator
	return q
}

// show formats an amount for a message: its value with at least two
// decimals, or its text when it is not a number.
func show(a Amount) string {
	if !a.Set {
		return fmt.Sprintf("%q", a.Text)
	}
	return num(a.Rat())
}

// num formats r with two decimals, or as many more as it needs.
func num(r *big.Rat) string {
	for d := 2; d <= 12; d++ {
		s := r.FloatString(d)
		if back, ok := new(big.Rat).SetString(s); ok && back.Cmp(r) == 0 {
			return s
		}
	}
	return r.FloatString(12)
}

// pct formats a rate without trailing zeros: 19, 7, 5.5.
func pct(r *big.Rat) string {
	s := num(r)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// lessRule orders rule identifiers naturally: runs of digits compare by
// value, so BR-2 sorts before BR-10, and digits before letters, so BR-01
// sorts before BR-CO-04.
func lessRule(a, b string) bool {
	for a != "" && b != "" {
		ca, ra := chunk(a)
		cb, rb := chunk(b)
		if ca != cb {
			da, db := isDigit(ca[0]), isDigit(cb[0])
			switch {
			case da && db:
				na, nb := strings.TrimLeft(ca, "0"), strings.TrimLeft(cb, "0")
				if len(na) != len(nb) {
					return len(na) < len(nb)
				}
				if na != nb {
					return na < nb
				}
				return ca < cb
			case da:
				return true
			case db:
				return false
			default:
				return ca < cb
			}
		}
		a, b = ra, rb
	}
	return len(a) < len(b)
}

// chunk splits s into its leading run of digits or of non-digits and the
// rest.
func chunk(s string) (string, string) {
	d := isDigit(s[0])
	i := 1
	for i < len(s) && isDigit(s[i]) == d {
		i++
	}
	return s[:i], s[i:]
}

func isDigit(b byte) bool { return '0' <= b && b <= '9' }
