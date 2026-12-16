package einvoice

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// The rules of XRechnung, the German CIUS of EN 16931, as KoSIT's
// Schematron for CII states them (xrechnung-schematron v2.6.0 of
// 2026-08-31, for XRechnung 3.0, https://github.com/itplr-kosit/xrechnung-schematron),
// with the severities of KoSIT's validator configuration of the same date.
// The UBL Schematron states the same rules on the UBL elements, which
// Content abstracts; only those on element names and formats (BR-DE-22,
// BR-TMP-7, BR-DEX-15) differ, and BR-TMP-7 and BR-DEX-15 are CII's alone.
// They apply when the specification identifier (BT-24) names XRechnung.

// xrMode says which XRechnung, if any, an invoice claims to be.
type xrMode int

const (
	notXR       xrMode = iota
	xrCIUS             // XRechnung itself, of any version
	xrExtension        // the XRechnung extension
	xrCVD              // XRechnung CVD, for clean vehicles
)

const (
	// xrPrefix starts the specification identifier of every XRechnung.
	xrPrefix = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_"
	// xrID, xrExtensionID and xrCVDID are those of XRechnung 3.0.
	xrID          = xrPrefix + "3.0"
	xrExtensionID = xrID + "#conformant#urn:xeinkauf.de:kosit:extension:xrechnung_3.0"
	xrCVDID       = xrID + "#compliant#urn:xeinkauf.de:kosit:xrechnung:cvd_0.9"
)

func xrechnungMode(guideline string) xrMode {
	switch {
	case guideline == xrExtensionID:
		return xrExtension
	case guideline == xrCVDID:
		return xrCVD
	case strings.HasPrefix(guideline, xrPrefix):
		return xrCIUS
	}
	return notXR
}

var (
	// skontoLine is BR-DE-18's syntax of one line of cash discount terms,
	// after its white space is normalized.
	skontoLine = regexp.MustCompile(`^#SKONTO#TAGE=[0-9]+#PROZENT=[0-9]+\.[0-9]{2}(#BASISBETRAG=-?[0-9]+\.[0-9]{2})?#$`)
	// skontoSegment is what BR-DE-18 cuts the terms at, to find what
	// follows the last line of cash discount terms; the dot stops at a
	// line break.
	skontoSegment = regexp.MustCompile(`#.+#`)
	skontoEnd     = regexp.MustCompile(`^\s*\n`)
	lineBreak     = regexp.MustCompile(`\r?\n`)
	xrEmail       = regexp.MustCompile(`^[^@\s]+@([^@.\s]+\.)+[^@.\s]+$`)
	xrURL         = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]+:`)
	xrIBAN        = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[a-zA-Z0-9]{0,30}$`)
	whiteSpace    = regexp.MustCompile(`\s`)
)

