package invoiceexport

import (
	"bytes"
	"encoding/csv"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func load(t *testing.T, name string) *einvoice.Content {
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

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs:\n%s\nwant:\n%s", name, got, want)
	}
}

func TestJSON(t *testing.T) {
	for _, name := range []string{"standard", "xrechnung", "reverse-charge", "not-subject"} {
		t.Run(name, func(t *testing.T) {
			b, err := JSON(load(t, name))
			if err != nil {
				t.Fatal(err)
			}
			golden(t, name+".json", b)
		})
	}
	if _, err := JSON(nil); err == nil {
		t.Error("JSON(nil) succeeded")
	}
}

func TestCSV(t *testing.T) {
	all := []*einvoice.Content{load(t, "standard"), load(t, "xrechnung"), load(t, "reverse-charge"), load(t, "not-subject")}
	tests := []struct {
		name string
		o    CSVOptions
	}{
		{"csv-default", CSVOptions{}},
		{"csv-point-comma", CSVOptions{Separator: ',', DecimalPoint: true}},
		{"csv-lines", CSVOptions{Lines: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := CSV(all, &b, tt.o); err != nil {
				t.Fatal(err)
			}
			golden(t, tt.name+".csv", b.Bytes())
		})
	}
	if err := CSV([]*einvoice.Content{nil}, &bytes.Buffer{}, CSVOptions{}); err == nil {
		t.Error("CSV with a nil invoice succeeded")
	}
	if err := CSV([]*einvoice.Content{nil}, &bytes.Buffer{}, CSVOptions{Lines: true}); err == nil {
		t.Error("CSV lines with a nil invoice succeeded")
	}
	if err := CSV(all, failWriter{}, CSVOptions{}); err == nil {
		t.Error("CSV to a failing writer succeeded")
	}
	// csv.Writer buffers, so a write error shows only once the buffer is
	// full: repeat the invoices until it is, per invoice and per line.
	var many []*einvoice.Content
	for range 40 {
		many = append(many, all...)
	}
	for _, o := range []CSVOptions{{}, {Lines: true}} {
		if err := CSV(many, failWriter{}, o); err == nil {
			t.Errorf("CSV %+v of many invoices to a failing writer succeeded", o)
		}
	}
	// A quote is no separator: the writer refuses the header.
	if err := CSV(all, &bytes.Buffer{}, CSVOptions{Separator: '"'}); err == nil {
		t.Error("CSV with a quote as separator succeeded")
	}
	if err := CSV(all, &limitWriter{n: 1 << 20}, CSVOptions{}); err != nil {
		t.Errorf("CSV to a roomy writer: %v", err)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("full") }

// limitWriter fails once n bytes are written.
type limitWriter struct{ n int }

func (w *limitWriter) Write(p []byte) (int, error) {
	if len(p) > w.n {
		return 0, errors.New("full")
	}
	w.n -= len(p)
	return len(p), nil
}

var created = time.Date(2026, 12, 15, 9, 30, 15, 123e6, time.UTC)

func TestDATEV(t *testing.T) {
	base := DATEVOptions{ConsultantNumber: 1234567, ClientNumber: 12345, Label: "Eingangsrechnungen", Created: created}
	withAE := base
	withAE.CategoryBUKeys = map[string]int{"AE": 94}
	custom := base
	custom.ExpenseAccounts = map[string]int{"19": 3400, "7": 3300}
	custom.BUKeys = map[string]int{"7": 28}
	custom.CreditorAccount = 70100
	custom.AccountLength = 5
	custom.SKR = "04"
	custom.FiscalYearStart = time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		files   []string
		o       DATEVOptions
		golden  string
		wantErr error
	}{
		{"standard", []string{"standard"}, base, "datev-standard.csv", nil},
		{"xrechnung and not-subject", []string{"xrechnung", "not-subject"}, base, "datev-mixed.csv", nil},
		{"reverse charge with a key", []string{"reverse-charge"}, withAE, "datev-reverse-charge.csv", nil},
		{"custom accounts", []string{"standard"}, custom, "datev-custom.csv", nil},
		{"reverse charge without a key", []string{"reverse-charge"}, base, "", ErrBUKeyRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cs []*einvoice.Content
			for _, f := range tt.files {
				cs = append(cs, load(t, f))
			}
			var b bytes.Buffer
			err := DATEV(cs, &b, tt.o)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if tt.golden != "" {
				golden(t, tt.golden, b.Bytes())
			}
		})
	}
}

