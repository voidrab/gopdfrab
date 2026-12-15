package gopdfrab

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBuildInvoiceXMLRoundTrip(t *testing.T) {
	for _, file := range []string{
		"internal/einvoice/testdata/standard.xml",
		"internal/einvoice/testdata/xrechnung.xml",
		"internal/einvoice/testdata/reverse-charge.xml",
	} {
		t.Run(file, func(t *testing.T) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			c, err := ReadInvoiceXML(src)
			if err != nil {
				t.Fatal(err)
			}
			out, err := BuildInvoiceXML(c, "")
			if err != nil {
				t.Fatal(err)
			}
			res, err := VerifyInvoiceXML(out)
			if err != nil || !res.Valid || !res.RulesChecked {
				t.Fatalf("built XML: %v %+v", err, res)
			}
			again, err := BuildInvoiceXML(res.Data, "")
			if err != nil || !bytes.Equal(out, again) {
				t.Errorf("building twice differs: %v", err)
			}
		})
	}
}

func TestBuildInvoiceXMLGuideline(t *testing.T) {
	src, err := os.ReadFile("internal/einvoice/testdata/standard.xml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadInvoiceXML(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		guideline string
		profile   InvoiceProfile
	}{
		{InvoiceGuidelineEN16931, InvoiceEN16931},
		{InvoiceGuidelineXRechnung, InvoiceXRechnung},
		{InvoiceGuidelineFacturXBasic, InvoiceBasic},
		{InvoiceGuidelineFacturXExtended, InvoiceExtended},
		{"", InvoiceEN16931},
	} {
		out, err := BuildInvoiceXML(c, tt.guideline)
		if err != nil {
			t.Errorf("%q: %v", tt.guideline, err)
			continue
		}
		res, err := VerifyInvoiceXML(out)
		if err != nil || res.Profile != tt.profile {
			t.Errorf("%q: profile %q, err %v, want %q", tt.guideline, res.Profile, err, tt.profile)
		}
	}
}

func TestBuildInvoiceXMLRefuses(t *testing.T) {
	ubl, err := os.ReadFile("internal/einvoice/testdata/ubl-standard.xml")
	if err != nil {
		t.Fatal(err)
	}
	u, err := ReadInvoiceXML(ubl)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]*InvoiceData{"nil": nil, "UBL": u} {
		if _, err := BuildInvoiceXML(data, ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCompleteInvoice(t *testing.T) {
	q, _ := NewInvoiceAmount("3")
	p, _ := NewInvoiceAmount("9.99")
	r, _ := NewInvoiceAmount("19")
	inv := &InvoiceData{Lines: []InvoiceLine{{Quantity: q, NetPrice: p, VATCategory: "S", VATRate: r}}}
	if err := CompleteInvoice(inv); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"line": "29.97", "total": "29.97", "tax": "5.69", "grand": "35.66", "due": "35.66",
	}
	got := map[string]string{
		"line": inv.Lines[0].NetAmount.String(), "total": inv.Totals.TaxBasis.String(),
		"tax": inv.Totals.TaxTotal.String(), "grand": inv.Totals.GrandTotal.String(), "due": inv.Totals.DuePayable.String(),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if len(inv.VAT) != 1 || inv.VAT[0].Category != "S" {
		t.Errorf("VAT breakdown %+v", inv.VAT)
	}

	bad := &InvoiceData{Lines: []InvoiceLine{{Quantity: InvoiceAmount{Text: "x"}}}}
	if err := CompleteInvoice(bad); err == nil {
		t.Error("an unreadable amount completed")
	}
	if err := CompleteInvoice(nil); err == nil {
		t.Error("nil completed")
	}
}

func TestNewInvoiceAmountAndDate(t *testing.T) {
	for in, ok := range map[string]bool{"19.00": true, "-0.5": true, "7": true, "": false, "1,5": false, "abc": false, "1e3": false} {
		a, err := NewInvoiceAmount(in)
		if (err == nil) != ok || (ok && (!a.Set || a.Text != in)) {
			t.Errorf("NewInvoiceAmount(%q) = %+v, %v", in, a, err)
		}
	}
	d := NewInvoiceDate(time.Date(2026, 12, 10, 23, 30, 0, 0, time.FixedZone("x", 7200)))
	if d.Text != "20261210" || d.Format != "102" || !d.Set || d.String() != "2026-12-10" || strings.Contains(d.Time.String(), "x") {
		t.Errorf("date %+v", d)
	}
}
