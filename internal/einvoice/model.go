package einvoice

import (
	"fmt"
	"strings"
	"time"
)

// Syntax is the XML syntax an invoice was read from.
type Syntax int

const (
	// CII is UN/CEFACT Cross Industry Invoice D16B, the syntax of
	// ZUGFeRD 2.x and Factur-X, to which EN 16931's CII binding applies.
	CII Syntax = iota
	// ZUGFeRD1 is ZUGFeRD 1.0's CrossIndustryDocument. Its content is read
	// for Match, but EN 16931 predates it and its rules do not apply.
	ZUGFeRD1
	// UBL is OASIS UBL 2.1, an Invoice or a CreditNote, the syntax of
	// XRechnung UBL and Peppol BIS Billing 3.0, to which EN 16931's UBL
	// binding applies. Its dates are read as CII's format 102 and its
	// note subject codes are dropped from the notes.
	UBL
)

// Content is the business content of an invoice, by EN 16931 business
// term (BT) and group (BG). Fields hold the XML's values as written; a
// value missing from the XML is empty, or an Amount with Set false. A
// term that is a single element counts as absent when it is empty; a
// group has a Given field that says whether its element is there.
type Content struct {
	Syntax Syntax

	Process   string // BT-23 business process type
	Guideline string // BT-24 specification identifier

	ID            string   // BT-1 invoice number
	TypeCode      string   // BT-3 invoice type code (UNTDID 1001)
	IssueDate     Date     // BT-2
	Currency      string   // BT-5 invoice currency code
	TaxCurrency   string   // BT-6 VAT accounting currency code
	BuyerRef      string   // BT-10 buyer reference (Leitweg-ID for XRechnung)
	ContractRef   string   // BT-12 contract reference
	Notes         []string // BT-22
	DeliveryDate  Date     // BT-72 actual delivery date
	InvoicePeriod Period   // BG-14
	DueDate       Date     // BT-9 payment due date
	PaymentTerms  string   // BT-20, the first description
	Terms         []Terms  // each SpecifiedTradePaymentTerms
	CreditorRef   string   // BT-90 bank assigned creditor identifier
	// PrecedingRefs holds BT-25 of each preceding invoice reference
	// (BG-3), empty where the reference has none.
	PrecedingRefs []string

	Seller Party // BG-4
	Buyer  Party // BG-7
	Payee  Party // BG-10
	TaxRep Party // BG-11 seller tax representative; its VATID is BT-63
	ShipTo Party // BG-13 deliver to; its Address is BG-15

	Documents []Document // BG-24 additional supporting documents

	Payments []PaymentMeans // BG-16

	Lines []Line // BG-25

	Allowances []AllowanceCharge // BG-20 document level allowances
	Charges    []AllowanceCharge // BG-21 document level charges

	VAT []VATBreakdown // BG-23

	Totals Totals // BG-22

	// root is the whole document, for the checks that look at every
	// element of a name, wherever it is: the code lists, mainly.
	root *node
}

// Date is a date as CII writes it: format 102 is YYYYMMDD.
type Date struct {
	Text   string // the DateTimeString
	Format string // its format attribute, "102" for YYYYMMDD
	Time   time.Time
	Set    bool // read as a date
}

// String returns the date as YYYY-MM-DD, as YYYY-MM for format 610, and
// Text as written when the date was not read.
func (d Date) String() string {
	if !d.Set {
		return d.Text
	}
	if d.Format == "610" {
		return d.Time.Format("2006-01")
	}
	return d.Time.Format("2006-01-02")
}

func parseDate(text, format string) Date {
	d := Date{Text: text, Format: format}
	if text == "" {
		return d
	}
	layout := "20060102"
	switch format {
	case "", "102":
	case "610":
		layout = "200601"
	default: // 616 (year and week) is not a calendar date
		return d
	}
	if t, err := time.Parse(layout, text); err == nil {
		d.Time, d.Set = t, true
	}
	return d
}

// Period is an invoicing period (BG-14) or invoice line period (BG-26).
type Period struct {
	Given      bool // the BillingSpecifiedPeriod element is there
	Start, End Date // BT-73 and BT-74, or BT-134 and BT-135
	// StartGiven and EndGiven report the StartDateTime and EndDateTime
	// elements, which the rules ask for whatever they hold.
	StartGiven, EndGiven bool
}

