package einvoice

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Specification identifiers (BT-24) WriteCII is meant for. They are the
// values the XML carries; internal/zugferd names the same URNs for the
// container, and einvoice does not import it.
const (
	// GuidelineEN16931 is the EN 16931 CII profile, ZUGFeRD's and
	// Factur-X's EN 16931.
	GuidelineEN16931 = "urn:cen.eu:en16931:2017"
	// GuidelineXRechnung30 is XRechnung 3.0 as a CII invoice.
	GuidelineXRechnung30 = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0"
	// GuidelineFacturXBasic is Factur-X's (and ZUGFeRD 2.1+'s) BASIC.
	GuidelineFacturXBasic = "urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic"
	// GuidelineFacturXExtended is Factur-X's (and ZUGFeRD 2.1+'s) EXTENDED.
	GuidelineFacturXExtended = "urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended"
)

// NewAmount returns the amount written as s, an xs:decimal such as "19.00"
// or "-0.5": an optional sign, digits and at most one point. WriteCII
// writes s as it is, so s fixes the decimals the XML shows. It fails when
// s is not such a number.
func NewAmount(s string) (Amount, error) {
	a := parseAmount(strings.TrimSpace(s))
	if !a.Set {
		return Amount{}, fmt.Errorf("einvoice: %q is not a decimal amount", s)
	}
	return a, nil
}

// NewDate returns the calendar date of t, in the year, month and day t
// states, as CII format 102 (YYYYMMDD).
func NewDate(t time.Time) Date {
	y, m, d := t.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return Date{Text: day.Format("20060102"), Format: "102", Time: day, Set: true}
}

// ProcessPeppolBilling is the business process (BT-23) of Peppol BIS
// Billing 3.0, which XRechnung recommends: WriteCII writes it for an
// XRechnung whose Content names none, as KoSIT's validator requires one
// (PEPPOL-EN16931-R001).
const ProcessPeppolBilling = "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0"

// WriteCII serializes c as a UN/CEFACT Cross Industry Invoice D16B
// (rsm:CrossIndustryInvoice): UTF-8, indented by two spaces, elements in the
// order the CII schema requires, so the same Content always gives the same
// bytes. guideline is the specification identifier (BT-24) to write, one of
// the Guideline constants for instance; when empty, c.Guideline is used, and
// when that is empty too, GuidelineEN16931. c is not changed.
//
// Empty optional elements are left out. Amounts are written from their Text
// exactly as it stands, dates from their Text in their format ("102" when
// it has none). A Content read by Read and written by WriteCII reads back
// equal, except for what Content does not hold: the bytes of attached
// documents (Document.Attachments is not written, and Document.Names is
// written as one name equal to the ID), and elements outside EN 16931
// (EXTENDED's). The business process (BT-23) is c.Process, and for an
// XRechnung without one ProcessPeppolBilling.
//
// A party's IDs are written as ID for the first len(LocalIDs) and as
// GlobalID, with GlobalSchemes, for the rest. WriteCII reports a Content of
// ZUGFeRD 1.0 syntax, and text XML 1.0 cannot carry.
func WriteCII(c *Content, guideline string) ([]byte, error) {
	if c == nil {
		return nil, errors.New("einvoice: no invoice to write")
	}
	if c.Syntax != CII {
		return nil, errors.New("einvoice: only a CII D16B invoice can be written")
	}
	if guideline == "" {
		guideline = c.Guideline
	}
	if guideline == "" {
		guideline = GuidelineEN16931
	}
	w := &xmlWriter{}
	w.buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	w.open("rsm:CrossIndustryInvoice",
		"xmlns:rsm", "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100",
		"xmlns:ram", "urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100",
		"xmlns:udt", "urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100")
	process := c.Process
	if process == "" && xrechnungMode(guideline) != notXR {
		process = ProcessPeppolBilling
	}
	w.group("rsm:ExchangedDocumentContext", func() {
		if process != "" {
			w.group("ram:BusinessProcessSpecifiedDocumentContextParameter", func() {
				w.elem("ram:ID", process)
			})
		}
		w.group("ram:GuidelineSpecifiedDocumentContextParameter", func() {
			w.elem("ram:ID", guideline)
		})
	})
	w.group("rsm:ExchangedDocument", func() {
		w.elem("ram:ID", c.ID)
		w.elem("ram:TypeCode", c.TypeCode)
		w.date("ram:IssueDateTime", c.IssueDate)
		for _, n := range c.Notes {
			w.group("ram:IncludedNote", func() { w.elem("ram:Content", n) })
		}
	})
	w.open("rsm:SupplyChainTradeTransaction")
	for _, l := range c.Lines {
		w.line(l)
	}
	w.agreement(c)
	w.delivery(c)
	w.settlement(c)
	w.close("rsm:SupplyChainTradeTransaction")
	w.close("rsm:CrossIndustryInvoice")
	if w.err != nil {
		return nil, w.err
	}
	return w.buf.Bytes(), nil
}

