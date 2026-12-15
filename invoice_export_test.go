package gopdfrab

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func exportInvoices(t *testing.T, names ...string) []*InvoiceData {
	t.Helper()
	var out []*InvoiceData
	for _, n := range names {
		data, err := os.ReadFile("internal/einvoice/testdata/" + n)
		if err != nil {
			t.Fatal(err)
		}
		c, err := ReadInvoiceXML(data)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

func TestInvoiceJSON(t *testing.T) {
	// A CII and a UBL invoice of one content give the same JSON.
	cii := exportInvoices(t, "standard.xml")[0]
	ubl := exportInvoices(t, "ubl-standard.xml")[0]
	a, err := InvoiceJSON(cii)
	if err != nil {
		t.Fatal(err)
	}
	b, err := InvoiceJSON(ubl)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(a, &doc); err != nil || doc["number"] != "RAB-2026-0042" || a[len(a)-1] != '\n' {
		t.Errorf("JSON %v: %s", err, a)
	}
	if !bytes.Equal(a, b) {
		t.Errorf("CII and UBL JSON differ:\n%s\n%s", a, b)
	}
	if _, err := InvoiceJSON(nil); err == nil {
		t.Error("nil exported")
	}
}

func TestWriteInvoiceCSV(t *testing.T) {
	data := exportInvoices(t, "standard.xml", "ubl-xrechnung.xml")
	var b bytes.Buffer
	if err := WriteInvoiceCSV(&b, data, InvoiceCSVOptions{}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "number;issueDate;") || !strings.HasPrefix(lines[1], "RAB-2026-0042;2026-12-10;") {
		t.Errorf("CSV:\n%s", b.String())
	}
	b.Reset()
	if err := WriteInvoiceCSV(&b, data, InvoiceCSVOptions{Lines: true, DecimalPoint: true, Separator: ','}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), ",lineId,lineName,") {
		t.Errorf("lines CSV:\n%s", b.String())
	}
	if err := WriteInvoiceCSV(&b, []*InvoiceData{nil}, InvoiceCSVOptions{}); err == nil {
		t.Error("nil invoice exported")
	}
}

func TestWriteInvoiceDATEV(t *testing.T) {
	var b bytes.Buffer
	o := InvoiceDATEVOptions{ConsultantNumber: 1001, ClientNumber: 20001}
	if err := WriteInvoiceDATEV(&b, exportInvoices(t, "standard.xml"), o); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(), `"EXTF";700;21;"Buchungsstapel";13;`) {
		t.Errorf("DATEV header: %.80s", b.String())
	}
	err := WriteInvoiceDATEV(&b, exportInvoices(t, "reverse-charge.xml"), o)
	if !errors.Is(err, ErrInvoiceBUKeyRequired) {
		t.Errorf("reverse charge without a BU key: %v", err)
	}
}