func readPeriod(p *node) Period {
	if p == nil {
		return Period{}
	}
	return Period{
		Given:      true,
		Start:      readDate(p.get("StartDateTime", "DateTimeString")),
		End:        readDate(p.get("EndDateTime", "DateTimeString")),
		StartGiven: p.has("StartDateTime"),
		EndGiven:   p.has("EndDateTime"),
	}
}

func readDate(n *node) Date {
	if n == nil {
		return Date{}
	}
	return parseDate(n.text, n.attrs["format"])
}

// Party is a seller (BG-4), buyer (BG-7), payee (BG-10), seller tax
// representative (BG-11) or deliver to party (BG-13).
type Party struct {
	Given       bool     // the party's element is there
	Name        string   // BT-27 / BT-44 / BT-59 / BT-62 / BT-70
	TradingName string   // BT-28 / BT-45
	IDs         []string // BT-29 / BT-46 / BT-60 / BT-71, as ID or GlobalID
	LocalIDs    []string // those written as ID
	LegalID     string   // BT-30 / BT-47 / BT-61
	VATID       string   // BT-31 / BT-48 (schemeID VA)
	TaxNumber   string   // BT-32 (schemeID FC)
	Email       string   // BT-34 / BT-49 electronic address
	EmailScheme string   // its scheme identifier, BT-34-1 / BT-49-1
	EmailGiven  bool     // a URIUniversalCommunication is there
	Address     Address  // BG-5 / BG-8 / BG-12 / BG-15
	Contact     Contact  // BG-6 / BG-9

	// LegalScheme is the scheme identifier of LegalID (BT-30-1, BT-47-1,
	// BT-61-1); GlobalSchemes are those of the IDs written as GlobalID,
	// that is of IDs[len(LocalIDs):], in order (BT-29-1, BT-46-1).
	LegalScheme   string
	GlobalSchemes []string
}

// Address is a postal address.
type Address struct {
	Given               bool // the PostalTradeAddress element is there
	Line1, Line2, Line3 string
	City                string
	PostCode            string
	Subdivision         string
	Country             string // BT-40 / BT-55 / BT-69 / BT-80, ISO 3166-1 alpha-2
}

// Contact is a party's contact.
type Contact struct {
	Given            bool // the DefinedTradeContact element is there
	Name, Department string
	Phone, Email     string
	// Both reports that the first contact has both a PersonName and a
	// DepartmentName, which CII-SR-465 and CII-SR-466 forbid.
	Both bool
}

// Terms is one SpecifiedTradePaymentTerms.
type Terms struct {
	// Descriptions are its BT-20 texts as written, whitespace and line
	// breaks kept: XRechnung's Skonto syntax depends on them.
	Descriptions []string
	Mandate      string // BT-89 direct debit mandate reference
}

// Document is an additional supporting document (BG-24), or on a line an
// invoice line object identifier (BT-128).
type Document struct {
	ID          string // BT-122 / BT-128
	TypeCode    string // 916 for a supporting document, 50 for a tender, 130 for an object
	Names       int    // how many BT-123 descriptions it has
	URI         string // BT-124 external document location
	Attachments int    // how many BT-125 attached documents it has
}

// PaymentMeans is BG-16: how the buyer pays.
type PaymentMeans struct {
	TypeCode  string // BT-81 (UNTDID 4461: 58 SEPA credit transfer, 59 SEPA direct debit, ...)
	IBAN      string // BT-84 payment account identifier, when an IBAN
	Account   string // BT-84 when a proprietary ID
	AccName   string // BT-85 payment account name
	BIC       string // BT-86
	Mandate   string // BT-89 direct debit mandate reference
	DebitIBAN string // BT-91 debited account
	CardID    string // BT-87 payment card primary account number

	// AccountGiven reports the PayeePartyCreditorFinancialAccount (BG-17),
	// CardGiven the ApplicableTradeSettlementFinancialCard (BG-18).
	AccountGiven, CardGiven bool
	// PayeeBankGiven and PayerBankGiven report the payee's and the payer's
	// financial institution elements.
	PayeeBankGiven, PayerBankGiven bool
}

