package zugferd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/voidrab/gopdfrab/internal/einvoice"
	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/verify"
)

// Invoice is an electronic invoice embedded in a PDF: what Read finds, and
// what a conversion embeds.
type Invoice struct {
	// XML is the invoice itself.
	XML []byte
	// FileName is the embedded file's name: factur-x.xml, xrechnung.xml,
	// zugferd-invoice.xml or ZUGFeRD-invoice.xml.
	FileName string
	// Relationship is the file specification's AFRelationship: Data,
	// Alternative when the XML is meant as the PDF's equivalent, Source when
	// the PDF was made from it. Data when written here without one, as
	// FeRD's own samples have it.
	Relationship string
	// MIMEType is the embedded file's type, text/xml when written here.
	MIMEType string
	// Description is the file specification's Desc.
	Description string
	// ModTime is the file's modification date, zero when it has none.
	ModTime time.Time
	// Flavor is the generation of the standard and Profile the conformance
	// level, as the XML's guideline names them.
	Flavor  Flavor
	Profile Profile
	// Guideline is the XML's GuidelineSpecifiedDocumentContextParameter ID.
	Guideline string
	// ID and TypeCode are the invoice's number and UNTDID 1001 document
	// type (380 commercial invoice, 381 credit note, ...).
	ID, TypeCode string
}

// Result is a verdict on a document as an electronic invoice.
type Result struct {
	// Valid reports whether the document is a conformant hybrid invoice:
	// PDF/A-3 conformant, and no Issue or Rule is an error.
	Valid bool
	// PDFA is the verdict of the PDF/A-3 profile the document was verified
	// against.
	PDFA pdf.Result
	// Invoice is the invoice judged, nil when the document has none.
	Invoice *Invoice
	// Issues are the container rules broken, errors first. PDF/A issues are
	// in PDFA, not here.
	Issues []Issue
	// Rules are the EN 16931 business rules and code lists the invoice's
	// content breaks, and for an XRechnung the rules of the German CIUS,
	// errors (the rules' fatal flag) first, each Code the rule's identifier
	// such as "BR-CO-15" or "BR-DE-15". RulesChecked reports whether they
	// were judged:
	// EN 16931 applies to the BASIC, EN 16931, EXTENDED and XRECHNUNG
	// profiles of ZUGFeRD 2 and Factur-X, not to MINIMUM, BASIC WL or
	// ZUGFeRD 1.0, nor to XML that cannot be read.
	Rules        []Issue
	RulesChecked bool
	// Visible compares the invoice's key values with the text the PDF
	// shows. Only the gopdfrab package fills it, as it reads page text;
	// the verify package leaves it unchecked.
	Visible Visible
}

// Visible is the comparison of an invoice's XML with the PDF's text.
type Visible struct {
	// Checked reports whether the comparison ran, and HasText whether the
	// PDF shows any text it could read: a scanned invoice has none, and its
	// fields are then all unfound.
	Checked bool `json:"checked"`
	HasText bool `json:"hasText"`
	// Fields are the values looked for, in a fixed order.
	Fields []einvoice.Field `json:"fields"`
}

// Missing returns the fields the PDF does not show.
func (v Visible) Missing() []einvoice.Field {
	var out []einvoice.Field
	for _, f := range v.Fields {
		if !f.Found {
			out = append(out, f)
		}
	}
	return out
}

// rulesApply reports whether EN 16931 governs an invoice of flavor f and
// profile p.
func rulesApply(f Flavor, p Profile) bool {
	if f == ZUGFeRD1 || f == UnknownFlavor {
		return false
	}
	switch p {
	case Basic, EN16931, Extended, XRechnung:
		return true
	}
	return false
}

// CheckRules judges inv's content against EN 16931 when the rules apply to
// its flavor and profile. It returns the rules broken as Issues and
// whether they were judged.
func CheckRules(inv *Invoice) ([]Issue, bool) {
	if inv == nil || !rulesApply(inv.Flavor, inv.Profile) {
		return nil, false
	}
	c, err := einvoice.Read(inv.XML)
	if err != nil {
		return nil, false
	}
	return rulesOf(c), true
}

