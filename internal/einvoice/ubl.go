package einvoice

import (
	"regexp"
	"strings"
	"time"
)

// The reader for OASIS UBL 2.1 invoices and credit notes, as XRechnung UBL
// and Peppol BIS Billing 3.0 use them. It fills the same Content as the CII
// reader, following the EN 16931 UBL binding (CEN/TS 16931-3-2). The tree
// keeps local names only, so "ID" is told apart by its path: cbc:ID and
// cac:TaxScheme/cbc:ID never meet under one parent.

// The root namespaces of the two UBL documents.
const (
	ublInvoiceNS    = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	ublCreditNoteNS = "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"
)

// ublNote is the subject code BT-21 that UBL writes before the text of a
// note, as #AAI#.
var ublNote = regexp.MustCompile(`^#[A-Za-z0-9]+#`)

// readUBL reads an Invoice or CreditNote root. A credit note has its own
// elements for the type code, the lines and their quantities, and no
// invoice level due date; the rest is shared.
func readUBL(root *node) *Content {
	c := &Content{root: root, Syntax: UBL}

	c.Process = root.str("ProfileID")
	c.Guideline = root.str("CustomizationID")
	c.ID = root.str("ID")
	c.TypeCode = firstOf(root.str("InvoiceTypeCode"), root.str("CreditNoteTypeCode"))
	c.IssueDate = ublDate(root.get("IssueDate"))
	c.Currency = root.str("DocumentCurrencyCode")
	c.TaxCurrency = root.str("TaxCurrencyCode")
	c.BuyerRef = root.str("BuyerReference")
	c.ContractRef = root.str("ContractDocumentReference", "ID")
	for _, n := range root.all("Note") {
		if t := strings.TrimSpace(ublNote.ReplaceAllString(n.text, "")); t != "" {
			c.Notes = append(c.Notes, t)
		}
	}
	c.DeliveryDate = ublDate(root.get("Delivery", "ActualDeliveryDate"))
	c.InvoicePeriod = readUBLPeriod(root.get("InvoicePeriod"))
	// BT-9 is the invoice's DueDate, or on a credit note, which has none,
	// the PaymentDueDate of its payment means.
	c.DueDate = ublDate(root.get("DueDate"))
	if !c.DueDate.Set && c.DueDate.Text == "" {
		c.DueDate = ublDate(root.get("PaymentMeans", "PaymentDueDate"))
	}
	for _, r := range root.all("BillingReference", "InvoiceDocumentReference") {
		c.PrecedingRefs = append(c.PrecedingRefs, r.str("ID"))
	}

	c.Seller = readUBLParty(root.get("AccountingSupplierParty", "Party"), true)
	c.Buyer = readUBLParty(root.get("AccountingCustomerParty", "Party"), true)
	c.Payee = readUBLParty(root.get("PayeeParty"), false)
	c.TaxRep = readUBLParty(root.get("TaxRepresentativeParty"), false)
	c.ShipTo = readUBLShipTo(root.get("Delivery"))
	// BT-90 is the party identifier with the scheme SEPA.
	for _, id := range root.all("AccountingSupplierParty", "Party", "PartyIdentification", "ID") {
		if isSEPA(id) && c.CreditorRef == "" {
			c.CreditorRef = id.text
		}
	}

	c.Documents = readUBLDocuments(root.all("AdditionalDocumentReference"), "916")
	c.Documents = append(c.Documents, readUBLDocuments(root.all("OriginatorDocumentReference"), "50")...)

	for _, pt := range root.all("PaymentTerms") {
		terms := Terms{}
		for _, d := range pt.all("Note") {
			terms.Descriptions = append(terms.Descriptions, d.raw)
		}
		c.Terms = append(c.Terms, terms)
		if c.PaymentTerms == "" {
			c.PaymentTerms = pt.str("Note")
		}
	}
	for _, pm := range root.all("PaymentMeans") {
		c.Payments = append(c.Payments, readUBLPayment(pm))
		// CII writes the direct debit mandate (BT-89) with the payment
		// terms, and Terms is where the rules look for it.
		if m := c.Payments[len(c.Payments)-1].Mandate; m != "" {
			c.Terms = append(c.Terms, Terms{Mandate: m})
		}
	}

	for _, ac := range root.all("AllowanceCharge") {
		x := readUBLAllowanceCharge(ac)
		if x.Charge {
			c.Charges = append(c.Charges, x)
		} else {
			c.Allowances = append(c.Allowances, x)
		}
	}

	// BT-7 and BT-8 are stated once for the invoice; CII states them on
	// each VAT breakdown.
	taxPoint := ublDate(root.get("TaxPointDate"))
	taxPointCode := root.str("InvoicePeriod", "DescriptionCode")
	for _, t := range root.all("TaxTotal") {
		for _, s := range t.all("TaxSubtotal") {
			cat := s.get("TaxCategory")
			c.VAT = append(c.VAT, VATBreakdown{
				Category:     cat.str("ID"),
				Rate:         parseAmount(cat.str("Percent")),
				Basis:        parseAmount(s.str("TaxableAmount")),
				Tax:          parseAmount(s.str("TaxAmount")),
				ExemptReason: cat.str("TaxExemptionReason"),
				ExemptCode:   cat.str("TaxExemptionReasonCode"),
				TaxPointDate: taxPoint,
				TaxPointCode: taxPointCode,
			})
		}
	}

	sum := root.get("LegalMonetaryTotal")
	c.Totals = Totals{
		LineTotal:      parseAmount(sum.str("LineExtensionAmount")),
		AllowanceTotal: parseAmount(sum.str("AllowanceTotalAmount")),
		ChargeTotal:    parseAmount(sum.str("ChargeTotalAmount")),
		TaxBasis:       parseAmount(sum.str("TaxExclusiveAmount")),
		GrandTotal:     parseAmount(sum.str("TaxInclusiveAmount")),
		Prepaid:        parseAmount(sum.str("PrepaidAmount")),
		Rounding:       parseAmount(sum.str("PayableRoundingAmount")),
		DuePayable:     parseAmount(sum.str("PayableAmount")),
	}
	// BT-110 is the TaxAmount of the TaxTotal in the invoice currency, BT-111
	// the one in the accounting currency, as for CII.
	for _, t := range root.all("TaxTotal") {
		a := t.get("TaxAmount")
		if a == nil {
			continue
		}
		cur := a.attrs["currencyID"]
		switch {
		case (cur == "" || cur == c.Currency) && !c.Totals.TaxTotal.Set && c.Totals.TaxTotal.Text == "":
			c.Totals.TaxTotal = parseAmount(a.text)
		case c.TaxCurrency != "" && cur == c.TaxCurrency:
			c.Totals.TaxTotalAcct = parseAmount(a.text)
		}
	}

	for _, li := range root.all("InvoiceLine") {
		c.Lines = append(c.Lines, readUBLLine(li))
	}
	for _, li := range root.all("CreditNoteLine") {
		c.Lines = append(c.Lines, readUBLLine(li))
	}
	return c
}

