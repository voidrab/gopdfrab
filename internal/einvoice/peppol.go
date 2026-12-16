package einvoice

import (
	"math/big"
	"strconv"
	"strings"
	"time"
)

// The Peppol BIS Billing 3.0 rules that KoSIT merges into its XRechnung
// Schematron (xrechnung-schematron v2.6.0, src/xsl/rule-list.xml and
// peppol-into-xr.xsl, with Peppol BIS Billing 3.0.21): PEPPOL-EN16931-R001,
// R005, R008, R010, R020, R040 to R044, R046, R053 to R055, R061, R101,
// R110, R111, R120, R121 and R130, with KoSIT's changes. They apply to
// every XRechnung, CII and UBL alike, and are judged on the elements, as
// the Schematron states them:
//
//   - R008 lets UBL leave the order reference (BT-13) empty, which the UBL
//     schema needs when it has a sales order reference (BT-14), and lets
//     CII leave ApplicableHeaderTradeDelivery empty;
//   - R044 and R046 are added for CII;
//   - R053 and R055 are corrected for CII;
//   - R040 and R120 allow 0.5 instead of 0.02 for an invoice in HUF, and
//     R120 is a warning; for CII, R120 takes the gross price's base
//     quantity when the net price has none.
//
// Within a Schematron pattern each element is judged by its first matching
// rule only: an allowance or charge with a percentage and no base amount is
// judged by R041 alone, one with a base amount and no percentage by R042
// alone, and the others by R040 and R043.

// peppol judges the Peppol rules of an XRechnung.
func (j *judge) peppol() {
	if j.c.Syntax == UBL {
		j.peppolUBL()
	} else {
		j.peppolCII()
	}
}

// peppolFinding adds a finding of rule on the element n.
func (j *judge) peppolFinding(rule string, sev Severity, n *node, up []*node, msg string) {
	j.add(rule, sev, "%s (%s)", msg, location(n, up))
}

// dec reads the decimal value of an element, false when it is missing or
// not a number.
func dec(n *node) (*big.Rat, bool) {
	if n == nil {
		return nil, false
	}
	a := parseAmount(strValue(n))
	return a.Rat(), a.Set
}

// decOr reads the decimal value of an element, or def when it is missing.
// ok is false when it is there but not a number.
func decOr(n *node, def int64) (*big.Rat, bool) {
	if n == nil {
		return big.NewRat(def, 1), true
	}
	return dec(n)
}

// slackValue is how far a computed amount may be from the stated one:
// 0.02, or 0.5 for an invoice in Hungarian forint, whose amounts have no
// decimals.
func slackValue(currency *node) *big.Rat {
	if currency != nil && strValue(currency) == "HUF" {
		return big.NewRat(1, 2)
	}
	return big.NewRat(2, 100)
}

// slack is Peppol's u:slack: exp and val differ by at most s.
func slack(exp, val, s *big.Rat) bool {
	return new(big.Rat).Sub(exp, val).Cmp(s) <= 0 && new(big.Rat).Sub(val, exp).Cmp(s) <= 0
}

// xpathRound2 is round(x * 100) div 100, XPath's rounding half up.
func xpathRound2(r *big.Rat) *big.Rat {
	return new(big.Rat).SetFrac(xpathRound(new(big.Rat).Mul(r, big.NewRat(100, 1))), big.NewInt(100))
}

// sumOf adds the decimal values of ns; false when one is not a number.
func sumOf(ns []*node) (*big.Rat, bool) {
	t := new(big.Rat)
	for _, n := range ns {
		r, ok := dec(n)
		if !ok {
			return nil, false
		}
		t.Add(t, r)
	}
	return t, true
}

// anySigned reports whether one of ns is a number that satisfies f of its
// sign, as a general comparison with 0 does; values that are not numbers
// satisfy nothing.
func anySigned(ns []*node, f func(int) bool) bool {
	for _, n := range ns {
		if r, ok := dec(n); ok && f(r.Sign()) {
			return true
		}
	}
	return false
}

