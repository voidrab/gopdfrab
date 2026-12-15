package gopdfrab

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab/internal/pdfgen"
	"github.com/voidrab/gopdfrab/verify"
)

// invoicePDF is a one-page PDF that is not PDF/A, with Info entries the
// conversion carries into the XMP the invoice metadata joins.
func invoicePDF() []byte {
	b := pdfgen.NewBuilder("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	b.Obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.Obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.Obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << >> /Contents 4 0 R >>")
	b.StreamObj(4, "<<", []byte("0 0 1 rg\n50 700 200 50 re f\n"))
	b.Obj(5, "<< /Title (Invoice INV-2026-0001) /Producer (test) >>")
	return b.FinishClassic("<< /Size 6 /Root 1 0 R /Info 5 0 R >>")
}

func readInvoiceXML(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/invoice/factur-x-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// convertInvoice embeds the fixture invoice in invoicePDF and returns the
// output.
func convertInvoice(t *testing.T, inv Invoice) []byte {
	t.Helper()
	cr, err := ConvertInvoiceBytes(invoicePDF(), inv)
	if err != nil {
		t.Fatalf("ConvertInvoiceBytes: %v", err)
	}
	defer cr.Close()
	if !cr.Result.Valid {
		t.Fatalf("output is not PDF/A-3b: %v", cr.Residual())
	}
	out, err := cr.Output()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestConvertInvoiceRoundTrip(t *testing.T) {
	xml := readInvoiceXML(t)
	mod := time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC)
	out := convertInvoice(t, Invoice{XML: xml, ModTime: mod})

	res, err := VerifyInvoiceBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Valid || len(res.Issues) > 0 {
		t.Fatalf("invoice verdict: valid=%v pdfa=%v issues=%v", res.Valid, res.PDFA.Valid, res.Issues)
	}

	doc, err := OpenBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	inv, err := doc.Invoice()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(inv.XML, xml) {
		t.Error("the extracted XML differs from the embedded XML")
	}
	want := Invoice{
		FileName: "factur-x.xml", Relationship: "Data", MIMEType: "text/xml",
		Flavor: InvoiceFacturX, Profile: InvoiceEN16931, Guideline: "urn:cen.eu:en16931:2017",
		ID: "INV-2026-0001", TypeCode: "380",
	}
	got := *inv
	got.XML, got.Description = nil, ""
	if !got.ModTime.Equal(mod) {
		t.Errorf("ModTime = %v, want %v", got.ModTime, mod)
	}
	got.ModTime = time.Time{}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Invoice() = %+v\nwant %+v", got, want)
	}
	// The XMP keeps the document's own metadata beside the invoice's.
	xmp, _ := doc.XMPMetadata()
	for _, s := range []string{"Invoice INV-2026-0001", "<fx:ConformanceLevel>EN 16931</fx:ConformanceLevel>", "<pdfaid:part>3</pdfaid:part>"} {
		if !bytes.Contains(xmp, []byte(s)) {
			t.Errorf("XMP lacks %q:\n%s", s, xmp)
		}
	}
}

func TestConvertInvoiceReplacesInvoice(t *testing.T) {
	xml := readInvoiceXML(t)
	once := convertInvoice(t, Invoice{XML: xml})
	cr, err := ConvertInvoiceBytes(once, Invoice{XML: xml, Relationship: "Source"})
	if err != nil {
		t.Fatal(err)
	}
	defer cr.Close()
	out, _ := cr.Output()
	res, err := VerifyInvoiceBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Valid {
		t.Fatalf("issues: %v (pdfa %v)", res.Issues, res.PDFA.Issues)
	}
	if res.Invoice.Relationship != "Source" {
		t.Errorf("Relationship = %q, want the second invoice's", res.Invoice.Relationship)
	}
	doc, _ := OpenBytes(out)
	defer doc.Close()
	xmp, _ := doc.XMPMetadata()
	if n := bytes.Count(xmp, []byte("DocumentFileName>")); n != 2 {
		t.Errorf("XMP holds %d DocumentFileName elements, want one property:\n%s", n/2, xmp)
	}
	if n := bytes.Count(xmp, []byte("urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#</pdfaSchema:namespaceURI>")); n != 1 {
		t.Errorf("XMP declares the Factur-X schema %d times", n)
	}
}

func TestVerifyInvoiceWithoutInvoice(t *testing.T) {
	cr, err := ConvertBytes(invoicePDF(), PDFA3B)
	if err != nil {
		t.Fatal(err)
	}
	defer cr.Close()
	out, _ := cr.Output()
	res, err := VerifyInvoiceBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || res.Invoice != nil || len(res.Issues) != 1 || res.Issues[0].Code != "no-invoice" {
		t.Fatalf("got valid=%v invoice=%v issues=%v", res.Valid, res.Invoice, res.Issues)
	}
	if !res.PDFA.Valid {
		t.Error("the PDF/A-3b verdict should be unaffected")
	}
	doc, _ := OpenBytes(out)
	defer doc.Close()
	if _, err := doc.Invoice(); !errors.Is(err, ErrNoInvoice) {
		t.Errorf("Invoice() error = %v, want ErrNoInvoice", err)
	}
}

