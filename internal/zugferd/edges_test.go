package zugferd

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/pdfgen"
)

// TestXMLTooDeep is well-formed to Inspect but nested past what Read takes.
func TestXMLTooDeep(t *testing.T) {
	deep := `<rsm:CrossIndustryInvoice xmlns:rsm="` + ciiNamespace + `">` +
		strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100) + `</rsm:CrossIndustryInvoice>`
	if _, err := ReadXML([]byte(deep)); !errors.Is(err, ErrInvalidInvoice) {
		t.Errorf("ReadXML: %v, want ErrInvalidInvoice", err)
	}
	if _, err := VerifyXML([]byte(deep)); !errors.Is(err, ErrInvalidInvoice) {
		t.Errorf("VerifyXML: %v, want ErrInvalidInvoice", err)
	}
}

func TestFlavorNames(t *testing.T) {
	for f, want := range map[Flavor]string{ZUGFeRD1: "ZUGFeRD 1.0", ZUGFeRD2: "ZUGFeRD 2.0", FacturX: "Factur-X / ZUGFeRD 2.1+", UnknownFlavor: "unknown"} {
		if f.String() != want {
			t.Errorf("%d.String() = %q", f, f.String())
		}
	}
	for name, want := range map[string]Flavor{"ZUGFeRD-invoice.xml": ZUGFeRD2, "Factur-X.xml": FacturX, "xrechnung.xml": FacturX, "invoice.xml": UnknownFlavor} {
		if got := FlavorOfFileName(name); got != want {
			t.Errorf("FlavorOfFileName(%q) = %v", name, got)
		}
	}
}

func TestInspectDeclaredCharset(t *testing.T) {
	data := append([]byte(`<?xml version="1.0" encoding="ISO-8859-1"?>`), ciiInvoice("urn:cen.eu:en16931:2017")[len(`<?xml version="1.0" encoding="UTF-8"?>`):]...)
	if x, err := Inspect(data); err != nil || x.Profile != EN16931 {
		t.Errorf("Inspect = %+v, %v", x, err)
	}
}

func TestSeverityText(t *testing.T) {
	for _, s := range []Severity{Error, Warning} {
		b, _ := s.MarshalText()
		var back Severity
		if err := back.UnmarshalText(b); err != nil || back != s {
			t.Errorf("%v round trip: %v, %v", s, back, err)
		}
	}
	var s Severity
	if err := s.UnmarshalText([]byte("fatal")); err == nil {
		t.Error("an unknown severity was accepted")
	}
}