func negative(s int) bool    { return s < 0 }
func nonPositive(s int) bool { return s <= 0 }
func nonNegative(s int) bool { return s >= 0 }

// lineNet is R120's test: the line net amount is the quantity times the
// price per base quantity, plus the charges and less the allowances, each
// sum rounded to two decimals, within slack s. ok is false when a value is
// not a number, which leaves the rule unjudged.
func lineNet(net, qty, price, base *big.Rat, allowances, charges []*node, s *big.Rat) (holds, ok bool) {
	a, okA := sumOf(allowances)
	c, okC := sumOf(charges)
	if !okA || !okC {
		return false, false
	}
	want := new(big.Rat).Quo(price, base)
	want.Mul(want, qty)
	want.Add(want, xpathRound2(c))
	want.Sub(want, xpathRound2(a))
	return slack(net, want, s), true
}

// emptyElement is R008's context: an element with no child elements and no
// text but white space.
func emptyElement(n *node) bool { return len(n.kids) == 0 && xmlSpace(n.raw) == "" }

// whereIndicator keeps the allowances and charges whose normalized
// indicator at path is v.
func whereIndicator(ns []*node, path, v string) []*node {
	var out []*node
	for _, n := range ns {
		if (xnode{n: n}).firstNormalized(path) == v {
			out = append(out, n)
		}
	}
	return out
}

// amountsOf returns the elements named name of each of ns.
func amountsOf(ns []*node, name string) []*node {
	var out []*node
	for _, n := range ns {
		out = append(out, n.all(name)...)
	}
	return out
}

// allowanceChargeRules judges R040 to R043 on an allowance or charge, as
// the three rules of the Peppol pattern take it: amount, base amount and
// percentage are the names of its elements, indicator the path of its
// charge indicator.
func (j *judge) allowanceChargeRules(n *node, up []*node, amount, base, percent, indicator string, s *big.Rat) {
	hasPct, hasBase := n.get(percent) != nil, n.get(base) != nil
	switch {
	case hasPct && !hasBase:
		j.peppolFinding("PEPPOL-EN16931-R041", Fatal, n, up, "the allowance or charge has a percentage but no base amount; Peppol needs both or neither")
		return
	case !hasPct && hasBase:
		j.peppolFinding("PEPPOL-EN16931-R042", Fatal, n, up, "the allowance or charge has a base amount but no percentage; Peppol needs both or neither")
		return
	}
	if hasPct && hasBase {
		b, okB := dec(n.get(base))
		p, okP := dec(n.get(percent))
		a, okA := decOr(n.get(amount), 0)
		if okB && okP && okA {
			want := new(big.Rat).Quo(new(big.Rat).Mul(b, p), big.NewRat(100, 1))
			if !slack(a, want, s) {
				j.peppolFinding("PEPPOL-EN16931-R040", Fatal, n, up, "the allowance or charge amount "+num(a)+" is not its base amount times its percentage, "+num(want))
			}
		}
	}
	if v := (xnode{n: n}).firstNormalized(indicator); v != "true" && v != "false" {
		j.peppolFinding("PEPPOL-EN16931-R043", Fatal, n, up, "the charge indicator is \""+v+"\"; Peppol allows only true or false")
	}
}

