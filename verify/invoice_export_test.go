package verify

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestInvoiceExport(t *testing.T) {
	src, err := os.ReadFile("../internal/einvoice/testdata/ubl-standard.xml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadInvoiceXML(src)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := InvoiceJSON(c); err != nil || !strings.Contains(string(b), `"number": "RAB-2026-0042"`) {
		t.Errorf("InvoiceJSON: %v\n%s", err, b)
	}
	var b bytes.Buffer
	if err := WriteInvoiceCSV(&b, []*InvoiceData{c}, InvoiceCSVOptions{}); err != nil || !strings.Contains(b.String(), "RAB-2026-0042") {
		t.Errorf("WriteInvoiceCSV: %v\n%s", err, b.String())
	}
	b.Reset()
	if err := WriteInvoiceDATEV(&b, []*InvoiceData{c}, InvoiceDATEVOptions{ConsultantNumber: 1, ClientNumber: 2}); err != nil || b.Len() == 0 {
		t.Errorf("WriteInvoiceDATEV: %v", err)
	}
}