// xrechnung judges the rules of XRechnung.
func (j *judge) xrechnung() {
	c := j.c
	warn := func(rule, format string, args ...any) { j.add(rule, Warning, format, args...) }

	if len(c.Payments) == 0 {
		j.fatal("BR-DE-1", "the invoice has no payment instructions (BG-16)")
	}
	if c.Seller.Given && !c.Seller.Contact.Given {
		j.fatal("BR-DE-2", "the seller has no contact (BG-6)")
	}
	j.xrAddress(c.Seller.Address, "BR-DE-3", "BR-DE-4", "seller", "BT-37", "BT-38")
	j.xrAddress(c.Buyer.Address, "BR-DE-8", "BR-DE-9", "buyer", "BT-52", "BT-53")
	j.xrAddress(c.ShipTo.Address, "BR-DE-10", "BR-DE-11", "deliver to", "BT-77", "BT-78")
	if k := c.Seller.Contact; k.Given {
		if k.Name == "" && k.Department == "" {
			j.fatal("BR-DE-5", "the seller contact (BG-6) has no contact point (BT-41)")
		}
		if k.Phone == "" {
			j.fatal("BR-DE-6", "the seller contact (BG-6) has no telephone number (BT-42)")
		}
		if k.Email == "" {
			j.fatal("BR-DE-7", "the seller contact (BG-6) has no email address (BT-43)")
		}
		if digits(k.Phone) < 3 {
			warn("BR-DE-27", "the seller contact telephone number (BT-42) %q has fewer than three digits", k.Phone)
		}
		if !xrEmail.MatchString(normalizeSpace(k.Email)) {
			warn("BR-DE-28", "the seller contact email address (BT-43) %q is not of the form name@domain.tld", k.Email)
		}
	}
	for i, v := range c.VAT {
		if !present(v.Rate) {
			j.fatal("BR-DE-14", "VAT breakdown %d has no VAT category rate (BT-119)", i+1)
		}
	}
	if c.BuyerRef == "" {
		j.fatal("BR-DE-15", "the buyer reference (BT-10), the Leitweg-ID for a German public buyer, is missing")
	}
	j.xrSellerTaxID()
	switch c.TypeCode {
	case "326", "380", "384", "389", "381", "875", "876", "877":
	default:
		warn("BR-DE-17", "the invoice type code (BT-3) %q is not one XRechnung allows: 326, 380, 384, 389, 381, 875, 876 or 877", c.TypeCode)
	}
	j.xrSkonto()
	if c.Guideline != xrID && c.Guideline != xrExtensionID && c.Guideline != xrCVDID {
		warn("BR-DE-21", "the specification identifier (BT-24) %q is not that of XRechnung 3.0, %s", c.Guideline, xrID)
	}
	j.xrFileNames()
	if c.TypeCode == "384" && len(c.PrecedingRefs) == 0 {
		warn("BR-DE-26", "the invoice is a corrected invoice (BT-3 384) without a preceding invoice reference (BG-3)")
	}
	j.xrPayments()
	j.xrDeliveryDate()
	j.xrDocuments()
	for i, l := range c.Lines {
		if present(l.GrossQty) && present(l.BaseQty) && (strings.TrimSpace(l.GrossQty.Text) != strings.TrimSpace(l.BaseQty.Text) ||
			l.GrossUnit != "" && l.BaseUnit != "" && l.GrossUnit != l.BaseUnit) {
			j.fatal("BR-TMP-3", "%s states the item price base quantity (BT-149, BT-150) as %s %s with the gross price but as %s %s with the net price",
				lineName(i, l), strings.TrimSpace(l.GrossQty.Text), l.GrossUnit, strings.TrimSpace(l.BaseQty.Text), l.BaseUnit)
		}
	}
	if c.Syntax != UBL {
		j.xrDates() // UBL's xs:date has no format
	}
	switch j.xr {
	case xrExtension:
		if c.Syntax == CII && c.root.find("ParentLineID") != nil && len(c.Lines) > 0 {
			warn("BR-DEX-15", "the invoice has sub invoice lines (ParentLineID), which XRechnung does not support")
		}
	case xrCVD:
		j.xrCVD()
	}
}

// xrAddress judges that an address, when given, has a city and a post code.
func (j *judge) xrAddress(a Address, cityRule, codeRule, who, cityBT, codeBT string) {
	if !a.Given {
		return
	}
	if a.City == "" {
		j.fatal(cityRule, "the %s address has no city (%s)", who, cityBT)
	}
	if a.PostCode == "" {
		j.fatal(codeRule, "the %s address has no post code (%s)", who, codeBT)
	}
}

// digits counts the decimal digits in s.
func digits(s string) int {
	n := 0
	for _, r := range s {
		if '0' <= r && r <= '9' {
			n++
		}
	}
	return n
}

// xrSellerTaxID judges BR-DE-16: an invoice with lines in a VAT category
// that is taxed (S, Z, E, AE, K, G, L or M) identifies the seller for tax:
// by VAT identifier (BT-31), tax number (BT-32) or tax representative
// (BG-11). KoSIT's test also looks at the document level allowances and
// charges, in a way that never holds, so only the lines count here.
func (j *judge) xrSellerTaxID() {
	c := j.c
	var vat, taxed bool
	for _, l := range c.Lines {
		vat = vat || l.VATType == "VAT"
		switch l.VATCategory {
		case "S", "Z", "E", "AE", "K", "G", "L", "M":
			taxed = true
		}
	}
	if vat && taxed && c.Seller.VATID == "" && c.Seller.TaxNumber == "" && !c.TaxRep.Given {
		j.fatal("BR-DE-16", "the invoice has lines in a VAT category that is taxed, but neither a seller VAT identifier (BT-31), a seller tax number (BT-32) nor a seller tax representative (BG-11)")
	}
}