// peppolCII judges the Peppol rules on a Cross Industry Invoice.
func (j *judge) peppolCII() {
	root := j.c.root
	set := root.get("SupplyChainTradeTransaction", "ApplicableHeaderTradeSettlement")
	docCur := set.get("InvoiceCurrencyCode")
	taxCur := set.get("TaxCurrencyCode")
	s := slackValue(docCur)
	withCurrency := func(ns []*node, cur *node, same bool) []*node {
		var out []*node
		for _, n := range ns {
			c, ok := n.attrs["currencyID"]
			if ok && cur != nil && (c == strValue(cur)) == same {
				out = append(out, n)
			}
		}
		return out
	}
	root.walk(func(n *node, up []*node) {
		x := xnode{n: n, up: up, root: root}
		parent := nameAt(up, 1)
		if emptyElement(n) && n.name != "ApplicableHeaderTradeDelivery" {
			j.peppolFinding("PEPPOL-EN16931-R008", Fatal, n, up, "the element is empty; Peppol allows no empty elements")
		}
		switch n.name {
		case "ExchangedDocumentContext":
			if !x.has("BusinessProcessSpecifiedDocumentContextParameter/ID") {
				j.peppolFinding("PEPPOL-EN16931-R001", Fatal, n, up, "the business process (BT-23) is missing")
			}
		case "ApplicableHeaderTradeSettlement":
			if x.has("TaxCurrencyCode") && x.firstNormalized("TaxCurrencyCode") == x.firstNormalized("InvoiceCurrencyCode") {
				j.peppolFinding("PEPPOL-EN16931-R005", Fatal, n, up, "the VAT accounting currency code (BT-6) is the invoice currency code (BT-5); give it only when it differs")
			}
			totals := x.sel("SpecifiedTradeSettlementHeaderMonetarySummation/TaxTotalAmount")
			inDoc, inTax := withCurrency(totals, docCur, true), withCurrency(totals, taxCur, true)
			if len(inDoc) > 1 {
				j.peppolFinding("PEPPOL-EN16931-R053", Fatal, n, up, "there is more than one invoice total VAT amount (BT-110) in the invoice currency")
			}
			want := 0
			if x.has("TaxCurrencyCode") {
				want = 1
			}
			if got := len(withCurrency(totals, docCur, false)); got != want {
				j.peppolFinding("PEPPOL-EN16931-R054", Fatal, n, up, "only one tax total amount must be given in a currency other than the invoice currency, the VAT accounting currency (BT-111), and only when the VAT accounting currency code (BT-6) is given")
			}
			if taxCur != nil && !(anySigned(inTax, negative) && anySigned(inDoc, negative) || anySigned(inTax, nonNegative) && anySigned(inDoc, nonNegative)) {
				j.peppolFinding("PEPPOL-EN16931-R055", Fatal, n, up, "the invoice total VAT amount (BT-110) and the one in accounting currency (BT-111) do not have the same sign")
			}
		case "BuyerTradeParty":
			if !x.has("URIUniversalCommunication/URIID") {
				j.peppolFinding("PEPPOL-EN16931-R010", Fatal, n, up, "the buyer electronic address (BT-49) is missing")
			}
		case "SellerTradeParty":
			if !x.has("URIUniversalCommunication/URIID") {
				j.peppolFinding("PEPPOL-EN16931-R020", Fatal, n, up, "the seller electronic address (BT-34) is missing")
			}
		case "SpecifiedTradeAllowanceCharge":
			j.allowanceChargeRules(n, up, "ActualAmount", "BasisAmount", "CalculationPercent", "ChargeIndicator/Indicator", s)
		case "AppliedTradeAllowanceCharge":
			if v := x.firstNormalized("ChargeIndicator/Indicator"); v != "true" && v != "false" {
				j.peppolFinding("PEPPOL-EN16931-R043", Fatal, n, up, "the charge indicator is \""+v+"\"; Peppol allows only true or false")
			}
		case "SpecifiedTradeSettlementPaymentMeans":
			if t := x.firstNormalized("TypeCode"); (t == "49" || t == "59") && !(xnode{n: up[len(up)-1]}).has("SpecifiedTradePaymentTerms/DirectDebitMandateID") {
				j.peppolFinding("PEPPOL-EN16931-R061", Fatal, n, up, "the payment is a direct debit (BT-81 "+t+") without a mandate reference (BT-89)")
			}
		case "StartDateTime", "EndDateTime":
			j.peppolCIIPeriod(x)
		case "IncludedSupplyChainTradeLineItem":
			j.peppolCIILine(x, s)
		case "GrossPriceProductTradePrice":
			if parent == "SpecifiedLineTradeAgreement" && nameAt(up, 2) == "IncludedSupplyChainTradeLineItem" && nameAt(up, 3) == "SupplyChainTradeTransaction" {
				j.peppolCIIGross(x)
			}
		}
		if n.name == "NetPriceProductTradePrice" || n.name == "GrossPriceProductTradePrice" {
			if b := n.get("BasisQuantity"); b != nil {
				if r, ok := dec(b); ok && r.Sign() <= 0 {
					j.peppolFinding("PEPPOL-EN16931-R121", Fatal, n, up, "the item price base quantity (BT-149) "+strings.TrimSpace(strValue(b))+" is not above zero")
				}
			}
		}
		if unit, ok := n.attrs["unitCode"]; ok && n.name == "BasisQuantity" && (parent == "NetPriceProductTradePrice" || parent == "GrossPriceProductTradePrice") {
			if len(up) < 3 || !anyAttr(up[len(up)-3].all("SpecifiedLineTradeDelivery", "BilledQuantity"), "unitCode", unit) {
				j.peppolFinding("PEPPOL-EN16931-R130", Fatal, n, up, "the unit code "+unit+" of the item price base quantity (BT-150) is not that of the invoiced quantity (BT-130)")
			}
		}
	})
}