// TestDATEVExpenseAccountOfCategory books a reverse-charge breakdown to the
// account configured for its VAT category.
func TestDATEVExpenseAccountOfCategory(t *testing.T) {
	o := DATEVOptions{Created: created, CategoryBUKeys: map[string]int{"AE": 94}, ExpenseAccounts: map[string]int{"AE": 3100}}
	var b bytes.Buffer
	if err := DATEV([]*einvoice.Content{load(t, "reverse-charge")}, &b, o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), ";3100;") {
		t.Errorf("account 3100 not booked:\n%s", b.String())
	}
}

// TestISODate covers the year-month format 610 beside the full date.
func TestISODate(t *testing.T) {
	d := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		d    einvoice.Date
		want string
	}{
		{einvoice.Date{}, ""},
		{einvoice.Date{Set: true, Format: "102", Time: d}, "2026-12-15"},
		{einvoice.Date{Set: true, Format: "610", Time: d}, "2026-12"},
	} {
		if got := isoDate(tt.d); got != tt.want {
			t.Errorf("isoDate(%+v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestDATEVErrors(t *testing.T) {
	std := func() *einvoice.Content { return load(t, "standard") }
	noDate := std()
	noDate.IssueDate = einvoice.Date{}
	noVAT := std()
	noVAT.VAT = nil
	unreadable := std()
	unreadable.VAT[0].Tax = einvoice.Amount{}
	euro := std()
	usd := std()
	usd.Currency = "USD"
	odd := std()
	odd.VAT[0].Rate = mustAmount(t, "5.5")
	tests := []struct {
		name string
		cs   []*einvoice.Content
		want string
	}{
		{"none", nil, "no invoices"},
		{"nil", []*einvoice.Content{nil}, "no invoice content"},
		{"no date", []*einvoice.Content{noDate}, "no issue date"},
		{"no breakdown", []*einvoice.Content{noVAT}, "no VAT breakdown"},
		{"unreadable", []*einvoice.Content{unreadable}, "readable amounts"},
		{"currencies", []*einvoice.Content{euro, usd}, "is in"},
		{"unkeyed rate", []*einvoice.Content{odd}, "BUKeys"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := DATEV(tt.cs, &bytes.Buffer{}, DATEVOptions{Created: created})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one containing %q", err, tt.want)
			}
		})
	}
	if err := DATEV([]*einvoice.Content{std()}, failWriter{}, DATEVOptions{}); err == nil {
		t.Error("DATEV to a failing writer succeeded")
	}
}

// TestDATEVBookings covers the signs, zero amounts and text limits that the
// testdata invoices do not reach.
func TestDATEVBookings(t *testing.T) {
	c := load(t, "xrechnung")
	c.TypeCode = "381"
	c.ID = "ÄÖ \"x\"/é€ " + strings.Repeat("9", 40)
	c.Seller.Name = strings.Repeat("ü", 70) + "\nZ"
	c.VAT = append(c.VAT, c.VAT[0], c.VAT[0])
	c.VAT[1].Basis = mustAmount(t, "0.00")
	c.VAT[1].Tax = mustAmount(t, "0.00")
	c.VAT[2].Basis = mustAmount(t, "-10.00")
	c.VAT[2].Tax = mustAmount(t, "-1.90")
	var b bytes.Buffer
	if err := DATEV([]*einvoice.Content{c}, &b, DATEVOptions{Created: created}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(b.String(), "\r\n"), "\r\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want header, columns and two bookings:\n%q", len(lines), lines)
	}
	f := strings.Split(lines[2], ";")
	if f[0] != "142,80" || f[1] != `"H"` {
		t.Errorf("credit note booking = %v", f[:2])
	}
	f = strings.Split(lines[3], ";")
	if f[0] != "11,90" || f[1] != `"S"` {
		t.Errorf("negative credit note booking = %v", f[:2])
	}
	if want := `;"` + strings.Repeat("\xfc", 60) + `"`; !strings.HasSuffix(lines[2], want) {
		t.Errorf("seller name not cut to 60 characters: %q", lines[2])
	}
	if !strings.Contains(lines[2], `;"-- -x-/-- `+strings.Repeat("9", 26)+`";`) {
		t.Errorf("Belegfeld 1 not cleaned and cut to 36 characters: %q", lines[2])
	}
}