// Line is an invoice line, BG-25.
type Line struct {
	ID             string            // BT-126
	Name           string            // BT-153
	Quantity       Amount            // BT-129
	Unit           string            // BT-130
	NetPrice       Amount            // BT-146
	BaseQty        Amount            // BT-149 price base quantity, as the net price states it
	BaseUnit       string            // BT-150, as the net price states it
	GrossPrice     Amount            // BT-148
	GrossQty       Amount            // BT-149 as the gross price states it
	GrossUnit      string            // BT-150 as the gross price states it
	NetAmount      Amount            // BT-131 line net amount
	VATType        string            // the TypeCode of its tax, VAT
	VATCategory    string            // BT-151
	VATRate        Amount            // BT-152
	Taxes          int               // how many ApplicableTradeTax it has
	Period         Period            // BG-26
	StandardID     string            // BT-157 item standard identifier
	StandardScheme string            // its scheme identifier, BT-157-1
	Classes        []Classification  // BT-158
	Attributes     []Attribute       // BG-32
	Documents      []Document        // BT-128 invoice line object identifier
	Allowances     []AllowanceCharge // BG-27
	Charges        []AllowanceCharge // BG-28
}

// Classification is an item classification identifier, BT-158.
type Classification struct {
	Code   string // BT-158
	ListID string // BT-158-1 scheme identifier (UNTDID 7143)
}

// Attribute is an item attribute, BG-32.
type Attribute struct {
	Name, Value string // BT-160 and BT-161
}

// AllowanceCharge is an allowance or charge, at document level (BG-20,
// BG-21) or on a line (BG-27, BG-28).
type AllowanceCharge struct {
	Charge      bool   // ChargeIndicator: true for a charge
	Amount      Amount // BT-92 / BT-99 / BT-136 / BT-141
	BaseAmount  Amount // BT-93 / BT-100
	Percent     Amount // BT-94 / BT-101
	Reason      string // BT-97 / BT-104
	ReasonCode  string // BT-98 / BT-105
	VATCategory string // BT-95 / BT-102, document level only
	VATRate     Amount // BT-96 / BT-103, document level only
}

// VATBreakdown is BG-23, one per VAT category and rate.
type VATBreakdown struct {
	Category     string // BT-118
	Rate         Amount // BT-119
	Basis        Amount // BT-116 taxable amount
	Tax          Amount // BT-117 tax amount
	ExemptReason string // BT-120
	ExemptCode   string // BT-121
	TaxPointDate Date   // BT-7 value added tax point date
	TaxPointCode string // BT-8 value added tax point date code
}

// Totals is BG-22, the document totals.
type Totals struct {
	LineTotal      Amount // BT-106 sum of line net amounts
	AllowanceTotal Amount // BT-107
	ChargeTotal    Amount // BT-108
	TaxBasis       Amount // BT-109 total without VAT
	TaxTotal       Amount // BT-110 VAT total in the invoice currency
	TaxTotalAcct   Amount // BT-111 VAT total in the accounting currency
	GrandTotal     Amount // BT-112 total with VAT
	Prepaid        Amount // BT-113
	Rounding       Amount // BT-114
	DuePayable     Amount // BT-115 amount due for payment
}

