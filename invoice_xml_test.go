package gopdfrab

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestVerifyInvoiceXML(t *testing.T) {
	tests := []struct {
		file    string
		profile InvoiceProfile
		checked bool
		valid   bool
	}{
		{"testdata/invoice/factur-x-en16931.xml", InvoiceEN16931, true, true},
		{"internal/einvoice/testdata/xrechnung.xml", InvoiceXRechnung, true, true},
		{"internal/einvoice/testdata/ubl-standard.xml", InvoiceEN16931, true, true},
		{"internal/einvoice/testdata/ubl-xrechnung.xml", InvoiceXRechnung, true, true},
		{"internal/einvoice/testdata/ubl-reverse-charge.xml", InvoiceEN16931, true, true},
		{"internal/einvoice/testdata/ubl-not-subject.xml", InvoiceEN16931, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			data, err := os.ReadFile(tt.file)
			if err != nil {
				t.Fatal(err)
			}
			res, err := VerifyInvoiceXML(data)
			if err != nil {
				t.Fatal(err)
			}
			if res.Valid != tt.valid || res.RulesChecked != tt.checked || res.Profile != tt.profile {
				t.Errorf("valid=%v checked=%v profile=%q, want %v %v %q; rules %v",
					res.Valid, res.RulesChecked, res.Profile, tt.valid, tt.checked, tt.profile, res.Rules)
			}
			if res.Data == nil || res.Data.ID == "" || res.Guideline == "" || res.Guideline != res.Data.Guideline {
				t.Errorf("data %+v, guideline %q", res.Data, res.Guideline)
			}
			c, err := ReadInvoiceXML(data)
			if err != nil || c.ID != res.Data.ID {
				t.Errorf("ReadInvoiceXML: %v, %+v", err, c)
			}
		})
	}
}

// TestVerifyInvoiceXMLRules pins that a standalone invoice is
// judged by the rules an embedded one is.
func TestVerifyInvoiceXMLRules(t *testing.T) {
	data, err := os.ReadFile("testdata/invoice/factur-x-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(string(data), "<ram:DuePayableAmount>", "<ram:DuePayableAmount>1", 1)
	res, err := VerifyInvoiceXML([]byte(broken))
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || len(res.Rules) == 0 {
		t.Fatalf("a broken total passed: %+v", res)
	}
	for _, r := range res.Rules {
		if r.Code == "" || r.Message == "" {
			t.Errorf("rule without code or message: %+v", r)
		}
	}
}

func TestInvoiceXMLErrors(t *testing.T) {
	for name, in := range map[string]string{
		"empty":     "",
		"text":      "not xml at all",
		"truncated": "<a><b>",
		"other xml": `<html xmlns="http://www.w3.org/1999/xhtml"><body/></html>`,
		"ubl other": `<Order xmlns="urn:oasis:names:specification:ubl:schema:xsd:Order-2"/>`,
	} {
		if _, err := VerifyInvoiceXML([]byte(in)); !errors.Is(err, ErrInvalidInvoice) {
			t.Errorf("%s: VerifyInvoiceXML err %v, want ErrInvalidInvoice", name, err)
		}
		if _, err := ReadInvoiceXML([]byte(in)); !errors.Is(err, ErrInvalidInvoice) {
			t.Errorf("%s: ReadInvoiceXML err %v, want ErrInvalidInvoice", name, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := VerifyInvoiceXMLContext(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled context: %v", err)
	}
}

func TestInvoiceDataStrings(t *testing.T) {
	data, err := os.ReadFile("internal/einvoice/testdata/standard.xml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadInvoiceXML(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.IssueDate.String(); got != "2026-12-10" {
		t.Errorf("date %q", got)
	}
	if got := c.Totals.DuePayable.String(); got != "250.00" {
		t.Errorf("amount %q", got)
	}
}

func TestRenderInvoiceHTML(t *testing.T) {
	data, err := os.ReadFile("internal/einvoice/testdata/standard.xml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadInvoiceXML(data)
	if err != nil {
		t.Fatal(err)
	}
	for lang, want := range map[string]string{"de": "Rechnung RAB-2026-0042", "en": "Commercial invoice RAB-2026-0042"} {
		out, err := RenderInvoiceHTML(c, lang)
		if err != nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: %v\n%s", lang, err, out)
		}
	}
	if _, err := RenderInvoiceHTML(c, "fr"); !errors.Is(err, ErrInvoiceLanguage) {
		t.Errorf("fr: %v", err)
	}
}

// TestVerifyInvoiceXMLUBL pins that a UBL invoice is judged as its CII twin
// is, by the guideline it names.
func TestVerifyInvoiceXMLUBL(t *testing.T) {
	const peppol = "urn:cen.eu:en16931:2017#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0"
	read := func(t *testing.T, name string) string {
		t.Helper()
		data, err := os.ReadFile("internal/einvoice/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	standard := read(t, "ubl-standard.xml")
	tests := []struct {
		name      string
		xml       string
		profile   InvoiceProfile
		checked   bool
		wantValid bool
		wantRule  string
	}{
		{"en16931", standard, InvoiceEN16931, true, true, ""},
		{"peppol", strings.Replace(standard, "<cbc:CustomizationID>urn:cen.eu:en16931:2017</cbc:CustomizationID>",
			"<cbc:CustomizationID>"+peppol+"</cbc:CustomizationID>", 1), InvoiceEN16931, true, true, ""},
		{"unknown guideline", strings.Replace(standard, "<cbc:CustomizationID>urn:cen.eu:en16931:2017</cbc:CustomizationID>",
			"<cbc:CustomizationID>urn:example:other</cbc:CustomizationID>", 1), "", false, true, ""},
		{"broken total", strings.Replace(standard, "<cbc:PayableAmount currencyID=\"EUR\">", "<cbc:PayableAmount currencyID=\"EUR\">1", 1),
			InvoiceEN16931, true, false, "BR-CO-16"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := VerifyInvoiceXML([]byte(tt.xml))
			if err != nil {
				t.Fatal(err)
			}
			if res.Valid != tt.wantValid || res.RulesChecked != tt.checked || res.Profile != tt.profile || res.Data.Syntax != InvoiceSyntaxUBL {
				t.Fatalf("valid=%v checked=%v profile=%q syntax=%v; rules %v", res.Valid, res.RulesChecked, res.Profile, res.Data.Syntax, res.Rules)
			}
			if res.Flavor != 0 {
				t.Errorf("flavor %v for UBL", res.Flavor)
			}
			found := tt.wantRule == ""
			for _, r := range res.Rules {
				found = found || r.Code == tt.wantRule
			}
			if !found {
				t.Errorf("rule %s not reported: %v", tt.wantRule, res.Rules)
			}
		})
	}
}

// TestRenderUBLInvoice pins that a UBL invoice has the readable view.
func TestRenderUBLInvoice(t *testing.T) {
	data, err := os.ReadFile("internal/einvoice/testdata/ubl-standard.xml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadInvoiceXML(data)
	if err != nil {
		t.Fatal(err)
	}
	out, err := RenderInvoiceHTML(c, "en")
	if err != nil || !strings.Contains(string(out), "Commercial invoice RAB-2026-0042") {
		t.Errorf("%v\n%s", err, out)
	}
}