// xmlWriter writes indented XML; the first problem it meets is kept in err.
type xmlWriter struct {
	buf   bytes.Buffer
	depth int
	err   error
}

func (w *xmlWriter) indent() {
	for i := 0; i < w.depth; i++ {
		w.buf.WriteString("  ")
	}
}

// escape writes s as XML text or as an attribute value.
func (w *xmlWriter) escape(s string, attr bool) {
	if !utf8.ValidString(s) && w.err == nil {
		w.err = errors.New("einvoice: text is not valid UTF-8")
	}
	for _, r := range s {
		switch {
		case r == '&':
			w.buf.WriteString("&amp;")
		case r == '<':
			w.buf.WriteString("&lt;")
		case r == '>':
			w.buf.WriteString("&gt;")
		case r == '"' && attr:
			w.buf.WriteString("&quot;")
		case r == '\r' || attr && (r == '\n' || r == '\t'):
			fmt.Fprintf(&w.buf, "&#x%X;", r)
		case r == '\t' || r == '\n' || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD && r != 0xFFFE || r >= 0x10000:
			w.buf.WriteRune(r)
		default:
			if w.err == nil {
				w.err = fmt.Errorf("einvoice: character U+%04X cannot be written in XML", r)
			}
		}
	}
}

// start writes the start tag of name with the attribute pairs in attrs,
// leaving out those with an empty value.
func (w *xmlWriter) start(name string, attrs []string) {
	w.indent()
	w.buf.WriteString("<" + name)
	for i := 0; i+1 < len(attrs); i += 2 {
		if attrs[i+1] == "" {
			continue
		}
		w.buf.WriteString(" " + attrs[i] + `="`)
		w.escape(attrs[i+1], true)
		w.buf.WriteString(`"`)
	}
}

func (w *xmlWriter) open(name string, attrs ...string) {
	w.start(name, attrs)
	w.buf.WriteString(">\n")
	w.depth++
}

func (w *xmlWriter) close(name string) {
	w.depth--
	w.indent()
	w.buf.WriteString("</" + name + ">\n")
}

// elem writes <name attrs>text</name>, unless text is empty.
func (w *xmlWriter) elem(name, text string, attrs ...string) {
	if text == "" {
		return
	}
	w.start(name, attrs)
	w.buf.WriteString(">")
	w.escape(text, false)
	w.buf.WriteString("</" + name + ">\n")
}

// amount writes an amount's text as it stands.
func (w *xmlWriter) amount(name string, a Amount, attrs ...string) {
	w.elem(name, strings.TrimSpace(a.Text), attrs...)
}

// group writes name around what fn writes, and nothing when fn writes
// nothing. It reports whether it wrote the element.
func (w *xmlWriter) group(name string, fn func(), attrs ...string) bool {
	outer := w.buf
	w.buf = bytes.Buffer{}
	w.depth++
	fn()
	w.depth--
	inner := w.buf
	w.buf = outer
	if inner.Len() == 0 {
		return false
	}
	w.start(name, attrs)
	w.buf.WriteString(">\n")
	w.buf.Write(inner.Bytes())
	w.indent()
	w.buf.WriteString("</" + name + ">\n")
	return true
}