// Read reads the content of a CII D16B, ZUGFeRD 1.0 or UBL 2.1 invoice
// (Invoice or CreditNote). It fails only when data is not well-formed XML
// or its root is none of them; missing terms are left empty, for Rules to
// report.
func Read(data []byte) (*Content, error) {
	root, err := parseTree(data)
	if err != nil {
		return nil, err
	}
	if root.space == ublInvoiceNS && root.name == "Invoice" || root.space == ublCreditNoteNS && root.name == "CreditNote" {
		return readUBL(root), nil
	}
	c := &Content{root: root}
	switch root.name {
	case "CrossIndustryInvoice":
		// ZUGFeRD 1.0's CrossIndustryDocument is aliased to this name; isZF1
		// tells them apart by namespace.
		c.Syntax = CII
	default:
		return nil, fmt.Errorf("%w: the root element is %s, not a Cross Industry Invoice or a UBL Invoice or CreditNote", errNotXML, root.name)
	}
	if isZF1(data) {
		c.Syntax = ZUGFeRD1
	}

	c.Process = root.str("ExchangedDocumentContext", "BusinessProcessSpecifiedDocumentContextParameter", "ID")
	c.Guideline = root.str("ExchangedDocumentContext", "GuidelineSpecifiedDocumentContextParameter", "ID")

	h := root.get("ExchangedDocument")
	c.ID = h.str("ID")
	c.TypeCode = h.str("TypeCode")
	c.IssueDate = readDate(h.get("IssueDateTime", "DateTimeString"))
	for _, n := range h.all("IncludedNote") {
		if t := n.str("Content"); t != "" {
			c.Notes = append(c.Notes, t)
		}
	}

	tx := root.get("SupplyChainTradeTransaction")
	agr := tx.get("ApplicableHeaderTradeAgreement")
	c.BuyerRef = agr.str("BuyerReference")
	c.ContractRef = agr.str("ContractReferencedDocument", "IssuerAssignedID")
	c.Seller = readParty(agr.get("SellerTradeParty"))
	c.Buyer = readParty(agr.get("BuyerTradeParty"))
	c.TaxRep = readParty(agr.get("SellerTaxRepresentativeTradeParty"))
	c.Documents = readDocuments(agr)

	del := tx.get("ApplicableHeaderTradeDelivery")
	c.DeliveryDate = readDate(del.get("ActualDeliverySupplyChainEvent", "OccurrenceDateTime", "DateTimeString"))
	c.ShipTo = readParty(del.get("ShipToTradeParty"))

	set := tx.get("ApplicableHeaderTradeSettlement")
	c.Currency = set.str("InvoiceCurrencyCode")
	c.TaxCurrency = set.str("TaxCurrencyCode")
	c.CreditorRef = set.str("CreditorReferenceID")
	c.Payee = readParty(set.get("PayeeTradeParty"))
	c.InvoicePeriod = readPeriod(set.get("BillingSpecifiedPeriod"))
	for _, pm := range set.all("SpecifiedTradeSettlementPaymentMeans") {
		c.Payments = append(c.Payments, PaymentMeans{
			TypeCode:       pm.str("TypeCode"),
			IBAN:           pm.str("PayeePartyCreditorFinancialAccount", "IBANID"),
			Account:        pm.str("PayeePartyCreditorFinancialAccount", "ProprietaryID"),
			AccName:        pm.str("PayeePartyCreditorFinancialAccount", "AccountName"),
			BIC:            pm.str("PayeeSpecifiedCreditorFinancialInstitution", "BICID"),
			DebitIBAN:      pm.str("PayerPartyDebtorFinancialAccount", "IBANID"),
			CardID:         pm.str("ApplicableTradeSettlementFinancialCard", "ID"),
			AccountGiven:   pm.has("PayeePartyCreditorFinancialAccount"),
			CardGiven:      pm.has("ApplicableTradeSettlementFinancialCard"),
			PayeeBankGiven: pm.has("PayeeSpecifiedCreditorFinancialInstitution"),
			PayerBankGiven: pm.has("PayerSpecifiedDebtorFinancialInstitution"),
		})
	}
	for _, t := range set.all("ApplicableTradeTax") {
		c.VAT = append(c.VAT, VATBreakdown{
			Category:     t.str("CategoryCode"),
			Rate:         parseAmount(firstOf(t.str("RateApplicablePercent"), t.str("ApplicablePercent"))),
			Basis:        parseAmount(t.str("BasisAmount")),
			Tax:          parseAmount(t.str("CalculatedAmount")),
			ExemptReason: t.str("ExemptionReason"),
			ExemptCode:   t.str("ExemptionReasonCode"),
			TaxPointDate: readDate(t.get("TaxPointDate", "DateString")),
			TaxPointCode: t.str("DueDateTypeCode"),
		})
	}
	for _, ac := range set.all("SpecifiedTradeAllowanceCharge") {
		x := readAllowanceCharge(ac)
		if x.Charge {
			c.Charges = append(c.Charges, x)
		} else {
			c.Allowances = append(c.Allowances, x)
		}
	}
	for _, pt := range set.all("SpecifiedTradePaymentTerms") {
		terms := Terms{Mandate: pt.str("DirectDebitMandateID")}
		for _, d := range pt.all("Description") {
			terms.Descriptions = append(terms.Descriptions, d.raw)
		}
		c.Terms = append(c.Terms, terms)
		if c.PaymentTerms == "" {
			c.PaymentTerms = pt.str("Description")
		}
		if !c.DueDate.Set && c.DueDate.Text == "" {
			c.DueDate = readDate(pt.get("DueDateDateTime", "DateTimeString"))
		}
		if m := terms.Mandate; m != "" {
			for i := range c.Payments {
				if c.Payments[i].Mandate == "" {
					c.Payments[i].Mandate = m
				}
			}
		}
	}
	for _, r := range set.all("InvoiceReferencedDocument") {
		c.PrecedingRefs = append(c.PrecedingRefs, r.str("IssuerAssignedID"))
	}

	sum := set.get("SpecifiedTradeSettlementHeaderMonetarySummation")
	c.Totals = Totals{
		LineTotal:      parseAmount(sum.str("LineTotalAmount")),
		AllowanceTotal: parseAmount(sum.str("AllowanceTotalAmount")),
		ChargeTotal:    parseAmount(sum.str("ChargeTotalAmount")),
		TaxBasis:       parseAmount(sum.str("TaxBasisTotalAmount")),
		GrandTotal:     parseAmount(sum.str("GrandTotalAmount")),
		Prepaid:        parseAmount(sum.str("TotalPrepaidAmount")),
		Rounding:       parseAmount(sum.str("RoundingAmount")),
		DuePayable:     parseAmount(sum.str("DuePayableAmount")),
	}
	// BT-110 is the TaxTotalAmount in the invoice currency, BT-111 the one
	// in the accounting currency; without currencyID the first is BT-110.
	for _, t := range sum.all("TaxTotalAmount") {
		cur := t.attrs["currencyID"]
		switch {
		case (cur == "" || cur == c.Currency) && !c.Totals.TaxTotal.Set && c.Totals.TaxTotal.Text == "":
			c.Totals.TaxTotal = parseAmount(t.text)
		case c.TaxCurrency != "" && cur == c.TaxCurrency:
			c.Totals.TaxTotalAcct = parseAmount(t.text)
		}
	}

	for _, li := range tx.all("IncludedSupplyChainTradeLineItem") {
		c.Lines = append(c.Lines, readLine(li))
	}
	return c, nil
}

