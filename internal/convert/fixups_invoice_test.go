package convert

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/pdfgen"
	"github.com/voidrab/gopdfrab/internal/verify"
	"github.com/voidrab/gopdfrab/internal/zugferd"
)

// customXMP is a PDF/A-3b packet with a property of an extension schema of
// its own, which a regenerated packet would lose.
const customXMP = `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
<rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/"><pdfaid:part>3</pdfaid:part><pdfaid:conformance>B</pdfaid:conformance></rdf:Description>
<rdf:Description rdf:about="" xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/" xmlns:pdfaSchema="http://www.aiim.org/pdfa/ns/schema#" xmlns:pdfaProperty="http://www.aiim.org/pdfa/ns/property#">
<pdfaExtension:schemas><rdf:Bag><rdf:li rdf:parseType="Resource">
<pdfaSchema:schema>Example</pdfaSchema:schema><pdfaSchema:namespaceURI>http://example.com/ns/</pdfaSchema:namespaceURI><pdfaSchema:prefix>ex</pdfaSchema:prefix>
<pdfaSchema:property><rdf:Seq><rdf:li rdf:parseType="Resource"><pdfaProperty:name>Ledger</pdfaProperty:name><pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category><pdfaProperty:description>The ledger</pdfaProperty:description></rdf:li></rdf:Seq></pdfaSchema:property>
</rdf:li></rdf:Bag></pdfaExtension:schemas></rdf:Description>
<rdf:Description rdf:about="" xmlns:ex="http://example.com/ns/"><ex:Ledger>4711</ex:Ledger></rdf:Description>
</rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`

// invoiceGraph is a catalog with the given XMP packet and an existing
// attachment, inside a trailer.
func invoiceGraph(packet string) (trailer, root pdf.PDFDict) {
	meta := pdf.NewStreamDict(nil, []byte(packet))
	meta.Entries.Set("Type", pdf.PDFName{Value: "Metadata"})
	meta.Entries.Set("Subtype", pdf.PDFName{Value: "XML"})
	meta.SetRef(pdf.PDFRef{ObjNum: 7})

	other := pdf.NewPDFDict()
	other.Entries.Set("Type", pdf.PDFName{Value: "Filespec"})
	other.Entries.Set("F", pdf.PDFString{Value: "notes.txt"})
	other.Entries.Set("EF", pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{"F": pdf.NewStreamDict(nil, []byte("hi"))})})
	tree := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{"Names": pdf.PDFArray{pdf.PDFString{Value: "notes.txt"}, other}})}

	root = pdf.NewPDFDict()
	root.Entries.Set("Type", pdf.PDFName{Value: "Catalog"})
	root.Entries.Set("Metadata", meta)
	root.Entries.Set("Names", pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{"EmbeddedFiles": tree})})
	root.Entries.Set("AF", pdf.PDFArray{other})
	trailer = pdf.NewPDFDict()
	trailer.Entries.Set("Root", root)
	return trailer, root
}

func testInvoice() Invoice {
	xml := []byte(`<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"><rsm:ExchangedDocumentContext><ram:GuidelineSpecifiedDocumentContextParameter><ram:ID>urn:factur-x.eu:1p0:minimum</ram:ID></ram:GuidelineSpecifiedDocumentContextParameter></rsm:ExchangedDocumentContext></rsm:CrossIndustryInvoice>`)
	a, m, err := zugferd.Prepare(zugferd.Invoice{XML: xml}, timeZero)
	if err != nil {
		panic(err)
	}
	return Invoice{Attach: a, Metadata: m}
}

