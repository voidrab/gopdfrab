package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voidrab/gopdfrab/internal/pdfgen"
)

// writeInvoiceInputs writes a plain one-page PDF and the repository's sample
// invoice into a temporary directory and returns their paths.
func writeInvoiceInputs(t *testing.T) (pdfPath, xmlPath string) {
	t.Helper()
	dir := t.TempDir()
	b := pdfgen.NewBuilder("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	b.Obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.Obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << >> /Contents 4 0 R >>")
	b.StreamObj(4, "<<", []byte("0 0 1 rg\n50 700 200 50 re f\n"))
	pdfPath = filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(pdfPath, b.FinishClassic("<< /Size 5 /Root 1 0 R >>"), 0o644); err != nil {
		t.Fatal(err)
	}
	xml, err := os.ReadFile("../../testdata/invoice/factur-x-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	xmlPath = filepath.Join(dir, "invoice.xml")
	if err := os.WriteFile(xmlPath, xml, 0o644); err != nil {
		t.Fatal(err)
	}
	return pdfPath, xmlPath
}

func TestInvoiceEmbedVerifyExtract(t *testing.T) {
	ctx := context.Background()
	pdfPath, xmlPath := writeInvoiceInputs(t)
	var stdout, stderr bytes.Buffer

	if code := run(ctx, []string{"invoice", "embed", pdfPath, xmlPath}, &stdout, &stderr); code != exitValid {
		t.Fatalf("embed exit %d\n%s%s", code, stdout.String(), stderr.String())
	}
	out := strings.TrimSuffix(pdfPath, ".pdf") + ".invoice.pdf"
	if !strings.Contains(stdout.String(), "result: conformant") {
		t.Errorf("embed output:\n%s", stdout.String())
	}

	stdout.Reset()
	if code := run(ctx, []string{"invoice", "verify", out}, &stdout, &stderr); code != exitValid {
		t.Fatalf("verify exit %d\n%s%s", code, stdout.String(), stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "PASS  ") || !strings.Contains(stdout.String(), `profile="EN 16931"`) {
		t.Errorf("verify output:\n%s", stdout.String())
	}

	stdout.Reset()
	if code := run(ctx, []string{"invoice", "verify", "--json", out, pdfPath}, &stdout, &stderr); code != exitInvalid {
		t.Fatalf("verify --json exit %d, want 1 for the plain PDF\n%s", code, stderr.String())
	}
	var rows []invoiceJSON
	if err := json.Unmarshal(stdout.Bytes(), &rows); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if len(rows) != 2 || !rows[0].Valid || rows[0].Invoice.FileName != "factur-x.xml" ||
		rows[1].Valid || rows[1].Issues[0].Code != "no-invoice" {
		t.Errorf("rows = %+v", rows)
	}
	if !rows[0].RulesChecked || len(rows[0].Rules) != 0 || rows[0].Visible == nil || !rows[0].Visible.Checked {
		t.Errorf("EN 16931 and visible results of the invoice: %+v", rows[0])
	}
	if !strings.Contains(stdout.String(), `"rules": []`) {
		t.Errorf("an empty rule list is not spelled out:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"severity": "error"`) {
		t.Errorf("severity is not spelled out:\n%s", stdout.String())
	}

	stdout.Reset()
	if code := run(ctx, []string{"invoice", "extract", "-o", "-", out}, &stdout, &stderr); code != exitValid {
		t.Fatalf("extract exit %d: %s", code, stderr.String())
	}
	want, _ := os.ReadFile(xmlPath)
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Error("extracted XML differs from the embedded XML")
	}

	// Without -o, the embedded name beside the input.
	stdout.Reset()
	if code := run(ctx, []string{"invoice", "extract", out}, &stdout, &stderr); code != exitValid {
		t.Fatalf("extract exit %d: %s", code, stderr.String())
	}
	if got, err := os.ReadFile(filepath.Join(filepath.Dir(out), "factur-x.xml")); err != nil || !bytes.Equal(got, want) {
		t.Errorf("extract to default path: %v", err)
	}

	// A PDF without an invoice has nothing to extract.
	if code := run(ctx, []string{"invoice", "extract", "-o", "-", pdfPath}, &stdout, &stderr); code != exitInvalid {
		t.Errorf("extract from a plain PDF: exit %d", code)
	}
}

func TestInvoiceUsageErrors(t *testing.T) {
	ctx := context.Background()
	pdfPath, xmlPath := writeInvoiceInputs(t)
	for _, args := range [][]string{
		{"invoice"},
		{"invoice", "bogus"},
		{"invoice", "verify"},
		{"invoice", "extract"},
		{"invoice", "embed", pdfPath},
		{"invoice", "embed", "-o", "x.pdf", pdfPath, xmlPath, "y.pdf"},
		{"invoice", "embed", pdfPath, pdfPath},                                 // not XML
		{"invoice", "embed", "--relationship", "Supplement", pdfPath, xmlPath}, // refused
		{"invoice", "embed", pdfPath, filepath.Join(t.TempDir(), "missing.xml")},
		{"invoice", "verify", filepath.Join(t.TempDir(), "missing.pdf")},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(ctx, args, &stdout, &stderr); code != exitError {
			t.Errorf("%v: exit %d, want %d\n%s%s", args, code, exitError, stdout.String(), stderr.String())
		}
	}
	var stdout bytes.Buffer
	if code := run(ctx, []string{"invoice", "help"}, &stdout, &stdout); code != exitValid || !strings.Contains(stdout.String(), "embed") {
		t.Errorf("help: exit %d\n%s", code, stdout.String())
	}
}

// TestInvoiceCommandBranches covers the reports and failures the round trip
// does not reach.
func TestInvoiceCommandBranches(t *testing.T) {
	ctx := context.Background()
	pdfPath, xmlPath := writeInvoiceInputs(t)
	dir := filepath.Dir(pdfPath)
	nowhere := filepath.Join(dir, "missing-dir", "x")
	var stdout, stderr bytes.Buffer
	runCode := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()
		return run(ctx, args, &stdout, &stderr)
	}

	// embed with the output as third argument, as JSON.
	out := filepath.Join(dir, "third.pdf")
	if code := runCode("invoice", "embed", "--json", pdfPath, xmlPath, out); code != exitValid || !strings.Contains(stdout.String(), `"valid": true`) {
		t.Fatalf("embed --json: exit %d\n%s%s", code, stdout.String(), stderr.String())
	}
	if code := runCode("invoice", "embed", pdfPath, xmlPath, nowhere); code != exitError {
		t.Errorf("embed into a missing directory: exit %d", code)
	}

	// verify in text: a FAIL with invoice and PDF/A issues, and an ERROR.
	notPDF := filepath.Join(dir, "not.pdf")
	os.WriteFile(notPDF, []byte("not a pdf"), 0o644)
	if code := runCode("invoice", "verify", pdfPath, notPDF); code != exitError {
		t.Errorf("verify: exit %d", code)
	}
	for _, want := range []string{"FAIL  " + pdfPath, "error   no-invoice", "pdfa3b: issues=", "ERROR " + notPDF} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("verify output lacks %q:\n%s", want, stdout.String())
		}
	}
	if code := run(ctx, []string{"invoice", "verify", "--json", out}, errWriter{}, &stderr); code != exitError {
		t.Errorf("verify --json to a failing writer: exit %d", code)
	}

	// extract failures.
	if code := runCode("invoice", "extract", notPDF); code != exitError {
		t.Errorf("extract from a non-PDF: exit %d", code)
	}
	if code := runCode("invoice", "extract", "-o", nowhere, out); code != exitError {
		t.Errorf("extract into a missing directory: exit %d", code)
	}
	if code := run(ctx, []string{"invoice", "extract", "-o", "-", out}, errWriter{}, &stderr); code != exitError {
		t.Errorf("extract to a failing writer: exit %d", code)
	}
	broken := filepath.Join(dir, "broken.pdf")
	os.WriteFile(broken, brokenInvoicePDF(), 0o644)
	if code := runCode("invoice", "extract", broken); code != exitError || !strings.Contains(stderr.String(), "factur-x.xml") {
		t.Errorf("extract an undecodable invoice: exit %d: %s", code, stderr.String())
	}

	for _, sub := range []string{"verify", "extract", "embed"} {
		if code := runCode("invoice", sub, "--bogus"); code != exitError {
			t.Errorf("%s --bogus: exit %d", sub, code)
		}
	}
}