// ublDate reads an xs:date as CII's format 102: Text is YYYYMMDD. Anything
// else is kept as written with no format, for BR-03 and the period rules
// to refuse.
func ublDate(n *node) Date {
	if n == nil {
		return Date{}
	}
	t, err := time.Parse("2006-01-02", n.text)
	if err != nil {
		return Date{Text: n.text}
	}
	return Date{Text: t.Format("20060102"), Format: "102", Time: t, Set: true}
}

// readUBLPeriod reads a cac:InvoicePeriod. One with only a description code
// (BT-8) is no invoicing period, as BR-CO-19 of the UBL schematron has it.
func readUBLPeriod(p *node) Period {
	if p == nil || (!p.has("StartDate") && !p.has("EndDate") && p.has("DescriptionCode")) {
		return Period{}
	}
	return Period{
		Given:      true,
		Start:      ublDate(p.get("StartDate")),
		End:        ublDate(p.get("EndDate")),
		StartGiven: p.has("StartDate"),
		EndGiven:   p.has("EndDate"),
	}
}

func isSEPA(id *node) bool { return strings.EqualFold(strings.TrimSpace(id.attrs["schemeID"]), "SEPA") }

// readUBLParty reads a cac:Party, or for the payee and the tax
// representative, whose elements hold the party's own, that element. The
// seller's and the buyer's name (BT-27, BT-44) is their legal registration
// name and their PartyName their trading name; a payee's and a tax
// representative's name (BT-59, BT-62) is their PartyName.
func readUBLParty(p *node, legal bool) Party {
	if p == nil {
		return Party{}
	}
	out := Party{
		Given:       true,
		Name:        p.str("PartyName", "Name"),
		LegalID:     p.str("PartyLegalEntity", "CompanyID"),
		LegalScheme: strings.TrimSpace(p.attr("schemeID", "PartyLegalEntity", "CompanyID")),
		Email:       p.str("EndpointID"),
		EmailScheme: strings.TrimSpace(p.attr("schemeID", "EndpointID")),
		EmailGiven:  p.has("EndpointID"),
		Address:     readUBLAddress(p.get("PostalAddress")),
		Contact:     readUBLContact(p.get("Contact")),
	}
	if legal {
		out.Name = p.str("PartyLegalEntity", "RegistrationName")
		out.TradingName = p.str("PartyName", "Name")
	}
	for _, id := range p.all("PartyIdentification", "ID") {
		if !isSEPA(id) {
			out.IDs = append(out.IDs, id.text)
			out.LocalIDs = append(out.LocalIDs, id.text)
		}
	}
	for _, t := range p.all("PartyTaxScheme") {
		switch strings.ToUpper(strings.TrimSpace(t.str("TaxScheme", "ID"))) {
		case "VAT":
			out.VATID = t.str("CompanyID")
		default:
			out.TaxNumber = t.str("CompanyID")
		}
	}
	return out
}