// isZF1 reports whether data is ZUGFeRD 1.0, by its namespace; the
// aliases have already folded its names into D16B's.
func isZF1(data []byte) bool {
	const ns = "urn:ferd:CrossIndustryDocument:invoice:1p0"
	return len(data) > 0 && containsBytes(data, ns)
}

func containsBytes(data []byte, s string) bool {
	n := len(s)
	limit := len(data)
	if limit > 4096 {
		limit = 4096 // the root, and with it the namespace, comes first
	}
	for i := 0; i+n <= limit; i++ {
		if string(data[i:i+n]) == s {
			return true
		}
	}
	return false
}

func readParty(p *node) Party {
	if p == nil {
		return Party{}
	}
	addr := p.get("PostalTradeAddress")
	contact := p.get("DefinedTradeContact")
	out := Party{
		LegalScheme: strings.TrimSpace(p.attr("schemeID", "SpecifiedLegalOrganization", "ID")),
		Given:       true,
		Name:        p.str("Name"),
		TradingName: p.str("SpecifiedLegalOrganization", "TradingBusinessName"),
		LegalID:     p.str("SpecifiedLegalOrganization", "ID"),
		Email:       p.str("URIUniversalCommunication", "URIID"),
		EmailScheme: strings.TrimSpace(p.attr("schemeID", "URIUniversalCommunication", "URIID")),
		EmailGiven:  p.has("URIUniversalCommunication"),
		Address: Address{
			Given:       addr != nil,
			Line1:       addr.str("LineOne"),
			Line2:       addr.str("LineTwo"),
			Line3:       addr.str("LineThree"),
			City:        addr.str("CityName"),
			PostCode:    addr.str("PostcodeCode"),
			Subdivision: addr.str("CountrySubDivisionName"),
			Country:     addr.str("CountryID"),
		},
		Contact: Contact{
			Given:      contact != nil,
			Name:       contact.str("PersonName"),
			Department: contact.str("DepartmentName"),
			Phone:      contact.str("TelephoneUniversalCommunication", "CompleteNumber"),
			Email:      contact.str("EmailURIUniversalCommunication", "URIID"),
			Both:       contact.has("PersonName") && contact.has("DepartmentName"),
		},
	}
	for _, id := range p.all("ID") {
		out.IDs = append(out.IDs, id.text)
		out.LocalIDs = append(out.LocalIDs, id.text)
	}
	for _, id := range p.all("GlobalID") {
		out.IDs = append(out.IDs, id.text)
		out.GlobalSchemes = append(out.GlobalSchemes, strings.TrimSpace(id.attrs["schemeID"]))
	}
	for _, t := range p.all("SpecifiedTaxRegistration", "ID") {
		switch t.attrs["schemeID"] {
		case "VA":
			out.VATID = t.text
		case "FC":
			out.TaxNumber = t.text
		}
	}
	return out
}

