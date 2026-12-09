package zugferd

import (
	"fmt"
	"strings"
)

// Severity says whether an issue breaks the format or only falls short of
// its recommendations.
type Severity int

const (
	// Error: a reader of the format may reject the document or misread it.
	Error Severity = iota
	// Warning: the document departs from a recommendation, or from a
	// national rule (German, mostly) that not every reader applies.
	Warning
)

// String returns "error" or "warning".
func (s Severity) String() string {
	if s == Warning {
		return "warning"
	}
	return "error"
}

// Issue is one finding of Check.
type Issue struct {
	// Code identifies the rule, stable across releases: see the Code
	// constants.
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
}

// The rules Check reports.
const (
	CodeNoInvoice          = "no-invoice"
	CodeSeveralInvoices    = "several-invoices"
	CodeNotAssociated      = "not-associated"
	CodeRelationship       = "relationship"
	CodeMIMEType           = "mime-type"
	CodeFileName           = "file-name"
	CodeXMLMalformed       = "xml-malformed"
	CodeXMLRoot            = "xml-root"
	CodeGuideline          = "guideline"
	CodeFlavorMismatch     = "flavor-mismatch"
	CodePDFAPart           = "pdfa-part"
	CodeXMPMissing         = "xmp-missing"
	CodeXMPUndeclared      = "xmp-undeclared"
	CodeXMPFlavor          = "xmp-flavor"
	CodeXMPDocumentType    = "xmp-document-type"
	CodeXMPFileName        = "xmp-file-name"
	CodeXMPVersion         = "xmp-version"
	CodeXMPConformance     = "xmp-conformance-level"
	CodeXMPMalformed       = "xmp-malformed"
	CodeInvoiceUnreadable  = "invoice-unreadable"
	CodeRelationshipLawful = "relationship-profile"
)

// Attachment is an embedded file of the document that is named as an
// invoice, as the caller found it.
type Attachment struct {
	// Name is the file's name in the EmbeddedFiles name tree, or else its
	// UF or F entry.
	Name string
	// F and UF are the file specification's file names.
	F, UF string
	// MIMEType is the embedded file stream's Subtype, decoded; empty when
	// absent.
	MIMEType string
	// Relationship is the AFRelationship name, empty when absent.
	Relationship string
	// Associated reports whether the catalog's AF array holds the file
	// specification.
	Associated bool
	// Data is the file's content; ReadErr why it could not be read.
	Data    []byte
	ReadErr error
}

// Input is what Check judges.
type Input struct {
	// Attachments are the embedded files named as invoices.
	Attachments []Attachment
	// XMP is the document's own XMP packet in UTF-8, nil when it has none.
	XMP []byte
}

// Report is Check's verdict.
type Report struct {
	// Invoice is the attachment judged, nil when there is none.
	Invoice *Attachment
	// XML is what its content says, and XMP what the metadata says.
	XML XMLInfo
	XMP XMPInfo
	// Issues are the rules broken, errors first.
	Issues []Issue
}

// Valid reports whether no issue is an error.
func (r Report) Valid() bool {
	for _, iss := range r.Issues {
		if iss.Severity == Error {
			return false
		}
	}
	return true
}

// validRelationships are the AFRelationship values the specifications
// allow for the invoice.
var validRelationships = map[string]bool{"Data": true, "Source": true, "Alternative": true}

