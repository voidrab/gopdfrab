package einvoice

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files of the write tests")

// canon is c as JSON: every exported field, and so every term, but not the
// tree Read keeps for the rules.
func canon(t *testing.T, c *Content) string {
	t.Helper()
	b, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustRead(t *testing.T, data []byte) *Content {
	t.Helper()
	c, err := Read(data)
	if err != nil {
		t.Fatalf("Read: %v\n%s", err, data)
	}
	return c
}

func TestWriteCIIRoundTrip(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.xml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no test data: %v", err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want := mustRead(t, data)
			// A UBL invoice is written as CII: its content is the same.
			want.Syntax = CII
			out, err := WriteCII(want, "")
			if err != nil {
				t.Fatal(err)
			}
			got := mustRead(t, out)
			// The bytes of an attachment are not Content.
			for i := range want.Documents {
				want.Documents[i].Attachments = 0
			}
			if g, w := canon(t, got), canon(t, want); g != w {
				t.Errorf("read back differs from the original\n--- written ---\n%s\n--- got ---\n%s\n--- want ---\n%s", out, g, w)
			}
			if len(Rules(mustRead(t, data))) == 0 {
				if fs := Rules(got); len(fs) != 0 {
					t.Errorf("the original keeps every rule, the written invoice breaks %v", fs)
				}
			}
			again, err := WriteCII(got, "")
			if err != nil || !bytes.Equal(again, out) {
				t.Errorf("writing is not stable: %v\n%s", err, again)
			}
		})
	}
}

func TestWriteCIIGuideline(t *testing.T) {
	c := &Content{}
	for _, tc := range []struct{ arg, field, want string }{
		{"", "", GuidelineEN16931},
		{"", "urn:example", "urn:example"},
		{GuidelineXRechnung30, "urn:example", GuidelineXRechnung30},
	} {
		c.Guideline = tc.field
		out, err := WriteCII(c, tc.arg)
		if err != nil {
			t.Fatal(err)
		}
		if got := mustRead(t, out).Guideline; got != tc.want {
			t.Errorf("WriteCII(%q) with %q wrote %q, want %q", tc.arg, tc.field, got, tc.want)
		}
	}
	if c.Guideline != "urn:example" {
		t.Errorf("WriteCII changed the content: %q", c.Guideline)
	}
}

func TestWriteCIIErrors(t *testing.T) {
	if _, err := WriteCII(nil, ""); err == nil {
		t.Error("nil content written")
	}
	if _, err := WriteCII(&Content{Syntax: ZUGFeRD1}, ""); err == nil {
		t.Error("ZUGFeRD 1.0 content written")
	}
	for name, s := range map[string]string{"control": "a\x01b", "latin1": "caf\xe9", "FFFE": "a￾b"} {
		if _, err := WriteCII(&Content{ID: s}, ""); err == nil {
			t.Errorf("%s: text XML cannot carry was written", name)
		}
	}
}

func TestWriteCIIEscapes(t *testing.T) {
	c := &Content{ID: `A&B <1> "q" 'x' ` + "ä\U0001F407", Notes: []string{"line1\nline2\r\n\ttab"}}
	c.Seller = Party{Email: `a"b@x.example`, EmailScheme: `E"M`}
	out, err := WriteCII(c, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "<ram:ID>A&amp;B &lt;1&gt; \"q\" 'x' ä\U0001F407</ram:ID>") {
		t.Errorf("ID not escaped as expected:\n%s", out)
	}
	got := mustRead(t, out)
	if got.ID != c.ID || got.Notes[0] != "line1\nline2\r\n\ttab" || got.Seller.Email != c.Seller.Email || got.Seller.EmailScheme != `E"M` {
		t.Errorf("read back %+v", got)
	}
}