// xrSkonto judges BR-DE-18: payment terms (BT-20) that state a cash
// discount write each discount on its own line as
// #SKONTO#TAGE=n#PROZENT=n.nn# with an optional #BASISBETRAG=n.nn before
// the last #, and end the last such line with a line break.
func (j *judge) xrSkonto() {
	for k, t := range j.c.Terms {
		if len(t.Descriptions) == 0 {
			continue
		}
		d := t.Descriptions[0]
		var lines, bad []string
		for _, line := range lineBreak.Split(d, -1) {
			if n := normalizeSpace(line); strings.HasPrefix(n, "#") {
				lines = append(lines, n)
				if !skontoLine.MatchString(n) {
					bad = append(bad, n)
				}
			}
		}
		if len(lines) == 0 {
			continue
		}
		rest := skontoSegment.Split(d, -1)
		switch {
		case len(bad) > 0:
			j.fatal("BR-DE-18", "the payment terms (BT-20) of payment terms %d have the line %q, which is not of the form #SKONTO#TAGE=n#PROZENT=n.nn# (with #BASISBETRAG=n.nn before the last # when the discount is on part of the amount)", k+1, bad[0])
		case !skontoEnd.MatchString(rest[len(rest)-1]):
			j.fatal("BR-DE-18", "the payment terms (BT-20) of payment terms %d do not end their last #SKONTO# line with a line break", k+1)
		}
	}
}

// xrFileNames judges BR-DE-22: no two additional supporting documents with
// the same parent carry attachments of the same file name.
func (j *judge) xrFileNames() {
	if j.c.Syntax == UBL {
		// UBL: the attachments of the invoice's AdditionalDocumentReference.
		seen := map[string]bool{}
		for _, d := range j.c.root.all("AdditionalDocumentReference") {
			for _, a := range d.all("Attachment", "EmbeddedDocumentBinaryObject") {
				if f, ok := a.attrs["filename"]; ok {
					if seen[f] {
						j.fatal("BR-DE-22", "two attached documents (BT-125) have the file name %q", f)
					}
					seen[f] = true
				}
			}
		}
		return
	}
	j.c.root.walk(func(n *node, _ []*node) {
		seen := map[string]bool{}
		for _, d := range n.kids {
			if d.name != "AdditionalReferencedDocument" {
				continue
			}
			var dup string
			var names []string
			for _, a := range d.all("AttachmentBinaryObject") {
				if f, ok := a.attrs["filename"]; ok {
					if seen[f] && dup == "" {
						dup = f
					}
					names = append(names, f)
				}
			}
			if dup != "" {
				j.fatal("BR-DE-22", "two attached documents (BT-125) have the file name %q", dup)
			}
			for _, f := range names {
				seen[f] = true
			}
		}
	})
}

