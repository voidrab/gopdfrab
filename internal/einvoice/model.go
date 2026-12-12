package einvoice

import (
	"fmt"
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
)

// Content is the business content of an invoice, by EN 16931 business
// term (BT) and group (BG). Fields hold the XML's values as written; a
// value missing from the XML is empty, or an Amount with Set false.
type Content struct {
	Syntax Syntax

	Guideline string // BT-24 specification identifier

	ID            string // BT-1 invoice number
	TypeCode      string // BT-3 invoice type code (UNTDID 1001)
	IssueDate     Date   // BT-2
	Currency      string // BT-5 invoice currency code
	TaxCurrency   string // BT-6 VAT accounting currency code
	BuyerRef      string // BT-10 buyer reference (Leitweg-ID for XRechnung)
	Notes         []string
	DeliveryDate  Date   // BT-72 actual delivery date
	DueDate       Date   // BT-9 payment due date
	PaymentTerms  string // BT-20
	PrecedingRefs []string

	Seller Party // BG-4
	Buyer  Party // BG-7
	TaxRep Party // BG-11 seller tax representative; its VATID is BT-63

	Payments []PaymentMeans // BG-16

	Lines []Line // BG-25

	Allowances []AllowanceCharge // BG-20 document level allowances
	Charges    []AllowanceCharge // BG-21 document level charges

	VAT []VATBreakdown // BG-23

	Totals Totals // BG-22
}

// Date is a date as CII writes it: format 102 is YYYYMMDD.
type Date struct {
	Text   string // the DateTimeString
	Format string // its format attribute, "102" for YYYYMMDD
	Time   time.Time
	Set    bool // read as a date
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
	case "616":
		return d // year and week: not a calendar date
	default:
		return d
	}
	if t, err := time.Parse(layout, text); err == nil {
		d.Time, d.Set = t, true
	}
	return d
}

// Party is a seller (BG-4) or buyer (BG-7).
type Party struct {
	Name        string   // BT-27 / BT-44
	TradingName string   // BT-28 / BT-45
	IDs         []string // BT-29 / BT-46
	LegalID     string   // BT-30 / BT-47
	VATID       string   // BT-31 / BT-48 (schemeID VA)
	TaxNumber   string   // BT-32 (schemeID FC)
	Email       string   // BT-34 / BT-49 electronic address
	Address     Address  // BG-5 / BG-8
	Contact     Contact  // BG-6 / BG-9
}

// Address is a postal address.
type Address struct {
	Line1, Line2, Line3 string
	City                string
	PostCode            string
	Subdivision         string
	Country             string // BT-40 / BT-55, ISO 3166-1 alpha-2
}

// Contact is a party's contact.
type Contact struct {
	Name, Phone, Email string
}

// PaymentMeans is BG-16: how the buyer pays.
type PaymentMeans struct {
	TypeCode  string // BT-81 (UNTDID 4461: 58 SEPA credit transfer, 59 SEPA direct debit, ...)
	IBAN      string // BT-84 payment account identifier, when an IBAN
	Account   string // BT-84 when a proprietary ID
	BIC       string // BT-86
	Mandate   string // BT-89 direct debit mandate reference
	DebitIBAN string // BT-91 debited account
}

