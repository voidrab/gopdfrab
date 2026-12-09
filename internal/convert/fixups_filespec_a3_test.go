package convert

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/pdfgen"
	"github.com/voidrab/gopdfrab/internal/verify"
)

func TestEmbeddedA3FixersApply(t *testing.T) {
	st := pdf.Checks.Structure
	for _, tc := range []struct {
		f    Fixer
		want pdf.Check
	}{
		{embeddedMIMETypeFixer{}, st.EmbeddedFileMIMEType},
		{embeddedRelationshipFixer{}, st.EmbeddedFileAFRelationship},
		{embeddedAssociationFixer{}, st.EmbeddedFileNotAssociated},
	} {
		for _, c := range pdf.AllChecks() {
			if got := tc.f.Applies(c); got != (c == tc.want) {
				t.Errorf("%T.Applies(%s) = %v", tc.f, c.Name(), got)
			}
		}
	}
}

func efStream(data string) pdf.PDFDict { return pdf.NewStreamDict(nil, []byte(data)) }

func TestGuessMIMEType(t *testing.T) {
	for name, want := range map[string]string{
		"a.PDF": "application/pdf", "b.txt": "text/plain", "c.xml": "text/xml", "d.JPEG": "image/jpeg",
		"e.xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"noext":  octetStream, "x.unknownext": octetStream, "": octetStream,
	} {
		fs := specDict("UF", pdf.PDFString{Value: name})
		if got := guessMIMEType(fs); got != want {
			t.Errorf("guessMIMEType(%q) = %q, want %q", name, got, want)
		}
	}
	// F is consulted when UF gives no known extension.
	if got := guessMIMEType(specDict("UF", pdf.PDFString{Value: "x"}, "F", pdf.PDFString{Value: "y.csv"})); got != "text/csv" {
		t.Errorf("F fallback = %q", got)
	}
}

func TestEmbeddedMIMETypeFixer(t *testing.T) {
	issues := issuesOf(pdf.Checks.Structure.EmbeddedFileMIMEType)
	missing := efStream("m")
	invalid := efStream("i")
	invalid.Entries.Set("Subtype", specName("pdf"))
	notName := efStream("n")
	notName.Entries.Set("Subtype", pdf.PDFString{Value: "application/pdf"})
	valid := efStream("v")
	valid.Entries.Set("Subtype", specName("text#2Fplain"))
	two := efStream("t")
	spec := func(name string, ef pdf.PDFDict) pdf.PDFDict {
		return specDict("Type", specName("Filespec"), "UF", pdf.PDFString{Value: name}, "EF", specDict("F", ef, "UF", ef))
	}
	fsMissing, fsValid := spec("a.pdf", missing), spec("b.txt", valid)
	// A file specification without Type is reached through the name tree.
	treeOnly := specDict("UF", pdf.PDFString{Value: "c.png"}, "EF", specDict("F", invalid))
	byTwo := spec("d.json", two)
	noEF := specDict("Type", specName("Filespec"), "UF", pdf.PDFString{Value: "e.txt"})
	trailer := trailerWith("X", pdf.PDFArray{fsMissing, fsValid, byTwo, noEF, spec("f.bin", notName)})
	root := trailer.Entries.Get("Root").(pdf.PDFDict)
	root.Entries.Set("Names", specDict("EmbeddedFiles", specDict("Names", pdf.PDFArray{pdf.PDFString{Value: "c"}, treeOnly})))

	if changed, err := (embeddedMIMETypeFixer{}).Fix(&trailer, issuesOf(pdf.Checks.Structure.EmbeddedFileNotAssociated)); changed || err != nil {
		t.Fatalf("Fix without its check reported = %v, %v", changed, err)
	}
	changed, err := embeddedMIMETypeFixer{}.Fix(&trailer, issues)
	if err != nil || !changed {
		t.Fatalf("Fix = %v, %v", changed, err)
	}
	for _, tc := range []struct {
		ef   pdf.PDFDict
		want string
	}{{missing, "application#2Fpdf"}, {invalid, "image#2Fpng"}, {two, "application#2Fjson"},
		{notName, "application#2Foctet-stream"}, {valid, "text#2Fplain"}} {
		if got := tc.ef.Entries.Get("Subtype"); got != (pdf.PDFName{Value: tc.want}) {
			t.Errorf("Subtype = %v, want /%s", got, tc.want)
		}
	}
	if _, ok := noEF.Entries.Lookup("Subtype"); ok {
		t.Error("a file specification without EF changed")
	}
	if changed, _ := (embeddedMIMETypeFixer{}).Fix(&trailer, issues); changed {
		t.Error("second Fix changed a repaired document")
	}
}

