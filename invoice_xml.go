package gopdfrab

import (
	"context"

	"github.com/voidrab/gopdfrab/internal/einvoice"
	"github.com/voidrab/gopdfrab/internal/zugferd"
)

// Standalone invoice XML.
//
// An electronic invoice is also exchanged as the XML alone, without a PDF:
// XRechnung usually is. ReadInvoiceXML reads such a file's business content
// and VerifyInvoiceXML judges it against the same EN 16931 business rules,
// and for an XRechnung the same KoSIT rules, that VerifyInvoice applies to
// the XML embedded in a PDF. Both take Cross Industry Invoice XML (ZUGFeRD 2,
// Factur-X and XRechnung CII) and UBL 2.1 Invoice and CreditNote XML
// (XRechnung UBL and Peppol BIS Billing 3.0). A UBL invoice is judged when its
// specification identifier is EN 16931's, Peppol BIS Billing 3.0's or
// XRechnung's, which is the same as XRechnung CII's. ZUGFeRD and Factur-X
// require CII, so a UBL invoice cannot be embedded in a PDF.

type (
	// InvoiceData is the business content of an invoice, by EN 16931
	// business term (BT) and group (BG), as ReadInvoiceXML reads it. Fields
	// hold the XML's values as written; a value missing from the XML is
	// empty, or an InvoiceAmount with Set false. A term that is a single
	// element counts as absent when it is empty; a group has a Given field
	// that says whether its element is there.
	//
	// Fields:
	//
	//	Syntax                    InvoiceSyntaxCII, InvoiceSyntaxUBL or
	//	                          InvoiceSyntaxZUGFeRD1
	//	Process                   BT-23 business process type
	//	Guideline                 BT-24 specification identifier
	//	ID, TypeCode              BT-1 invoice number, BT-3 type (UNTDID 1001)
	//	IssueDate                 BT-2
	//	Currency, TaxCurrency     BT-5 invoice currency, BT-6 VAT currency
	//	BuyerRef                  BT-10 buyer reference, the Leitweg-ID of an
	//	                          XRechnung
	//	ContractRef               BT-12
	//	Notes                     BT-22
	//	DeliveryDate              BT-72
	//	InvoicePeriod             BG-14
	//	DueDate                   BT-9
	//	PaymentTerms, Terms       BT-20, the first description, and each
	//	                          payment terms element
	//	CreditorRef               BT-90
	//	PrecedingRefs             BT-25 of each preceding invoice
	//	Seller, Buyer, Payee      BG-4, BG-7, BG-10
	//	TaxRep, ShipTo            BG-11, BG-13
	//	Documents                 BG-24 supporting documents
	//	Payments                  BG-16 payment means
	//	Lines                     BG-25 invoice lines
	//	Allowances, Charges       BG-20, BG-21 at document level
	//	VAT                       BG-23 VAT breakdown
	//	Totals                    BG-22 document totals
	InvoiceData = einvoice.Content

	// InvoiceSyntax is the XML syntax an invoice was read from.
	InvoiceSyntax = einvoice.Syntax

	// InvoiceParty is a seller, buyer, payee, tax representative or
	// deliver to party.
	//
	// Fields:
	//
	//	Given         the party's element is there
	//	Name          BT-27, BT-44, BT-59, BT-62 or BT-70
	//	TradingName   BT-28 or BT-45
	//	IDs, LocalIDs the identifiers, and those written as ID
	//	LegalID       the legal registration identifier
	//	VATID         the VAT identifier
	//	TaxNumber     the tax registration number
	//	Email         the electronic address, with its EmailScheme
	//	Address       the postal address
	//	Contact       the contact
	InvoiceParty = einvoice.Party

	// InvoiceAddress is a postal address: Line1 to Line3, City, PostCode,
	// Subdivision and Country, an ISO 3166-1 alpha-2 code. Given reports
	// that the address element is there.
	InvoiceAddress = einvoice.Address

	// InvoiceContact is a party's contact: Name, Department, Phone and
	// Email. Given reports that the contact element is there.
	InvoiceContact = einvoice.Contact

	// InvoiceLine is an invoice line, BG-25.
	//
	// Fields:
	//
	//	ID, Name                  BT-126 line identifier, BT-153 item name
	//	Quantity, Unit            BT-129, BT-130 (UN/ECE Recommendation 20)
	//	NetPrice, BaseQty         BT-146 and the quantity it is stated per
	//	GrossPrice                BT-148
	//	NetAmount                 BT-131 line net amount
	//	VATCategory, VATRate      BT-151, BT-152
	//	Period                    BG-26
	//	StandardID, Classes       BT-157, BT-158
	//	Attributes                BG-32 item attributes
	//	Allowances, Charges       BG-27, BG-28
	InvoiceLine = einvoice.Line

	// InvoiceAllowanceCharge is an allowance or charge, at document level
	// or on a line: Charge is true for a charge, Amount, BaseAmount and
	// Percent state it, and Reason, ReasonCode, VATCategory and VATRate
	// describe it.
	InvoiceAllowanceCharge = einvoice.AllowanceCharge

	// InvoiceVATBreakdown is one VAT breakdown, BG-23: Category and Rate,
	// the taxable amount Basis and the Tax on it, with the exemption
	// reason and its code, and the tax point date.
	InvoiceVATBreakdown = einvoice.VATBreakdown

	// InvoiceTotals is the document totals, BG-22: LineTotal,
	// AllowanceTotal, ChargeTotal, TaxBasis, TaxTotal, TaxTotalAcct,
	// GrandTotal, Prepaid, Rounding and DuePayable.
	InvoiceTotals = einvoice.Totals

	// InvoicePaymentMeans is how the buyer pays, BG-16: TypeCode
	// (UNTDID 4461), IBAN or Account, the AccName, BIC, Mandate,
	// DebitIBAN and CardID.
	InvoicePaymentMeans = einvoice.PaymentMeans

	// InvoiceTerms is one payment terms element: its Descriptions as
	// written and the direct debit Mandate.
	InvoiceTerms = einvoice.Terms

	// InvoiceDocument is an additional supporting document, BG-24: ID,
	// TypeCode and URI.
	InvoiceDocument = einvoice.Document

	// InvoicePeriod is an invoicing period, BG-14, or a line's, BG-26:
	// Start and End.
	InvoicePeriod = einvoice.Period

	// InvoiceClassification is an item classification identifier: Code
	// and the ListID of its scheme.
	InvoiceClassification = einvoice.Classification

	// InvoiceAttribute is an item attribute, BG-32: Name and Value.
	InvoiceAttribute = einvoice.Attribute

	// InvoiceAmount is a decimal from the XML, kept as written: Text is
	// the lexical value and Set reports whether it is a readable number.
	// String returns it with two decimals, Rat as an exact fraction, and
	// Decimals how many digits follow the point in Text.
	InvoiceAmount = einvoice.Amount

	// InvoiceDate is a date as the XML writes it: Text and its Format
	// ("102" is YYYYMMDD), and Time when Set reports it is a calendar
	// date. String returns it as YYYY-MM-DD.
	InvoiceDate = einvoice.Date

	// InvoiceXMLResult is a verdict on a standalone invoice XML.
	//
	// Fields:
	//
	//	Valid        no Rule is an error
	//	Data         the invoice's business content
	//	Flavor       the generation of the standard
	//	Profile      the conformance level the guideline names, empty when
	//	             it names none; for UBL EN 16931 for the plain and
	//	             Peppol BIS Billing 3.0 guidelines, XRECHNUNG for
	//	             XRechnung's, and Flavor is the zero value
	//	Guideline    the XML's guideline URN
	//	Rules        the EN 16931 business rules and code lists broken,
	//	             with XRechnung's own rules for an XRechnung, errors
	//	             first, each Code a rule identifier such as "BR-CO-15"
	//	RulesChecked whether EN 16931 applied: BASIC, EN 16931, EXTENDED
	//	             and XRECHNUNG profiles of ZUGFeRD 2 and Factur-X, and
	//	             UBL invoices of an EN 16931, Peppol or XRechnung
	//	             guideline
	InvoiceXMLResult = zugferd.XMLResult
)