// required is group for an element the schema demands: empty, it is written
// as <name/>.
func (w *xmlWriter) required(name string, fn func()) {
	if !w.group(name, fn) {
		w.indent()
		w.buf.WriteString("<" + name + "/>\n")
	}
}

// date writes <name><udt:DateTimeString format="102">...</...></name>.
func (w *xmlWriter) date(name string, d Date) { w.dateAs(name, "udt:DateTimeString", d) }

func (w *xmlWriter) dateAs(name, inner string, d Date) {
	if d.Text == "" {
		return
	}
	f := d.Format
	if f == "" {
		f = "102"
	}
	w.group(name, func() { w.elem(inner, d.Text, "format", f) })
}

func (w *xmlWriter) period(p Period) {
	if p.Start.Text == "" && p.End.Text == "" {
		return
	}
	w.group("ram:BillingSpecifiedPeriod", func() {
		w.date("ram:StartDateTime", p.Start)
		w.date("ram:EndDateTime", p.End)
	})
}

func (w *xmlWriter) party(name string, p Party) {
	w.group(name, func() {
		for i, id := range p.IDs {
			if i < len(p.LocalIDs) {
				w.elem("ram:ID", id)
				continue
			}
			scheme := ""
			if k := i - len(p.LocalIDs); k < len(p.GlobalSchemes) {
				scheme = p.GlobalSchemes[k]
			}
			w.elem("ram:GlobalID", id, "schemeID", scheme)
		}
		w.elem("ram:Name", p.Name)
		w.group("ram:SpecifiedLegalOrganization", func() {
			w.elem("ram:ID", p.LegalID, "schemeID", p.LegalScheme)
			w.elem("ram:TradingBusinessName", p.TradingName)
		})
		w.group("ram:DefinedTradeContact", func() {
			w.elem("ram:PersonName", p.Contact.Name)
			w.elem("ram:DepartmentName", p.Contact.Department)
			w.group("ram:TelephoneUniversalCommunication", func() { w.elem("ram:CompleteNumber", p.Contact.Phone) })
			w.group("ram:EmailURIUniversalCommunication", func() { w.elem("ram:URIID", p.Contact.Email) })
		})
		a := p.Address
		w.group("ram:PostalTradeAddress", func() {
			w.elem("ram:PostcodeCode", a.PostCode)
			w.elem("ram:LineOne", a.Line1)
			w.elem("ram:LineTwo", a.Line2)
			w.elem("ram:LineThree", a.Line3)
			w.elem("ram:CityName", a.City)
			w.elem("ram:CountryID", a.Country)
			w.elem("ram:CountrySubDivisionName", a.Subdivision)
		})
		w.group("ram:URIUniversalCommunication", func() { w.elem("ram:URIID", p.Email, "schemeID", p.EmailScheme) })
		w.group("ram:SpecifiedTaxRegistration", func() { w.elem("ram:ID", p.VATID, "schemeID", "VA") })
		w.group("ram:SpecifiedTaxRegistration", func() { w.elem("ram:ID", p.TaxNumber, "schemeID", "FC") })
	})
}

// documents writes additional referenced documents; a document's Names
// count becomes one name, which the ID stands in for.
func (w *xmlWriter) documents(ds []Document) {
	for _, d := range ds {
		w.group("ram:AdditionalReferencedDocument", func() {
			w.elem("ram:IssuerAssignedID", d.ID)
			w.elem("ram:URIID", d.URI)
			w.elem("ram:TypeCode", d.TypeCode)
			if d.Names > 0 {
				w.elem("ram:Name", d.ID)
			}
		})
	}
}

func (w *xmlWriter) tax(t VATBreakdown) {
	w.group("ram:ApplicableTradeTax", func() {
		w.amount("ram:CalculatedAmount", t.Tax)
		w.elem("ram:TypeCode", "VAT")
		w.elem("ram:ExemptionReason", t.ExemptReason)
		w.amount("ram:BasisAmount", t.Basis)
		w.elem("ram:CategoryCode", t.Category)
		w.elem("ram:ExemptionReasonCode", t.ExemptCode)
		w.dateAs("ram:TaxPointDate", "udt:DateString", t.TaxPointDate)
		w.elem("ram:DueDateTypeCode", t.TaxPointCode)
		w.amount("ram:RateApplicablePercent", t.Rate)
	})
}

