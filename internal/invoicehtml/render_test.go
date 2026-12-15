package invoicehtml

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func readInvoice(t *testing.T, name string) *einvoice.Content {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "einvoice", "testdata", name+".xml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := einvoice.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRenderGolden(t *testing.T) {
	for _, name := range []string{"standard", "xrechnung", "reverse-charge", "not-subject"} {
		for _, lang := range []string{"de", "en"} {
			t.Run(name+"."+lang, func(t *testing.T) {
				got, err := Render(readInvoice(t, name), lang)
				if err != nil {
					t.Fatal(err)
				}
				golden := filepath.Join("testdata", name+"."+lang+".html")
				if *update {
					if err := os.WriteFile(golden, got, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("%v (run go test -update)", err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("%s differs from the output; run go test -update and review the diff", golden)
				}
			})
		}
	}
}

func TestRenderContent(t *testing.T) {
	tests := []struct {
		name, lang string
		want       []string
	}{
		{"standard", "de", []string{`<html lang="de">`, "Rechnung RAB-2026-0042", "2026-12-10", "Stück", "10 <abbr", "DE02120300000000202051", "SEPA-Überweisung", "&nbsp;€"}},
		{"standard", "en", []string{`<html lang="en">`, "Commercial invoice RAB-2026-0042", "piece", "SEPA credit transfer", "€"}},
		{"xrechnung", "de", []string{"Käuferreferenz / Leitweg-ID", "Zahlungsbedingungen", "Verkäufer", "Käufer"}},
	}
	for _, tt := range tests {
		got, err := Render(readInvoice(t, tt.name), tt.lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range tt.want {
			if !strings.Contains(string(got), w) {
				t.Errorf("%s/%s: output lacks %q", tt.name, tt.lang, w)
			}
		}
	}
}

// TestRenderSelfContained pins that a page loads and runs nothing.
func TestRenderSelfContained(t *testing.T) {
	for _, lang := range []string{"de", "en"} {
		got, err := Render(readInvoice(t, "xrechnung"), lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"<script", "<link", "<img", "<iframe", "src=", "href=", "http://", "https://", "@import", "url("} {
			if strings.Contains(strings.ToLower(string(got)), bad) {
				t.Errorf("%s: output contains %q", lang, bad)
			}
		}
	}
}

func TestRenderEscapes(t *testing.T) {
	c := readInvoice(t, "standard")
	evil := `<script>alert("x")</script> & "q"`
	c.ID, c.Seller.Name, c.Buyer.Address.City, c.Notes = evil, evil, evil, []string{evil}
	c.Lines[0].Name, c.Lines[0].Unit = evil, evil
	c.Payments[0].IBAN = evil
	got, err := Render(c, "en")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "<script>") || strings.Contains(string(got), `alert("x")`) {
		t.Error("a value was written unescaped")
	}
	if !strings.Contains(string(got), "&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; &amp; &#34;q&#34;") {
		t.Error("the escaped value is missing")
	}
}

func TestRenderErrors(t *testing.T) {
	c := readInvoice(t, "standard")
	for _, lang := range []string{"", "fr", "DE", "de-DE"} {
		if _, err := Render(c, lang); !errors.Is(err, ErrLanguage) {
			t.Errorf("language %q: err %v, want ErrLanguage", lang, err)
		}
	}
	if _, err := Render(nil, "de"); err == nil {
		t.Error("a nil invoice was rendered")
	}
}

func TestNumber(t *testing.T) {
	tests := []struct {
		in, lang string
		minDec   int
		want     string
	}{
		{"1234.56", "de", 2, "1.234,56"},
		{"1234.56", "en", 2, "1,234.56"},
		{"1234567.5", "de", 2, "1.234.567,50"},
		{"-1234.5", "en", 2, "-1,234.50"},
		{"0.05", "de", 2, "0,05"},
		{"10", "de", 0, "10"},
		{"10.000", "en", 0, "10"},
		{"2.50000", "en", 0, "2.5"},
		{"12.3456", "de", 2, "12,3456"},
		{"999", "en", 2, "999.00"},
		{"1000", "en", 0, "1,000"},
	}
	for _, tt := range tests {
		a := parse(t, tt.in)
		if got := number(a, tt.minDec, tt.lang); got != tt.want {
			t.Errorf("number(%q, %d, %s) = %q, want %q", tt.in, tt.minDec, tt.lang, got, tt.want)
		}
	}
	if got := number(einvoice.Amount{Text: "abc"}, 2, "de"); got != "abc" {
		t.Errorf("an unreadable amount is shown as %q", got)
	}
}

// parse reads an amount through a minimal invoice, as the model offers no
// constructor.
func parse(t *testing.T, s string) einvoice.Amount {
	t.Helper()
	const doc = `<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"><rsm:SupplyChainTradeTransaction><ram:ApplicableHeaderTradeSettlement><ram:SpecifiedTradeSettlementHeaderMonetarySummation><ram:GrandTotalAmount>`
	c, err := einvoice.Read([]byte(doc + s + `</ram:GrandTotalAmount></ram:SpecifiedTradeSettlementHeaderMonetarySummation></ram:ApplicableHeaderTradeSettlement></rsm:SupplyChainTradeTransaction></rsm:CrossIndustryInvoice>`))
	if err != nil {
		t.Fatal(err)
	}
	return c.Totals.GrandTotal
}
