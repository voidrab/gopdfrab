package gopdfrab

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/voidrab/gopdfrab/internal/corpustest"
	"github.com/voidrab/gopdfrab/internal/pdf"
)

// mustOutput returns cr's converted bytes, failing the test on error.
func mustOutput(t *testing.T, cr ConvertResult) []byte {
	t.Helper()
	b, err := cr.Output()
	if err != nil {
		t.Fatalf("Output(): %v", err)
	}
	return b
}

// TestSentinelReExports pins each root sentinel to its internal identity so
// errors.Is matches across the package boundary.
func TestSentinelReExports(t *testing.T) {
	pairs := []struct {
		name           string
		root, internal error
	}{
		{"ErrNotPDF", ErrNotPDF, pdf.ErrNotPDF},
		{"ErrDamaged", ErrDamaged, pdf.ErrDamaged},
		{"ErrEncrypted", ErrEncrypted, pdf.ErrEncrypted},
		{"ErrPasswordRequired", ErrPasswordRequired, pdf.ErrPasswordRequired},
		{"ErrUnresolvableGraph", ErrUnresolvableGraph, pdf.ErrUnresolvableGraph},
	}
	for _, p := range pairs {
		if p.root == nil || !errors.Is(p.internal, p.root) {
			t.Errorf("%s does not match its internal sentinel", p.name)
		}
	}
}

// TestRegistryPassthroughs exercises the check-registry facade functions,
// which need no PDF fixture.
func TestRegistryPassthroughs(t *testing.T) {
	if p := NewProfile(A1B); p == nil {
		t.Fatal("NewProfile returned nil")
	}

	all := AllChecks()
	if len(all) == 0 {
		t.Fatal("AllChecks returned no checks")
	}

	c := all[0]
	if got, ok := CheckByClause(c.Clause(), c.Subclause()); !ok {
		t.Errorf("CheckByClause(%q, %d) not found", c.Clause(), c.Subclause())
	} else if got.Clause() != c.Clause() {
		t.Errorf("CheckByClause returned clause %q, want %q", got.Clause(), c.Clause())
	}

	if len(ChecksForClause(c.Clause())) == 0 {
		t.Errorf("ChecksForClause(%q) returned nothing", c.Clause())
	}
}

// TestLevelQualifiedLookups verifies that a clause names a check only within a
// level.
func TestLevelQualifiedLookups(t *testing.T) {
	c := Checks.Font.SimpleNotEmbedded
	if clause, sub, ok := c.ClauseIn(A1B); !ok || clause != "6.3.4" || sub != 1 {
		t.Errorf("ClauseIn(A1B) = %s/%d, %v", clause, sub, ok)
	}
	if got, ok := CheckByClauseIn(A1B, "6.3.4", 1); !ok || got != c {
		t.Errorf("CheckByClauseIn(A1B, 6.3.4, 1) = %s, %v", got.Name(), ok)
	}
	if _, ok := CheckByClauseIn(ObjectModel, "6.3.4", 1); ok {
		t.Error("CheckByClauseIn(ObjectModel, 6.3.4, 1) found a check; 6.3.4 is a PDF/A clause")
	}
	if got := ChecksForClauseIn(A1B, "6.3.4"); len(got) != 2 {
		t.Errorf("ChecksForClauseIn(A1B, 6.3.4) = %v, want the two embedding checks", got)
	}
}