// brokenInvoicePDF holds a factur-x.xml whose stream does not decode.
func brokenInvoicePDF() []byte {
	b := pdfgen.NewBuilder("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	b.Obj(1, "<< /Type /Catalog /Pages 2 0 R /AF [5 0 R] >>")
	b.Obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>")
	b.StreamObj(4, "<< /Type /EmbeddedFile /Filter /FlateDecode", []byte("not deflate"))
	b.Obj(5, "<< /Type /Filespec /F (factur-x.xml) /UF (factur-x.xml) /EF << /F 4 0 R >> >>")
	return b.FinishClassic("<< /Size 6 /Root 1 0 R >>")
}

func TestInvoiceVerifyXML(t *testing.T) {
	ctx := context.Background()
	_, xmlPath := writeInvoiceInputs(t)
	data, _ := os.ReadFile(xmlPath)
	// The file's extension does not decide: a .pdf name holding XML is XML.
	disguised := filepath.Join(t.TempDir(), "invoice.pdf")
	broken := filepath.Join(t.TempDir(), "broken.xml")
	notInvoice := filepath.Join(t.TempDir(), "other.xml")
	for p, b := range map[string][]byte{
		disguised:  append([]byte("\xef\xbb\xbf\n"), data...),
		broken:     []byte(strings.Replace(string(data), "<ram:DuePayableAmount>", "<ram:DuePayableAmount>1", 1)),
		notInvoice: []byte("<html/>"),
	} {
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	for _, p := range []string{xmlPath, disguised} {
		stdout.Reset()
		if code := run(ctx, []string{"invoice", "verify", p}, &stdout, &stderr); code != exitValid {
			t.Fatalf("verify %s: exit %d\n%s%s", p, code, stdout.String(), stderr.String())
		}
		for _, want := range []string{"PASS  " + p, `profile="EN 16931"`, "en16931: no rule broken"} {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("verify %s output lacks %q:\n%s", p, want, stdout.String())
			}
		}
	}

	stdout.Reset()
	if code := run(ctx, []string{"invoice", "verify", broken}, &stdout, &stderr); code != exitInvalid {
		t.Fatalf("broken invoice: exit %d\n%s", code, stdout.String())
	}
	if !strings.HasPrefix(stdout.String(), "FAIL  ") || !strings.Contains(stdout.String(), "BR-") {
		t.Errorf("broken invoice output:\n%s", stdout.String())
	}

	stdout.Reset()
	if code := run(ctx, []string{"invoice", "verify", notInvoice}, &stdout, &stderr); code != exitError {
		t.Fatalf("a non-invoice: exit %d\n%s", code, stdout.String())
	}
	if !strings.HasPrefix(stdout.String(), "ERROR ") {
		t.Errorf("a non-invoice output:\n%s", stdout.String())
	}

	stdout.Reset()
	if code := run(ctx, []string{"invoice", "verify", "--json", xmlPath, broken}, &stdout, &stderr); code != exitInvalid {
		t.Fatalf("json: exit %d", code)
	}
	var rows []invoiceJSON
	if err := json.Unmarshal(stdout.Bytes(), &rows); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if len(rows) != 2 || !rows[0].Valid || rows[0].PDFA != nil || rows[0].Invoice.ID == "" || !rows[0].RulesChecked ||
		rows[1].Valid || len(rows[1].Rules) == 0 || rows[0].Issues == nil || rows[0].Rules == nil {
		t.Errorf("rows = %+v", rows)
	}
}

func TestInvoiceShow(t *testing.T) {
	ctx := context.Background()
	pdfPath, xmlPath := writeInvoiceInputs(t)
	var stdout, stderr bytes.Buffer

	if code := run(ctx, []string{"invoice", "show", xmlPath}, &stdout, &stderr); code != exitValid {
		t.Fatalf("show xml: exit %d: %s", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "<!DOCTYPE html>") || !strings.Contains(stdout.String(), `<html lang="de">`) {
		t.Errorf("default language is not German:\n%.200s", stdout.String())
	}

	out := filepath.Join(t.TempDir(), "out.html")
	stdout.Reset()
	if code := run(ctx, []string{"invoice", "show", "--lang", "en", "-o", out, xmlPath}, &stdout, &stderr); code != exitValid {
		t.Fatalf("show -o: exit %d: %s", code, stderr.String())
	}
	if b, err := os.ReadFile(out); err != nil || !strings.Contains(string(b), `<html lang="en">`) {
		t.Errorf("output file: %v\n%.200s", err, b)
	}

	// A PDF shows the invoice it carries.
	if code := run(ctx, []string{"invoice", "embed", pdfPath, xmlPath}, &stdout, &stderr); code != exitValid {
		t.Fatalf("embed: exit %d\n%s", code, stderr.String())
	}
	embedded := strings.TrimSuffix(pdfPath, ".pdf") + ".invoice.pdf"
	stdout.Reset()
	if code := run(ctx, []string{"invoice", "show", "--lang", "en", embedded}, &stdout, &stderr); code != exitValid {
		t.Fatalf("show pdf: exit %d: %s", code, stderr.String())
	}
	want, _ := showEnglish(t, xmlPath)
	if stdout.String() != want {
		t.Error("the PDF's view differs from the XML's")
	}

	// A plain PDF has none; a bad language and a missing file are errors.
	stdout.Reset()
	stderr.Reset()
	if code := run(ctx, []string{"invoice", "show", pdfPath}, &stdout, &stderr); code != exitInvalid {
		t.Errorf("show plain pdf: exit %d", code)
	}
	for _, args := range [][]string{
		{"invoice", "show"},
		{"invoice", "show", "--lang", "fr", xmlPath},
		{"invoice", "show", filepath.Join(t.TempDir(), "missing.xml")},
		{"invoice", "show", xmlPath, xmlPath},
	} {
		if code := run(ctx, args, &stdout, &stderr); code != exitError {
			t.Errorf("%v: exit %d, want %d", args, code, exitError)
		}
	}
}

// showEnglish returns the English view of the XML at path.
func showEnglish(t *testing.T, path string) (string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"invoice", "show", "--lang", "en", path}, &stdout, &stderr)
	return stdout.String(), code
}

