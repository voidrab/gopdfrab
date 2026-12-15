package einvoice

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestReadRejectsWhatIsNotAnInvoice(t *testing.T) {
	deep := strings.Repeat("<a>", maxDepth+1) + strings.Repeat("</a>", maxDepth+1)
	for name, doc := range map[string]string{
		"malformed":  "<CrossIndustryInvoice><a></CrossIndustryInvoice>",
		"too deep":   deep,
		"no root":    "<!-- nothing but a comment -->",
		"other root": "<Order/>",
	} {
		if _, err := Read([]byte(doc)); !errors.Is(err, errNotXML) {
			t.Errorf("%s: err %v, want errNotXML", name, err)
		}
	}
}

func TestReadDeclaredCharset(t *testing.T) {
	doc := `<?xml version="1.0" encoding="ISO-8859-1"?><CrossIndustryInvoice><ExchangedDocument><ID>R-1</ID><IncludedNote><Content>Danke</Content></IncludedNote><IncludedNote/></ExchangedDocument>` +
		`<SupplyChainTradeTransaction><ApplicableHeaderTradeAgreement><SellerTradeParty><GlobalID schemeID="0088">4000001000005</GlobalID></SellerTradeParty></ApplicableHeaderTradeAgreement></SupplyChainTradeTransaction></CrossIndustryInvoice>`
	c, err := Read([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != "R-1" || c.Syntax != CII || strings.Join(c.Notes, "|") != "Danke" || strings.Join(c.Seller.IDs, "|") != "4000001000005" {
		t.Errorf("read %+v", c)
	}
}

func TestReadZUGFeRD1(t *testing.T) {
	doc := `<rsm:CrossIndustryDocument xmlns:rsm="urn:ferd:CrossIndustryDocument:invoice:1p0" xmlns:ram="x">
  <rsm:HeaderExchangedDocument><ram:ID>ZF1-7</ram:ID></rsm:HeaderExchangedDocument>
  <rsm:SpecifiedSupplyChainTradeTransaction>
    <ram:ApplicableSupplyChainTradeSettlement>
      <ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>
      <ram:SpecifiedTradeSettlementMonetarySummation>
        <ram:GrandTotalAmount>11.90</ram:GrandTotalAmount>
      </ram:SpecifiedTradeSettlementMonetarySummation>
    </ram:ApplicableSupplyChainTradeSettlement>
  </rsm:SpecifiedSupplyChainTradeTransaction>
</rsm:CrossIndustryDocument>`
	c, err := Read([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if c.Syntax != ZUGFeRD1 || c.ID != "ZF1-7" || c.Currency != "EUR" || c.Totals.GrandTotal.String() != "11.90" {
		t.Errorf("read %+v", c)
	}
}

func TestReadPrecedingInvoices(t *testing.T) {
	doc := apply(t, fixture(t, standard), []mut{one("<ram:SpecifiedTradePaymentTerms>",
		`<ram:InvoiceReferencedDocument><ram:IssuerAssignedID>RAB-2026-0001</ram:IssuerAssignedID></ram:InvoiceReferencedDocument>
		<ram:InvoiceReferencedDocument><ram:IssuerAssignedID/></ram:InvoiceReferencedDocument>
		<ram:SpecifiedTradePaymentTerms>`)})
	c, err := Read([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.PrecedingRefs, ",") != "RAB-2026-0001," {
		t.Errorf("preceding invoices %q", c.PrecedingRefs)
	}
}

func TestDateString(t *testing.T) {
	d := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		d    Date
		want string
	}{
		{Date{Text: "garbled"}, "garbled"},
		{Date{Set: true, Format: "102", Time: d}, "2026-12-15"},
		{Date{Set: true, Format: "610", Time: d}, "2026-12"},
	} {
		if got := tt.d.String(); got != tt.want {
			t.Errorf("%+v.String() = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestParseDate(t *testing.T) {
	for _, tc := range []struct {
		text, format string
		want         string // the date read, or "" when none
	}{
		{"20261210", "102", "2026-12-10"},
		{"20261210", "", "2026-12-10"},
		{"202612", "610", "2026-12-01"},
		{"202650", "616", ""},
		{"20261210", "203", ""},
		{"2026-12-10", "102", ""},
		{"", "102", ""},
	} {
		d := parseDate(tc.text, tc.format)
		got := ""
		if d.Set {
			got = d.Time.Format("2006-01-02")
		}
		if got != tc.want || d.Text != tc.text || d.Format != tc.format {
			t.Errorf("parseDate(%q, %q) = %q, want %q", tc.text, tc.format, got, tc.want)
		}
	}
}

func TestAmount(t *testing.T) {
	for _, tc := range []struct {
		text     string
		set      bool
		str      string
		decimals int
	}{
		{"12.50", true, "12.50", 2},
		{" -3 ", true, "-3.00", 0},
		{"+0.125", true, "0.13", 3},
		{"1e3", false, "1e3", 0},
		{"1.2.3", false, "1.2.3", 3},
		{"--1", false, "--1", 0},
		{".", false, ".", 0},
		{"", false, "", 0},
		{strings.Repeat("1", 65), false, strings.Repeat("1", 65), 0},
	} {
		a := parseAmount(tc.text)
		if a.Set != tc.set || a.String() != tc.str || a.Decimals() != tc.decimals {
			t.Errorf("parseAmount(%q): set %v %q %d decimals, want %v %q %d",
				tc.text, a.Set, a.String(), a.Decimals(), tc.set, tc.str, tc.decimals)
		}
	}
}

func TestRound2HalfAwayFromZero(t *testing.T) {
	for in, want := range map[[2]int64]string{{1, 8}: "0.13", {-1, 8}: "-0.13", {-1, 1000}: "0.00", {-3, 200}: "-0.02"} {
		if got := round2(big.NewRat(in[0], in[1])).FloatString(2); got != want {
			t.Errorf("round2(%d/%d) = %s, want %s", in[0], in[1], got, want)
		}
	}
}

func TestNumBeyondTwelveDecimals(t *testing.T) {
	if got := num(big.NewRat(1, 3)); got != "0.333333333333" {
		t.Errorf("num(1/3) = %q", got)
	}
	if got := num(big.NewRat(1, 8)); got != "0.125" {
		t.Errorf("num(1/8) = %q", got)
	}
}