// xrPayments judges the payment rules: the IBAN check digits (BR-DE-19,
// BR-DE-20), the groups each payment means needs and forbids (BR-DE-23 to
// BR-DE-25) and the parts of a direct debit (BR-DE-30, BR-DE-31).
func (j *judge) xrPayments() {
	c := j.c
	mandate := false
	for _, t := range c.Terms {
		mandate = mandate || t.Mandate != ""
	}
	for _, p := range c.Payments {
		mandate = mandate || p.Mandate != ""
	}
	debitIBAN := false
	for _, p := range c.Payments {
		debitIBAN = debitIBAN || p.DebitIBAN != ""
	}
	for i, p := range c.Payments {
		n := i + 1
		directDebit := mandate || c.CreditorRef != "" || p.DebitIBAN != ""
		switch p.TypeCode {
		case "30", "58":
			if p.TypeCode == "58" && !checkIBAN(p.IBAN) {
				j.add("BR-DE-19", Warning, "payment instruction %d is a SEPA credit transfer whose payment account identifier (BT-84) %q is not a valid IBAN", n, p.IBAN)
			}
			if !p.AccountGiven {
				j.fatal("BR-DE-23-a", "payment instruction %d is a credit transfer (BT-81 %s) without a credit transfer group (BG-17)", n, p.TypeCode)
			}
			if p.CardGiven || directDebit {
				j.fatal("BR-DE-23-b", "payment instruction %d is a credit transfer (BT-81 %s), but the invoice also has payment card (BG-18) or direct debit (BG-19) details", n, p.TypeCode)
			}
		case "48", "54", "55":
			if !p.CardGiven {
				j.fatal("BR-DE-24-a", "payment instruction %d is a card payment (BT-81 %s) without payment card information (BG-18)", n, p.TypeCode)
			}
			if p.AccountGiven || directDebit {
				j.fatal("BR-DE-24-b", "payment instruction %d is a card payment (BT-81 %s), but the invoice also has credit transfer (BG-17) or direct debit (BG-19) details", n, p.TypeCode)
			}
		case "59":
			if !checkIBAN(p.DebitIBAN) {
				j.add("BR-DE-20", Warning, "payment instruction %d is a SEPA direct debit whose debited account identifier (BT-91) %q is not a valid IBAN", n, p.DebitIBAN)
			}
			if !directDebit {
				j.fatal("BR-DE-25-a", "payment instruction %d is a direct debit (BT-81 59) without direct debit details (BG-19)", n)
			}
			if p.AccountGiven || p.PayeeBankGiven || p.PayerBankGiven || p.CardGiven {
				j.fatal("BR-DE-25-b", "payment instruction %d is a direct debit (BT-81 59), but also has credit transfer (BG-17) or payment card (BG-18) details", n)
			}
		}
	}
	if mandate || c.CreditorRef != "" || debitIBAN {
		if c.CreditorRef == "" {
			j.fatal("BR-DE-30", "the invoice has direct debit details (BG-19) without the bank assigned creditor identifier (BT-90)")
		}
		if !debitIBAN {
			j.fatal("BR-DE-31", "the invoice has direct debit details (BG-19) without the debited account identifier (BT-91)")
		}
	}
}

// checkIBAN is KoSIT's IBAN test: two capital letters, two digits and up to
// 30 letters or digits, white space removed, whose ISO 7064 check (the
// first four characters moved to the end, letters as 10 to 35) leaves 1
// modulo 97.
func checkIBAN(s string) bool {
	s = whiteSpace.ReplaceAllString(s, "")
	if !xrIBAN.MatchString(s) {
		return false
	}
	var b strings.Builder
	for _, r := range s[4:] + s[:4] {
		if r > 64 {
			fmt.Fprintf(&b, "%d", r-55)
		} else {
			b.WriteRune(r)
		}
	}
	n, _ := new(big.Int).SetString(b.String(), 10)
	return new(big.Int).Mod(n, big.NewInt(97)).Int64() == 1
}

// xrDeliveryDate judges BR-DE-TMP-32: the invoice states when it delivered,
// by an actual delivery date (BT-72), an invoicing period (BG-14) or a
// period on every line (BG-26). KoSIT flags it as information; it is
// reported as a warning.
func (j *judge) xrDeliveryDate() {
	c := j.c
	if c.DeliveryDate.Text != "" || c.InvoicePeriod.Given {
		return
	}
	for _, l := range c.Lines {
		if !l.Period.Given {
			j.add("BR-DE-TMP-32", Warning, "the invoice states no date of delivery or service: neither an actual delivery date (BT-72), an invoicing period (BG-14) nor a period on every line (BG-26)")
			return
		}
	}
}

// xrDocuments judges the additional supporting documents (BG-24): an
// external location (BT-124) is an absolute URL (BR-TMP-2), and each has at
// most one description (BR-TMP-4) and one attachment (BR-TMP-5).
func (j *judge) xrDocuments() {
	for k, d := range j.c.Documents {
		if d.TypeCode != "916" {
			continue
		}
		if d.URI != "" && !xrURL.MatchString(d.URI) {
			j.fatal("BR-TMP-2", "the external document location (BT-124) %q of additional supporting document %d is not an absolute URL", d.URI, k+1)
		}
		if d.Names > 1 {
			j.add("BR-TMP-4", Warning, "additional supporting document %d has %d descriptions (BT-123), not one", k+1, d.Names)
		}
		if d.Attachments > 1 {
			j.add("BR-TMP-5", Warning, "additional supporting document %d has %d attached documents (BT-125), not one", k+1, d.Attachments)
		}
	}
}