// Line is an invoice line, BG-25.
type Line struct {
	ID          string            // BT-126
	Name        string            // BT-153
	Quantity    Amount            // BT-129
	Unit        string            // BT-130
	NetPrice    Amount            // BT-146
	BaseQty     Amount            // BT-149 price base quantity
	GrossPrice  Amount            // BT-148
	NetAmount   Amount            // BT-131 line net amount
	VATCategory string            // BT-151
	VATRate     Amount            // BT-152
	Allowances  []AllowanceCharge // BG-27
	Charges     []AllowanceCharge // BG-28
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

// Read reads the content of a CII D16B or ZUGFeRD 1.0 invoice. It fails
// only when data is not well-formed XML or its root is neither; missing
// terms are left empty, for Rules to report.
func Read(data []byte) (*Content, error) {
	root, err := parseTree(data)
	if err != nil {
		return nil, err
	}
	c := &Content{}
	switch root.name {
	case "CrossIndustryInvoice":
		// ZUGFeRD 1.0's CrossIndustryDocument is aliased to this name; isZF1
		// tells them apart by namespace.
		c.Syntax = CII
	default:
		return nil, fmt.Errorf("%w: the root element is %s, not a Cross Industry Invoice", errNotXML, root.name)
	}
	if isZF1(data) {
		c.Syntax = ZUGFeRD1
	}

	c.Guideline = root.str("ExchangedDocumentContext", "GuidelineSpecifiedDocumentContextParameter", "ID")

	h := root.get("ExchangedDocument")
	c.ID = h.str("ID")
	c.TypeCode = h.str("TypeCode")
	c.IssueDate = parseDate(h.str("IssueDateTime", "DateTimeString"), h.attr("format", "IssueDateTime", "DateTimeString"))
	for _, n := range h.all("IncludedNote") {
		if t := n.str("Content"); t != "" {
			c.Notes = append(c.Notes, t)
		}
	}

	tx := root.get("SupplyChainTradeTransaction")
	agr := tx.get("ApplicableHeaderTradeAgreement")
	c.BuyerRef = agr.str("BuyerReference")
	c.Seller = readParty(agr.get("SellerTradeParty"))
	c.Buyer = readParty(agr.get("BuyerTradeParty"))
	c.TaxRep = readParty(agr.get("SellerTaxRepresentativeTradeParty"))

	del := tx.get("ApplicableHeaderTradeDelivery")
	ev := del.get("ActualDeliverySupplyChainEvent", "OccurrenceDateTime", "DateTimeString")
	if ev != nil {
		c.DeliveryDate = parseDate(ev.text, ev.attrs["format"])
	}

	set := tx.get("ApplicableHeaderTradeSettlement")
	c.Currency = set.str("InvoiceCurrencyCode")
	c.TaxCurrency = set.str("TaxCurrencyCode")
	for _, pm := range set.all("SpecifiedTradeSettlementPaymentMeans") {
		c.Payments = append(c.Payments, PaymentMeans{
			TypeCode:  pm.str("TypeCode"),
			IBAN:      pm.str("PayeePartyCreditorFinancialAccount", "IBANID"),
			Account:   pm.str("PayeePartyCreditorFinancialAccount", "ProprietaryID"),
			BIC:       pm.str("PayeeSpecifiedCreditorFinancialInstitution", "BICID"),
			DebitIBAN: pm.str("PayerPartyDebtorFinancialAccount", "IBANID"),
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
		if c.PaymentTerms == "" {
			c.PaymentTerms = pt.str("Description")
		}
		if !c.DueDate.Set && c.DueDate.Text == "" {
			if d := pt.get("DueDateDateTime", "DateTimeString"); d != nil {
				c.DueDate = parseDate(d.text, d.attrs["format"])
			}
		}
		if m := pt.str("DirectDebitMandateID"); m != "" {
			for i := range c.Payments {
				if c.Payments[i].Mandate == "" {
					c.Payments[i].Mandate = m
				}
			}
		}
	}
	for _, r := range set.all("InvoiceReferencedDocument") {
		if id := r.str("IssuerAssignedID"); id != "" {
			c.PrecedingRefs = append(c.PrecedingRefs, id)
		}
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
	out := Party{
		Name:        p.str("Name"),
		TradingName: p.str("SpecifiedLegalOrganization", "TradingBusinessName"),
		LegalID:     p.str("SpecifiedLegalOrganization", "ID"),
		Email:       p.str("URIUniversalCommunication", "URIID"),
		Address: Address{
			Line1:       p.str("PostalTradeAddress", "LineOne"),
			Line2:       p.str("PostalTradeAddress", "LineTwo"),
			Line3:       p.str("PostalTradeAddress", "LineThree"),
			City:        p.str("PostalTradeAddress", "CityName"),
			PostCode:    p.str("PostalTradeAddress", "PostcodeCode"),
			Subdivision: p.str("PostalTradeAddress", "CountrySubDivisionName"),
			Country:     p.str("PostalTradeAddress", "CountryID"),
		},
		Contact: Contact{
			Name:  p.str("DefinedTradeContact", "PersonName"),
			Phone: p.str("DefinedTradeContact", "TelephoneUniversalCommunication", "CompleteNumber"),
			Email: p.str("DefinedTradeContact", "EmailURIUniversalCommunication", "URIID"),
		},
	}
	for _, id := range p.all("ID") {
		out.IDs = append(out.IDs, id.text)
	}
	for _, id := range p.all("GlobalID") {
		out.IDs = append(out.IDs, id.text)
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
	l := Line{
		ID:          li.str("AssociatedDocumentLineDocument", "LineID"),
		Name:        li.str("SpecifiedTradeProduct", "Name"),
		Quantity:    parseAmount(del.str("BilledQuantity")),
		Unit:        del.attr("unitCode", "BilledQuantity"),
		NetPrice:    parseAmount(agr.str("NetPriceProductTradePrice", "ChargeAmount")),
		BaseQty:     parseAmount(agr.str("NetPriceProductTradePrice", "BasisQuantity")),
		GrossPrice:  parseAmount(agr.str("GrossPriceProductTradePrice", "ChargeAmount")),
		VATCategory: set.str("ApplicableTradeTax", "CategoryCode"),
		VATRate:     parseAmount(firstOf(set.str("ApplicableTradeTax", "RateApplicablePercent"), set.str("ApplicableTradeTax", "ApplicablePercent"))),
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