func TestCheckMoreRules(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*Input)
		want string
	}{
		"bad xmp":       {func(in *Input) { in.XMP = []byte("<x:xmpmeta") }, "error:xmp-malformed"},
		"pdf mime":      {func(in *Input) { in.Attachments[0].MIMEType = "application/pdf" }, "error:mime-type"},
		"unknown guide": {func(in *Input) { in.Attachments[0].Data = ciiInvoice("urn:example") }, "error:guideline"},
		"no version": {func(in *Input) {
			in.XMP = []byte(strings.Replace(string(in.XMP), "<fx:Version>1.0</fx:Version>", "", 1))
		},
			"error:xmp-version"},
	} {
		in := goodInput()
		tc.edit(&in)
		if got := strings.Join(codes(Check(in)), " "); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestReadXMPForms(t *testing.T) {
	// Properties as attributes, the schema's namespace URI as an attribute,
	// and pdfaid:part as an element.
	packet := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
<rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/"><pdfaid:part>3</pdfaid:part></rdf:Description>
<rdf:Description rdf:about="" xmlns:s="http://www.aiim.org/pdfa/ns/schema#"><rdf:li s:namespaceURI="urn:zugferd:pdfa:CrossIndustryDocument:invoice:2p0#"/></rdf:Description>
<rdf:Description rdf:about="" xmlns:zf="urn:zugferd:pdfa:CrossIndustryDocument:invoice:2p0#" zf:DocumentType="INVOICE" zf:Version="1.0"/>
</rdf:RDF></x:xmpmeta>`
	x, err := ReadXMP([]byte(packet))
	want := XMPInfo{Flavor: ZUGFeRD2, DocumentType: "INVOICE", Version: "1.0", Declared: true, PDFAPart: "3"}
	if err != nil || x != want {
		t.Errorf("ReadXMP = %+v, %v\nwant %+v", x, err, want)
	}

	// A declaration without properties still names the flavor.
	x, _ = ReadXMP([]byte(strings.Replace(packet, `zf:DocumentType="INVOICE" zf:Version="1.0"`, "", 1)))
	if x.Flavor != ZUGFeRD2 || !x.Declared || x.DocumentType != "" {
		t.Errorf("declaration only: %+v", x)
	}

	for _, bad := range []string{
		`<a>`,
		`<a xmlns:fx="urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"><fx:Version><b></fx:Version></a>`,
	} {
		if _, err := ReadXMP([]byte(bad)); err == nil {
			t.Errorf("ReadXMP(%q) succeeded", bad)
		}
	}
}

func TestPatchXMPRefuses(t *testing.T) {
	m := NewMetadata(FacturX, Basic)
	for name, packet := range map[string]string{
		"truncated":                  `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">`,
		"truncated invoice property": `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:fx="urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"><fx:Version>`,
		"truncated schema entry":     `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:e="http://www.aiim.org/pdfa/ns/extension/"><rdf:Description><e:schemas><rdf:Bag><rdf:li>`,
		"unprefixed rdf":             `<RDF xmlns="http://www.w3.org/1999/02/22-rdf-syntax-ns#"></RDF>`,
	} {
		if _, err := PatchXMP([]byte(packet), m); err == nil {
			t.Errorf("%s: patched", name)
		}
	}

	// A second rdf:RDF gets nothing: the invoice is described once.
	two := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"></rdf:RDF><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"></rdf:RDF></x:xmpmeta>`
	out, err := PatchXMP([]byte(two), m)
	if err != nil || strings.Count(string(out), "<fx:Version>") != 1 {
		t.Errorf("two rdf:RDF: %v\n%s", err, out)
	}
}

// documentPDF is a PDF whose catalog lists, in its EmbeddedFiles tree and
// AF array, the file specification object 5 written by fileSpec.
func documentPDF(fileSpec, stream string) []byte {
	b := pdfgen.NewBuilder("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	b.Obj(1, "<< /Type /Catalog /Pages 2 0 R /Names << /EmbeddedFiles << /Names [(factur-x.xml) 5 0 R] >> >> /AF [5 0 R] >>")
	b.Obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>")
	b.StreamObj(4, stream, ciiInvoice("urn:cen.eu:en16931:2017"))
	b.Obj(5, fileSpec)
	return b.FinishClassic("<< /Size 6 /Root 1 0 R >>")
}

func openDocument(t *testing.T, data []byte) *pdf.Reader {
	t.Helper()
	r, err := pdf.OpenBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func TestReadDocument(t *testing.T) {
	r := openDocument(t, documentPDF(
		"<< /Type /Filespec /F (factur-x.xml) /UF (factur-x.xml) /AFRelationship (Alternative) /EF << /F 4 0 R >> >>",
		"<< /Type /EmbeddedFile /Subtype /text#2Fxml /Params << /ModDate (D:20261209103000+01'00') >>"))
	inv, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	// AFRelationship is a string, not a name, so it reads as none.
	if inv.Relationship != "" || inv.Profile != EN16931 || inv.ModTime.Hour() != 10 {
		t.Errorf("Read = %+v", inv)
	}

	// An undecodable stream is reported, not returned as content.
	r = openDocument(t, documentPDF(
		"<< /Type /Filespec /F (factur-x.xml) /UF (factur-x.xml) /EF << /F 4 0 R >> >>",
		"<< /Type /EmbeddedFile /Filter /FlateDecode"))
	if _, err := Read(r); err == nil {
		t.Error("an undecodable invoice was read")
	}

	// A file specification without an embedded file holds no invoice.
	r = openDocument(t, documentPDF("<< /Type /Filespec /F (factur-x.xml) >>", "<<"))
	if _, err := Read(r); !errors.Is(err, ErrNoInvoice) {
		t.Errorf("error = %v, want ErrNoInvoice", err)
	}
}

func TestVerifyDocumentRefuses(t *testing.T) {
	r := openDocument(t, documentPDF("<< /Type /Filespec /F (factur-x.xml) >>", "<<"))
	if _, err := Verify(context.Background(), r, pdf.PDFA2B); err == nil {
		t.Error("verified against PDF/A-2b")
	}
	if _, err := Verify(context.Background(), r, nil); err == nil {
		t.Error("verified against no profile")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Verify(ctx, r, pdf.PDFA3B); err == nil {
		t.Error("a cancelled verify succeeded")
	}
}

// TestCheckZUGFeRD2EN16931 holds Check to ZUGFeRD 2.0's EN 16931 profile,
// whose guideline is Factur-X's too: the container decides the flavor.
func TestCheckZUGFeRD2EN16931(t *testing.T) {
	a, m, err := Prepare(Invoice{XML: ciiInvoice("urn:cen.eu:en16931:2017"), Flavor: ZUGFeRD2}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	xmp, err := PatchXMP(packet(false), m)
	if err != nil {
		t.Fatal(err)
	}
	in := Input{XMP: xmp, Attachments: []Attachment{{
		Name: a.Name, F: a.Name, UF: a.Name, MIMEType: "text/xml",
		Relationship: a.Relationship, Associated: true, Data: a.Data,
	}}}
	r := Check(in)
	if len(r.Issues) != 0 || r.XML.Flavor != ZUGFeRD2 || r.XML.Profile != EN16931 {
		t.Fatalf("ZUGFeRD 2.0 EN 16931: flavor %v, profile %q, issues %v", r.XML.Flavor, r.XML.Profile, r.Issues)
	}
	// Named as ZUGFeRD 2.0 but declared as Factur-X: the XMP disagrees.
	in.XMP, _ = PatchXMP(packet(false), NewMetadata(FacturX, EN16931))
	if got := codes(Check(in)); strings.Join(got, " ") != "error:xmp-flavor error:xmp-file-name" {
		t.Errorf("Factur-X XMP: %v", got)
	}
}

// TestPrepareProfileOfFlavor refuses a profile the flavor does not define.
func TestPrepareProfileOfFlavor(t *testing.T) {
	for _, tc := range []struct {
		inv  Invoice
		want bool
	}{
		{Invoice{XML: ciiInvoice("urn:example"), Profile: "EN16931"}, false},
		{Invoice{XML: ciiInvoice("urn:example"), Profile: Comfort}, false},
		{Invoice{XML: ciiInvoice("urn:example"), Profile: XRechnung, Flavor: ZUGFeRD2}, false},
		{Invoice{XML: ciiInvoice("urn:example"), Profile: XRechnung}, true},
		{Invoice{XML: []byte(zf1Invoice), Flavor: ZUGFeRD1}, true},
	} {
		_, _, err := Prepare(tc.inv, time.Now())
		if (err == nil) != tc.want || err != nil && !errors.Is(err, ErrInvalidInvoice) {
			t.Errorf("Prepare(%v, %q): %v", tc.inv.Flavor, tc.inv.Profile, err)
		}
	}
}

// TestPatchXMPEmptyBag puts the schema entry inside a self-closed schemas
// bag, which becomes a bag with content.
func TestPatchXMPEmptyBag(t *testing.T) {
	in := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
		`<rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/" pdfaid:part="3" pdfaid:conformance="B"/>` +
		`<rdf:Description rdf:about="" xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/"><pdfaExtension:schemas><rdf:Bag/></pdfaExtension:schemas></rdf:Description>` +
		`</rdf:RDF></x:xmpmeta>`
	out, err := PatchXMP([]byte(in), NewMetadata(FacturX, EN16931))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "<rdf:Bag/>") || strings.Count(s, "<pdfaExtension:schemas>") != 1 ||
		!strings.Contains(s, "<pdfaExtension:schemas><rdf:Bag>\n<rdf:li") {
		t.Fatalf("the entry is not in the bag:\n%s", s)
	}
	info, err := ReadXMP(out)
	if err != nil || !info.Declared || info.Flavor != FacturX {
		t.Errorf("ReadXMP = %+v, %v", info, err)
	}
	if got := startTagPrefix([]byte("<Bag/>")); got != "" {
		t.Errorf("startTagPrefix(<Bag/>) = %q", got)
	}
}

