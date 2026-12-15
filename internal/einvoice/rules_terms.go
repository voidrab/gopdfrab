package einvoice

import (
	"fmt"
	"strings"
)

// The EN 16931 rules on payees, periods, references, payment cards and item
// details, listed in otherRules. Each follows its assertion in the CEN
// schematron for CII; where an assertion asks only that an element be
// there, an empty one counts as absent, as Content reads it.

// ruleBR17: a payee (BG-10) is named (BT-59), and differs from the seller:
// the CEN schematron also fails a payee that has the seller's name,
// identifier or legal registration identifier.
func ruleBR17(j *judge) {
	p, s := j.c.Payee, j.c.Seller
	if !p.Given {
		return
	}
	// The UBL schematron compares the payee's name with the seller's
	// trading name (BT-28), not its name (BT-27), and does not look at the
	// legal registration identifier.
	sellerName, ubl := s.Name, j.c.Syntax == UBL
	if ubl {
		sellerName = s.TradingName
	}
	var why string
	switch {
	case p.Name == "":
		why = "has no name (BT-59)"
	case p.Name == sellerName:
		why = fmt.Sprintf("has the seller's name %q", p.Name)
	case shared(p.LocalIDs, s.LocalIDs) != "":
		why = fmt.Sprintf("has the seller's identifier %q", shared(p.LocalIDs, s.LocalIDs))
	case !ubl && p.LegalID != "" && p.LegalID == s.LegalID:
		why = fmt.Sprintf("has the seller's legal registration identifier %q", p.LegalID)
	default:
		return
	}
	j.fatal("BR-17", "the payee (BG-10) %s; a payee is given only when it is not the seller, and then with its own name", why)
}

// shared returns a non-empty value that a and b both hold, or "".
func shared(a, b []string) string {
	for _, x := range a {
		for _, y := range b {
			if x != "" && x == y {
				return x
			}
		}
	}
	return ""
}

// ruleBR29andCO19: the invoicing period (BG-14) has a start (BT-73) or an
// end (BT-74), and does not end before it starts.
func ruleBR29andCO19(j *judge) {
	j.period(j.c.InvoicePeriod, "BR-29", "BR-CO-19", "the invoicing period (BG-14)", "BT-73", "BT-74")
}

// ruleBR30andCO20: each invoice line period (BG-26) has a start (BT-134)
// or an end (BT-135), and does not end before it starts.
func ruleBR30andCO20(j *judge) {
	for i, l := range j.c.Lines {
		j.period(l.Period, "BR-30", "BR-CO-20", "the period (BG-26) of "+lineName(i, l), "BT-134", "BT-135")
	}
}

// period judges one period. The schematron compares the two dates as
// strings, and only in format 102; a date in another format fails.
func (j *judge) period(p Period, order, given, what, start, end string) {
	if !p.Given {
		return
	}
	if !p.StartGiven && !p.EndGiven {
		j.fatal(given, "%s has neither a start date (%s) nor an end date (%s)", what, start, end)
		return
	}
	if !p.StartGiven || !p.EndGiven {
		return
	}
	switch {
	case p.Start.Format != "102" || p.End.Format != "102" || p.Start.Text == "" || p.End.Text == "":
		j.fatal(order, "%s has a start date (%s) %q and an end date (%s) %q that are not both dates in format 102", what, start, p.Start.Text, end, p.End.Text)
	case p.End.Text < p.Start.Text:
		j.fatal(order, "%s ends (%s) on %s, before it starts (%s) on %s", what, end, p.End.Text, start, p.Start.Text)
	}
}

// ruleBR51: a payment card's number (BT-87) is at most 10 characters: the
// invoice gives no more of the card number than the payment card industry
// allows, the first six and last four digits.
func ruleBR51(j *judge) {
	for i, p := range j.c.Payments {
		if !p.CardGiven {
			continue
		}
		if n := len([]rune(normalizeSpace(p.CardID))); n > 10 {
			j.fatal("BR-51", "the payment card account number (BT-87) of payment instruction %d has %d characters; at most the last 4 to 6 digits may be given", i+1, n)
		}
	}
}

// ruleBR52: each additional supporting document (BG-24), and each invoice
// line object identifier, has a reference (BT-122).
func ruleBR52(j *judge) {
	for k, d := range j.c.Documents {
		if d.ID == "" {
			j.fatal("BR-52", "additional supporting document %d (BG-24) has no supporting document reference (BT-122)", k+1)
		}
	}
	for i, l := range j.c.Lines {
		for k, d := range l.Documents {
			if d.ID == "" {
				j.fatal("BR-52", "referenced document %d of %s has no identifier (BT-128)", k+1, lineName(i, l))
			}
		}
	}
}

// ruleBR54: each item attribute (BG-32) has a name (BT-160) and a value
// (BT-161).
func ruleBR54(j *judge) {
	for i, l := range j.c.Lines {
		for k, a := range l.Attributes {
			if a.Name == "" || a.Value == "" {
				j.fatal("BR-54", "item attribute %d (BG-32) of %s lacks its name (BT-160) or its value (BT-161)", k+1, lineName(i, l))
			}
		}
	}
}