// TestVerifyWrappers exercises the file, in-memory, and batch verify facades.
func TestVerifyWrappers(t *testing.T) {
	paths := passFixtures(t)
	if len(paths) == 0 {
		t.Skip("veraPDF suite not present")
	}
	path := paths[0]

	if _, err := Verify(path, PDFA1B); err != nil {
		t.Errorf("Verify: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if _, err := VerifyBytes(data, PDFA1B); err != nil {
		t.Errorf("VerifyBytes: %v", err)
	}

	results, err := VerifyAll([]string{path}, PDFA1B)
	if err != nil {
		t.Errorf("VerifyAll: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("VerifyAll returned %d results, want 1", len(results))
	}
}

// plainPDF is a minimal one-page PDF with no PDF/A structure but a
// well-formed base object model, so object-model-only checks pass on it.
const plainPDF = "%PDF-1.4\n" +
	"1 0 obj\n<</Type/Catalog/Pages 2 0 R>>\nendobj\n" +
	"2 0 obj\n<</Type/Pages/Kids[3 0 R]/Count 1>>\nendobj\n" +
	"3 0 obj\n<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>\nendobj\n" +
	"xref\n0 4\n" +
	"0000000000 65535 f \n" +
	"0000000009 00000 n \n" +
	"0000000054 00000 n \n" +
	"0000000105 00000 n \n" +
	"trailer\n<</Size 4/Root 1 0 R>>\n" +
	"startxref\n170\n%%EOF"

// TestProfileLookup verifies that the facade's profile lookup finds each
// ready-made profile under its name and the package variable holding it.
func TestProfileLookup(t *testing.T) {
	want := []*Profile{PDFA1B, Legacy1B, PDFA2B, PDFA3B, PDF}
	for i, p := range Profiles() {
		if p != want[i] {
			t.Errorf("Profiles()[%d] = %v, want %v", i, p, want[i])
		}
		if got, ok := ProfileByName(p.Name()); !ok || got != p {
			t.Errorf("ProfileByName(%q) = %v, %v; want %v, true", p.Name(), got, ok, p)
		}
	}
	if _, ok := ProfileByName("bogus"); ok {
		t.Error(`ProfileByName("bogus") found a profile`)
	}
}

// TestObjectModelWrappers exercises every ObjectModel-related facade
// function, independent of any PDF/A profile or corpus fixture.
func TestObjectModelWrappers(t *testing.T) {
	if p := ObjectModelOnly(); p == nil {
		t.Fatal("ObjectModelOnly returned nil")
	} else if p.Level != ObjectModel {
		t.Errorf("ObjectModelOnly Level = %v, want %v", p.Level, ObjectModel)
	}

	data := []byte(plainPDF)

	res, err := VerifyObjectModelBytes(data)
	if err != nil {
		t.Fatalf("VerifyObjectModelBytes: %v", err)
	}
	if res.Type != ObjectModel {
		t.Errorf("VerifyObjectModelBytes Type = %v, want %v", res.Type, ObjectModel)
	}
	if !res.Valid {
		t.Errorf("VerifyObjectModelBytes Valid = false, issues: %v", res.Issues)
	}

	path := filepath.Join(t.TempDir(), "plain.pdf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	res, err = VerifyObjectModel(path)
	if err != nil {
		t.Fatalf("VerifyObjectModel: %v", err)
	}
	if !res.Valid {
		t.Errorf("VerifyObjectModel Valid = false, issues: %v", res.Issues)
	}

	doc, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	res, err = doc.VerifyObjectModel()
	if err != nil {
		t.Fatalf("Document.VerifyObjectModel: %v", err)
	}
	if !res.Valid {
		t.Errorf("Document.VerifyObjectModel Valid = false, issues: %v", res.Issues)
	}
}

// TestDocumentAccessors exercises Open and every Document accessor facade,
// including Open's error path.
func TestDocumentAccessors(t *testing.T) {
	paths := passFixtures(t)
	if len(paths) == 0 {
		t.Skip("veraPDF suite not present")
	}

	doc, err := Open(paths[0])
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	if _, err := doc.IsPDFA(); err != nil {
		t.Errorf("IsPDFA: %v", err)
	}
	if _, err := doc.IsPDF(); err != nil {
		t.Errorf("IsPDF: %v", err)
	}
	if xmp, err := doc.XMPMetadata(); err != nil {
		t.Errorf("XMPMetadata: %v", err)
	} else if len(xmp) == 0 {
		t.Error("XMPMetadata returned empty packet")
	}
	if part, _, err := doc.ClaimedConformance(); err != nil {
		t.Errorf("ClaimedConformance: %v", err)
	} else if part != "1" {
		t.Errorf("ClaimedConformance part = %q, want \"1\"", part)
	}
	if n, err := doc.PageCount(); err != nil {
		t.Errorf("PageCount: %v", err)
	} else if n < 1 {
		t.Errorf("PageCount = %d, want >= 1", n)
	}
	if v, err := doc.Version(); err != nil {
		t.Errorf("Version: %v", err)
	} else if v == "" {
		t.Error("Version returned empty string")
	}
	// Info is optional in PDF/A, so a missing dictionary is not a failure;
	// exercise the facade either way.
	doc.Metadata()

	// The IsPDFA/IsPDF error paths only fire when the underlying verify
	// fails, which for a fixed profile means an undefined conformance level.
	// Swap the profile variables to drive those branches, then restore them.
	savedPDFA := PDFA1B
	savedPDF := PDF
	PDFA1B = NewProfile(Undefined)
	PDF = NewProfile(Undefined)
	if ok, err := doc.IsPDFA(); err == nil || ok {
		t.Errorf("IsPDFA with undefined profile = (%v, %v), want (false, error)", ok, err)
	}
	if ok, err := doc.IsPDF(); err == nil || ok {
		t.Errorf("IsPDF with undefined profile = (%v, %v), want (false, error)", ok, err)
	}
	PDFA1B = savedPDFA
	PDF = savedPDF

	if _, err := Open("testdata/does-not-exist.pdf"); err == nil {
		t.Error("Open of a missing file returned nil error")
	}
}

// TestOpenBytes confirms OpenBytes parses in-memory bytes the way Open parses
// the same file, and reports a non-PDF rather than returning a broken document.
func TestOpenBytes(t *testing.T) {
	data := []byte(plainPDF)

	path := filepath.Join(t.TempDir(), "plain.pdf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fromFile, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer fromFile.Close()

	doc, err := OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer doc.Close()

	gotPages, err := doc.PageCount()
	if err != nil {
		t.Fatalf("PageCount: %v", err)
	}
	wantPages, err := fromFile.PageCount()
	if err != nil {
		t.Fatalf("Open PageCount: %v", err)
	}
	if gotPages != wantPages {
		t.Errorf("PageCount = %d, want %d", gotPages, wantPages)
	}

	gotVer, err := doc.Version()
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	wantVer, err := fromFile.Version()
	if err != nil {
		t.Fatalf("Open Version: %v", err)
	}
	if gotVer != wantVer {
		t.Errorf("Version = %q, want %q", gotVer, wantVer)
	}

	if _, err := OpenBytes([]byte("not a pdf")); !errors.Is(err, ErrNotPDF) {
		t.Errorf("OpenBytes of non-PDF bytes: err=%v, want ErrNotPDF", err)
	}
}

// TestOpenBytesWithPassword confirms the password reaches the decryption step:
// without it the encrypted fixture reports ErrPasswordRequired, with it the
// document opens and is usable.
func TestOpenBytesWithPassword(t *testing.T) {
	data, err := os.ReadFile("internal/pdf/testdata/crypt/enc_aesv2_pw.pdf")
	if err != nil {
		t.Skipf("encrypted fixture absent: %v", err)
	}

	if _, err := OpenBytesWithPassword(data, nil); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("OpenBytesWithPassword(nil): err=%v, want ErrPasswordRequired", err)
	}

	doc, err := OpenBytesWithPassword(data, []byte("ownerpw"))
	if err != nil {
		t.Fatalf("OpenBytesWithPassword: %v", err)
	}
	defer doc.Close()

	if _, err := doc.Verify(PDFA1B); err != nil {
		t.Errorf("Verify on the decrypted document: %v", err)
	}
}

// TestResultMarshalsToJSON verifies that the public Result, PDFError and Check
// aliases serialize to a populated, stable JSON shape rather than to empty
// objects.
func TestResultMarshalsToJSON(t *testing.T) {
	data, err := os.ReadFile("internal/pdf/testdata/crypt/enc_aesv3.pdf")
	if err != nil {
		t.Skipf("fixture absent: %v", err)
	}
	res, err := VerifyBytes(data, PDFA1B)
	if err != nil {
		t.Fatalf("VerifyBytes: %v", err)
	}
	if res.Valid || len(res.Issues) == 0 {
		t.Fatalf("expected an invalid result with issues (6.1.3 Encrypt), got valid=%v issues=%d", res.Valid, len(res.Issues))
	}

	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("json.Marshal(Result): %v", err)
	}
	if bytes.Contains(b, []byte("{}")) {
		t.Fatalf("result JSON still contains empty objects: %s", b)
	}

	var decoded struct {
		Valid      bool `json:"valid"`
		IssueCount int  `json:"issueCount"`
		Issues     []struct {
			Check struct {
				Name   string `json:"name"`
				Clause string `json:"clause"`
			} `json:"check"`
			Text string `json:"text"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if decoded.IssueCount != len(res.Issues) || len(decoded.Issues) == 0 {
		t.Fatalf("issueCount/issues mismatch: %s", b)
	}
	if decoded.Issues[0].Check.Clause == "" || decoded.Issues[0].Text == "" {
		t.Errorf("issue check/text not populated: %s", b)
	}
}

// passFixtures returns the path of every PDF/A-1b pass fixture in the
// committed corpora, or nil if none is present.
func passFixtures(t *testing.T) []string {
	t.Helper()
	return a1bFixtures(false)
}

// failFixtures returns the path of every PDF/A-1b fail fixture in the
// committed corpora, or nil if none is present.
func failFixtures(t *testing.T) []string {
	t.Helper()
	return a1bFixtures(true)
}

func a1bFixtures(wantFail bool) []string {
	var out []string
	for _, f := range corpustest.AllFixtures(wantFail) {
		if f.Corpus.Level() == pdf.A1B {
			out = append(out, f.Path)
		}
	}
	return out
}

// TestUnsupportedLevelIsAnError verifies that Verify and Convert return an
// error for a profile whose level has no checks, either a level the library
// does not know or the empty level of a zero-value Profile, even with every
// check enabled.
func TestUnsupportedLevelIsAnError(t *testing.T) {
	data := []byte(plainPDF)
	for name, p := range map[string]*Profile{
		"unknown level": NewProfile("A-9z").AddCheck(AllChecks()...),
		"zero value":    {},
	} {
		t.Run(name, func(t *testing.T) {
			if res, err := VerifyBytes(data, p); err == nil || res.Valid {
				t.Errorf("VerifyBytes = (Valid %v, %v), want an error", res.Valid, err)
			}
			if cr, err := ConvertBytes(data, p); err == nil || cr.Result.Valid {
				t.Errorf("ConvertBytes = (Valid %v, %v), want an error", cr.Result.Valid, err)
			}
		})
	}
}

// pdfa2bDeviceGray is a PDF/A-2b fail file whose device-colour rule is
// 6.2.4.3 under Part 2 but 6.2.3.3 under Part 1.
var pdfa2bDeviceGray = filepath.Join("tests", "veraPDF", "PDF_A-2b", "6.2 Graphics",
	"6.2.4.3 Uncalibrated -Device colour spaces", "veraPDF test suite 6-2-4-3-t01-fail-g.pdf")

// TestPDFA2BReportsPart2Clauses verifies that the exported PDF/A-2b profile
// reports each issue under A2B, so it names the Part 2 clause.
func TestPDFA2BReportsPart2Clauses(t *testing.T) {
	res, err := Verify(pdfa2bDeviceGray, PDFA2B)
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || res.Type != A2B {
		t.Fatalf("Verify = valid %v type %q, want invalid A2B", res.Valid, res.Type)
	}
	for _, e := range res.Issues {
		if e.Level() != A2B {
			t.Errorf("issue %s has level %q, want %q", e, e.Level(), A2B)
		}
		if clause, _, _ := e.Check().ClauseIn(A2B); clause != "6.2.4.3" {
			t.Errorf("issue %s is under clause %q, want 6.2.4.3", e, clause)
		}
	}
}

// TestConvertPDFA2BWritesPDF17 verifies that a file converted to PDF/A-2b
// declares PDF 1.7, the version whose object model Part 2 builds on, while
// PDF/A-1b output stays at 1.4.
func TestConvertPDFA2BWritesPDF17(t *testing.T) {
	for _, tc := range []struct {
		profile *Profile
		header  string
	}{
		{PDFA2B, "%PDF-1.7\n"},
		{PDFA3B, "%PDF-1.7\n"},
		{PDFA1B, "%PDF-1.4\n"},
	} {
		cr, err := Convert(pdfa2bDeviceGray, tc.profile)
		if err != nil {
			t.Fatalf("Convert(%s): %v", tc.profile.Name(), err)
		}
		out := mustOutput(t, cr)
		cr.Close()
		if !cr.Result.Valid {
			t.Errorf("Convert(%s) left %s", tc.profile.Name(), cr.Result.Summary())
		}
		if !bytes.HasPrefix(out, []byte(tc.header)) {
			t.Errorf("Convert(%s) header = %q, want %q", tc.profile.Name(), out[:min(len(out), 9)], tc.header)
		}
	}
}