// TestInvoiceUBL pins that UBL XML verifies and shows like CII XML, and that a
// directory walk takes the invoice XML in it and leaves other XML alone.
func TestInvoiceUBL(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	for _, name := range []string{"ubl-standard.xml", "ubl-xrechnung.xml"} {
		data, err := os.ReadFile("../../internal/einvoice/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run(ctx, []string{"invoice", "verify", dir}, &stdout, &stderr); code != exitValid {
		t.Fatalf("verify dir: exit %d\n%s%s", code, stdout.String(), stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"PASS  " + filepath.Join(dir, "ubl-standard.xml"), `flavor="UBL 2.1" profile="EN 16931"`,
		`profile="XRECHNUNG"`, "en16931: no rule broken"} {
		if !strings.Contains(out, want) {
			t.Errorf("verify output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "pom.xml") {
		t.Errorf("a directory walk took XML that is no invoice:\n%s", out)
	}

	stdout.Reset()
	if code := run(ctx, []string{"invoice", "show", "--lang", "en", filepath.Join(dir, "ubl-standard.xml")}, &stdout, &stderr); code != exitValid {
		t.Fatalf("show: exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Commercial invoice RAB-2026-0042") {
		t.Errorf("show output:\n%.300s", stdout.String())
	}

	// A file named on the command line is judged whatever it is.
	stdout.Reset()
	if code := run(ctx, []string{"invoice", "verify", filepath.Join(dir, "pom.xml")}, &stdout, &stderr); code != exitError {
		t.Errorf("verify non-invoice: exit %d", code)
	}
}