// Check judges in against the container rules of ZUGFeRD 1.0, 2.0 and
// Factur-X / ZUGFeRD 2.1 and later, whichever the document follows.
func Check(in Input) Report {
	var r Report
	add := func(code string, sev Severity, format string, args ...any) {
		r.Issues = append(r.Issues, Issue{Code: code, Severity: sev, Message: fmt.Sprintf(format, args...)})
	}

	var xmpErr error
	if in.XMP != nil {
		r.XMP, xmpErr = ReadXMP(in.XMP)
	}

	switch len(in.Attachments) {
	case 0:
		add(CodeNoInvoice, Error, "no embedded file is named factur-x.xml, xrechnung.xml, zugferd-invoice.xml or ZUGFeRD-invoice.xml")
		return sorted(r)
	case 1:
	default:
		add(CodeSeveralInvoices, Warning, "%d embedded files are named as invoices; the first is judged", len(in.Attachments))
	}
	a := in.Attachments[0]
	// A file the XMP names is the one a reader takes, when there is one.
	for i := range in.Attachments {
		if r.XMP.DocumentFileName != "" && strings.EqualFold(in.Attachments[i].Name, r.XMP.DocumentFileName) {
			a = in.Attachments[i]
			break
		}
	}
	r.Invoice = &a

	// --- the file specification ---
	if !a.Associated {
		add(CodeNotAssociated, Error, "the invoice's file specification is not in the catalog's AF array")
	}
	switch {
	case a.Relationship == "":
		add(CodeRelationship, Error, "the invoice's file specification has no AFRelationship")
	case !validRelationships[a.Relationship]:
		add(CodeRelationship, Error, "the invoice's AFRelationship is %s, not Data, Source or Alternative", a.Relationship)
	}
	switch strings.ToLower(a.MIMEType) {
	case "text/xml":
	case "application/xml":
		add(CodeMIMEType, Warning, "the invoice's MIME type is application/xml; the specifications name text/xml")
	case "":
		add(CodeMIMEType, Error, "the invoice's embedded file stream has no MIME type (Subtype)")
	default:
		add(CodeMIMEType, Error, "the invoice's MIME type is %s, not text/xml", a.MIMEType)
	}
	for _, n := range []struct{ key, v string }{{"F", a.F}, {"UF", a.UF}} {
		if n.v != a.Name {
			add(CodeFileName, Warning, "the file specification's %s is %q, not the embedded name %q", n.key, n.v, a.Name)
		}
	}

	// --- the XML ---
	if a.ReadErr != nil {
		add(CodeInvoiceUnreadable, Error, "the invoice cannot be read: %v", a.ReadErr)
		return sorted(r)
	}
	x, err := Inspect(a.Data)
	r.XML = x
	if err != nil {
		add(CodeXMLMalformed, Error, "%v", err)
		return sorted(r)
	}
	if x.Flavor == UnknownFlavor {
		add(CodeXMLRoot, Error, "the invoice's root element is {%s}%s, not a CII CrossIndustryInvoice or ZUGFeRD 1.0 CrossIndustryDocument", x.Namespace, x.Root)
		return sorted(r)
	}
	switch {
	case x.Guideline == "":
		add(CodeGuideline, Error, "the invoice has no GuidelineSpecifiedDocumentContextParameter ID")
	case x.Profile == "":
		add(CodeGuideline, Error, "the invoice's guideline %q names no profile of %s", x.Guideline, x.Flavor)
	}
	names := acceptableNames(x.Flavor, x.Profile)
	switch {
	case containsName(names, a.Name, false):
	case containsName(names, a.Name, true):
		add(CodeFileName, Warning, "the invoice is embedded as %q; %s spells it %q", a.Name, x.Flavor, names[0])
	default:
		add(CodeFlavorMismatch, Error, "the invoice is %s XML but is embedded as %q; %s names it %q", x.Flavor, a.Name, x.Flavor, names[0])
	}
	switch {
	case x.Profile == "":
	case x.Profile.IsInvoice() && a.Relationship == "Data":
		add(CodeRelationshipLawful, Warning, "the profile %s is an invoice, which Germany requires to be embedded as Alternative, not Data", x.Profile)
	case !x.Profile.IsInvoice() && a.Relationship == "Alternative":
		add(CodeRelationshipLawful, Warning, "the profile %s is not an invoice under EN 16931, so its XML is Data to the PDF, not an Alternative", x.Profile)
	}

	// --- the XMP ---
	switch {
	case in.XMP == nil:
		add(CodeXMPMissing, Error, "the document has no XMP metadata, so it does not declare itself an invoice")
		return sorted(r)
	case xmpErr != nil:
		add(CodeXMPMalformed, Error, "the document's XMP metadata is not well-formed XML: %v", xmpErr)
		return sorted(r)
	}
	m := r.XMP
	if m.PDFAPart != "3" {
		add(CodePDFAPart, Error, "the XMP claims PDF/A part %q; an invoice is PDF/A-3", m.PDFAPart)
	}
	if m.Flavor == UnknownFlavor || (m.DocumentType == "" && m.DocumentFileName == "" && m.ConformanceLevel == "") {
		add(CodeXMPMissing, Error, "the XMP has no invoice properties (DocumentType, DocumentFileName, Version, ConformanceLevel)")
		return sorted(r)
	}
	if !m.Declared {
		add(CodeXMPUndeclared, Error, "no PDF/A extension schema declares the namespace %s", m.Flavor.Namespace())
	}
	if m.Flavor != x.Flavor {
		add(CodeXMPFlavor, Error, "the XMP properties are in the %s namespace but the invoice is %s XML", m.Flavor, x.Flavor)
	}
	if m.DocumentType != documentTypeInvoice {
		add(CodeXMPDocumentType, Error, "the XMP DocumentType is %q, not INVOICE", m.DocumentType)
	}
	if m.DocumentFileName != a.Name {
		add(CodeXMPFileName, Error, "the XMP DocumentFileName is %q but the invoice is embedded as %q", m.DocumentFileName, a.Name)
	}
	if m.Version == "" {
		add(CodeXMPVersion, Error, "the XMP has no Version")
	} else if m.Flavor != ZUGFeRD2 && m.Flavor != UnknownFlavor && m.Version != m.Flavor.Version() {
		add(CodeXMPVersion, Error, "the XMP Version is %q, not %q", m.Version, m.Flavor.Version())
	}
	if x.Profile != "" && !strings.EqualFold(m.ConformanceLevel, string(x.Profile)) {
		add(CodeXMPConformance, Error, "the XMP ConformanceLevel is %q but the invoice's guideline names %s", m.ConformanceLevel, x.Profile)
	}
	return sorted(r)
}

