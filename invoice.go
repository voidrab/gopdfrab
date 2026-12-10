package gopdfrab

import (
	"context"
	"time"

	"github.com/voidrab/gopdfrab/internal/convert"
	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/zugferd"
)

// Electronic invoices: ZUGFeRD and Factur-X.
//
// A ZUGFeRD or Factur-X invoice is a PDF/A-3 document that carries its own
// machine-readable copy: Cross Industry Invoice XML, embedded as an
// associated file under a fixed name and declared in the XMP metadata.
// gopdfrab reads that invoice out (Document.Invoice), judges the container
// (VerifyInvoice) and makes one from any PDF and an XML invoice
// (ConvertInvoice). Whether the XML's content is a correct invoice, its sums
// and the EN 16931 business rules, takes a business-rule validator and is
// not judged here.

type (
	// Invoice is an electronic invoice embedded in a PDF, as
	// Document.Invoice reads it and ConvertInvoice embeds it.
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
	// ConvertInvoice reads XML, FileName, Relationship, Description,
	// ModTime, Flavor and Profile; it fills those left empty from the XML,
	// as the specifications prescribe. It always writes MIMEType text/xml.
	Invoice = zugferd.Invoice

	// InvoiceResult is a verdict on a document as an electronic invoice.
	//
	// Fields:
	//
	//	Valid   PDF/A-3 conformant, and no Issue is an error
	//	PDFA    the PDF/A-3b verdict
	//	Invoice the invoice judged, nil when there is none
	//	Issues  the invoice container rules broken, errors first
	InvoiceResult = zugferd.Result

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

// Invoice flavors. The zero InvoiceFlavor is unknown: ConvertInvoice then
// takes the flavor from the XML.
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
// document carries no embedded invoice. ErrInvalidInvoice: ConvertInvoice
// was given XML it cannot embed, or fields that contradict it.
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

// ConvertInvoice converts the PDF at path to PDF/A-3b with inv embedded,
// making it a ZUGFeRD or Factur-X invoice: the visible invoice and its
// machine-readable copy in one file. An invoice the document already carries
// is replaced.
//
// inv.XML must be a CII invoice whose guideline names its profile, or inv
// must name the profile. Fields left empty are filled as the specifications
// prescribe: the file name of the flavor (factur-x.xml for current
// invoices), the relationship Data, as FeRD's own samples have it, and the
// current time. An invoice ConvertInvoice cannot embed is refused with an
// error matching ErrInvalidInvoice.
//
// The result is judged against PDF/A-3b, as Convert's is; VerifyInvoiceBytes
// on its output judges it as an invoice.
func ConvertInvoice(path string, inv Invoice) (ConvertResult, error) {
	return ConvertInvoiceContext(context.Background(), path, inv, Options{})
}

// ConvertInvoiceContext is ConvertInvoice honouring ctx and o, as
// ConvertContext does.
func ConvertInvoiceContext(ctx context.Context, path string, inv Invoice, o Options) (ConvertResult, error) {
	co, err := invoiceOptions(inv, o)
	if err != nil {
		return ConvertResult{}, err
	}
	return convert.ConvertContext(ctx, path, PDFA3B, co)
}

// ConvertInvoiceBytes is ConvertInvoice for an in-memory PDF.
func ConvertInvoiceBytes(data []byte, inv Invoice) (ConvertResult, error) {
	return ConvertInvoiceBytesContext(context.Background(), data, inv, Options{})
}

// ConvertInvoiceBytesContext is ConvertInvoiceBytes honouring ctx and o.
func ConvertInvoiceBytesContext(ctx context.Context, data []byte, inv Invoice, o Options) (ConvertResult, error) {
	co, err := invoiceOptions(inv, o)
	if err != nil {
		return ConvertResult{}, err
	}
	return convert.ConvertBytesContext(ctx, data, PDFA3B, co)
}

// ConvertInvoice converts d, an already-open document, as the package-level
// ConvertInvoice does. o.Password is ignored.
func (d *Document) ConvertInvoice(ctx context.Context, inv Invoice, o Options) (ConvertResult, error) {
	co, err := invoiceOptions(inv, o)
	if err != nil {
		return ConvertResult{}, err
	}
	return convert.RunContext(ctx, d.r, PDFA3B, co)
}

// invoiceOptions settles inv and returns the conversion options that embed
// it.
func invoiceOptions(inv Invoice, o Options) (convert.Options, error) {
	attach, meta, err := zugferd.Prepare(inv, time.Now())
	if err != nil {
		return convert.Options{}, err
	}
	co := o.convert()
	co.Invoice = &convert.Invoice{Attach: attach, Metadata: meta}
	return co, nil
}