// readDocuments reads the AdditionalReferencedDocument children of n.
func readDocuments(n *node) []Document {
	var out []Document
	for _, d := range n.all("AdditionalReferencedDocument") {
		out = append(out, Document{
			ID:          d.str("IssuerAssignedID"),
			TypeCode:    d.str("TypeCode"),
			Names:       len(d.all("Name")),
			URI:         d.str("URIID"),
			Attachments: len(d.all("AttachmentBinaryObject")),
		})
	}
	return out
}

func readAllowanceCharge(n *node) AllowanceCharge {
	ind := n.str("ChargeIndicator", "Indicator")
	return AllowanceCharge{
		Charge:      ind == "true" || ind == "1",
		Amount:      parseAmount(n.str("ActualAmount")),
		BaseAmount:  parseAmount(n.str("BasisAmount")),
		Percent:     parseAmount(n.str("CalculationPercent")),
		Reason:      n.str("Reason"),
		ReasonCode:  n.str("ReasonCode"),
		VATCategory: n.str("CategoryTradeTax", "CategoryCode"),
		VATRate:     parseAmount(firstOf(n.str("CategoryTradeTax", "RateApplicablePercent"), n.str("CategoryTradeTax", "ApplicablePercent"))),
	}
}

func readLine(li *node) Line {
	agr := li.get("SpecifiedLineTradeAgreement")
	del := li.get("SpecifiedLineTradeDelivery")
	set := li.get("SpecifiedLineTradeSettlement")
	prod := li.get("SpecifiedTradeProduct")
	l := Line{
		ID:             li.str("AssociatedDocumentLineDocument", "LineID"),
		Name:           prod.str("Name"),
		Quantity:       parseAmount(del.str("BilledQuantity")),
		Unit:           del.attr("unitCode", "BilledQuantity"),
		NetPrice:       parseAmount(agr.str("NetPriceProductTradePrice", "ChargeAmount")),
		BaseQty:        parseAmount(agr.str("NetPriceProductTradePrice", "BasisQuantity")),
		BaseUnit:       agr.attr("unitCode", "NetPriceProductTradePrice", "BasisQuantity"),
		GrossPrice:     parseAmount(agr.str("GrossPriceProductTradePrice", "ChargeAmount")),
		GrossQty:       parseAmount(agr.str("GrossPriceProductTradePrice", "BasisQuantity")),
		GrossUnit:      agr.attr("unitCode", "GrossPriceProductTradePrice", "BasisQuantity"),
		VATType:        set.str("ApplicableTradeTax", "TypeCode"),
		VATCategory:    set.str("ApplicableTradeTax", "CategoryCode"),
		VATRate:        parseAmount(firstOf(set.str("ApplicableTradeTax", "RateApplicablePercent"), set.str("ApplicableTradeTax", "ApplicablePercent"))),
		Taxes:          len(set.all("ApplicableTradeTax")),
		Period:         readPeriod(set.get("BillingSpecifiedPeriod")),
		StandardID:     prod.str("GlobalID"),
		StandardScheme: strings.TrimSpace(prod.attr("schemeID", "GlobalID")),
		Documents:      append(readDocuments(agr), readDocuments(set)...),
	}
	for _, k := range prod.all("DesignatedProductClassification") {
		l.Classes = append(l.Classes, Classification{Code: k.str("ClassCode"), ListID: strings.TrimSpace(k.attr("listID", "ClassCode"))})
	}
	for _, a := range prod.all("ApplicableProductCharacteristic") {
		l.Attributes = append(l.Attributes, Attribute{Name: a.str("Description"), Value: a.str("Value")})
	}
	// D16B: SpecifiedTradeSettlementLineMonetarySummation. ZUGFeRD 1.0 names
	// it like the header's, which the aliases map to the header name.
	l.NetAmount = parseAmount(firstOf(
		set.str("SpecifiedTradeSettlementLineMonetarySummation", "LineTotalAmount"),
		set.str("SpecifiedTradeSettlementHeaderMonetarySummation", "LineTotalAmount")))
	for _, ac := range set.all("SpecifiedTradeAllowanceCharge") {
		x := readAllowanceCharge(ac)
		if x.Charge {
			l.Charges = append(l.Charges, x)
		} else {
			l.Allowances = append(l.Allowances, x)
		}
	}
	return l
}

func firstOf(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