func TestAttachInvoiceKeepsCustomXMP(t *testing.T) {
	spec, err := verify.LevelSpec(pdf.PDFA3B)
	if err != nil {
		t.Fatal(err)
	}
	if !verify.DocumentXMPConforms([]byte(customXMP), spec) {
		t.Fatal("fixture packet does not conform to begin with")
	}
	trailer, root := invoiceGraph(customXMP)
	if err := attachInvoice(&trailer, spec, testInvoice()); err != nil {
		t.Fatal(err)
	}

	meta := root.Entries.Get("Metadata").(pdf.PDFDict)
	packet := string(meta.Stream())
	if !strings.Contains(packet, "<ex:Ledger>4711</ex:Ledger>") {
		t.Errorf("the custom property was lost, so the packet was rebuilt:\n%s", packet)
	}
	if !verify.DocumentXMPConforms([]byte(packet), spec) {
		t.Errorf("the patched packet fails PDF/A-3:\n%s", packet)
	}
	if strings.Count(packet, "pdfaExtension:schemas>") != 2 {
		t.Errorf("want the one schemas bag:\n%s", packet)
	}

	found := zugferd.FindAttachments(root, pdf.DecodeStream)
	if len(found) != 1 || found[0].Name != "factur-x.xml" || !found[0].Associated || found[0].Relationship != "Data" || found[0].MIMEType != "text/xml" {
		t.Fatalf("FindAttachments = %+v", found)
	}
	if _, ok := found[0].Spec.Ref(); !ok {
		t.Error("the file specification is not indirect, so the name tree and AF would hold copies")
	}
	// The unrelated attachment stays in the tree, sorted before it, and in AF.
	names := verify.EmbeddedFilesTree(root)
	if len(names) != 2 || names[0].Name != "factur-x.xml" || names[1].Name != "notes.txt" {
		t.Errorf("name tree: %+v", names)
	}
	if af := root.Entries.Get("AF").(pdf.PDFArray); len(af) != 2 {
		t.Errorf("AF holds %d entries", len(af))
	}
}

func TestAttachInvoiceRebuildsBrokenXMP(t *testing.T) {
	spec, _ := verify.LevelSpec(pdf.PDFA3B)
	trailer, root := invoiceGraph(`<not-xmp/>`)
	if err := attachInvoice(&trailer, spec, testInvoice()); err != nil {
		t.Fatal(err)
	}
	packet := root.Entries.Get("Metadata").(pdf.PDFDict).Stream()
	if !verify.DocumentXMPConforms(packet, spec) {
		t.Errorf("the rebuilt packet fails PDF/A-3:\n%s", packet)
	}
	if x, err := zugferd.ReadXMP(packet); err != nil || x.ConformanceLevel != "MINIMUM" || !x.Declared {
		t.Errorf("ReadXMP = %+v, %v", x, err)
	}
}

func TestAttachInvoiceNeedsPartThree(t *testing.T) {
	spec, _ := verify.LevelSpec(pdf.PDFA2B)
	trailer, _ := invoiceGraph(customXMP)
	if err := attachInvoice(&trailer, spec, testInvoice()); !errors.Is(err, errInvoiceLevel) {
		t.Errorf("error = %v, want errInvoiceLevel", err)
	}
}

// timeZero dates the test invoice, so its output does not depend on the clock.
var timeZero = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestAttachInvoiceFailures(t *testing.T) {
	spec, _ := verify.LevelSpec(pdf.PDFA3B)

	noRoot := pdf.NewPDFDict()
	if err := attachInvoice(&noRoot, spec, testInvoice()); err == nil {
		t.Error("attached without a catalog")
	}

	trailer, root := invoiceGraph(customXMP)
	root.Entries.Del("Metadata")
	if err := attachInvoice(&trailer, spec, testInvoice()); err == nil {
		t.Error("attached without a metadata stream")
	}

	// A level whose identification no packet can carry accepts none.
	odd := spec
	odd.XMPPart = ""
	trailer, _ = invoiceGraph(customXMP)
	if err := attachInvoice(&trailer, odd, testInvoice()); err == nil {
		t.Error("attached with XMP the level rejects")
	}
}

// An undecodable metadata stream is replaced by a packet built from Info.
func TestAttachInvoiceUndecodableXMP(t *testing.T) {
	spec, _ := verify.LevelSpec(pdf.PDFA3B)
	trailer, root := invoiceGraph(customXMP)
	meta := root.Entries.Get("Metadata").(pdf.PDFDict)
	meta.Entries.Set("Filter", pdf.PDFName{Value: "FlateDecode"})
	if err := attachInvoice(&trailer, spec, testInvoice()); err != nil {
		t.Fatal(err)
	}
	if packet := string(meta.Stream()); strings.Contains(packet, "Ledger") || !strings.Contains(packet, "fx:ConformanceLevel") {
		t.Errorf("packet:\n%s", packet)
	}
}

func TestRunRefusesInvoiceBelowPartThree(t *testing.T) {
	inv := testInvoice()
	_, err := ConvertBytes(pdfgen.PlainThreeIssue(), pdf.PDFA2B, Options{Invoice: &inv})
	if !errors.Is(err, errInvoiceLevel) {
		t.Errorf("error = %v, want errInvoiceLevel", err)
	}
}
