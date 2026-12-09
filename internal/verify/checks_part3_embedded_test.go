package verify

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/pdfa"
	"github.com/voidrab/gopdfrab/internal/pdfgen"
)

func a3bContext() *ValidationContext {
	spec, _ := pdfa.For(pdf.A3B)
	return &ValidationContext{Spec: &spec}
}

// assocDoc returns a PDF whose catalog and page 3 0 R have the extra entries
// catalog and page. Object 4 is an embedded file stream with the extra entries
// efHead, and objs maps the object numbers from 5 onward to the objects that
// follow it.
func assocDoc(catalog, page, efHead string, objs map[int]string) []byte {
	b := pdfgen.NewBuilder("%PDF-1.7\n")
	b.Obj(1, "<< /Type /Catalog /Pages 2 0 R "+catalog+" >>")
	b.Obj(2, "<< /Type /Pages /Count 1 /Kids [3 0 R] >>")
	b.Obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] "+page+" >>")
	b.StreamObj(4, "<< /Type /EmbeddedFile "+efHead, []byte("text"))
	for n := 5; n < 5+len(objs); n++ {
		b.Obj(n, objs[n])
	}
	return b.FinishClassic(fmt.Sprintf("<< /Size %d /Root 1 0 R >>", 5+len(objs)))
}

// embeddedCheckNames returns the names of the 6.8 checks verifying doc under p
// reports, in order.
func embeddedCheckNames(t *testing.T, doc []byte, p *pdf.Profile) []string {
	t.Helper()
	res, err := VerifyBytes(doc, p, nil)
	if err != nil {
		t.Fatalf("VerifyBytes: %v", err)
	}
	var got []string
	for _, is := range res.Issues {
		if strings.HasPrefix(is.Check().Name(), "EmbeddedFile") {
			got = append(got, is.Check().Name())
		}
	}
	return got
}

func TestVerifyAssociatedFiles(t *testing.T) {
	const (
		mime    = "/Subtype /text#2Fplain"
		af      = "/AF [5 0 R]"
		tree    = "/Names << /EmbeddedFiles << /Names [(a) 5 0 R] >> >>"
		noName  = "EmbeddedFileMissingNames"
		noMIME  = "EmbeddedFileMIMEType"
		noRel   = "EmbeddedFileAFRelationship"
		noAssoc = "EmbeddedFileNotAssociated"
	)
	spec := func(extra string) string {
		return "<< /Type /Filespec /F (a.txt) /UF (a.txt) /EF << /F 4 0 R >> " + extra + " >>"
	}
	related := spec("/AFRelationship /Data")
	one := map[int]string{5: related}
	for _, tc := range []struct {
		name          string
		catalog, page string
		ef            string
		objs          map[int]string
		want          []string
	}{
		{"associated through the catalog", af, "", mime, one, nil},
		{"associated through a page", "", af, mime, one, nil},
		{"associated through an annotation", "", "/Annots [<< /Type /Annot /Subtype /Text /Rect [0 0 1 1] /F 4 /Contents (x) /AF [5 0 R] >>]", mime, one, nil},
		{"associated through a direct specification", "/AF [" + related + "]", "", mime, nil, nil},
		{"an Undefined relationship is a relationship", af, "", mime, map[int]string{5: spec("/AFRelationship /Undefined")}, nil},
		{"MIME type with every legal character", af, "", "/Subtype /application#2Fvnd.a-b+c_d", one, nil},
		{"no MIME type", af, "", "", one, []string{noMIME}},
		{"MIME type without a slash", af, "", "/Subtype /text", one, []string{noMIME}},
		{"MIME type with a space", af, "", "/Subtype /text#2Fa#20b", one, []string{noMIME}},
		{"MIME type with three parts", af, "", "/Subtype /a#2Fb#2Fc", one, []string{noMIME}},
		{"MIME type not a name", af, "", "/Subtype (text/plain)", one, []string{noMIME}},
		{"no relationship", af, "", mime, map[int]string{5: spec("")}, []string{noRel}},
		{"no names", af, "", mime, map[int]string{5: "<< /Type /Filespec /F (a) /AFRelationship /Data /EF << /F 4 0 R >> >>"}, []string{noName}},
		{"not associated", "/X 5 0 R", "", mime, one, []string{noAssoc}},
		{"AF entry that is no array", "/AF 5 0 R", "", mime, one, []string{noAssoc}},
		{"AF array of other values", "/AF [1 6 0 R] /X 5 0 R", "", mime, map[int]string{5: related, 6: "<< /F (b) >>"}, []string{noAssoc}},
		{"linked file in no AF array", "", "", "", map[int]string{5: "<< /Type /Filespec /F (a.txt) >>"}, nil},
		{"untyped specification in an AF array", af, "", mime, map[int]string{5: "<< /F (a.txt) /EF << /F 4 0 R >> >>"}, []string{noName, noRel}},
		{"untyped linked file in an AF array", af, "", mime, map[int]string{5: "<< /F (a.txt) >>"}, nil},
		{"untyped specification in the tree and an AF array", af + " " + tree, "", mime, map[int]string{5: "<< /F (a.txt) /EF << /F 4 0 R >> >>"}, []string{noName, noRel}},
		{"untyped specification in the tree only", tree, "", mime, map[int]string{5: "<< /UF (a.txt) /EF << /F 4 0 R >> >>"}, []string{noName, noRel, noAssoc}},
		{"second stream without a MIME type", af, "", mime, map[int]string{
			5: "<< /Type /Filespec /F (a) /UF (a) /AFRelationship /Data /EF << /F 4 0 R /UF 6 0 R >> >>",
			6: "<< /Length 0 >>\nstream\n\nendstream"}, []string{noMIME}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := embeddedCheckNames(t, assocDoc(tc.catalog, tc.page, tc.ef, tc.objs), pdf.PDFA3B)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("PDF/A-3b reports %v, want %v", got, tc.want)
			}
		})
	}
}