// xrDates judges BR-TMP-7: every date in the document is written in
// format 102, YYYYMMDD.
func (j *judge) xrDates() {
	j.c.root.walk(func(n *node, up []*node) {
		if n.name != "DateTimeString" && n.name != "DateString" {
			return
		}
		f, t := normalizeSpace(n.attrs["format"]), normalizeSpace(n.text)
		if f != "102" || len(t) != 8 || digits(t) != 8 {
			j.add("BR-TMP-7", Warning, "the date %q in %s has format %q; XRechnung writes dates as YYYYMMDD in format 102", t, nameAt(up, 1), f)
		}
	})
}

// xrCVD judges the rules of XRechnung CVD, for invoices on clean vehicles
// under the Clean Vehicles Directive.
func (j *judge) xrCVD() {
	c := j.c
	if c.ContractRef == "" {
		j.fatal("BR-DE-CVD-01", "the contract reference (BT-12) is missing")
	}
	tender := false
	for _, d := range c.Documents {
		tender = tender || d.TypeCode == "50" && d.ID != ""
	}
	if !tender {
		j.fatal("BR-DE-CVD-02", "the tender or lot reference (BT-17) is missing")
	}
	found := false
	for i, l := range c.Lines {
		var cvd, cva int
		for _, k := range l.Classes {
			if k.ListID == "CVD" {
				cvd++
				switch normalizeSpace(k.Code) {
				case "M1", "M2", "M3", "N1", "N2", "N3":
				default:
					j.fatal("BR-DE-CVD-04", "%s has the vehicle category %q (BT-158 with scheme CVD), not one of M1, M2, M3, N1, N2 or N3", lineName(i, l), k.Code)
				}
			}
		}
		for _, a := range l.Attributes {
			if a.Name == "cva" {
				cva++
				switch normalizeSpace(a.Value) {
				case "clean", "zero-emission", "other":
				default:
					j.fatal("BR-DE-CVD-05", "%s has the item attribute cva (BT-160) with the value %q (BT-161), not clean, zero-emission or other", lineName(i, l), a.Value)
				}
			}
		}
		found = found || cvd > 0 && cva > 0
		if cvd > 0 && cva != 1 {
			j.fatal("BR-DE-CVD-06-a", "%s has a vehicle category (BT-158 with scheme CVD) and %d item attributes named cva (BT-160), not one", lineName(i, l), cva)
		}
		if cva > 0 && cvd != 1 {
			j.fatal("BR-DE-CVD-06-b", "%s has an item attribute named cva (BT-160) and %d vehicle categories (BT-158 with scheme CVD), not one", lineName(i, l), cvd)
		}
	}
	if !found {
		j.fatal("BR-DE-CVD-03", "no invoice line has both a vehicle category (BT-158 with scheme CVD) and an item attribute named cva (BT-160)")
	}
}

// syntaxRules judges, for an invoice outside the CII binding (such as
// Factur-X EXTENDED, see bindsCII), the five rules of the CEN schematron's
// CII syntax pattern that XRechnung raises from warnings to errors, as
// warnings: one payment terms element (CII-SR-452) with one description
// (CII-SR-453), one tax per line (CII-SR-454), and a contact point that is
// a person or a department, not both (CII-SR-465, CII-SR-466).
func (j *judge) syntaxRules() {
	c := j.c
	const sev = Warning
	if n := len(c.Terms); n > 1 {
		j.add("CII-SR-452", sev, "the invoice has %d SpecifiedTradePaymentTerms, not one", n)
	}
	descriptions := 0
	for _, t := range c.Terms {
		descriptions += len(t.Descriptions)
	}
	if descriptions > 1 {
		j.add("CII-SR-453", sev, "the payment terms have %d descriptions (BT-20), not one", descriptions)
	}
	for i, l := range c.Lines {
		if l.Taxes != 1 {
			j.add("CII-SR-454", sev, "%s has %d ApplicableTradeTax, not one", lineName(i, l), l.Taxes)
		}
	}
	for _, p := range []struct {
		rule, who string
		c         Contact
	}{{"CII-SR-465", "seller", c.Seller.Contact}, {"CII-SR-466", "buyer", c.Buyer.Contact}} {
		if p.c.Both {
			j.add(p.rule, sev, "the %s contact has both a person name and a department name; the contact point (BT-41, BT-56) is one of them", p.who)
		}
	}
}