// rulesOf judges c against EN 16931 and returns the rules broken as Issues.
func rulesOf(c *einvoice.Content) []Issue {
	var out []Issue
	for _, f := range einvoice.Rules(c) {
		sev := Error
		if f.Severity == einvoice.Warning {
			sev = Warning
		}
		out = append(out, Issue{Code: f.Rule, Severity: sev, Message: f.Message})
	}
	return out
}

// ErrorCount returns how many of issues are errors.
func ErrorCount(issues []Issue) int {
	n := 0
	for _, i := range issues {
		if i.Severity == Error {
			n++
		}
	}
	return n
}

// ErrNoInvoice is returned by Read for a document without an embedded file
// named as an invoice.
var ErrNoInvoice = errors.New("zugferd: the document has no embedded invoice")

// ErrInvalidInvoice wraps the reason Prepare refuses an invoice.
var ErrInvalidInvoice = errors.New("zugferd: invalid invoice")

// input gathers what Check judges from the open document r. A catalog
// that cannot be resolved holds no invoice; the PDF/A verdict reports why.
func input(r *pdf.Reader) (Input, []Found) {
	v, _ := r.ResolveGraphByPath([]string{"Root"})
	root, _ := v.(pdf.PDFDict)
	found := FindAttachments(root, r.DecodeStreamCached)
	in := Input{}
	for _, f := range found {
		in.Attachments = append(in.Attachments, f.Attachment)
	}
	if xmp, err := r.XMPMetadata(); err == nil {
		in.XMP = xmp
	}
	return in, found
}

// Read returns the invoice the document r carries: the first embedded file
// named as one, preferring the one the XMP names. It returns ErrNoInvoice
// when there is none. Read does not judge the invoice; Verify does.
func Read(r *pdf.Reader) (*Invoice, error) {
	in, found := input(r)
	if len(found) == 0 {
		return nil, ErrNoInvoice
	}
	rep := Check(in)
	if rep.Invoice.ReadErr != nil {
		return nil, fmt.Errorf("zugferd: read %s: %w", rep.Invoice.Name, rep.Invoice.ReadErr)
	}
	var spec pdf.PDFDict
	for _, f := range found {
		if f.Name == rep.Invoice.Name {
			spec = f.Spec
			break
		}
	}
	return invoiceOf(rep, spec), nil
}

// invoiceOf builds the Invoice a report judged, whose file specification is
// spec.
func invoiceOf(rep Report, spec pdf.PDFDict) *Invoice {
	a := rep.Invoice
	inv := &Invoice{
		XML:          a.Data,
		FileName:     a.Name,
		Relationship: a.Relationship,
		MIMEType:     a.MIMEType,
		Flavor:       rep.XML.Flavor,
		Profile:      rep.XML.Profile,
		Guideline:    rep.XML.Guideline,
		ID:           rep.XML.ID,
		TypeCode:     rep.XML.TypeCode,
	}
	if spec.Entries != nil {
		inv.Description = pdf.DecodeInfoTextString(spec.Entries.Get("Desc"))
		if streams := verify.EmbeddedFileStreams(spec); len(streams) > 0 {
			params, _ := streams[0].Entries.Get("Params").(pdf.PDFDict)
			if t, ok := parsePDFDate(pdf.DecodeInfoTextString(params.Entries.Get("ModDate"))); ok {
				inv.ModTime = t
			}
		}
	}
	return inv
}