func TestCheckRulesBranches(t *testing.T) {
	// ZUGFeRD 1.0 is not governed by EN 16931, whatever its profile.
	if issues, checked := CheckRules(&Invoice{Flavor: ZUGFeRD1, Profile: EN16931}); checked || issues != nil {
		t.Errorf("ZUGFeRD 1.0: checked %v, issues %v", checked, issues)
	}
	// XML the content reader cannot read is left to the container rules.
	if issues, checked := CheckRules(&Invoice{Flavor: FacturX, Profile: EN16931, XML: []byte("<Order/>")}); checked || issues != nil {
		t.Errorf("unreadable XML: checked %v, issues %v", checked, issues)
	}
	// A warning of the rules is a warning here.
	data, err := os.ReadFile("../einvoice/testdata/standard.xml")
	if err != nil {
		t.Fatal(err)
	}
	xml := string(data)
	for _, r := range [][2]string{
		{"<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>4.91</ram:CalculatedAmount>"},
		{">35.30<", ">35.31<"},
		{"<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265.31</ram:GrandTotalAmount>"},
		{"<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:DuePayableAmount>250.01</ram:DuePayableAmount>"},
	} {
		if strings.Count(xml, r[0]) != 1 {
			t.Fatalf("fixture has %q not once", r[0])
		}
		xml = strings.Replace(xml, r[0], r[1], 1)
	}
	issues, checked := CheckRules(&Invoice{Flavor: FacturX, Profile: EN16931, XML: []byte(xml)})
	if !checked || len(issues) != 1 || issues[0].Code != "BR-CO-17" || issues[0].Severity != Warning || ErrorCount(issues) != 0 {
		t.Errorf("checked %v, issues %+v", checked, issues)
	}
}