func TestEmbeddedRelationshipFixer(t *testing.T) {
	issues := issuesOf(pdf.Checks.Structure.EmbeddedFileAFRelationship)
	ef := func() pdf.PDFDict { return specDict("F", efStream("x")) }
	missing := specDict("Type", specName("Filespec"), "EF", ef())
	existing := specDict("Type", specName("Filespec"), "AFRelationship", specName("Source"), "EF", ef())
	badType := specDict("Type", specName("Filespec"), "AFRelationship", pdf.PDFString{Value: "Data"}, "EF", ef())
	noEF := specDict("Type", specName("Filespec"))
	trailer := trailerWith("X", pdf.PDFArray{missing, existing, badType, noEF})

	if changed, _ := (embeddedRelationshipFixer{}).Fix(&trailer, nil); changed {
		t.Fatal("Fix without its check reported changed the document")
	}
	if changed, err := (embeddedRelationshipFixer{}).Fix(&trailer, issues); err != nil || !changed {
		t.Fatalf("Fix = %v, %v", changed, err)
	}
	if got := missing.Entries.Get("AFRelationship"); got != specName("Unspecified") {
		t.Errorf("missing: %v", got)
	}
	if got := existing.Entries.Get("AFRelationship"); got != specName("Source") {
		t.Errorf("existing value touched: %v", got)
	}
	if got := badType.Entries.Get("AFRelationship"); got != specName("Unspecified") {
		t.Errorf("non-name value: %v", got)
	}
	if _, ok := noEF.Entries.Lookup("AFRelationship"); ok {
		t.Error("a file specification without EF changed")
	}
	if changed, _ := (embeddedRelationshipFixer{}).Fix(&trailer, issues); changed {
		t.Error("second Fix changed a repaired document")
	}
}

func TestEmbeddedAssociationFixer(t *testing.T) {
	issues := issuesOf(pdf.Checks.Structure.EmbeddedFileNotAssociated)
	spec := func(name string) pdf.PDFDict {
		return specDict("Type", specName("Filespec"), "UF", pdf.PDFString{Value: name}, "EF", specDict("F", efStream(name)))
	}
	t.Run("creates the catalog array, tree files first", func(t *testing.T) {
		fromTree, typed := spec("a"), spec("b")
		untyped := specDict("EF", specDict("F", efStream("c")))
		trailer := trailerWith("X", pdf.PDFArray{typed})
		root := trailer.Entries.Get("Root").(pdf.PDFDict)
		root.Entries.Set("Names", specDict("EmbeddedFiles", specDict("Names",
			pdf.PDFArray{pdf.PDFString{Value: "a"}, fromTree, pdf.PDFString{Value: "c"}, untyped})))
		if changed, _ := (embeddedAssociationFixer{}).Fix(&trailer, nil); changed {
			t.Fatal("Fix without its check reported changed the document")
		}
		if changed, err := (embeddedAssociationFixer{}).Fix(&trailer, issues); err != nil || !changed {
			t.Fatalf("Fix = %v, %v", changed, err)
		}
		af, _ := root.Entries.Get("AF").(pdf.PDFArray)
		if len(af) != 3 || af[0].(pdf.PDFDict).Entries != fromTree.Entries ||
			af[1].(pdf.PDFDict).Entries != untyped.Entries || af[2].(pdf.PDFDict).Entries != typed.Entries {
			t.Fatalf("AF = %v", af)
		}
		if changed, _ := (embeddedAssociationFixer{}).Fix(&trailer, issues); changed {
			t.Error("second Fix changed a repaired document")
		}
	})
	t.Run("keeps what is associated and appends the rest", func(t *testing.T) {
		inCatalog, inPage, loose := spec("a"), spec("b"), spec("c")
		page := specDict("Type", specName("Page"), "AF", pdf.PDFArray{inPage})
		trailer := trailerWith("Pages", pdf.PDFArray{page, loose, spec("d")})
		root := trailer.Entries.Get("Root").(pdf.PDFDict)
		root.Entries.Set("AF", pdf.PDFArray{inCatalog, pdf.PDFInteger(1)})
		before := root.Entries.Get("AF").(pdf.PDFArray)
		if changed, _ := (embeddedAssociationFixer{}).Fix(&trailer, issues); !changed {
			t.Fatal("Fix did not change the document")
		}
		af := root.Entries.Get("AF").(pdf.PDFArray)
		if len(af) != 4 || af[0].(pdf.PDFDict).Entries != inCatalog.Entries || len(before) != 2 {
			t.Errorf("AF = %v (before %v)", af, before)
		}
		for _, v := range af[2:] {
			if e := v.(pdf.PDFDict).Entries; e == inPage.Entries || e == inCatalog.Entries {
				t.Error("an associated file was duplicated")
			}
		}
		if _, ok := page.Entries.Get("AF").(pdf.PDFArray); !ok {
			t.Error("the page's AF array was lost")
		}
	})
	t.Run("all associated", func(t *testing.T) {
		fs := spec("a")
		trailer := trailerWith("AF", pdf.PDFArray{fs})
		if changed, _ := (embeddedAssociationFixer{}).Fix(&trailer, issues); changed {
			t.Error("Fix changed a document whose files are associated")
		}
	})
	t.Run("no files", func(t *testing.T) {
		trailer := trailerWith("X", pdf.NewPDFDict())
		if changed, _ := (embeddedAssociationFixer{}).Fix(&trailer, issues); changed {
			t.Error("Fix changed a document without embedded files")
		}
	})
	t.Run("no catalog", func(t *testing.T) {
		empty := pdf.NewPDFDict()
		if changed, _ := (embeddedAssociationFixer{}).Fix(&empty, issues); changed {
			t.Error("Fix changed a trailer without a catalog")
		}
	})
}