func TestWriteCIIOmitsEmpty(t *testing.T) {
	out, err := WriteCII(&Content{ID: "1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	const want = `<?xml version="1.0" encoding="UTF-8"?>
<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100" xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100">
  <rsm:ExchangedDocumentContext>
    <ram:GuidelineSpecifiedDocumentContextParameter>
      <ram:ID>urn:cen.eu:en16931:2017</ram:ID>
    </ram:GuidelineSpecifiedDocumentContextParameter>
  </rsm:ExchangedDocumentContext>
  <rsm:ExchangedDocument>
    <ram:ID>1</ram:ID>
  </rsm:ExchangedDocument>
  <rsm:SupplyChainTradeTransaction>
    <ram:ApplicableHeaderTradeAgreement/>
    <ram:ApplicableHeaderTradeDelivery/>
    <ram:ApplicableHeaderTradeSettlement>
    </ram:ApplicableHeaderTradeSettlement>
  </rsm:SupplyChainTradeTransaction>
</rsm:CrossIndustryInvoice>
`
	if string(out) != want {
		t.Errorf("got\n%s", out)
	}
}

func TestNewAmountAndDate(t *testing.T) {
	a, err := NewAmount(" 19.90 ")
	if err != nil || a.Text != "19.90" || !a.Set || a.Rat().FloatString(2) != "19.90" {
		t.Errorf("NewAmount = %+v, %v", a, err)
	}
	for _, s := range []string{"", "1e3", "1,5", "--1", "."} {
		if _, err := NewAmount(s); err == nil {
			t.Errorf("NewAmount(%q) succeeded", s)
		}
	}
	d := NewDate(time.Date(2026, 12, 5, 23, 59, 0, 0, time.FixedZone("x", 3600)))
	if d.Text != "20261205" || d.Format != "102" || !d.Set || d.Time.Day() != 5 {
		t.Errorf("NewDate = %+v", d)
	}
	if got := parseDate(d.Text, d.Format); got != d {
		t.Errorf("parseDate = %+v, NewDate = %+v", got, d)
	}
}

// amt is NewAmount for a literal.
func amt(t *testing.T, s string) Amount {
	t.Helper()
	a, err := NewAmount(s)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// builtInvoice is an invoice made only in Go: two lines at 19% and 7%,
// paid by SEPA credit transfer, to a public buyer with a Leitweg-ID.
func builtInvoice(t *testing.T) *Content {
	t.Helper()
	return &Content{
		ID:           "RE-2026-0042",
		TypeCode:     "380",
		IssueDate:    NewDate(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)),
		Currency:     "EUR",
		BuyerRef:     "04011000-12345-67",
		DeliveryDate: NewDate(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)),
		Notes:        []string{"Thank you for your order."},
		DueDate:      NewDate(time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC)),
		Seller: Party{
			Name: "Hopper Woodworks GmbH", LocalIDs: []string{"SUP-88"}, IDs: []string{"SUP-88"},
			VATID:   "DE999999999",
			Address: Address{Line1: "Burrow Lane 3", City: "Berlin", PostCode: "10115", Country: "DE"},
			Contact: Contact{Name: "Erika Hase", Phone: "+49 30 1234567", Email: "erika.hase@hopper.example"},
			Email:   "invoices@hopper.example", EmailScheme: "EM",
		},
		Buyer: Party{
			Name:    "Stadt Musterhausen",
			Address: Address{Line1: "Rathausplatz 1", City: "Musterhausen", PostCode: "12345", Country: "DE"},
			Email:   "rechnung@musterhausen.example", EmailScheme: "EM",
		},
		Payments:     []PaymentMeans{{TypeCode: "58", IBAN: "DE02120300000000202051"}},
		PaymentTerms: "Payable within 30 days.",
		Lines: []Line{
			{
				ID: "1", Name: "Rabbit hutch, oak", Quantity: amt(t, "3"), Unit: "H87", NetPrice: amt(t, "40.00"),
				VATType: "VAT", VATCategory: "S", VATRate: amt(t, "19"),
			},
			{
				ID: "2", Name: "Hay bale", Quantity: amt(t, "10"), Unit: "H87", NetPrice: amt(t, "4.50"),
				VATType: "VAT", VATCategory: "S", VATRate: amt(t, "7"),
			},
		},
	}
}

func TestBuiltInvoice(t *testing.T) {
	c := builtInvoice(t)
	if err := Complete(c); err != nil {
		t.Fatal(err)
	}
	tot := c.Totals
	for name, p := range map[string][2]string{
		"BT-106": {tot.LineTotal.Text, "165.00"}, "BT-109": {tot.TaxBasis.Text, "165.00"}, "BT-110": {tot.TaxTotal.Text, "25.95"},
		"BT-112": {tot.GrandTotal.Text, "190.95"}, "BT-115": {tot.DuePayable.Text, "190.95"},
		"line 1": {c.Lines[0].NetAmount.Text, "120.00"}, "line 2": {c.Lines[1].NetAmount.Text, "45.00"},
		"S 7 basis": {c.VAT[0].Basis.Text, "45.00"}, "S 7 tax": {c.VAT[0].Tax.Text, "3.15"},
		"S 19 basis": {c.VAT[1].Basis.Text, "120.00"}, "S 19 tax": {c.VAT[1].Tax.Text, "22.80"},
	} {
		if p[0] != p[1] {
			t.Errorf("%s = %q, want %q", name, p[0], p[1])
		}
	}

	for _, guideline := range []string{GuidelineEN16931, GuidelineXRechnung30} {
		out, err := WriteCII(c, guideline)
		if err != nil {
			t.Fatal(err)
		}
		if fs := Rules(mustRead(t, out)); len(fs) != 0 {
			t.Errorf("%s: the written invoice breaks %v", guideline, fs)
		}
		// Rules on the Content itself, which has no tree, agrees.
		d := *c
		d.Guideline = guideline
		if fs := Rules(&d); len(fs) != 0 {
			t.Errorf("%s: the Content breaks %v", guideline, fs)
		}
		if guideline != GuidelineXRechnung30 {
			continue
		}
		golden := filepath.Join("testdata", "built", "xrechnung.xml")
		if *updateGolden {
			if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(golden, out, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, want) {
			t.Errorf("the XML differs from %s (go test -run TestBuiltInvoice -update rewrites it)\n%s", golden, out)
		}
	}
}

func TestBuiltInvoiceBreaksRules(t *testing.T) {
	// A wrong total survives Complete, which never overwrites, and Rules
	// finds it in what was written.
	c := builtInvoice(t)
	c.Totals.GrandTotal = amt(t, "1.00")
	if err := Complete(c); err != nil {
		t.Fatal(err)
	}
	out, err := WriteCII(c, GuidelineEN16931)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ruleSet(Rules(mustRead(t, out))), " "); got != "BR-CO-15" {
		t.Errorf("rules broken: %q", got)
	}
}

func TestCompleteKeepsAndRounds(t *testing.T) {
	c := builtInvoice(t)
	// 3 x 0.333 / 2 = 0.4995 -> 0.50, plus a line charge of 0.10 less an
	// allowance of 0.05; the document has an allowance and a charge; BT-107
	// is set by hand, wrongly, and stays.
	c.Lines = c.Lines[:1]
	c.Lines[0].NetPrice, c.Lines[0].BaseQty = amt(t, "0.333"), amt(t, "2")
	c.Lines[0].Charges = []AllowanceCharge{{Charge: true, Amount: amt(t, "0.10")}}
	c.Lines[0].Allowances = []AllowanceCharge{{Amount: amt(t, "0.05")}}
	c.Allowances = []AllowanceCharge{{Amount: amt(t, "0.20"), VATCategory: "S", VATRate: amt(t, "19")}}
	c.Charges = []AllowanceCharge{{Charge: true, Amount: amt(t, "1.005"), VATCategory: "S", VATRate: amt(t, "19")}}
	c.Totals.AllowanceTotal = amt(t, "9.99")
	c.Totals.Prepaid, c.Totals.Rounding = amt(t, "0.50"), amt(t, "-0.01")
	if err := Complete(c); err != nil {
		t.Fatal(err)
	}
	// Line: 3 x 0.333 / 2 = 0.4995, + 0.10 - 0.05 = 0.5495, so 0.55.
	// BT-108: 1.005 rounds away from zero to 1.01. S 19: 0.55 + 1.01 - 0.20 =
	// 1.36, tax 0.2584 -> 0.26. BT-107 stays as set, and the totals follow it:
	// BT-109 = 0.55 - 9.99 + 1.01, BT-112 = BT-109 + 0.26, BT-115 = BT-112 - 0.50 - 0.01.
	for name, p := range map[string][2]string{
		"line": {c.Lines[0].NetAmount.Text, "0.55"}, "BT-106": {c.Totals.LineTotal.Text, "0.55"},
		"BT-107": {c.Totals.AllowanceTotal.Text, "9.99"}, "BT-108": {c.Totals.ChargeTotal.Text, "1.01"},
		"BT-116": {c.VAT[0].Basis.Text, "1.36"}, "BT-117": {c.VAT[0].Tax.Text, "0.26"},
		"BT-109": {c.Totals.TaxBasis.Text, "-8.43"}, "BT-110": {c.Totals.TaxTotal.Text, "0.26"},
		"BT-112": {c.Totals.GrandTotal.Text, "-8.17"}, "BT-115": {c.Totals.DuePayable.Text, "-8.68"},
	} {
		if p[0] != p[1] {
			t.Errorf("%s = %q, want %q", name, p[0], p[1])
		}
	}
	// Completing again changes nothing.
	before := canon(t, c)
	if err := Complete(c); err != nil || canon(t, c) != before {
		t.Errorf("a second Complete changed the invoice: %v", err)
	}
}

func TestCompleteErrors(t *testing.T) {
	if err := Complete(nil); err == nil {
		t.Error("Complete(nil) succeeded")
	}
	c := builtInvoice(t)
	c.Lines[1].NetPrice = Amount{Text: "x"}
	c.Lines[1].Quantity = amt(t, "1")
	if err := Complete(c); err == nil {
		t.Error("an unreadable price did not fail")
	}
	if c.Totals.LineTotal.Text != "" || c.Lines[0].NetAmount.Text != "" {
		t.Errorf("a failed Complete changed the invoice: %+v", c.Totals)
	}
}

func TestWriteCIIRarerTerms(t *testing.T) {
	c := builtInvoice(t)
	c.IssueDate = Date{Text: "20261201"} // no format: written as 102
	c.PaymentTerms, c.DueDate = "", Date{}
	c.Seller.IDs = []string{"L1", "4000001000005", "4000001000012"}
	c.Seller.LocalIDs = []string{"L1"}
	c.Seller.GlobalSchemes = []string{"0160"} // the second has none
	c.Payments = []PaymentMeans{{TypeCode: "59", DebitIBAN: "DE02100100109307118603", Mandate: "MANDATE-1"}}
	c.PrecedingRefs = []string{"RE-2026-0001", "RE-2026-0002"}
	c.TaxCurrency = "USD"
	c.Totals.TaxTotalAcct = amt(t, "28.00")
	out, err := WriteCII(c, "")
	if err != nil {
		t.Fatal(err)
	}
	got := mustRead(t, out)
	if got.IssueDate.Format != "102" || !got.IssueDate.Set {
		t.Errorf("date %+v", got.IssueDate)
	}
	if strings.Join(got.Seller.IDs, " ") != "L1 4000001000005 4000001000012" || strings.Join(got.Seller.LocalIDs, " ") != "L1" ||
		strings.Join(got.Seller.GlobalSchemes, " ") != "0160 " {
		t.Errorf("seller IDs %q local %q schemes %q", got.Seller.IDs, got.Seller.LocalIDs, got.Seller.GlobalSchemes)
	}
	if len(got.Terms) != 1 || got.Terms[0].Mandate != "MANDATE-1" || got.Payments[0].Mandate != "MANDATE-1" {
		t.Errorf("mandate: terms %+v payments %+v", got.Terms, got.Payments)
	}
	if strings.Join(got.PrecedingRefs, " ") != "RE-2026-0001 RE-2026-0002" || got.Totals.TaxTotalAcct.Text != "28.00" || got.TaxCurrency != "USD" {
		t.Errorf("read %+v", got)
	}
	// BT-9 and BT-20 without Terms are written as one.
	c.Payments[0].Mandate, c.DueDate, c.PaymentTerms = "", NewDate(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)), "Net 30"
	out, err = WriteCII(c, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, out); len(got.Terms) != 1 || got.PaymentTerms != "Net 30" || got.DueDate.Text != "20270101" {
		t.Errorf("terms %+v, %q, %+v", got.Terms, got.PaymentTerms, got.DueDate)
	}
}

func TestCompleteBreakdown(t *testing.T) {
	c := builtInvoice(t)
	// A line of category E has no rate, one without a category adds to no
	// breakdown, a document allowance in S 19 counts there, and the breakdown
	// for Z that the caller made has no amounts to take.
	c.Lines = append(c.Lines,
		Line{ID: "3", Quantity: amt(t, "1"), NetPrice: amt(t, "10"), VATCategory: "E"},
		Line{ID: "4", NetAmount: amt(t, "5.00")},
		Line{ID: "5", NetAmount: amt(t, "1.00"), VATCategory: "S", VATRate: amt(t, "19.00")},
	)
	c.Allowances = []AllowanceCharge{{Amount: amt(t, "2.00"), VATCategory: "S", VATRate: amt(t, "19")}, {Amount: amt(t, "1.00")}}
	c.VAT = []VATBreakdown{{Category: "Z", Rate: amt(t, "0")}}
	if err := Complete(c); err != nil {
		t.Fatal(err)
	}
	if v := c.VAT[0]; v.Basis.Text != "" || v.Tax.Text != "" {
		t.Errorf("breakdown Z: %+v", v)
	}
	if c.Totals.TaxTotal.Text != "" {
		t.Errorf("BT-110 %q from a breakdown without a tax amount", c.Totals.TaxTotal.Text)
	}
	if c.Lines[2].NetAmount.Text != "10.00" || c.Totals.LineTotal.Text != "181.00" {
		t.Errorf("line 3 %q, BT-106 %q", c.Lines[2].NetAmount.Text, c.Totals.LineTotal.Text)
	}

	// Without breakdown: sorted by category, then rate.
	c.VAT = nil
	c.Lines[3].NetAmount = Amount{}
	c.Lines[3].VATCategory, c.Lines[3].VATRate = "S", amt(t, "7")
	c.Lines[3].Quantity, c.Lines[3].NetPrice = amt(t, "1"), amt(t, "5")
	if err := Complete(c); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range c.VAT {
		got = append(got, v.Category+"/"+v.Rate.Text+"/"+v.Basis.Text+"/"+v.Tax.Text)
	}
	if want := "E//10.00/0.00 S/7/50.00/3.50 S/19/119.00/22.61"; strings.Join(got, " ") != want {
		t.Errorf("breakdown %q, want %q", got, want)
	}
	// BT-110 is the sum of those tax amounts.
	if c.Totals.TaxTotal.Text != "26.11" {
		t.Errorf("BT-110 %q", c.Totals.TaxTotal.Text)
	}
}
