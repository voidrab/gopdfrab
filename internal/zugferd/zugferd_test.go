package zugferd

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func ciiInvoice(guideline string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
  xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100">
 <rsm:ExchangedDocumentContext>
  <ram:GuidelineSpecifiedDocumentContextParameter><ram:ID>` + guideline + `</ram:ID></ram:GuidelineSpecifiedDocumentContextParameter>
 </rsm:ExchangedDocumentContext>
 <rsm:ExchangedDocument><ram:ID>R-1</ram:ID><ram:TypeCode>381</ram:TypeCode></rsm:ExchangedDocument>
 <rsm:SupplyChainTradeTransaction><ram:IncludedSupplyChainTradeLineItem><ram:AssociatedDocumentLineDocument><ram:LineID>9</ram:LineID></ram:AssociatedDocumentLineDocument></ram:IncludedSupplyChainTradeLineItem></rsm:SupplyChainTradeTransaction>
</rsm:CrossIndustryInvoice>`)
}

const zf1Invoice = `<rsm:CrossIndustryDocument xmlns:rsm="urn:ferd:CrossIndustryDocument:invoice:1p0"
  xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:12">
 <rsm:SpecifiedExchangedDocumentContext>
  <ram:GuidelineSpecifiedDocumentContextParameter><ram:ID>urn:ferd:CrossIndustryDocument:invoice:1p0:comfort</ram:ID></ram:GuidelineSpecifiedDocumentContextParameter>
 </rsm:SpecifiedExchangedDocumentContext>
 <rsm:HeaderExchangedDocument><ram:ID>Z-1</ram:ID><ram:TypeCode>380</ram:TypeCode></rsm:HeaderExchangedDocument>
</rsm:CrossIndustryDocument>`

func TestProfileOfGuideline(t *testing.T) {
	for _, tc := range []struct {
		id      string
		flavor  Flavor
		profile Profile
	}{
		{"urn:factur-x.eu:1p0:minimum", FacturX, Minimum},
		{" urn:factur-x.eu:1p0:basicwl ", FacturX, BasicWL},
		{"urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic", FacturX, Basic},
		{"urn:cen.eu:en16931:2017", FacturX, EN16931},
		{"urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended", FacturX, Extended},
		{"urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0", FacturX, XRechnung},
		{"urn:zugferd.de:2p0:minimum", ZUGFeRD2, Minimum},
		{"urn:cen.eu:en16931:2017#conformant#urn:zugferd.de:2p0:extended", ZUGFeRD2, Extended},
		{"urn:ferd:CrossIndustryDocument:invoice:1p0:comfort", ZUGFeRD1, Comfort},
	} {
		f, p, ok := ProfileOfGuideline(tc.id)
		if !ok || f != tc.flavor || p != tc.profile {
			t.Errorf("ProfileOfGuideline(%q) = %v, %q, %v; want %v, %q", tc.id, f, p, ok, tc.flavor, tc.profile)
		}
	}
	if _, _, ok := ProfileOfGuideline("urn:example"); ok {
		t.Error("an unknown guideline names a profile")
	}
}

func TestInspect(t *testing.T) {
	x, err := Inspect(ciiInvoice("urn:zugferd.de:2p0:basicwl"))
	if err != nil {
		t.Fatal(err)
	}
	want := XMLInfo{Root: "CrossIndustryInvoice", Namespace: ciiNamespace, Flavor: ZUGFeRD2,
		Guideline: "urn:zugferd.de:2p0:basicwl", Profile: BasicWL, ID: "R-1", TypeCode: "381"}
	if x != want {
		t.Errorf("Inspect = %+v\nwant %+v", x, want)
	}

	x, err = Inspect([]byte(zf1Invoice))
	if err != nil || x.Flavor != ZUGFeRD1 || x.Profile != Comfort || x.ID != "Z-1" {
		t.Errorf("ZUGFeRD 1.0: %+v, %v", x, err)
	}

	// A 1.0 guideline in CII D16B names no profile of the document.
	x, _ = Inspect(ciiInvoice("urn:ferd:CrossIndustryDocument:invoice:1p0:basic"))
	if x.Flavor != FacturX || x.Profile != "" {
		t.Errorf("mixed syntax: %+v", x)
	}

	for _, bad := range []string{"", "<a>", "<a></b>", "text"} {
		if _, err := Inspect([]byte(bad)); !errors.Is(err, errNotXML) {
			t.Errorf("Inspect(%q) error = %v", bad, err)
		}
	}
	if x, err := Inspect([]byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`)); err != nil || x.Flavor != UnknownFlavor {
		t.Errorf("UBL: %+v, %v", x, err)
	} else if p := x.rootProblem(); !strings.Contains(p, "UBL") || !strings.Contains(p, "require a CII") {
		t.Errorf("UBL root problem %q", p)
	}
	// A UBL root in the wrong namespace, and another syntax, are no UBL invoice.
	for _, doc := range []string{
		`<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"/>`,
		`<Order xmlns="urn:oasis:names:specification:ubl:schema:xsd:Order-2"/>`,
		`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"/>`,
		`<Invoice/>`,
	} {
		x, err := Inspect([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if got, ubl := x.rootProblem(), strings.Contains(x.rootProblem(), "UBL"); ubl != strings.HasPrefix(doc, "<CreditNote") {
			t.Errorf("%s: root problem %q", doc, got)
		}
	}
}

// packet is a document XMP packet with Dublin Core metadata, an extension
// schema for an unrelated namespace and, when stale is set, the
// declaration and properties of an old ZUGFeRD 1.0 invoice.
func packet(stale bool) []byte {
	var b strings.Builder
	b.WriteString(`<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
<rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/" pdfaid:part="3" pdfaid:conformance="B"/>
<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title><rdf:Alt><rdf:li xml:lang="x-default">Kept</rdf:li></rdf:Alt></dc:title></rdf:Description>
<rdf:Description rdf:about="" xmlns:ext="http://www.aiim.org/pdfa/ns/extension/" xmlns:s="http://www.aiim.org/pdfa/ns/schema#" xmlns:p="http://www.aiim.org/pdfa/ns/property#">
<ext:schemas><rdf:Bag>
<rdf:li rdf:parseType="Resource"><s:schema>Other</s:schema><s:namespaceURI>http://example.com/other/</s:namespaceURI><s:prefix>o</s:prefix>
<s:property><rdf:Seq><rdf:li rdf:parseType="Resource"><p:name>Thing</p:name><p:valueType>Text</p:valueType><p:category>external</p:category><p:description>d</p:description></rdf:li></rdf:Seq></s:property></rdf:li>
`)
	if stale {
		b.WriteString(`<rdf:li rdf:parseType="Resource"><s:schema>ZUGFeRD PDFA Extension Schema</s:schema><s:namespaceURI>urn:ferd:pdfa:CrossIndustryDocument:invoice:1p0#</s:namespaceURI><s:prefix>zf</s:prefix></rdf:li>
`)
	}
	b.WriteString(`</rdf:Bag></ext:schemas></rdf:Description>
<rdf:Description rdf:about="" xmlns:o="http://example.com/other/" o:Thing="x"/>
`)
	if stale {
		b.WriteString(`<rdf:Description rdf:about="" xmlns:zf="urn:ferd:pdfa:CrossIndustryDocument:invoice:1p0#" zf:Version="1.0"><zf:DocumentFileName>ZUGFeRD-invoice.xml</zf:DocumentFileName><zf:ConformanceLevel>BASIC</zf:ConformanceLevel></rdf:Description>
`)
	}
	b.WriteString(`</rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`)
	return []byte(b.String())
}

func TestPatchXMP(t *testing.T) {
	for _, stale := range []bool{false, true} {
		m := NewMetadata(FacturX, EN16931)
		out, err := PatchXMP(packet(stale), m)
		if err != nil {
			t.Fatalf("stale=%v: %v", stale, err)
		}
		s := string(out)
		x, err := ReadXMP(out)
		if err != nil {
			t.Fatalf("stale=%v: the patched packet does not parse: %v\n%s", stale, err, s)
		}
		want := XMPInfo{Flavor: FacturX, DocumentType: "INVOICE", DocumentFileName: "factur-x.xml",
			Version: "1.0", ConformanceLevel: "EN 16931", Declared: true, PDFAPart: "3"}
		if x != want {
			t.Errorf("stale=%v: ReadXMP = %+v\nwant %+v", stale, x, want)
		}
		for _, gone := range []string{"zf:", "ferd"} {
			if strings.Contains(s, gone) {
				t.Errorf("stale=%v: %q survives:\n%s", stale, gone, s)
			}
		}
		for _, kept := range []string{"<s:namespaceURI>http://example.com/other/", `o:Thing="x"`, ">Kept<"} {
			if !strings.Contains(s, kept) {
				t.Errorf("stale=%v: %q lost:\n%s", stale, kept, s)
			}
		}
		if n := strings.Count(s, "schemas>"); n != 2 {
			t.Errorf("stale=%v: %d schemas tags, want the one bag:\n%s", stale, n, s)
		}
	}

	// Without a bag, the schemas property comes with the properties.
	bare := []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"></rdf:RDF></x:xmpmeta>`)
	out, err := PatchXMP(bare, NewMetadata(ZUGFeRD1, Basic))
	if err != nil {
		t.Fatal(err)
	}
	x, err := ReadXMP(out)
	if err != nil || x.Flavor != ZUGFeRD1 || !x.Declared || x.DocumentFileName != "ZUGFeRD-invoice.xml" {
		t.Errorf("bare: %+v, %v\n%s", x, err, out)
	}

	if _, err := PatchXMP([]byte(`<a/>`), NewMetadata(FacturX, Basic)); err == nil {
		t.Error("a packet without rdf:RDF was patched")
	}
}

// goodInput is a correct Factur-X EN 16931 invoice.
func goodInput() Input {
	xmp, _ := PatchXMP(packet(false), NewMetadata(FacturX, EN16931))
	return Input{
		XMP: xmp,
		Attachments: []Attachment{{
			Name: "factur-x.xml", F: "factur-x.xml", UF: "factur-x.xml", MIMEType: "text/xml",
			Relationship: "Alternative", Associated: true, Data: ciiInvoice("urn:cen.eu:en16931:2017"),
		}},
	}
}

func codes(r Report) []string {
	var out []string
	for _, iss := range r.Issues {
		out = append(out, iss.Severity.String()+":"+iss.Code)
	}
	return out
}

func TestCheck(t *testing.T) {
	if r := Check(goodInput()); len(r.Issues) != 0 || !r.Valid() {
		t.Fatalf("good input: %v", r.Issues)
	}
	for name, tc := range map[string]struct {
		edit func(*Input)
		want []string
	}{
		"none":            {func(in *Input) { in.Attachments = nil }, []string{"error:no-invoice"}},
		"unassociated":    {func(in *Input) { in.Attachments[0].Associated = false }, []string{"error:not-associated"}},
		"no relationship": {func(in *Input) { in.Attachments[0].Relationship = "" }, []string{"error:relationship"}},
		"supplement":      {func(in *Input) { in.Attachments[0].Relationship = "Supplement" }, []string{"error:relationship"}},
		"source":          {func(in *Input) { in.Attachments[0].Relationship = "Source" }, nil},
		"application/xml": {func(in *Input) { in.Attachments[0].MIMEType = "application/xml" }, nil},
		"no mime":         {func(in *Input) { in.Attachments[0].MIMEType = "" }, []string{"error:mime-type"}},
		"uf differs":      {func(in *Input) { in.Attachments[0].UF = "x.xml" }, []string{"warning:file-name"}},
		"bad xml":         {func(in *Input) { in.Attachments[0].Data = []byte("<a>") }, []string{"error:xml-malformed"}},
		"unreadable": {func(in *Input) { in.Attachments[0].ReadErr = errors.New("boom") },
			[]string{"error:invoice-unreadable"}},
		"ubl": {func(in *Input) {
			in.Attachments[0].Data = []byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`)
		},
			[]string{"error:xml-root"}},
		"no guideline":  {func(in *Input) { in.Attachments[0].Data = ciiInvoice("") }, []string{"error:guideline"}},
		"other profile": {func(in *Input) { in.Attachments[0].Data = ciiInvoice("urn:factur-x.eu:1p0:minimum") }, []string{"error:xmp-conformance-level"}},
		"wrong name case": {func(in *Input) {
			a := &in.Attachments[0]
			a.Name, a.F, a.UF = "Factur-X.xml", "Factur-X.xml", "Factur-X.xml"
		},
			[]string{"error:xmp-file-name", "warning:file-name"}},
		"zf1 xml as factur-x": {func(in *Input) { in.Attachments[0].Data = []byte(zf1Invoice) },
			[]string{"error:flavor-mismatch", "error:xmp-flavor", "error:xmp-conformance-level"}},
		"no xmp":   {func(in *Input) { in.XMP = nil }, []string{"error:xmp-missing"}},
		"bare xmp": {func(in *Input) { in.XMP = packet(false) }, []string{"error:xmp-missing"}},
		"part 2": {func(in *Input) {
			in.XMP = []byte(strings.Replace(string(in.XMP), `pdfaid:part="3"`, `pdfaid:part="2"`, 1))
		},
			[]string{"error:pdfa-part"}},
		"undeclared": {func(in *Input) {
			in.XMP = []byte(strings.Replace(string(in.XMP), "<pdfaSchema:namespaceURI>urn:factur-x", "<pdfaSchema:namespaceURI>urn:other", 1))
		}, []string{"error:xmp-undeclared"}},
		"order": {func(in *Input) { in.XMP = []byte(strings.Replace(string(in.XMP), ">INVOICE<", ">ORDER<", 1)) },
			[]string{"error:xmp-document-type"}},
		"version": {func(in *Input) { in.XMP = []byte(strings.Replace(string(in.XMP), ">1.0<", ">2.0<", 1)) },
			[]string{"error:xmp-version"}},
		"two": {func(in *Input) { in.Attachments = append(in.Attachments, in.Attachments[0]) },
			[]string{"warning:several-invoices"}},
	} {
		in := goodInput()
		tc.edit(&in)
		if got := codes(Check(in)); strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("%s: issues %v, want %v", name, got, tc.want)
		}
	}
}

func TestPrepare(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	a, m, err := Prepare(Invoice{XML: ciiInvoice("urn:factur-x.eu:1p0:basicwl")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "factur-x.xml" || a.Relationship != "Data" || !a.ModTime.Equal(now) || m.ConformanceLevel != BasicWL || m.Flavor != FacturX {
		t.Errorf("Prepare = %+v, %+v", a, m)
	}
	a, m, err = Prepare(Invoice{XML: ciiInvoice("urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0")}, now)
	if err != nil || a.Name != "xrechnung.xml" || m.DocumentFileName != "xrechnung.xml" || a.Relationship != "Data" {
		t.Errorf("XRechnung: %+v, %+v, %v", a, m, err)
	}
	a, m, err = Prepare(Invoice{XML: []byte(zf1Invoice)}, now)
	if err != nil || a.Name != "ZUGFeRD-invoice.xml" || m.Flavor != ZUGFeRD1 || m.ConformanceLevel != Comfort {
		t.Errorf("ZUGFeRD 1.0: %+v, %+v, %v", a, m, err)
	}
	// A guideline that names no profile needs one given.
	if _, _, err := Prepare(Invoice{XML: ciiInvoice("urn:example")}, now); !errors.Is(err, ErrInvalidInvoice) {
		t.Errorf("unknown guideline: %v", err)
	}
	if _, m, err := Prepare(Invoice{XML: ciiInvoice("urn:example"), Profile: Extended}, now); err != nil || m.ConformanceLevel != Extended {
		t.Errorf("unknown guideline, profile given: %+v, %v", m, err)
	}
}

func TestParsePDFDate(t *testing.T) {
	for in, want := range map[string]time.Time{
		"D:20261209103000Z":       time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC),
		"D:20261209103000+01'00'": time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC),
		"D:20261209103000-05'30":  time.Date(2026, 12, 9, 16, 0, 0, 0, time.UTC),
		"D:2026":                  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		"D:202612":                time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	} {
		got, ok := parsePDFDate(in)
		if !ok || !got.Equal(want) {
			t.Errorf("parsePDFDate(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "D:26", "D:20261", "D:20261399", "yesterday"} {
		if _, ok := parsePDFDate(bad); ok {
			t.Errorf("parsePDFDate(%q) succeeded", bad)
		}
	}
	if got := pdfDate(time.Date(2026, 12, 9, 10, 30, 0, 0, time.FixedZone("", -(5*3600+30*60)))); got != "D:20261209103000-05'30'" {
		t.Errorf("pdfDate = %q", got)
	}
}