// TestConvertA3BKeepsEmbeddedFiles converts a document that embeds a text file
// with no Subtype, AFRelationship or AF. The file must survive unchanged, and
// the output must be PDF/A-3 with the three entries the clause requires.
func TestConvertA3BKeepsEmbeddedFiles(t *testing.T) {
	const payload = "plain text, not a PDF\n"
	input := embedManyIn(t, pdfgen.PlainThreeIssue(), []byte(payload), 1)
	before, err := verify.VerifyBytes(input, pdf.PDFA3B, nil)
	if err != nil {
		t.Fatal(err)
	}
	reports := map[pdf.Check]bool{}
	for _, iss := range before.Issues {
		reports[iss.Check()] = true
	}
	st := pdf.Checks.Structure
	if reports[st.EmbeddedFileNotPDFA] {
		t.Error("PDF/A-3b reported EmbeddedFileNotPDFA")
	}
	for _, c := range []pdf.Check{st.EmbeddedFileMIMEType, st.EmbeddedFileAFRelationship, st.EmbeddedFileNotAssociated} {
		if !reports[c] {
			t.Errorf("input not reported for %s", c.Name())
		}
	}

	cr, err := ConvertBytes(input, pdf.PDFA3B, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer cr.Close()
	out := mustOutput(t, cr)
	if len(cr.LostObjects) != 0 {
		t.Errorf("conversion lost %v", cr.LostObjects)
	}
	doc, err := pdf.OpenBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	trailer, err := resolveTrailer(doc)
	if err != nil {
		t.Fatal(err)
	}
	root := trailer.Entries.Get("Root").(pdf.PDFDict)
	meta, _ := root.Entries.Get("Metadata").(pdf.PDFDict)
	xmp, err := pdf.DecodeStream(meta)
	if err != nil || !strings.Contains(string(xmp), "<pdfaid:part>3</pdfaid:part>") {
		t.Errorf("XMP lacks pdfaid:part 3: %v\n%s", err, xmp)
	}
	specs := verify.EmbeddedFilesTree(root)
	if len(specs) != 1 {
		t.Fatalf("%d embedded files in the output, want 1", len(specs))
	}
	fs := specs[0].Spec
	streams := verify.EmbeddedFileStreams(fs)
	if len(streams) == 0 {
		t.Fatal("the embedded file stream was dropped")
	}
	if data, err := pdf.DecodeStream(streams[0]); err != nil || !bytes.Equal(data, []byte(payload)) {
		t.Errorf("embedded data = %q, %v", data, err)
	}
	if !validMIMEType(streams[0].Entries.Get("Subtype")) {
		t.Errorf("Subtype = %v", streams[0].Entries.Get("Subtype"))
	}
	if fs.Entries.Get("AFRelationship") == nil {
		t.Error("AFRelationship missing")
	}
	if af, _ := root.Entries.Get("AF").(pdf.PDFArray); len(af) != 1 {
		t.Errorf("catalog AF = %v", af)
	}
}

// TestConvertRepairsAFRelationship converts the PDF/A-3b corpus files whose
// AFRelationship is missing or not a role ISO 32000 names. Under PDF/A-3b a
// missing one is added and an unknown one kept, as veraPDF reads the rule;
// under PDF/A-2b the object model holds the key to its enumeration, so the
// unknown role is repaired to Unspecified.
func TestConvertRepairsAFRelationship(t *testing.T) {
	cases := []struct {
		name    string
		profile *pdf.Profile
		want    string
	}{
		{"6-8-t01-fail-a", pdf.PDFA3B, "/AFRelationship /Unspecified"},
		{"6-8-t02-pass-g", pdf.PDFA3B, "/AFRelationship /Undefined"},
		{"6-8-t02-pass-g", pdf.PDFA2B, "/AFRelationship /Unspecified"},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/"+tc.profile.Name(), func(t *testing.T) {
			data, err := os.ReadFile("../../tests/veraPDF/PDF_A-3b/6.8 Embedded files/veraPDF test suite " + tc.name + ".pdf")
			if err != nil {
				t.Skip("corpus file not present")
			}
			cr, err := ConvertBytes(data, tc.profile, Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer cr.Close()
			out := mustOutput(t, cr)
			if !cr.Result.Valid || len(cr.RasterizedPages) != 0 {
				t.Errorf("valid = %v, rasterized = %v, issues = %v", cr.Result.Valid, cr.RasterizedPages, cr.Result.Issues)
			}
			if !bytes.Contains(out, []byte(tc.want)) {
				t.Errorf("%s not in the output", tc.want)
			}
		})
	}
}