func TestConvertInvoiceRefuses(t *testing.T) {
	xml := readInvoiceXML(t)
	ubl, err := os.ReadFile("internal/einvoice/testdata/ubl-xrechnung.xml")
	if err != nil {
		t.Fatal(err)
	}
	for name, inv := range map[string]Invoice{
		"not xml":            {XML: []byte("not xml")},
		"not an invoice":     {XML: []byte("<a/>")},
		"profile mismatch":   {XML: xml, Profile: InvoiceBasic},
		"bad relationship":   {XML: xml, Relationship: "Supplement"},
		"bad file name":      {XML: xml, FileName: "invoice.xml"},
		"xrechnung name":     {XML: xml, FileName: "xrechnung.xml"},
		"zugferd 1 flavored": {XML: xml, Flavor: InvoiceZUGFeRD1},
		"ubl":                {XML: ubl},
	} {
		if _, err := ConvertInvoiceBytesContext(context.Background(), invoicePDF(), inv, Options{}); !errors.Is(err, ErrInvalidInvoice) {
			t.Errorf("%s: error = %v, want ErrInvalidInvoice", name, err)
		}
	}
}

// TestInvoiceEntryPoints runs each path, bytes and Document form, in the
// root and the verify package, on one invoice and on inputs they refuse.
func TestInvoiceEntryPoints(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, invoicePDF(), 0o644); err != nil {
		t.Fatal(err)
	}
	inv := Invoice{XML: readInvoiceXML(t)}

	cr, err := ConvertInvoice(in, inv)
	if err != nil || !cr.Result.Valid {
		t.Fatalf("ConvertInvoice: %v, %v", err, cr.Residual())
	}
	out := filepath.Join(dir, "out.pdf")
	if err := cr.Save(out); err != nil {
		t.Fatal(err)
	}
	cr.Close()

	doc, err := Open(in)
	if err != nil {
		t.Fatal(err)
	}
	cr, err = doc.ConvertInvoice(ctx, inv, Options{})
	doc.Close()
	if err != nil || !cr.Result.Valid {
		t.Fatalf("Document.ConvertInvoice: %v", err)
	}
	cr.Close()

	data, _ := os.ReadFile(out)
	for name, verdict := range map[string]func() (InvoiceResult, error){
		"VerifyInvoice":             func() (InvoiceResult, error) { return VerifyInvoice(out) },
		"verify.VerifyInvoice":      func() (InvoiceResult, error) { return verify.VerifyInvoice(out) },
		"verify.VerifyInvoiceBytes": func() (InvoiceResult, error) { return verify.VerifyInvoiceBytes(data) },
		"Document.VerifyInvoice": func() (InvoiceResult, error) {
			d, err := Open(out)
			if err != nil {
				return InvoiceResult{}, err
			}
			defer d.Close()
			return d.VerifyInvoice(ctx)
		},
		"verify.Document.VerifyInvoice": func() (InvoiceResult, error) {
			d, err := verify.Open(out)
			if err != nil {
				return InvoiceResult{}, err
			}
			defer d.Close()
			if inv, err := d.Invoice(); err != nil || inv.FileName != "factur-x.xml" {
				return InvoiceResult{}, fmt.Errorf("Invoice: %v, %v", inv, err)
			}
			return d.VerifyInvoice(ctx)
		},
	} {
		res, err := verdict()
		if err != nil || !res.Valid {
			t.Errorf("%s: %v, %v", name, err, res.Issues)
		}
	}

	missing := filepath.Join(dir, "missing.pdf")
	notPDF := []byte("not a pdf")
	for name, call := range map[string]func() error{
		"VerifyInvoiceContext":             func() error { _, err := VerifyInvoiceContext(ctx, missing, Options{}); return err },
		"VerifyInvoiceBytesContext":        func() error { _, err := VerifyInvoiceBytesContext(ctx, notPDF, Options{}); return err },
		"verify.VerifyInvoiceContext":      func() error { _, err := verify.VerifyInvoiceContext(ctx, missing, verify.Options{}); return err },
		"verify.VerifyInvoiceBytesContext": func() error { _, err := verify.VerifyInvoiceBytesContext(ctx, notPDF, verify.Options{}); return err },
		"ConvertInvoiceContext":            func() error { _, err := ConvertInvoiceContext(ctx, in, Invoice{}, Options{}); return err },
		"Document.ConvertInvoice": func() error {
			d, _ := Open(in)
			defer d.Close()
			_, err := d.ConvertInvoice(ctx, Invoice{}, Options{})
			return err
		},
	} {
		if call() == nil {
			t.Errorf("%s succeeded", name)
		}
	}
}