// anyAttr reports whether one of ns has the attribute key with the value v.
func anyAttr(ns []*node, key, v string) bool {
	for _, n := range ns {
		if a, ok := n.attrs[key]; ok && a == v {
			return true
		}
	}
	return false
}

// peppolCIIPeriod judges R110 and R111 on a line period's start or end:
// within the invoice period, compared as YYYYMMDD strings.
func (j *judge) peppolCIIPeriod(x xnode) {
	up := x.up
	if nameAt(up, 1) != "BillingSpecifiedPeriod" || nameAt(up, 2) != "SpecifiedLineTradeSettlement" ||
		nameAt(up, 3) != "IncludedSupplyChainTradeLineItem" || nameAt(up, 4) != "SupplyChainTradeTransaction" {
		return
	}
	header := up[len(up)-4].all("ApplicableHeaderTradeSettlement", "BillingSpecifiedPeriod", x.n.name)
	if len(header) == 0 {
		return
	}
	rule, word, ok := "PEPPOL-EN16931-R110", "start", func(a, b string) bool { return a >= b }
	if x.n.name == "EndDateTime" {
		rule, word, ok = "PEPPOL-EN16931-R111", "end", func(a, b string) bool { return a <= b }
	}
	lineDates := x.n.all("DateTimeString")
	var headerDates []*node
	for _, h := range header {
		headerDates = append(headerDates, h.all("DateTimeString")...)
	}
	for _, l := range lineDates {
		for _, h := range headerDates {
			if ok(strValue(l), strValue(h)) {
				return
			}
		}
	}
	date := ""
	if len(lineDates) > 0 {
		date = strings.TrimSpace(strValue(lineDates[0]))
	}
	j.peppolFinding(rule, Fatal, x.n, x.up, "the "+word+" date "+date+" of the line period is not within the invoice period")
}

// peppolCIILine judges R101 and R120 on a CII line.
func (j *judge) peppolCIILine(x xnode, s *big.Rat) {
	n, up := x.n, x.up
	if docs := x.sel("SpecifiedLineTradeSettlement/AdditionalReferencedDocument"); len(docs) > 0 &&
		!anyValue(amountsOf(docs, "TypeCode"), is("130")) {
		j.peppolFinding("PEPPOL-EN16931-R101", Fatal, n, up, "the line has a referenced document that is not an invoice line object identifier (type 130)")
	}
	net, ok1 := decOr(n.get("SpecifiedLineTradeSettlement", "SpecifiedTradeSettlementLineMonetarySummation", "LineTotalAmount"), 0)
	qty, ok2 := decOr(n.get("SpecifiedLineTradeDelivery", "BilledQuantity"), 1)
	price, ok3 := decOr(n.get("SpecifiedLineTradeAgreement", "NetPriceProductTradePrice", "ChargeAmount"), 0)
	base := big.NewRat(1, 1)
	for _, p := range []string{"NetPriceProductTradePrice", "GrossPriceProductTradePrice"} {
		if b, ok := dec(n.get("SpecifiedLineTradeAgreement", p, "BasisQuantity")); ok && b.Sign() != 0 {
			base = b
			break
		}
	}
	if !ok1 || !ok2 || !ok3 {
		return
	}
	acs := n.all("SpecifiedLineTradeSettlement", "SpecifiedTradeAllowanceCharge")
	allowances := amountsOf(whereIndicator(acs, "ChargeIndicator/Indicator", "false"), "ActualAmount")
	charges := amountsOf(whereIndicator(acs, "ChargeIndicator/Indicator", "true"), "ActualAmount")
	if holds, ok := lineNet(net, qty, price, base, allowances, charges, s); ok && !holds {
		j.peppolFinding("PEPPOL-EN16931-R120", Warning, n, up, "the line net amount (BT-131) "+num(net)+" is not the invoiced quantity times the net price per base quantity, plus the line charges, less the line allowances")
	}
}