func mustAmount(t *testing.T, s string) einvoice.Amount {
	t.Helper()
	// An Amount can only be made by reading; borrow one from a minimal invoice.
	xml := `<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"><rsm:SupplyChainTradeTransaction><ram:ApplicableHeaderTradeSettlement><ram:SpecifiedTradeSettlementHeaderMonetarySummation><ram:GrandTotalAmount>` + s + `</ram:GrandTotalAmount></ram:SpecifiedTradeSettlementHeaderMonetarySummation></ram:ApplicableHeaderTradeSettlement></rsm:SupplyChainTradeTransaction></rsm:CrossIndustryInvoice>`
	c, err := einvoice.Read([]byte(xml))
	if err != nil || !c.Totals.GrandTotal.Set {
		t.Fatalf("amount %q: %v", s, err)
	}
	return c.Totals.GrandTotal
}

func TestRateKey(t *testing.T) {
	for in, want := range map[string]string{"19": "19", "19.00": "19", "7.0": "7", "5.5": "5.5", "0": "0", "0.00": "0", "x": "x"} {
		if got := rateKey(mustRate(t, in)); got != want {
			t.Errorf("rateKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func mustRate(t *testing.T, s string) einvoice.Amount {
	t.Helper()
	if s == "x" {
		return einvoice.Amount{Text: " x "}
	}
	return mustAmount(t, s)
}

func TestEncodeCP1252(t *testing.T) {
	tests := []struct{ in, want string }{
		{"abc", "abc"},
		{"Müller ß", "M\xfcller \xdf"},
		{"€ „“ – …", "\x80 \x84\x93 \x96 \x85"},
		{"Ł日😀", "???"},
		{"\u0081", "?"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := string(encodeCP1252(tt.in)); got != tt.want {
			t.Errorf("encodeCP1252(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBelegfeldAndQuote(t *testing.T) {
	if got := belegfeld("RE 2026/1_a:ü"); got != "RE 2026/1-a--" {
		t.Errorf("belegfeld = %q", got)
	}
	if got := truncate("äöü", 2); got != "äö" {
		t.Errorf("truncate = %q", got)
	}
	if got := quote("a\"b\r\nc"); got != `"a""b c"` {
		t.Errorf("quote = %q", got)
	}
}

func TestTextCell(t *testing.T) {
	for in, want := range map[string]string{
		"":            "",
		"RE-1":        "RE-1",
		"=1+1":        "'=1+1",
		"+49 30":      "'+49 30",
		"-cmd":        "'-cmd",
		"@SUM(A1)":    "'@SUM(A1)",
		"\tx":         "'\tx",
		"\rx":         "'\rx",
		"a=b":         "a=b",
		" =1":         " =1",
		"Müller GmbH": "Müller GmbH",
	} {
		if got := textCell(in); got != want {
			t.Errorf("textCell(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCSVFormulaInjection pins that text a spreadsheet would run as a formula
// is defused, in the invoice and the line columns, and that amounts and dates
// stay numeric-looking, a negative amount included.
func TestCSVFormulaInjection(t *testing.T) {
	c := load(t, "standard")
	c.ID = "=HYPERLINK(\"http://evil\")"
	c.Seller.Name = "+Seller"
	c.Seller.VATID = "-DE1"
	c.Buyer.Name = "@Buyer"
	c.BuyerRef = "\tref"
	c.Payments = []einvoice.PaymentMeans{{IBAN: "=IBAN"}}
	c.Totals.DuePayable = mustAmount(t, "-5.00")
	c.Totals.GrandTotal = mustAmount(t, "+7.50")
	c.Lines = []einvoice.Line{{ID: "=1", Name: "-Item", Unit: "@x", VATCategory: "S", NetPrice: mustAmount(t, "-2.00"), Quantity: mustAmount(t, "-1")}}

	var b bytes.Buffer
	if err := CSV([]*einvoice.Content{c}, &b, CSVOptions{Lines: true}); err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(&b)
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	head, row := rows[0], rows[1]
	col := func(name string) string {
		for i, h := range head {
			if h == name {
				return row[i]
			}
		}
		t.Fatalf("no column %s", name)
		return ""
	}
	for name, want := range map[string]string{
		"number": "'=HYPERLINK(\"http://evil\")", "sellerName": "'+Seller", "sellerVatId": "'-DE1", "buyerName": "'@Buyer",
		"buyerReference": "'\tref", "iban": "'=IBAN", "lineId": "'=1", "lineName": "'-Item", "unitCode": "'@x",
		"amountDue": "-5,00", "grossTotal": "+7,50", "netPrice": "-2,00", "quantity": "-1", "issueDate": "2026-12-10",
	} {
		if got := col(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
