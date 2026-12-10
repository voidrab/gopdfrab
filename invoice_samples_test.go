package gopdfrab

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// zugferdSample is one entry of tests/zugferd/manifest.json: an official
// sample invoice and the verdict gopdfrab must give on it.
type zugferdSample struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Profile string `json:"profile"`
	// InvoiceIssues are the error-severity invoice issues, as
	// "error:code", and PDFAIssues the PDF/A-3b checks failed, as
	// "clause/subclause".
	InvoiceIssues []string `json:"invoiceIssues"`
	PDFAIssues    []string `json:"pdfaIssues"`
	Note          string   `json:"note"`
}

// zugferdSamples reads the manifest and returns the entries whose file is
// present, skipping the test when none is.
func zugferdSamples(t *testing.T) []zugferdSample {
	t.Helper()
	data, err := os.ReadFile("tests/zugferd/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files []zugferdSample `json:"files"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	var present []zugferdSample
	for _, s := range m.Files {
		if _, err := os.Stat(filepath.Join("tests/zugferd", s.Path)); err == nil {
			present = append(present, s)
		}
	}
	if len(present) == 0 {
		t.Skip("no ZUGFeRD samples present; run scripts/fetch-zugferd-samples.sh")
	}
	return present
}

// TestZUGFeRDSamples holds gopdfrab to its recorded verdict on each official
// sample invoice present, then repairs the sample with ConvertInvoice.
func TestZUGFeRDSamples(t *testing.T) {
	for _, s := range zugferdSamples(t) {
		t.Run(filepath.Base(s.Path), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("tests/zugferd", s.Path))
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != s.SHA256 {
				t.Fatalf("the file does not have the manifest's sha256; refetch it")
			}

			res, err := VerifyInvoiceBytes(data)
			if err != nil {
				t.Fatal(err)
			}
			if res.Invoice == nil {
				t.Fatalf("no invoice found: %v", res.Issues)
			}
			if string(res.Invoice.Profile) != s.Profile {
				t.Errorf("profile %q, want %q", res.Invoice.Profile, s.Profile)
			}
			if got := invoiceErrorCodes(res); !slices.Equal(got, sorted(s.InvoiceIssues)) {
				t.Errorf("invoice errors %v, want %v (%s)\nall issues: %v", got, s.InvoiceIssues, s.Note, res.Issues)
			}
			if got := pdfaClauses(res.PDFA.Issues); !slices.Equal(got, sorted(s.PDFAIssues)) {
				t.Errorf("PDF/A-3b issues %v, want %v (%s)\n%v", got, s.PDFAIssues, s.Note, res.PDFA.Issues)
			}
			if want := len(s.InvoiceIssues) == 0 && len(s.PDFAIssues) == 0; res.Valid != want {
				t.Errorf("Valid = %v, want %v", res.Valid, want)
			}

			// Repair: the sample's own invoice, embedded again.
			inv := res.Invoice
			cr, err := ConvertInvoiceBytes(data, Invoice{XML: inv.XML, Relationship: inv.Relationship, ModTime: inv.ModTime})
			if err != nil {
				t.Fatalf("ConvertInvoiceBytes: %v", err)
			}
			defer cr.Close()
			out, err := cr.Output()
			if err != nil {
				t.Fatal(err)
			}
			fixed, err := VerifyInvoiceBytes(out)
			if err != nil {
				t.Fatal(err)
			}
			if !fixed.Valid || len(fixed.Issues) > 0 {
				t.Fatalf("repaired: valid=%v issues=%v pdfa=%v", fixed.Valid, fixed.Issues, fixed.PDFA.Issues)
			}
			if !bytes.Equal(fixed.Invoice.XML, inv.XML) || fixed.Invoice.Profile != inv.Profile {
				t.Error("the repaired file does not carry the sample's invoice")
			}
			if dir := os.Getenv("GOPDFRAB_ZUGFERD_OUT"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, "repaired-"+filepath.Base(s.Path)), out, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// invoiceErrorCodes returns res's error-severity issues as sorted
// "error:code" strings.
func invoiceErrorCodes(res InvoiceResult) []string {
	codes := []string{}
	for _, iss := range res.Issues {
		if iss.Severity == InvoiceError {
			codes = append(codes, "error:"+iss.Code)
		}
	}
	return sorted(codes)
}

// pdfaClauses returns the distinct checks issues report, as sorted
// "clause/subclause" strings.
func pdfaClauses(issues []PDFError) []string {
	clauses := []string{}
	for _, iss := range issues {
		c, sub := iss.Clause()
		clauses = append(clauses, fmt.Sprintf("%s/%d", c, sub))
	}
	return slices.Compact(sorted(clauses))
}

// sorted returns a sorted copy of s, never nil.
func sorted(s []string) []string {
	out := append([]string{}, s...)
	slices.Sort(out)
	return out
}