// peppolCIIGross judges R044 and R046, which KoSIT adds for CII, on a
// line's gross price.
func (j *judge) peppolCIIGross(x xnode) {
	n, up := x.n, x.up
	if x.has("AppliedTradeAllowanceCharge/ActualAmount") && !anyValue(x.sel("AppliedTradeAllowanceCharge/ChargeIndicator/Indicator"), is("false")) {
		j.peppolFinding("PEPPOL-EN16931-R044", Fatal, n, up, "the gross price has a charge; Peppol allows only a price discount")
	}
	if g := n.get("ChargeAmount"); g != nil {
		gross, ok1 := dec(g)
		discount, ok2 := decOr(n.get("AppliedTradeAllowanceCharge", "ActualAmount"), 0)
		netNode := up[len(up)-1].get("NetPriceProductTradePrice", "ChargeAmount")
		net, ok3 := dec(netNode)
		if ok1 && ok2 && (netNode == nil || ok3) {
			if netNode == nil || net.Cmp(new(big.Rat).Sub(gross, discount)) != 0 {
				j.peppolFinding("PEPPOL-EN16931-R046", Fatal, n, up, "the item net price (BT-146) is not the gross price (BT-148) less the price discount (BT-147)")
			}
		}
	}
}

// peppolUBL judges the Peppol rules on a UBL invoice or credit note.
func (j *judge) peppolUBL() {
	root := j.c.root
	invoice := root.name == "Invoice"
	lineName := "CreditNoteLine"
	if invoice {
		lineName = "InvoiceLine"
	}
	s := slackValue(root.get("DocumentCurrencyCode"))
	root.walk(func(n *node, up []*node) {
		x := xnode{n: n, up: up, root: root}
		parent := nameAt(up, 1)
		if emptyElement(n) && !(n.name == "ID" && parent == "OrderReference") {
			j.peppolFinding("PEPPOL-EN16931-R008", Fatal, n, up, "the element is empty; Peppol allows no empty elements")
		}
		if len(up) == 0 {
			j.peppolUBLDocument(x)
			return
		}
		switch {
		case n.name == "TaxCurrencyCode":
			if xmlSpace(n.raw) == xmlSpace(rawOf(up[len(up)-1].get("DocumentCurrencyCode"))) {
				j.peppolFinding("PEPPOL-EN16931-R005", Fatal, n, up, "the VAT accounting currency code (BT-6) is the invoice currency code (BT-5); give it only when it differs")
			}
		case n.name == "Party" && parent == "AccountingCustomerParty":
			if n.get("EndpointID") == nil {
				j.peppolFinding("PEPPOL-EN16931-R010", Fatal, n, up, "the buyer electronic address (BT-49) is missing")
			}
		case n.name == "Party" && parent == "AccountingSupplierParty":
			if n.get("EndpointID") == nil {
				j.peppolFinding("PEPPOL-EN16931-R020", Fatal, n, up, "the seller electronic address (BT-34) is missing")
			}
		case n.name == "AllowanceCharge" && (len(up) == 1 && (root.name == "Invoice" || root.name == "CreditNote") ||
			len(up) == 2 && (parent == "InvoiceLine" && root.name == "Invoice" || parent == "CreditNoteLine" && root.name == "CreditNote")):
			j.allowanceChargeRules(n, up, "Amount", "BaseAmount", "MultiplierFactorNumeric", "ChargeIndicator", s)
		case n.name == "AllowanceCharge" && parent == "Price":
			j.peppolUBLPriceDiscount(x)
		case n.name == "PaymentMeans":
			if t := x.firstNormalized("PaymentMeansCode"); (t == "49" || t == "59") && !x.has("PaymentMandate/ID") {
				j.peppolFinding("PEPPOL-EN16931-R061", Fatal, n, up, "the payment is a direct debit (BT-81 "+t+") without a mandate reference (BT-89)")
			}
		case (n.name == "StartDate" || n.name == "EndDate") && parent == "InvoicePeriod" && nameAt(up, 2) == lineName && len(up) == 3:
			j.peppolUBLPeriod(x)
		case n.name == "InvoiceLine" || n.name == "CreditNoteLine":
			j.peppolUBLLine(x, invoice, s)
		case n.name == "BaseQuantity" && parent == "Price":
			if unit, ok := n.attrs["unitCode"]; ok && len(up) >= 2 {
				line := up[len(up)-2]
				hasQty := line.get("InvoicedQuantity") != nil || line.get("CreditedQuantity") != nil
				qtyName := "CreditedQuantity"
				if invoice {
					qtyName = "InvoicedQuantity"
				}
				if hasQty && !anyAttr(line.all(qtyName), "unitCode", unit) {
					j.peppolFinding("PEPPOL-EN16931-R130", Fatal, n, up, "the unit code "+unit+" of the item price base quantity (BT-150) is not that of the invoiced quantity (BT-130)")
				}
			}
		}
	})
}

