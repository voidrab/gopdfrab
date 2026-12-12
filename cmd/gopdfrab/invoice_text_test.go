package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voidrab/gopdfrab/internal/pdfgen"
)

// textPDF is a one-page PDF whose text shows lines, in Helvetica.
func textPDF(lines ...string) []byte {
	var content bytes.Buffer
	content.WriteString("BT /F1 11 Tf 50 780 Td 14 TL\n")
	for _, l := range lines {
		content.WriteString("(" + l + ") '\n")
	}
	content.WriteString("ET\n")
	b := pdfgen.NewBuilder("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	b.Obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.Obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")
	b.StreamObj(4, "<<", content.Bytes())
	b.Obj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	return b.FinishClassic("<< /Size 6 /Root 1 0 R >>")
}

// TestInvoiceVerifyTextContent runs invoice verify in text mode on
// invoices whose PDF shows all, or not all, of the XML's key values, whose
// XML breaks an EN 16931 rule, and whose profile the rules do not govern.
func TestInvoiceVerifyTextContent(t *testing.T) {
	ctx := context.Background()
	xml, err := os.ReadFile("../../testdata/invoice/factur-x-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	embed := func(name string, pdf, xml []byte) string {
		t.Helper()
		pdfPath, xmlPath := filepath.Join(dir, name+".pdf"), filepath.Join(dir, name+".xml")
		out := filepath.Join(dir, name+".invoice.pdf")
		if err := os.WriteFile(pdfPath, pdf, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(xmlPath, xml, 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := run(ctx, []string{"invoice", "embed", pdfPath, xmlPath, out}, &stdout, &stderr); code != exitValid {
			t.Fatalf("embed %s: exit %d\n%s%s", name, code, stdout.String(), stderr.String())
		}
		return out
	}
	shown := textPDF(
		"Rechnung Nr. INV-2026-0001 vom 09.12.2026",
		"Example Seller GmbH, USt-IdNr. DE 123 456 789",
		"Netto 100,00 EUR",
		"USt 19 % 19,00 EUR",
		"Gesamtbetrag 119,00 EUR")
	broken := bytes.Replace(xml, []byte("<ram:GrandTotalAmount>119.00</ram:GrandTotalAmount>"), []byte("<ram:GrandTotalAmount>120.00</ram:GrandTotalAmount>"), 1)
	minimum := bytes.Replace(xml, []byte("<ram:ID>urn:cen.eu:en16931:2017</ram:ID>"), []byte("<ram:ID>urn:factur-x.eu:1p0:minimum</ram:ID>"), 1)
	if bytes.Equal(broken, xml) || bytes.Equal(minimum, xml) {
		t.Fatal("the fixture changed: the replacements no longer apply")
	}

	for _, tc := range []struct {
		name     string
		pdf, xml []byte
		code     int
		want     []string
	}{
		{"shown", shown, xml, exitValid, []string{"en16931: no rule broken", "visible: the PDF shows all 6 key values of the XML"}},
		{"broken", textPDF("Rechnung Nr. INV-2026-0001 vom 09.12.2026"), broken, exitInvalid, []string{
			"BR-CO-15", "visible: the PDF does not show 5 of 7 key values of the XML",
			`check   BT-112                 "total with VAT 120.00 not found in the PDF's text"`,
		}},
		{"minimum", shown, minimum, exitValid, []string{"en16931: not checked (applies to BASIC, EN 16931, EXTENDED and XRECHNUNG)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := embed(tc.name, tc.pdf, tc.xml)
			var stdout, stderr bytes.Buffer
			if code := run(ctx, []string{"invoice", "verify", out}, &stdout, &stderr); code != tc.code {
				t.Errorf("verify: exit %d, want %d\n%s%s", code, tc.code, stdout.String(), stderr.String())
			}
			for _, want := range tc.want {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("verify output lacks %q:\n%s", want, stdout.String())
				}
			}
		})
	}
}