// readUBLShipTo reads the deliver to party (BG-13) of a cac:Delivery: its
// name (BT-70) is the delivery party's, its identifier (BT-71) the
// location's, and its address (BG-15) the location's.
func readUBLShipTo(d *node) Party {
	party, loc := d.get("DeliveryParty"), d.get("DeliveryLocation")
	if party == nil && loc == nil {
		return Party{}
	}
	out := Party{
		Given:   true,
		Name:    party.str("PartyName", "Name"),
		Address: readUBLAddress(loc.get("Address")),
	}
	for _, id := range loc.all("ID") {
		out.IDs = append(out.IDs, id.text)
		out.LocalIDs = append(out.LocalIDs, id.text)
	}
	return out
}

func readUBLAddress(a *node) Address {
	return Address{
		Given:       a != nil,
		Line1:       a.str("StreetName"),
		Line2:       a.str("AdditionalStreetName"),
		Line3:       a.str("AddressLine", "Line"),
		City:        a.str("CityName"),
		PostCode:    a.str("PostalZone"),
		Subdivision: a.str("CountrySubentity"),
		Country:     a.str("Country", "IdentificationCode"),
	}
}

// readUBLContact reads a cac:Contact. UBL has one name for the contact
// point (BT-41), which is a person or a department.
func readUBLContact(k *node) Contact {
	return Contact{
		Given: k != nil,
		Name:  k.str("Name"),
		Phone: k.str("Telephone"),
		Email: k.str("ElectronicMail"),
	}
}

// readUBLDocuments reads document references. Those without a document type
// code get typeCode: an additional document reference without one is a
// supporting document (BG-24), as CII's 916.
func readUBLDocuments(refs []*node, typeCode string) []Document {
	var out []Document
	for _, d := range refs {
		att := d.get("Attachment")
		out = append(out, Document{
			ID:          d.str("ID"),
			TypeCode:    firstOf(d.str("DocumentTypeCode"), typeCode),
			Names:       len(d.all("DocumentDescription")),
			URI:         att.str("ExternalReference", "URI"),
			Attachments: len(att.all("EmbeddedDocumentBinaryObject")),
		})
	}
	return out
}

