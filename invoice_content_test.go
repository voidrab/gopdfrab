package gopdfrab

import (
	"bytes"
	"testing"

	"github.com/voidrab/gopdfrab/internal/pdfgen"
)

// textInvoicePDF is a one-page invoice whose text shows lines, in
// Helvetica, for the visible comparison to read.
func textInvoicePDF(lines ...string) []byte {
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

func verifyTextInvoice(t *testing.T, lines ...string) InvoiceResult {
	t.Helper()
	cr, err := ConvertInvoiceBytes(textInvoicePDF(lines...), Invoice{XML: readInvoiceXML(t)})
	if err != nil {
		t.Fatalf("ConvertInvoiceBytes: %v", err)
	}
	defer cr.Close()
	out, err := cr.Output()
	if err != nil {
		t.Fatal(err)
	}
	res, err := VerifyInvoiceBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestVerifyInvoiceVisibleMatches(t *testing.T) {
	res := verifyTextInvoice(t,
		"Rechnung Nr. INV-2026-0001 vom 09.12.2026",
		"Example Seller GmbH, USt-IdNr. DE 123 456 789",
		"Netto 100,00 EUR",
		"USt 19 % 19,00 EUR",
		"Gesamtbetrag 119,00 EUR")
	if !res.Visible.Checked || !res.Visible.HasText {
		t.Fatalf("visible comparison did not run: %+v", res.Visible)
	}
	if m := res.Visible.Missing(); len(m) > 0 {
		t.Errorf("missing %+v; fields %+v", m, res.Visible.Fields)
	}
	if !res.RulesChecked || len(res.Rules) > 0 {
		t.Errorf("rules checked=%v findings=%v", res.RulesChecked, res.Rules)
	}
}

func TestVerifyInvoiceVisibleMismatch(t *testing.T) {
	// The PDF shows a different total and invoice number than the XML.
	res := verifyTextInvoice(t,
		"Rechnung Nr. INV-2026-0002 vom 09.12.2026",
		"Netto 100,00 EUR",
		"USt 19,00 EUR",
		"Gesamtbetrag 1.119,00 EUR")
	var missing []string
	for _, f := range res.Visible.Missing() {
		missing = append(missing, f.Term)
	}
	want := []string{"BT-1", "BT-112", "BT-31"}
	if len(missing) != len(want) {
		t.Fatalf("missing %v, want %v", missing, want)
	}
	for i := range want {
		if missing[i] != want[i] {
			t.Fatalf("missing %v, want %v", missing, want)
		}
	}
	// A mismatch is reported, not judged: the verdict stands on the format
	// and the rules.
	if !res.Valid {
		t.Errorf("Valid = false; issues %v rules %v", res.Issues, res.Rules)
	}
}

func TestVerifyInvoiceWithoutText(t *testing.T) {
	res, err := VerifyInvoiceBytes(convertInvoice(t, Invoice{XML: readInvoiceXML(t)}))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Visible.Checked || res.Visible.HasText {
		t.Errorf("Visible = %+v, want checked without text", res.Visible)
	}
}

func TestVerifyInvoiceBreaksBusinessRule(t *testing.T) {
	xml := bytes.Replace(readInvoiceXML(t), []byte("<ram:GrandTotalAmount>119.00</ram:GrandTotalAmount>"), []byte("<ram:GrandTotalAmount>120.00</ram:GrandTotalAmount>"), 1)
	cr, err := ConvertInvoiceBytes(invoicePDF(), Invoice{XML: xml})
	if err != nil {
		t.Fatal(err)
	}
	defer cr.Close()
	out, err := cr.Output()
	if err != nil {
		t.Fatal(err)
	}
	res, err := VerifyInvoiceBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid {
		t.Error("an invoice whose total does not add up is valid")
	}
	codes := map[string]bool{}
	for _, r := range res.Rules {
		codes[r.Code] = true
	}
	if !codes["BR-CO-15"] {
		t.Errorf("rules %v lack BR-CO-15", res.Rules)
	}
}