// rawOf is the text of n, or "" for no element.
func rawOf(n *node) string {
	if n == nil {
		return ""
	}
	return strValue(n)
}

// peppolUBLDocument judges the rules on the Invoice or CreditNote: R001
// and the tax totals, R053 to R055.
func (j *judge) peppolUBLDocument(x xnode) {
	n := x.n
	if n.get("ProfileID") == nil {
		j.peppolFinding("PEPPOL-EN16931-R001", Fatal, n, nil, "the business process (BT-23) is missing")
	}
	var with, without []*node
	for _, t := range n.all("TaxTotal") {
		if t.get("TaxSubtotal") != nil {
			with = append(with, t)
		} else {
			without = append(without, t)
		}
	}
	if len(with) != 1 {
		j.peppolFinding("PEPPOL-EN16931-R053", Fatal, n, nil, "there must be exactly one tax total with tax subtotals, not "+strconv.Itoa(len(with)))
	}
	want := 0
	if n.get("TaxCurrencyCode") != nil {
		want = 1
	}
	if len(without) != want {
		j.peppolFinding("PEPPOL-EN16931-R054", Fatal, n, nil, "there must be one tax total without tax subtotals, the VAT total in accounting currency (BT-111), when the VAT accounting currency code (BT-6) is given, and none otherwise, not "+strconv.Itoa(len(without)))
	}
	if tc := n.get("TaxCurrencyCode"); tc != nil {
		taxCur := xmlSpace(strValue(tc))
		docCur := x.firstNormalized("DocumentCurrencyCode")
		var inTax, inDoc []*node
		for _, a := range x.sel("TaxTotal/TaxAmount") {
			c, ok := a.attrs["currencyID"]
			if ok && c == taxCur {
				inTax = append(inTax, a)
			}
			if ok && c == docCur {
				inDoc = append(inDoc, a)
			}
		}
		if !(anySigned(inTax, nonPositive) && anySigned(inDoc, nonPositive) || anySigned(inTax, nonNegative) && anySigned(inDoc, nonNegative)) {
			j.peppolFinding("PEPPOL-EN16931-R055", Fatal, n, nil, "the invoice total VAT amount (BT-110) and the one in accounting currency (BT-111) do not have the same sign")
		}
	}
}