// acceptableNames returns the names an invoice of flavor f and profile p may
// be embedded under, the preferred one first. Factur-X names every profile's
// file factur-x.xml, and ZUGFeRD 2.1.1 the XRECHNUNG profile's xrechnung.xml,
// so both are accepted for XRECHNUNG and for an unknown profile.
func acceptableNames(f Flavor, p Profile) []string {
	if f != FacturX {
		return []string{f.FileName(p)}
	}
	switch p {
	case XRechnung:
		return []string{xrechnungFileName, f.FileName(EN16931)}
	case "":
		return []string{f.FileName(EN16931), xrechnungFileName}
	}
	return []string{f.FileName(p)}
}

// containsName reports whether names holds name, without regard to case
// when fold is set.
func containsName(names []string, name string, fold bool) bool {
	for _, n := range names {
		if n == name || fold && strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// sorted orders r's issues errors first, keeping the order within each.
func sorted(r Report) Report {
	var errs, warns []Issue
	for _, iss := range r.Issues {
		if iss.Severity == Error {
			errs = append(errs, iss)
		} else {
			warns = append(warns, iss)
		}
	}
	r.Issues = append(errs, warns...)
	return r
}

// MarshalText encodes the severity as its name, so an Issue marshals to
// {"code":..., "severity":"error", ...}.
func (s Severity) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText decodes the name MarshalText writes.
func (s *Severity) UnmarshalText(b []byte) error {
	switch string(b) {
	case "error":
		*s = Error
	case "warning":
		*s = Warning
	default:
		return fmt.Errorf("zugferd: unknown severity %q", b)
	}
	return nil
}