// TestPart2HasNoAssociatedFileRules verifies that PDF/A-2b reports none of
// 6.8 tests 1, 3 and 4 and still judges the embedded file, once.
func TestPart2HasNoAssociatedFileRules(t *testing.T) {
	doc := assocDoc("/Names << /EmbeddedFiles << /Names [(a) 5 0 R] >> >> /AF [5 0 R]", "", "", map[int]string{
		5: "<< /F (a.txt) /EF << /F 4 0 R >> >>"})
	want := []string{"EmbeddedFileMissingNames", "EmbeddedFileNotPDFA"}
	if got := embeddedCheckNames(t, doc, pdf.PDFA2B); !reflect.DeepEqual(got, want) {
		t.Errorf("PDF/A-2b reports %v, want %v", got, want)
	}
}

// TestPart3SkipsThePDFAJudgement verifies that PDF/A-3b judges no embedded
// file as a PDF/A one, which would decode and verify it, and PDF/A-2b does.
func TestPart3SkipsThePDFAJudgement(t *testing.T) {
	ef := pdf.NewStreamDict(nil, []byte("text"))
	ef.Entries.Set("Subtype", name("text/plain"))
	fs := kv("Type", name("Filespec"), "F", pdf.PDFString{Value: "a"}, "UF", pdf.PDFString{Value: "a"},
		"AFRelationship", name("Data"), "EF", kv("F", ef))

	ctx3 := a3bContext()
	checkEmbeddedFileSpec(fs, ctx3)
	if ctx3.embeddedFiles != nil || len(ctx3.errs) != 0 {
		t.Errorf("PDF/A-3b judged the embedded file or reported: judge %v, issues %v", ctx3.embeddedFiles, ctx3.errs)
	}
	ctx2 := a2bContext()
	checkEmbeddedFileSpec(fs, ctx2)
	if ctx2.embeddedFiles == nil || len(ctx2.errs) != 1 {
		t.Errorf("PDF/A-2b did not judge the embedded file: judge %v, issues %v", ctx2.embeddedFiles, ctx2.errs)
	}
}

// TestPart2IgnoresAssociation verifies that a level without associated file
// rules notes no file specification, and takes no untyped one of an AF array
// for an embedded file.
func TestPart2IgnoresAssociation(t *testing.T) {
	fs := kv("F", pdf.PDFString{Value: "a"}, "EF", kv("F", pdf.NewStreamDict(nil, []byte("text"))))
	ctx := a2bContext()
	ctx.awaitAssociation(fs)
	collectAssociatedFiles(kv("AF", pdf.PDFArray{fs}), ctx)
	if len(ctx.awaiting) != 0 || len(ctx.embeddedSpecs) != 0 || len(ctx.errs) != 0 {
		t.Errorf("PDF/A-2b noted %v or reported %v", ctx.awaiting, ctx.errs)
	}
	if !ctx.associated[fs.Entries] {
		t.Error("the AF array did not record its specification")
	}
}

// TestPart3ObjectModelLeavesAFRelationshipToItsCheck verifies that PDF/A-3b
// leaves the AFRelationship key to 6.8 test 3 where PDF/A-2b's object model
// judges it.
func TestPart3ObjectModelLeavesAFRelationshipToItsCheck(t *testing.T) {
	doc := assocDoc("/AF [5 0 R 6 0 R]", "", "/Subtype /text#2Fplain /Params << /ModDate (D:20200101000000Z) >>", map[int]string{
		5: "<< /Type /Filespec /F (a) /UF (a) /AFRelationship /Undefined /EF << /F 4 0 R >> >>",
		6: "<< /Type /Filespec /F (b) /UF (b) /EF << /F 4 0 R >> >>"})
	objModel := func(p *pdf.Profile) (n int) {
		res, err := VerifyBytes(doc, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, is := range res.Issues {
			if is.Check().Clause() == pdf.ObjectModelClause {
				n++
			}
		}
		return n
	}
	if got := objModel(pdf.PDFA3B); got != 0 {
		t.Errorf("PDF/A-3b object model reported %d issues, want 0", got)
	}
	if got := objModel(pdf.PDFA2B); got == 0 {
		t.Error("PDF/A-2b object model reported nothing for an AFRelationship of /Undefined")
	}
}