func (w *xmlWriter) allowanceCharge(a AllowanceCharge, doc bool) {
	w.group("ram:SpecifiedTradeAllowanceCharge", func() {
		ind := "false"
		if a.Charge {
			ind = "true"
		}
		w.group("ram:ChargeIndicator", func() { w.elem("udt:Indicator", ind) })
		w.amount("ram:CalculationPercent", a.Percent)
		w.amount("ram:BasisAmount", a.BaseAmount)
		w.amount("ram:ActualAmount", a.Amount)
		w.elem("ram:ReasonCode", a.ReasonCode)
		w.elem("ram:Reason", a.Reason)
		if doc {
			w.group("ram:CategoryTradeTax", func() {
				w.elem("ram:TypeCode", "VAT")
				w.elem("ram:CategoryCode", a.VATCategory)
				w.amount("ram:RateApplicablePercent", a.VATRate)
			})
		}
	})
}

func (w *xmlWriter) line(l Line) {
	w.group("ram:IncludedSupplyChainTradeLineItem", func() {
		w.group("ram:AssociatedDocumentLineDocument", func() { w.elem("ram:LineID", l.ID) })
		w.group("ram:SpecifiedTradeProduct", func() {
			w.elem("ram:GlobalID", l.StandardID, "schemeID", l.StandardScheme)
			w.elem("ram:Name", l.Name)
			for _, a := range l.Attributes {
				w.group("ram:ApplicableProductCharacteristic", func() {
					w.elem("ram:Description", a.Name)
					w.elem("ram:Value", a.Value)
				})
			}
			for _, k := range l.Classes {
				w.group("ram:DesignatedProductClassification", func() { w.elem("ram:ClassCode", k.Code, "listID", k.ListID) })
			}
		})
		w.group("ram:SpecifiedLineTradeAgreement", func() {
			w.group("ram:GrossPriceProductTradePrice", func() {
				w.amount("ram:ChargeAmount", l.GrossPrice)
				w.amount("ram:BasisQuantity", l.GrossQty, "unitCode", l.GrossUnit)
			})
			w.group("ram:NetPriceProductTradePrice", func() {
				w.amount("ram:ChargeAmount", l.NetPrice)
				w.amount("ram:BasisQuantity", l.BaseQty, "unitCode", l.BaseUnit)
			})
		})
		w.group("ram:SpecifiedLineTradeDelivery", func() { w.amount("ram:BilledQuantity", l.Quantity, "unitCode", l.Unit) })
		w.group("ram:SpecifiedLineTradeSettlement", func() {
			w.group("ram:ApplicableTradeTax", func() {
				w.elem("ram:TypeCode", firstOf(l.VATType, "VAT"))
				w.elem("ram:CategoryCode", l.VATCategory)
				w.amount("ram:RateApplicablePercent", l.VATRate)
			})
			w.period(l.Period)
			for _, a := range l.Allowances {
				w.allowanceCharge(a, false)
			}
			for _, a := range l.Charges {
				w.allowanceCharge(a, false)
			}
			w.group("ram:SpecifiedTradeSettlementLineMonetarySummation", func() { w.amount("ram:LineTotalAmount", l.NetAmount) })
			w.documents(l.Documents)
		})
	})
}

func (w *xmlWriter) agreement(c *Content) {
	w.required("ram:ApplicableHeaderTradeAgreement", func() {
		w.elem("ram:BuyerReference", c.BuyerRef)
		w.party("ram:SellerTradeParty", c.Seller)
		w.party("ram:BuyerTradeParty", c.Buyer)
		w.party("ram:SellerTaxRepresentativeTradeParty", c.TaxRep)
		w.group("ram:ContractReferencedDocument", func() { w.elem("ram:IssuerAssignedID", c.ContractRef) })
		w.documents(c.Documents)
	})
}