// ruleBR55: each preceding invoice reference (BG-3) names the invoice
// (BT-25).
func ruleBR55(j *judge) {
	for k, r := range j.c.PrecedingRefs {
		if r == "" {
			j.fatal("BR-55", "preceding invoice reference %d (BG-3) has no preceding invoice reference (BT-25)", k+1)
		}
	}
}

// ruleBR57: a deliver to address (BG-15) has a country code (BT-80).
func ruleBR57(j *judge) {
	if a := j.c.ShipTo.Address; a.Given && a.Country == "" {
		j.fatal("BR-57", "the deliver to address (BG-15) has no country code (BT-80)")
	}
}

// ruleBR62and63: the seller's (BT-34) and the buyer's (BT-49) electronic
// addresses have a scheme identifier.
func ruleBR62and63(j *judge) {
	for _, p := range []struct {
		rule, who, bt string
		p             Party
	}{{"BR-62", "seller", "BT-34", j.c.Seller}, {"BR-63", "buyer", "BT-49", j.c.Buyer}} {
		if p.p.EmailGiven && p.p.EmailScheme == "" {
			j.fatal(p.rule, "the %s electronic address (%s) %q has no scheme identifier (%s-1)", p.who, p.bt, p.p.Email, p.bt)
		}
	}
}

// ruleBR64and65: an item standard identifier (BT-157) and each item
// classification identifier (BT-158) have a scheme identifier.
func ruleBR64and65(j *judge) {
	for i, l := range j.c.Lines {
		if l.StandardID != "" && l.StandardScheme == "" {
			j.fatal("BR-64", "the item standard identifier (BT-157) %q of %s has no scheme identifier (BT-157-1)", l.StandardID, lineName(i, l))
		}
		for _, k := range l.Classes {
			if k.Code != "" && k.ListID == "" {
				j.fatal("BR-65", "the item classification identifier (BT-158) %q of %s has no scheme identifier (BT-158-1)", k.Code, lineName(i, l))
			}
		}
	}
}

// ruleBRCO03: the invoice has a value added tax point date (BT-7) or a
// value added tax point date code (BT-8), not both.
func ruleBRCO03(j *judge) {
	var date, code string
	for _, v := range j.c.VAT {
		if v.TaxPointDate.Text != "" && date == "" {
			date = v.TaxPointDate.Text
		}
		if v.TaxPointCode != "" && code == "" {
			code = v.TaxPointCode
		}
	}
	if date != "" && code != "" {
		j.fatal("BR-CO-03", "the invoice has both a value added tax point date (BT-7) %s and a value added tax point date code (BT-8) %s", date, code)
	}
}

// intraCommunity judges BR-IC-11 and BR-IC-12 on VAT breakdown i, in
// category K: an intra-community supply states when (BT-72 or BG-14) and
// whither (BT-80) the goods went.
func (j *judge) intraCommunity(i int) {
	c := j.c
	if c.DeliveryDate.Text == "" && !c.InvoicePeriod.StartGiven && !c.InvoicePeriod.EndGiven {
		j.fatal("BR-IC-11", "VAT breakdown %d is in VAT category K (intra-community supply), but the invoice has neither an actual delivery date (BT-72) nor an invoicing period (BG-14)", i+1)
	}
	if c.ShipTo.Address.Country == "" {
		j.fatal("BR-IC-12", "VAT breakdown %d is in VAT category K (intra-community supply), but the invoice has no deliver to country code (BT-80)", i+1)
	}
}

// ruleBRB: an invoice with VAT category B, Italian split payment, is
// domestic Italian (BR-B-01): every country code in it is IT; and it has
// nothing in category S (BR-B-02). Like the schematron, these look at
// every country code and VAT category code in the document: CountryID and
// CategoryCode in CII, IdentificationCode and the ID of a TaxCategory or
// ClassifiedTaxCategory in UBL.
func ruleBRB(j *judge) {
	var hasB, hasS bool
	var foreign []string
	ubl := j.c.Syntax == UBL
	country := func(n *node) {
		if n.text != "IT" {
			foreign = append(foreign, fmt.Sprintf("%q", n.text))
		}
	}
	category := func(n *node) {
		hasB = hasB || n.text == "B"
		hasS = hasS || n.text == "S"
	}
	j.c.root.walk(func(n *node, up []*node) {
		switch {
		case ubl && n.name == "IdentificationCode":
			country(n)
		case ubl && n.name == "ID" && (nameAt(up, 1) == "TaxCategory" || nameAt(up, 1) == "ClassifiedTaxCategory"):
			category(n)
		case !ubl && n.name == "CategoryCode":
			category(n)
		case !ubl && n.name == "CountryID":
			country(n)
		}
	})
	if !hasB {
		return
	}
	if len(foreign) > 0 {
		j.fatal("BR-B-01", "the invoice uses VAT category B (split payment), which only a domestic Italian invoice may, but has the country codes %s", strings.Join(foreign, ", "))
	}
	if hasS {
		j.fatal("BR-B-02", "the invoice uses VAT category B (split payment) together with category S (standard rated)")
	}
}

// normalizeSpace is XPath's normalize-space: runs of white space become
// one space, and none is left at either end.
func normalizeSpace(s string) string { return strings.Join(strings.Fields(s), " ") }
