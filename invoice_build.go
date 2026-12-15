package gopdfrab

import (
	"time"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

// Building an invoice.
//
// An InvoiceData made in code, rather than read from XML, becomes an invoice
// in three steps: CompleteInvoice fills the amounts that follow from the
// others, VerifyInvoiceXML judges the result, and BuildInvoiceXML writes the
// Cross Industry Invoice XML, which ConvertInvoice embeds in a PDF or which
// is sent as it is. Only the content of an invoice is built here; the
// specifications' own rules, and the tax advisor's, still decide whether it
// is right.

// The specification identifiers (BT-24) BuildInvoiceXML writes, for the
// guideline argument. Each is the identifier of a Cross Industry Invoice.
const (
	// InvoiceGuidelineEN16931 is the EN 16931 profile of ZUGFeRD 2 and
	// Factur-X.
	InvoiceGuidelineEN16931 = einvoice.GuidelineEN16931
	// InvoiceGuidelineXRechnung is XRechnung 3.0 as a CII invoice.
	InvoiceGuidelineXRechnung = einvoice.GuidelineXRechnung30
	// InvoiceGuidelineFacturXBasic is the BASIC profile of Factur-X and
	// ZUGFeRD 2.1 and later.
	InvoiceGuidelineFacturXBasic = einvoice.GuidelineFacturXBasic
	// InvoiceGuidelineFacturXExtended is the EXTENDED profile of Factur-X
	// and ZUGFeRD 2.1 and later.
	InvoiceGuidelineFacturXExtended = einvoice.GuidelineFacturXExtended
)

// BuildInvoiceXML writes data as a UN/CEFACT Cross Industry Invoice D16B:
// UTF-8, indented, with the elements in the order the schema requires, so
// the same data always gives the same bytes. guideline is the specification
// identifier (BT-24) to write, one of the InvoiceGuideline constants; when
// empty, data.Guideline is used, and when that is empty too,
// InvoiceGuidelineEN16931. data is not changed.
//
// Empty optional elements are left out. Amounts and dates are written as
// their Text states them, so use NewInvoiceAmount and NewInvoiceDate to make
// them. Amounts that follow from others are not computed here; call
// CompleteInvoice first. An invoice read by ReadInvoiceXML and written by
// BuildInvoiceXML reads back equal, except for the business process (BT-23),
// attached documents and the elements outside EN 16931.
//
// BuildInvoiceXML does not judge the invoice: pass the result to
// VerifyInvoiceXML for that. It returns an error for a nil data, for data of
// UBL or ZUGFeRD 1.0 syntax, and for text XML 1.0 cannot carry.
func BuildInvoiceXML(data *InvoiceData, guideline string) ([]byte, error) {
	return einvoice.WriteCII(data, guideline)
}

// CompleteInvoice fills the amounts of data that follow from others, with
// the rounding EN 16931's calculation rules check: a line's net amount
// (BT-131) from its quantity and price, the totals BT-106 to BT-112 and
// BT-115 from the lines, allowances and charges, and, when data has none,
// the VAT breakdown, one per category and rate. It also sets the Given
// flags of the parts you filled in, so that VerifyInvoiceXML judges data as
// it would judge the XML BuildInvoiceXML writes from it.
//
// A value that is present is never changed, right or not; a value whose
// inputs are absent stays absent. The VAT breakdowns it makes carry no
// exemption reason: for category E, AE, K, G or O set InvoiceVATBreakdown's
// ExemptReason or ExemptCode afterwards. CompleteInvoice returns an error,
// leaving data as it was, when an amount it would compute with is not a
// decimal.
func CompleteInvoice(data *InvoiceData) error { return einvoice.Complete(data) }

// NewInvoiceAmount returns the amount written as s, an xs:decimal such as
// "19.00" or "-0.5": an optional sign, digits and at most one point.
// BuildInvoiceXML writes s as it is, so s fixes the decimals the XML shows.
// It returns an error when s is not such a number.
func NewInvoiceAmount(s string) (InvoiceAmount, error) { return einvoice.NewAmount(s) }

// NewInvoiceDate returns the calendar date of t, in the year, month and day
// t states, as the XML's format 102 (YYYYMMDD).
func NewInvoiceDate(t time.Time) InvoiceDate { return einvoice.NewDate(t) }