func (w *xmlWriter) delivery(c *Content) {
	w.required("ram:ApplicableHeaderTradeDelivery", func() {
		w.party("ram:ShipToTradeParty", c.ShipTo)
		w.group("ram:ActualDeliverySupplyChainEvent", func() { w.date("ram:OccurrenceDateTime", c.DeliveryDate) })
	})
}

// termsToWrite returns the payment terms to write: c.Terms, or one made of
// BT-20 and BT-9 when it has none. A mandate that only a payment holds
// (BT-89) goes into the first.
func termsToWrite(c *Content) []Terms {
	terms := append([]Terms(nil), c.Terms...)
	if len(terms) == 0 && (c.PaymentTerms != "" || c.DueDate.Text != "") {
		terms = []Terms{{}}
		if c.PaymentTerms != "" {
			terms[0].Descriptions = []string{c.PaymentTerms}
		}
	}
	mandate := false
	for _, t := range terms {
		mandate = mandate || t.Mandate != ""
	}
	if !mandate {
		for _, p := range c.Payments {
			if p.Mandate == "" {
				continue
			}
			if len(terms) == 0 {
				terms = []Terms{{}}
			}
			terms[0].Mandate = p.Mandate
			break
		}
	}
	return terms
}

func (w *xmlWriter) settlement(c *Content) {
	w.open("ram:ApplicableHeaderTradeSettlement")
	w.elem("ram:CreditorReferenceID", c.CreditorRef)
	w.elem("ram:TaxCurrencyCode", c.TaxCurrency)
	w.elem("ram:InvoiceCurrencyCode", c.Currency)
	w.party("ram:PayeeTradeParty", c.Payee)
	for _, p := range c.Payments {
		w.group("ram:SpecifiedTradeSettlementPaymentMeans", func() {
			w.elem("ram:TypeCode", p.TypeCode)
			w.group("ram:ApplicableTradeSettlementFinancialCard", func() { w.elem("ram:ID", p.CardID) })
			w.group("ram:PayerPartyDebtorFinancialAccount", func() { w.elem("ram:IBANID", p.DebitIBAN) })
			w.group("ram:PayeePartyCreditorFinancialAccount", func() {
				w.elem("ram:IBANID", p.IBAN)
				w.elem("ram:ProprietaryID", p.Account)
			})
			w.group("ram:PayeeSpecifiedCreditorFinancialInstitution", func() { w.elem("ram:BICID", p.BIC) })
		})
	}
	for _, t := range c.VAT {
		w.tax(t)
	}
	w.period(c.InvoicePeriod)
	for _, a := range c.Allowances {
		w.allowanceCharge(a, true)
	}
	for _, a := range c.Charges {
		w.allowanceCharge(a, true)
	}
	for i, t := range termsToWrite(c) {
		w.group("ram:SpecifiedTradePaymentTerms", func() {
			for _, d := range t.Descriptions {
				w.elem("ram:Description", d)
			}
			if i == 0 {
				w.date("ram:DueDateDateTime", c.DueDate)
			}
			w.elem("ram:DirectDebitMandateID", t.Mandate)
		})
	}
	t := c.Totals
	w.group("ram:SpecifiedTradeSettlementHeaderMonetarySummation", func() {
		w.amount("ram:LineTotalAmount", t.LineTotal)
		w.amount("ram:ChargeTotalAmount", t.ChargeTotal)
		w.amount("ram:AllowanceTotalAmount", t.AllowanceTotal)
		w.amount("ram:TaxBasisTotalAmount", t.TaxBasis)
		w.amount("ram:TaxTotalAmount", t.TaxTotal, "currencyID", c.Currency)
		w.amount("ram:TaxTotalAmount", t.TaxTotalAcct, "currencyID", c.TaxCurrency)
		w.amount("ram:RoundingAmount", t.Rounding)
		w.amount("ram:GrandTotalAmount", t.GrandTotal)
		w.amount("ram:TotalPrepaidAmount", t.Prepaid)
		w.amount("ram:DuePayableAmount", t.DuePayable)
	})
	for _, r := range c.PrecedingRefs {
		w.group("ram:InvoiceReferencedDocument", func() { w.elem("ram:IssuerAssignedID", r) })
	}
	w.close("ram:ApplicableHeaderTradeSettlement")
}