// readUBLPayment reads a cac:PaymentMeans. UBL has one element for the
// account identifier (BT-84), IBAN or not; one that looks like an IBAN is
// read as such.
func readUBLPayment(pm *node) PaymentMeans {
	acct := pm.get("PayeeFinancialAccount")
	mandate := pm.get("PaymentMandate")
	p := PaymentMeans{
		TypeCode:       pm.str("PaymentMeansCode"),
		BIC:            acct.str("FinancialInstitutionBranch", "ID"),
		Mandate:        mandate.str("ID"),
		DebitIBAN:      mandate.str("PayerFinancialAccount", "ID"),
		CardID:         pm.str("CardAccount", "PrimaryAccountNumberID"),
		AccountGiven:   acct != nil,
		CardGiven:      pm.has("CardAccount"),
		PayeeBankGiven: acct.has("FinancialInstitutionBranch"),
		PayerBankGiven: mandate.has("PayerFinancialAccount", "FinancialInstitutionBranch"),
	}
	if id := acct.str("ID"); xrIBAN.MatchString(whiteSpace.ReplaceAllString(id, "")) {
		p.IBAN = id
	} else {
		p.Account = id
	}
	return p
}

func readUBLAllowanceCharge(n *node) AllowanceCharge {
	ind := n.str("ChargeIndicator")
	return AllowanceCharge{
		Charge:      ind == "true" || ind == "1",
		Amount:      parseAmount(n.str("Amount")),
		BaseAmount:  parseAmount(n.str("BaseAmount")),
		Percent:     parseAmount(n.str("MultiplierFactorNumeric")),
		Reason:      n.str("AllowanceChargeReason"),
		ReasonCode:  n.str("AllowanceChargeReasonCode"),
		VATCategory: n.str("TaxCategory", "ID"),
		VATRate:     parseAmount(n.str("TaxCategory", "Percent")),
	}
}

// readUBLLine reads a cac:InvoiceLine or cac:CreditNoteLine.
func readUBLLine(li *node) Line {
	item := li.get("Item")
	price := li.get("Price")
	tax := item.get("ClassifiedTaxCategory")
	qty := li.get("InvoicedQuantity")
	if qty == nil {
		qty = li.get("CreditedQuantity")
	}
	l := Line{
		ID:             li.str("ID"),
		Name:           item.str("Name"),
		Quantity:       parseAmount(qty.str()),
		Unit:           qty.attr("unitCode"),
		NetPrice:       parseAmount(price.str("PriceAmount")),
		BaseQty:        parseAmount(price.str("BaseQuantity")),
		BaseUnit:       price.attr("unitCode", "BaseQuantity"),
		NetAmount:      parseAmount(li.str("LineExtensionAmount")),
		VATType:        tax.str("TaxScheme", "ID"),
		VATCategory:    tax.str("ID"),
		VATRate:        parseAmount(tax.str("Percent")),
		Taxes:          len(item.all("ClassifiedTaxCategory")),
		Period:         readUBLPeriod(li.get("InvoicePeriod")),
		StandardID:     item.str("StandardItemIdentification", "ID"),
		StandardScheme: strings.TrimSpace(item.attr("schemeID", "StandardItemIdentification", "ID")),
		Documents:      readUBLDocuments(li.all("DocumentReference"), ""),
	}
	// BT-148 is the base amount of the price's allowance; UBL states the
	// price base quantity once, for both prices.
	if disc := price.get("AllowanceCharge", "BaseAmount"); disc != nil {
		l.GrossPrice = parseAmount(disc.text)
		l.GrossQty, l.GrossUnit = l.BaseQty, l.BaseUnit
	}
	for _, k := range item.all("CommodityClassification", "ItemClassificationCode") {
		l.Classes = append(l.Classes, Classification{Code: k.text, ListID: strings.TrimSpace(k.attrs["listID"])})
	}
	for _, a := range item.all("AdditionalItemProperty") {
		l.Attributes = append(l.Attributes, Attribute{Name: a.str("Name"), Value: a.str("Value")})
	}
	for _, ac := range li.all("AllowanceCharge") {
		x := readUBLAllowanceCharge(ac)
		if x.Charge {
			l.Charges = append(l.Charges, x)
		} else {
			l.Allowances = append(l.Allowances, x)
		}
	}
	return l
}