// Invoice syntaxes. InvoiceSyntaxUBL is OASIS UBL 2.1's, an Invoice or a
// CreditNote. InvoiceSyntaxZUGFeRD1 is ZUGFeRD 1.0's, which is read but not
// judged: EN 16931 predates it.
const (
	InvoiceSyntaxCII      = einvoice.CII
	InvoiceSyntaxUBL      = einvoice.UBL
	InvoiceSyntaxZUGFeRD1 = einvoice.ZUGFeRD1
)

// ReadInvoiceXML reads the business content of a standalone Cross Industry
// Invoice or UBL 2.1 Invoice or CreditNote XML, without judging it: use
// VerifyInvoiceXML for that. It returns an error matching ErrInvalidInvoice when data is not well-formed
// XML or is not an invoice.
func ReadInvoiceXML(data []byte) (*InvoiceData, error) { return zugferd.ReadXML(data) }

// VerifyInvoiceXML judges a standalone invoice XML, a Cross Industry Invoice
// (ZUGFeRD 2, Factur-X, XRechnung) or a UBL 2.1 Invoice or CreditNote
// (XRechnung, Peppol BIS Billing 3.0), against the EN 16931 business rules
// and code lists and, for an XRechnung, the KoSIT rules: the rules
// VerifyInvoice runs on an embedded invoice. Rules that do not apply to the invoice's profile are not
// judged, as InvoiceXMLResult.RulesChecked reports. It returns an error
// matching ErrInvalidInvoice when data is not well-formed XML or is not an
// invoice.
func VerifyInvoiceXML(data []byte) (InvoiceXMLResult, error) {
	return VerifyInvoiceXMLContext(context.Background(), data)
}

// VerifyInvoiceXMLContext is VerifyInvoiceXML honouring ctx: it returns
// ctx's error if ctx is done before the judging starts.
func VerifyInvoiceXMLContext(ctx context.Context, data []byte) (InvoiceXMLResult, error) {
	if err := ctx.Err(); err != nil {
		return InvoiceXMLResult{}, err
	}
	return zugferd.VerifyXML(data)
}