// Verify judges the document r as an electronic invoice: against the
// PDF/A-3 profile p, which must be of a PDF/A-3 level, and against the
// container rules of Check.
func Verify(ctx context.Context, r *pdf.Reader, p *pdf.Profile) (Result, error) {
	if p == nil || p.Level != pdf.A3B {
		return Result{}, errors.New("zugferd: an invoice is verified against a PDF/A-3 profile")
	}
	res, err := verify.VerifyContext(ctx, r, p)
	if err != nil {
		return Result{}, err
	}
	in, found := input(r)
	rep := Check(in)
	out := Result{PDFA: res, Issues: rep.Issues}
	if rep.Invoice != nil && rep.Invoice.ReadErr == nil {
		var spec pdf.PDFDict
		for _, f := range found {
			if f.Name == rep.Invoice.Name {
				spec = f.Spec
				break
			}
		}
		out.Invoice = invoiceOf(rep, spec)
		out.Rules, out.RulesChecked = CheckRules(out.Invoice)
	}
	out.Valid = res.Valid && rep.Valid() && ErrorCount(out.Rules) == 0
	return out, nil
}

// Prepare settles an invoice for embedding: it reads the XML, fills each
// field left empty from it, as the specifications prescribe, and refuses
// an invoice whose fields contradict the XML or the format. now is the
// modification date given to an invoice without one.
func Prepare(inv Invoice, now time.Time) (AttachOptions, Metadata, error) {
	bad := func(format string, args ...any) (AttachOptions, Metadata, error) {
		return AttachOptions{}, Metadata{}, fmt.Errorf("%w: "+format, append([]any{ErrInvalidInvoice}, args...)...)
	}
	x, err := Inspect(inv.XML)
	if err != nil {
		return bad("%v", err)
	}
	if x.Flavor == UnknownFlavor {
		return bad("%s", x.rootProblem())
	}
	f := inv.Flavor
	switch {
	case f == UnknownFlavor:
		f = x.Flavor
	case (f == ZUGFeRD1) != (x.Flavor == ZUGFeRD1):
		return bad("the XML is %s, which cannot be embedded as %s", x.Flavor, f)
	}
	p := inv.Profile
	switch {
	case p == "" && x.Profile == "":
		return bad("the guideline %q names no profile; set the profile", x.Guideline)
	case p == "":
		p = x.Profile
	case x.Profile != "" && p != x.Profile:
		return bad("the profile is %s but the XML's guideline names %s", p, x.Profile)
	}
	if !f.HasProfile(p) {
		return bad("%s has no profile %q", f, p)
	}
	name := inv.FileName
	if name == "" {
		name = f.FileName(p)
	}
	if names := acceptableNames(f, p); !containsName(names, name, false) {
		return bad("%s names the invoice %q, not %q", f, names[0], name)
	}
	rel := inv.Relationship
	if rel == "" {
		rel = DefaultRelationship
	}
	if !validRelationships[rel] {
		return bad("the relationship is %s, not Data, Source or Alternative", rel)
	}
	mod := inv.ModTime
	if mod.IsZero() {
		mod = now
	}
	desc := inv.Description
	if desc == "" {
		desc = "Electronic invoice (" + f.String() + ", profile " + string(p) + ")"
	}
	m := NewMetadata(f, p)
	m.DocumentFileName = name
	return AttachOptions{Data: inv.XML, Name: name, Relationship: rel, ModTime: mod, Description: desc}, m, nil
}

// parsePDFDate reads a PDF date string (ISO 32000-1 7.9.4), as much of
// it as is there, with the defaults of 7.9.4 for the fields left out and
// UTC for an unstated timezone.
func parsePDFDate(s string) (time.Time, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "D:")
	digits := 0
	for digits < len(s) && digits < 14 && s[digits] >= '0' && s[digits] <= '9' {
		digits++
	}
	if digits < 4 || digits%2 != 0 {
		return time.Time{}, false
	}
	full := s[:digits] + "0101000000"[digits-4:]
	t, err := time.Parse("20060102150405", full)
	if err != nil {
		return time.Time{}, false
	}
	tz := strings.ReplaceAll(s[digits:], "'", "")
	if len(tz) >= 3 && (tz[0] == '+' || tz[0] == '-') {
		h, errH := strconv.Atoi(tz[1:3])
		m := 0
		if len(tz) >= 5 {
			m, _ = strconv.Atoi(tz[3:5])
		}
		if errH == nil {
			off := h*3600 + m*60
			if tz[0] == '-' {
				off = -off
			}
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.FixedZone("", off))
		}
	}
	return t, true
}