// peppolUBLPriceDiscount judges R044 and R046 on a price's allowance.
func (j *judge) peppolUBLPriceDiscount(x xnode) {
	n, up := x.n, x.up
	if x.firstNormalized("ChargeIndicator") != "false" {
		j.peppolFinding("PEPPOL-EN16931-R044", Fatal, n, up, "the price has a charge; Peppol allows only a price discount")
	}
	if b := n.get("BaseAmount"); b != nil {
		amount, priceNode := n.get("Amount"), up[len(up)-1].get("PriceAmount")
		gross, okG := dec(b)
		discount, okD := dec(amount)
		price, okP := dec(priceNode)
		// A missing amount or price makes the comparison false; one that is
		// not a number leaves it unjudged.
		if amount == nil || priceNode == nil || okG && okD && okP && price.Cmp(new(big.Rat).Sub(gross, discount)) != 0 {
			j.peppolFinding("PEPPOL-EN16931-R046", Fatal, n, up, "the item net price (BT-146) is not the gross price (BT-148) less the price discount (BT-147)")
		}
	}
}

// peppolUBLPeriod judges R110 and R111 on a line period's start or end
// date: within the invoice period.
func (j *judge) peppolUBLPeriod(x xnode) {
	header := x.root.get("InvoicePeriod", x.n.name)
	if header == nil {
		return
	}
	line, okL := xsDate(strValue(x.n))
	head, okH := xsDate(strValue(header))
	if !okL || !okH {
		return
	}
	if x.n.name == "StartDate" && line.Before(head) {
		j.peppolFinding("PEPPOL-EN16931-R110", Fatal, x.n, x.up, "the start date "+line.Format("2006-01-02")+" of the line period is before the invoice period starts, "+head.Format("2006-01-02"))
	}
	if x.n.name == "EndDate" && line.After(head) {
		j.peppolFinding("PEPPOL-EN16931-R111", Fatal, x.n, x.up, "the end date "+line.Format("2006-01-02")+" of the line period is after the invoice period ends, "+head.Format("2006-01-02"))
	}
}

// xsDate reads an xs:date without its time zone.
func xsDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) > 10 {
		s = s[:10]
	}
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// peppolUBLLine judges R101, R120 and R121 on a UBL line.
func (j *judge) peppolUBLLine(x xnode, invoice bool, s *big.Rat) {
	n, up := x.n, x.up
	if docs := n.all("DocumentReference"); len(docs) > 0 && !anyValue(amountsOf(docs, "DocumentTypeCode"), is("130")) {
		j.peppolFinding("PEPPOL-EN16931-R101", Fatal, n, up, "the line has a document reference that is not an invoice line object identifier (type 130)")
	}
	qtyName := "CreditedQuantity"
	if invoice {
		qtyName = "InvoicedQuantity"
	}
	baseNode := n.get("Price", "BaseQuantity")
	if baseNode != nil {
		if b, ok := dec(baseNode); ok && b.Sign() <= 0 {
			j.peppolFinding("PEPPOL-EN16931-R121", Fatal, n, up, "the item price base quantity (BT-149) "+strings.TrimSpace(strValue(baseNode))+" is not above zero")
		}
	}
	net, ok1 := decOr(n.get("LineExtensionAmount"), 0)
	qty, ok2 := decOr(n.get(qtyName), 1)
	price, ok3 := decOr(n.get("Price", "PriceAmount"), 0)
	base := big.NewRat(1, 1)
	if b, ok := dec(baseNode); ok && b.Sign() != 0 {
		base = b
	} else if baseNode != nil && !ok {
		return
	}
	if !ok1 || !ok2 || !ok3 {
		return
	}
	acs := n.all("AllowanceCharge")
	allowances := amountsOf(whereIndicator(acs, "ChargeIndicator", "false"), "Amount")
	charges := amountsOf(whereIndicator(acs, "ChargeIndicator", "true"), "Amount")
	if holds, ok := lineNet(net, qty, price, base, allowances, charges, s); ok && !holds {
		j.peppolFinding("PEPPOL-EN16931-R120", Warning, n, up, "the line net amount (BT-131) "+num(net)+" is not the invoiced quantity times the net price per base quantity, plus the line charges, less the line allowances")
	}
}
