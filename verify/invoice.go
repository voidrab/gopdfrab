package verify

import (
	"context"

	"github.com/voidrab/gopdfrab/internal/einvoice"
	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/zugferd"
)

// Electronic invoices: ZUGFeRD and Factur-X.
//
// A ZUGFeRD or Factur-X invoice is a PDF/A-3 document that carries its own
// machine-readable copy: Cross Industry Invoice XML, embedded as an
// associated file under a fixed name and declared in the XMP metadata.
// gopdfrab reads that invoice out (Document.Invoice), judges the container
// (VerifyInvoice); the gopdfrab package also makes one from any PDF and an
// XML invoice (ConvertInvoice). VerifyInvoice also judges the XML's content
// against the EN 16931 business rules (InvoiceResult.Rules). Comparing the
// XML with the text the PDF shows needs the page text, which only the
// gopdfrab package reads: here InvoiceResult.Visible is left unchecked.

type (
	// Invoice is an electronic invoice embedded in a PDF, as
	// Document.Invoice reads it and gopdfrab.ConvertInvoice embeds it.
	//
	// Fields:
	//
	//	XML          the invoice itself
	//	FileName     the embedded file's name, e.g. factur-x.xml
	//	Relationship the AFRelationship: Alternative, Data or Source
	//	MIMEType     the embedded file's type, text/xml
	//	Description  the file specification's description
	//	ModTime      the file's modification date
	//	Flavor       the generation of the standard
	//	Profile      the conformance level, e.g. InvoiceEN16931
	//	Guideline    the XML's guideline URN
	//	ID, TypeCode the invoice number and its UNTDID 1001 type
	//
	Invoice = zugferd.Invoice

	// InvoiceResult is a verdict on a document as an electronic invoice.
	//
	// Fields:
	//
	//	Valid        PDF/A-3 conformant, and no Issue or Rule is an error
	//	PDFA         the PDF/A-3b verdict
	//	Invoice      the invoice judged, nil when there is none
	//	Issues       the invoice container rules broken, errors first
	//	Rules        the EN 16931 business rules and code lists broken,
	//	             with XRechnung's own rules for an XRechnung, errors first
	//	RulesChecked whether EN 16931 applied to the invoice's profile
	//	Visible      unchecked here; see gopdfrab.Document.VerifyInvoice
	InvoiceResult = zugferd.Result

	// InvoiceVisible compares an invoice's XML with the text its PDF shows.
	// This package leaves it unchecked; gopdfrab.Document.VerifyInvoice
	// fills it. See the gopdfrab package for its fields.
	InvoiceVisible = zugferd.Visible

	// InvoiceField is one value of the XML looked for in the PDF's text.
	// See the gopdfrab package for its fields.
	InvoiceField = einvoice.Field

	// InvoiceIssue is one invoice container rule broken.
	//
	// Fields:
	//
	//	Code     the rule, a stable identifier such as "xmp-file-name"
	//	Severity InvoiceError or InvoiceWarning
	//	Message  what is wrong
	InvoiceIssue = zugferd.Issue

	// InvoiceSeverity says whether an InvoiceIssue breaks the format
	// (InvoiceError) or falls short of a recommendation (InvoiceWarning).
	InvoiceSeverity = zugferd.Severity

	// InvoiceFlavor is the generation of the standard: InvoiceZUGFeRD1,
	// InvoiceZUGFeRD2, or InvoiceFacturX for Factur-X and ZUGFeRD 2.1 and
	// later, which are the same format.
	InvoiceFlavor = zugferd.Flavor

	// InvoiceProfile is an invoice's conformance level, spelled as its XMP
	// spells it, such as "EN 16931".
	InvoiceProfile = zugferd.Profile
)

// Invoice issue severities.
const (
	InvoiceError   = zugferd.Error
	InvoiceWarning = zugferd.Warning
)

// Invoice flavors. The zero InvoiceFlavor is unknown.
const (
	InvoiceZUGFeRD1 = zugferd.ZUGFeRD1
	InvoiceZUGFeRD2 = zugferd.ZUGFeRD2
	InvoiceFacturX  = zugferd.FacturX
)

// Invoice profiles. InvoiceComfort is ZUGFeRD 1.0's; InvoiceXRechnung is
// the profile ZUGFeRD 2.1.1 added for the German XRechnung.
const (
	InvoiceMinimum   = zugferd.Minimum
	InvoiceBasicWL   = zugferd.BasicWL
	InvoiceBasic     = zugferd.Basic
	InvoiceComfort   = zugferd.Comfort
	InvoiceEN16931   = zugferd.EN16931
	InvoiceExtended  = zugferd.Extended
	InvoiceXRechnung = zugferd.XRechnung
)

// Errors of the invoice functions, for errors.Is. ErrNoInvoice: the
// document carries no embedded invoice. ErrInvalidInvoice:
// gopdfrab.ConvertInvoice was given XML it cannot embed, or fields that
// contradict it.
var (
	ErrNoInvoice      = zugferd.ErrNoInvoice
	ErrInvalidInvoice = zugferd.ErrInvalidInvoice
)

// Invoice returns the electronic invoice the document carries, or an error
// matching ErrNoInvoice when it has none. It reads the invoice without
// judging it: use VerifyInvoice for that.
func (d *Document) Invoice() (*Invoice, error) { return zugferd.Read(d.r) }

// VerifyInvoice judges the document as a ZUGFeRD or Factur-X invoice:
// against PDF/A-3b, and against the rules for the embedded invoice and its
// metadata.
func (d *Document) VerifyInvoice(ctx context.Context) (InvoiceResult, error) {
	return zugferd.Verify(ctx, d.r, PDFA3B)
}

// VerifyInvoice opens the PDF at path and judges it as an electronic
// invoice; see Document.VerifyInvoice.
func VerifyInvoice(path string) (InvoiceResult, error) {
	return VerifyInvoiceContext(context.Background(), path, Options{})
}

// VerifyInvoiceContext is VerifyInvoice honouring ctx and o.Password.
func VerifyInvoiceContext(ctx context.Context, path string, o Options) (InvoiceResult, error) {
	r, err := pdf.OpenWithPassword(path, o.Password)
	if err != nil {
		return InvoiceResult{}, err
	}
	defer r.Close()
	return zugferd.Verify(ctx, r, PDFA3B)
}

// VerifyInvoiceBytes is VerifyInvoice for an in-memory PDF.
func VerifyInvoiceBytes(data []byte) (InvoiceResult, error) {
	return VerifyInvoiceBytesContext(context.Background(), data, Options{})
}

// VerifyInvoiceBytesContext is VerifyInvoiceBytes honouring ctx and
// o.Password.
func VerifyInvoiceBytesContext(ctx context.Context, data []byte, o Options) (InvoiceResult, error) {
	r, err := pdf.OpenBytesWithPassword(data, o.Password)
	if err != nil {
		return InvoiceResult{}, err
	}
	defer r.Close()
	return zugferd.Verify(ctx, r, PDFA3B)
}
