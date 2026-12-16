package einvoice

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// mut is one change to a fixture: replace occurrence n of old (counted
// from 1) with new, or every occurrence when n is 0. The test fails when
// old is not there, so a fixture edit cannot silently disarm a case.
type mut struct {
	n        int
	old, new string
	unique   bool
	cut      bool // remove from old through the first end (new) after it
}

// one replaces old, which must occur exactly once.
func one(old, new string) mut { return mut{old: old, new: new, unique: true} }

// all replaces every occurrence of old.
func all(old, new string) mut { return mut{old: old, new: new} }

// nth replaces occurrence n of old.
func nth(n int, old, new string) mut { return mut{n: n, old: old, new: new} }

// cut removes the text from the first start through the first end after
// it.
func cut(start, end string) mut { return mut{old: start, new: end, cut: true} }

func apply(t *testing.T, doc string, muts []mut) string {
	t.Helper()
	for _, m := range muts {
		count := strings.Count(doc, m.old)
		switch {
		case count == 0:
			t.Fatalf("fixture has no %q", m.old)
		case m.unique && count != 1:
			t.Fatalf("fixture has %q %d times, not once", m.old, count)
		case m.n > count:
			t.Fatalf("fixture has %q %d times, not %d", m.old, count, m.n)
		}
		if m.cut {
			i := strings.Index(doc, m.old)
			k := strings.Index(doc[i:], m.new)
			if k < 0 {
				t.Fatalf("fixture has no %q after %q", m.new, m.old)
			}
			doc = doc[:i] + doc[i+k+len(m.new):]
			continue
		}
		if m.n == 0 {
			doc = strings.ReplaceAll(doc, m.old, m.new)
			continue
		}
		at := 0
		for k := 1; ; k++ {
			i := strings.Index(doc[at:], m.old) + at
			if k == m.n {
				doc = doc[:i] + m.new + doc[i+len(m.old):]
				break
			}
			at = i + len(m.old)
		}
	}
	return doc
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func judgeXML(t *testing.T, doc string) []Finding {
	t.Helper()
	c, err := Read([]byte(doc))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return Rules(c)
}

// ruleSet returns the distinct rules of fs, sorted.
func ruleSet(fs []Finding) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range fs {
		if !seen[f.Rule] {
			seen[f.Rule] = true
			out = append(out, f.Rule)
		}
	}
	sort.Strings(out)
	return out
}

func describe(fs []Finding) string {
	var b strings.Builder
	for _, f := range fs {
		fmt.Fprintf(&b, "\n\t%s %s: %s", f.Rule, f.Severity, f.Message)
	}
	return b.String()
}

type ruleCase struct {
	name    string
	fixture string
	muts    []mut
	want    []string // the rules reported, in any order
	warning bool     // every finding is a warning; otherwise every one is fatal
	warn    []string // the rules of want that are warnings, the rest fatal
}

// runCases runs cases on their fixture, or else on def.
func runCases(t *testing.T, def string, cases []ruleCase) {
	t.Helper()
	for _, tc := range cases {
		if tc.fixture == "" {
			tc.fixture = def
		}
		t.Run(tc.name, func(t *testing.T) {
			fs := judgeXML(t, apply(t, fixture(t, tc.fixture), tc.muts))
			want := append([]string(nil), tc.want...)
			sort.Strings(want)
			if got := ruleSet(fs); strings.Join(got, " ") != strings.Join(want, " ") {
				t.Fatalf("rules %v, want %v%s", got, want, describe(fs))
			}
			for _, f := range fs {
				if (f.Severity == Warning) != (tc.warning || slices.Contains(tc.warn, f.Rule)) {
					t.Errorf("%s is %s%s", f.Rule, f.Severity, describe(fs))
				}
				if f.Message == "" {
					t.Errorf("%s has no message", f.Rule)
				}
			}
		})
	}
}

const (
	standard      = "standard.xml"
	reverseCharge = "reverse-charge.xml"
	notSubject    = "not-subject.xml"
	xrechnungXML  = "xrechnung.xml"
)

func TestRulesValid(t *testing.T) {
	for _, p := range []string{
		"testdata/" + standard,
		"testdata/" + reverseCharge,
		"testdata/" + notSubject,
		"testdata/" + xrechnungXML,
		"../../testdata/invoice/factur-x-en16931.xml",
	} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		c, err := Read(b)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if fs := Rules(c); fs != nil {
			t.Errorf("%s:%s", p, describe(fs))
		}
	}
}

func TestRulesNotApplicable(t *testing.T) {
	if fs := Rules(nil); fs != nil {
		t.Errorf("nil content: %s", describe(fs))
	}
	if fs := Rules(&Content{Syntax: ZUGFeRD1}); fs != nil {
		t.Errorf("ZUGFeRD 1.0: %s", describe(fs))
	}
}

func TestRulesEmptyInvoice(t *testing.T) {
	fs := judgeXML(t, `<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"/>`)
	want := []string{"BR-01", "BR-02", "BR-03", "BR-04", "BR-05", "BR-06", "BR-07", "BR-08", "BR-09", "BR-10",
		"BR-11", "BR-12", "BR-13", "BR-14", "BR-15", "BR-16", "BR-CO-18", "BR-CO-26"}
	var got []string
	for _, f := range fs {
		got = append(got, f.Rule)
	}
	// Sorted naturally, fatal first: this order is Rules' own.
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("rules %v, want %v", got, want)
	}
}

// Paths into standard.xml that the cases below change.
const (
	sellerVA      = `<ram:ID schemeID="VA">DE999999999</ram:ID>`
	breakdownS    = "\n        <ram:CategoryCode>S</ram:CategoryCode>" // the VAT breakdowns' codes, indented 8
	categoryS     = "<ram:CategoryCode>S</ram:CategoryCode>"
	allowanceRate = "<ram:CategoryCode>S</ram:CategoryCode>\n          <ram:RateApplicablePercent>19.00</ram:RateApplicablePercent>\n        </ram:CategoryTradeTax>"
	chargeRate    = "<ram:CategoryCode>S</ram:CategoryCode>\n          <ram:RateApplicablePercent>7.00</ram:RateApplicablePercent>\n        </ram:CategoryTradeTax>"
	lineA3Rate    = "<ram:RateApplicablePercent>19</ram:RateApplicablePercent>"
	taxRep        = `</ram:BuyerTradeParty><ram:SellerTaxRepresentativeTradeParty><ram:Name>Fiscal Rep BV</ram:Name><ram:PostalTradeAddress><ram:CountryID>NL</ram:CountryID></ram:PostalTradeAddress><ram:SpecifiedTaxRegistration><ram:ID schemeID="VA">NL999999999B01</ram:ID></ram:SpecifiedTaxRegistration></ram:SellerTaxRepresentativeTradeParty>`
)

// basis19Plus1 raises the 19% taxable amount by 1.00 and carries the
// change through the tax and the totals, so only rule 08 breaks.
var basis19Plus1 = []mut{
	one("<ram:BasisAmount>160.00</ram:BasisAmount>", "<ram:BasisAmount>161.00</ram:BasisAmount>"),
	one("<ram:CalculatedAmount>30.40</ram:CalculatedAmount>", "<ram:CalculatedAmount>30.59</ram:CalculatedAmount>"),
	one(">35.30<", ">35.49<"),
	one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265.49</ram:GrandTotalAmount>"),
	one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:DuePayableAmount>250.19</ram:DuePayableAmount>"),
}

func TestRulesStandard(t *testing.T) {
	runCases(t, standard, []ruleCase{
		{name: "BR-01", muts: []mut{one("<ram:ID>urn:cen.eu:en16931:2017</ram:ID>", "<ram:ID></ram:ID>")}, want: []string{"BR-01"}},
		{name: "BR-02", muts: []mut{one("<ram:ID>RAB-2026-0042</ram:ID>", "")}, want: []string{"BR-02"}},
		{name: "BR-03 missing", muts: []mut{one(`<udt:DateTimeString format="102">20261210</udt:DateTimeString>`, "")}, want: []string{"BR-03"}},
		{name: "BR-03 format", muts: []mut{one(`<udt:DateTimeString format="102">20261210</udt:DateTimeString>`, `<udt:DateTimeString format="610">202612</udt:DateTimeString>`)}, want: []string{"BR-03"}},
		{name: "BR-04", muts: []mut{one("<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode/>")}, want: []string{"BR-04", "BR-CL-01"}},
		// Without an invoice currency BT-110 cannot be told apart, and
		// BR-CO-14 and BR-CO-15, which read it by that currency, say nothing.
		{name: "BR-05", muts: []mut{one("<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>", "")}, want: []string{"BR-05"}},
		{name: "BR-06", muts: []mut{one("<ram:Name>Warren Supplies GmbH</ram:Name>", "")}, want: []string{"BR-06"}},
		{name: "BR-07", muts: []mut{one("<ram:Name>Meadow Pets SARL</ram:Name>", "")}, want: []string{"BR-07"}},
		{name: "BR-08 and BR-09", muts: []mut{one(`<ram:PostalTradeAddress>
          <ram:PostcodeCode>10115</ram:PostcodeCode>
          <ram:LineOne>Burrow Lane 1</ram:LineOne>
          <ram:CityName>Berlin</ram:CityName>
          <ram:CountryID>DE</ram:CountryID>
        </ram:PostalTradeAddress>`, "")}, want: []string{"BR-08", "BR-09"}},
		// An empty address is there, as BR-08 asks, without a country.
		{name: "BR-09 empty address", muts: []mut{one(`<ram:PostcodeCode>10115</ram:PostcodeCode>
          <ram:LineOne>Burrow Lane 1</ram:LineOne>
          <ram:CityName>Berlin</ram:CityName>
          <ram:CountryID>DE</ram:CountryID>`, "")}, want: []string{"BR-09"}},
		{name: "BR-09", muts: []mut{one("<ram:CountryID>DE</ram:CountryID>", "")}, want: []string{"BR-09"}},
		{name: "BR-10 and BR-11", muts: []mut{one(`<ram:PostalTradeAddress>
          <ram:PostcodeCode>67000</ram:PostcodeCode>
          <ram:LineOne>Rue des Lapins 2</ram:LineOne>
          <ram:CityName>Strasbourg</ram:CityName>
          <ram:CountryID>FR</ram:CountryID>
        </ram:PostalTradeAddress>`, "")}, want: []string{"BR-10", "BR-11"}},
		{name: "BR-11", muts: []mut{one("<ram:CountryID>FR</ram:CountryID>", "")}, want: []string{"BR-11"}},
		{name: "BR-12", muts: []mut{one("<ram:LineTotalAmount>232.00</ram:LineTotalAmount>", "")}, want: []string{"BR-12"}},
		{name: "BR-13", muts: []mut{one("<ram:TaxBasisTotalAmount>230.00</ram:TaxBasisTotalAmount>", "")}, want: []string{"BR-13"}},
		{name: "BR-14", muts: []mut{one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "")}, want: []string{"BR-14"}},
		{name: "BR-15", muts: []mut{one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "")}, want: []string{"BR-15"}},
		{name: "BR-21", muts: []mut{one("<ram:LineID>A3</ram:LineID>", "<ram:LineID></ram:LineID>")}, want: []string{"BR-21"}},
		{name: "BR-22", muts: []mut{one(`<ram:BilledQuantity unitCode="HUR">1</ram:BilledQuantity>`, `<ram:BilledQuantity unitCode="HUR"></ram:BilledQuantity>`)}, want: []string{"BR-22"}},
		{name: "BR-23", muts: []mut{one(` unitCode="HUR"`, "")}, want: []string{"BR-23"}},
		// A missing line amount counts as zero in the sums, as in the schematron.
		{name: "BR-24", muts: []mut{one("<ram:LineTotalAmount>50.00</ram:LineTotalAmount>", "")}, want: []string{"BR-24", "BR-CO-10", "BR-S-08"}},
		{name: "BR-25", muts: []mut{one("<ram:Name>Hutch cleaning</ram:Name>", "<ram:Name/>")}, want: []string{"BR-25"}},
		{name: "BR-26", muts: []mut{one("<ram:ChargeAmount>50.00</ram:ChargeAmount>", "<ram:ChargeAmount></ram:ChargeAmount>")}, want: []string{"BR-26"}},
		{name: "BR-27", muts: []mut{one("<ram:ChargeAmount>50.00</ram:ChargeAmount>", "<ram:ChargeAmount>-50.00</ram:ChargeAmount>")}, want: []string{"BR-27"}},
		{name: "BR-28", muts: []mut{nth(1, "<ram:ChargeAmount>12.50</ram:ChargeAmount>", "<ram:ChargeAmount>-12.50</ram:ChargeAmount>")}, want: []string{"BR-28"}},
		{name: "BR-CO-04", muts: []mut{one("<ram:CategoryCode>S</ram:CategoryCode>\n          "+lineA3Rate, lineA3Rate)}, want: []string{"BR-CO-04", "BR-S-08"}},
		{name: "BR-31", muts: []mut{one("<ram:ActualAmount>10.00</ram:ActualAmount>", "")}, want: []string{"BR-31", "BR-CO-11", "BR-S-08"}},
		{name: "BR-32", muts: []mut{one(allowanceRate, "<ram:CategoryCode></ram:CategoryCode></ram:CategoryTradeTax>")}, want: []string{"BR-32", "BR-CL-17", "BR-S-08"}},
		{name: "BR-33", muts: []mut{one("<ram:Reason>Loyalty discount</ram:Reason>", "")}, want: []string{"BR-33", "BR-CO-21"}},
		{name: "BR-36", muts: []mut{one("<ram:ActualAmount>8.00</ram:ActualAmount>", "")}, want: []string{"BR-36", "BR-CO-12", "BR-S-08"}},
		{name: "BR-37", muts: []mut{one(chargeRate, "</ram:CategoryTradeTax>")}, want: []string{"BR-37", "BR-S-08"}},
		{name: "BR-38", muts: []mut{one("<ram:ReasonCode>FC</ram:ReasonCode>", ""), one("<ram:Reason>Freight</ram:Reason>", "")}, want: []string{"BR-38", "BR-CO-22"}},
		{name: "BR-41", muts: []mut{one("<ram:ActualAmount>5.00</ram:ActualAmount>", "")}, want: []string{"BR-41"}},
		{name: "BR-42", muts: []mut{one("<ram:Reason>Volume discount</ram:Reason>", "")}, want: []string{"BR-42", "BR-CO-23"}},
		{name: "BR-43", muts: []mut{one("<ram:ActualAmount>2.00</ram:ActualAmount>", "")}, want: []string{"BR-43"}},
		{name: "BR-44", muts: []mut{one("<ram:ReasonCode>ABK</ram:ReasonCode>", "")}, want: []string{"BR-44", "BR-CO-24"}},
		{name: "BR-45", muts: []mut{one("<ram:BasisAmount>70.00</ram:BasisAmount>", "")}, want: []string{"BR-45"}},
		{name: "BR-46", muts: []mut{one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "")}, want: []string{"BR-46", "BR-CO-14"}},
		{name: "BR-47", muts: []mut{one("<ram:BasisAmount>70.00</ram:BasisAmount>\n        <ram:CategoryCode>S</ram:CategoryCode>", "<ram:BasisAmount>70.00</ram:BasisAmount>")}, want: []string{"BR-47"}},
		// Without a rate the schematron's BR-CO-17 wants a tax that rounds to 0.
		{name: "BR-48", muts: []mut{one("<ram:RateApplicablePercent>7.00</ram:RateApplicablePercent>\n      </ram:ApplicableTradeTax>", "</ram:ApplicableTradeTax>")}, want: []string{"BR-48", "BR-CO-17"}},
		{name: "BR-49", muts: []mut{one("<ram:TypeCode>58</ram:TypeCode>", "<ram:TypeCode></ram:TypeCode>")}, want: []string{"BR-49", "BR-CL-16"}},
		{name: "BR-53", muts: []mut{one("<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>", "<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode><ram:TaxCurrencyCode>USD</ram:TaxCurrencyCode>")}, want: []string{"BR-53"}},
		{name: "BR-53 kept", muts: []mut{
			one("<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>", "<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode><ram:TaxCurrencyCode>USD</ram:TaxCurrencyCode>"),
			one(`<ram:TaxTotalAmount currencyID="EUR">35.30</ram:TaxTotalAmount>`, `<ram:TaxTotalAmount currencyID="EUR">35.30</ram:TaxTotalAmount><ram:TaxTotalAmount currencyID="USD">41.02</ram:TaxTotalAmount>`),
		}},
		// An empty account breaks both BR-50 and BR-61; without the account
		// neither applies.
		{name: "BR-50 and BR-61", muts: []mut{one("<ram:IBANID>DE02120300000000202051</ram:IBANID>", "")}, want: []string{"BR-50", "BR-61", "CII-SR-470"}},
		{name: "BR-61 no account", muts: []mut{cut("<ram:PayeePartyCreditorFinancialAccount>", "</ram:PayeePartyCreditorFinancialAccount>")}, want: []string{"CII-SR-470"}},
		{name: "BR-CO-09", muts: []mut{one(sellerVA, `<ram:ID schemeID="VA">XX999999999</ram:ID>`)}, want: []string{"BR-CO-09"}},
		{name: "BR-CO-09 Greece", muts: []mut{one(sellerVA, `<ram:ID schemeID="VA">EL999999999</ram:ID>`)}},
		{name: "BR-CO-10", muts: []mut{one("<ram:LineTotalAmount>232.00</ram:LineTotalAmount>", "<ram:LineTotalAmount>233.00</ram:LineTotalAmount>")}, want: []string{"BR-CO-10", "BR-CO-13"}},
		{name: "BR-CO-11", muts: []mut{one("<ram:AllowanceTotalAmount>10.00</ram:AllowanceTotalAmount>", "<ram:AllowanceTotalAmount>11.00</ram:AllowanceTotalAmount>")}, want: []string{"BR-CO-11", "BR-CO-13"}},
		{name: "BR-CO-11 missing", muts: []mut{one("<ram:AllowanceTotalAmount>10.00</ram:AllowanceTotalAmount>", "")}, want: []string{"BR-CO-11", "BR-CO-13"}},
		{name: "BR-CO-12", muts: []mut{one("<ram:ChargeTotalAmount>8.00</ram:ChargeTotalAmount>", "<ram:ChargeTotalAmount>9.00</ram:ChargeTotalAmount>")}, want: []string{"BR-CO-12", "BR-CO-13"}},
		{name: "BR-CO-13", muts: []mut{one("<ram:TaxBasisTotalAmount>230.00</ram:TaxBasisTotalAmount>", "<ram:TaxBasisTotalAmount>231.00</ram:TaxBasisTotalAmount>")}, want: []string{"BR-CO-13", "BR-CO-15"}},
		{name: "BR-CO-14", muts: []mut{one(">35.30<", ">35.31<")}, want: []string{"BR-CO-14", "BR-CO-15"}},
		{name: "BR-CO-15", muts: []mut{one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265.31</ram:GrandTotalAmount>")}, want: []string{"BR-CO-15", "BR-CO-16"}},
		{name: "BR-CO-16", muts: []mut{one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:DuePayableAmount>249.99</ram:DuePayableAmount>")}, want: []string{"BR-CO-16"}},
		{name: "BR-CO-16 rounding", muts: []mut{one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:RoundingAmount>0.01</ram:RoundingAmount><ram:DuePayableAmount>250.01</ram:DuePayableAmount>")}},
		// 4.91 is a cent off 70.00 x 7% = 4.90: within the schematron's
		// tolerance, so a warning, with the totals carried through.
		{name: "BR-CO-17 warning", warning: true, muts: []mut{
			one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>4.91</ram:CalculatedAmount>"),
			one(">35.30<", ">35.31<"),
			one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265.31</ram:GrandTotalAmount>"),
			one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:DuePayableAmount>250.01</ram:DuePayableAmount>"),
		}, want: []string{"BR-CO-17"}},
		{name: "BR-CO-17 and BR-S-09", muts: []mut{one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>6.00</ram:CalculatedAmount>")}, want: []string{"BR-CO-14", "BR-CO-17", "BR-S-09"}},
		{name: "BR-S-01", muts: []mut{all(breakdownS, "\n        <ram:CategoryCode>AA</ram:CategoryCode>")}, want: []string{"BR-CL-18", "BR-S-01"}},
		{name: "BR-S-02 to 04", muts: []mut{one(sellerVA, `<ram:ID schemeID="XY">DE999999999</ram:ID>`)}, want: []string{"BR-S-02", "BR-S-03", "BR-S-04"}},
		{name: "BR-S-02 tax number", muts: []mut{one(sellerVA, `<ram:ID schemeID="FC">11/222/33333</ram:ID>`)}},
		{name: "BR-S-02 tax representative", muts: []mut{one(sellerVA, `<ram:ID schemeID="XY">DE999999999</ram:ID>`), one("</ram:BuyerTradeParty>", taxRep)}},
		{name: "BR-18 to 20 and 56", muts: []mut{one("</ram:BuyerTradeParty>", `</ram:BuyerTradeParty><ram:SellerTaxRepresentativeTradeParty><ram:SpecifiedTaxRegistration><ram:ID schemeID="FC">123</ram:ID></ram:SpecifiedTaxRegistration></ram:SellerTaxRepresentativeTradeParty>`)}, want: []string{"BR-18", "BR-19", "BR-20", "BR-56"}},
		{name: "BR-S-05", muts: []mut{one(lineA3Rate, "<ram:RateApplicablePercent>0</ram:RateApplicablePercent>")}, want: []string{"BR-S-05", "BR-S-08"}},
		{name: "BR-S-05 missing", muts: []mut{one(lineA3Rate, "")}, want: []string{"BR-S-05", "BR-S-08"}},
		{name: "BR-S-06", muts: []mut{one(allowanceRate, categoryS+"<ram:RateApplicablePercent>0</ram:RateApplicablePercent></ram:CategoryTradeTax>")}, want: []string{"BR-S-06", "BR-S-08"}},
		{name: "BR-S-07", muts: []mut{one(chargeRate, categoryS+"<ram:RateApplicablePercent>0</ram:RateApplicablePercent></ram:CategoryTradeTax>")}, want: []string{"BR-S-07", "BR-S-08"}},
		{name: "BR-S-08", muts: basis19Plus1, want: []string{"BR-S-08"}},
		{name: "BR-S-10", muts: []mut{one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>4.90</ram:CalculatedAmount><ram:ExemptionReason>None</ram:ExemptionReason>")}, want: []string{"BR-S-10"}},
		{name: "BR-DEC", muts: []mut{
			one("<ram:ActualAmount>10.00</ram:ActualAmount>", "<ram:ActualAmount>10.000</ram:ActualAmount>"),
			one("<ram:TaxBasisTotalAmount>230.00</ram:TaxBasisTotalAmount>", "<ram:TaxBasisTotalAmount>230.000</ram:TaxBasisTotalAmount>"),
			one("<ram:BasisAmount>160.00</ram:BasisAmount>", "<ram:BasisAmount>160.000</ram:BasisAmount>"),
			one("<ram:CalculatedAmount>30.40</ram:CalculatedAmount>", "<ram:CalculatedAmount>30.400</ram:CalculatedAmount>"),
			one("<ram:LineTotalAmount>120.00</ram:LineTotalAmount>", "<ram:LineTotalAmount>120.000</ram:LineTotalAmount>"),
			// BR-DEC-13 judges the value, not the digits written.
			one(">35.30<", ">35.300<"),
		}, want: []string{"BR-DEC-01", "BR-DEC-12", "BR-DEC-19", "BR-DEC-20", "BR-DEC-23"}},
		{name: "BR-DEC more", muts: []mut{
			one("<ram:ActualAmount>8.00</ram:ActualAmount>", "<ram:ActualAmount>8.000</ram:ActualAmount>"),
			one("<ram:ActualAmount>5.00</ram:ActualAmount>", "<ram:ActualAmount>5.000</ram:ActualAmount>"),
			one("<ram:ActualAmount>2.00</ram:ActualAmount>", "<ram:ActualAmount>2.000</ram:ActualAmount>"),
			one("<ram:LineTotalAmount>232.00</ram:LineTotalAmount>", "<ram:LineTotalAmount>232.000</ram:LineTotalAmount>"),
			one("<ram:AllowanceTotalAmount>10.00</ram:AllowanceTotalAmount>", "<ram:AllowanceTotalAmount>10.000</ram:AllowanceTotalAmount>"),
			one("<ram:ChargeTotalAmount>8.00</ram:ChargeTotalAmount>", "<ram:ChargeTotalAmount>8.000</ram:ChargeTotalAmount>"),
			one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265.300</ram:GrandTotalAmount>"),
			one("<ram:TotalPrepaidAmount>15.30</ram:TotalPrepaidAmount>", "<ram:TotalPrepaidAmount>15.300</ram:TotalPrepaidAmount>"),
			one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:RoundingAmount>0.000</ram:RoundingAmount><ram:DuePayableAmount>250.000</ram:DuePayableAmount>"),
		}, want: []string{"BR-DEC-05", "BR-DEC-09", "BR-DEC-10", "BR-DEC-11", "BR-DEC-14", "BR-DEC-16", "BR-DEC-17", "BR-DEC-18", "BR-DEC-24", "BR-DEC-27"}},
		{name: "BR-DEC base amounts", muts: []mut{
			one("<ram:ActualAmount>10.00</ram:ActualAmount>", "<ram:ActualAmount>10.00</ram:ActualAmount><ram:BasisAmount>100.000</ram:BasisAmount>"),
			one("<ram:ActualAmount>8.00</ram:ActualAmount>", "<ram:ActualAmount>8.00</ram:ActualAmount><ram:BasisAmount>80.000</ram:BasisAmount>"),
			one("<ram:ActualAmount>5.00</ram:ActualAmount>", "<ram:ActualAmount>5.00</ram:ActualAmount><ram:BasisAmount>125.000</ram:BasisAmount>"),
			one("<ram:ActualAmount>2.00</ram:ActualAmount>", "<ram:ActualAmount>2.00</ram:ActualAmount><ram:BasisAmount>60.000</ram:BasisAmount>"),
		}, want: []string{"BR-DEC-02", "BR-DEC-06", "BR-DEC-25", "BR-DEC-28"}},
		{name: "BR-DEC-13", muts: []mut{one(">35.30<", ">35.305<")}, want: []string{"BR-CO-14", "BR-CO-15", "BR-DEC-13"}},
		{name: "BR-DEC-15", muts: []mut{
			one("<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>", "<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode><ram:TaxCurrencyCode>USD</ram:TaxCurrencyCode>"),
			one(`<ram:TaxTotalAmount currencyID="EUR">35.30</ram:TaxTotalAmount>`, `<ram:TaxTotalAmount currencyID="EUR">35.30</ram:TaxTotalAmount><ram:TaxTotalAmount currencyID="USD">41.025</ram:TaxTotalAmount>`),
		}, want: []string{"BR-DEC-15"}},
		// An unreadable amount is reported once; the sums it is part of
		// are not judged.
		{name: "syntax line amount", muts: []mut{one("<ram:LineTotalAmount>120.00</ram:LineTotalAmount>", "<ram:LineTotalAmount>120,00</ram:LineTotalAmount>")}, want: []string{RuleSyntax}},
		{name: "syntax total", muts: []mut{one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265,30</ram:GrandTotalAmount>")}, want: []string{RuleSyntax}},
		{name: "syntax rate", muts: []mut{one(lineA3Rate, "<ram:RateApplicablePercent>19%</ram:RateApplicablePercent>")}, want: []string{RuleSyntax}},
		{name: "syntax VAT", muts: []mut{one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>4.9e0</ram:CalculatedAmount>")}, want: []string{RuleSyntax}},
		{name: "syntax allowance total", muts: []mut{one("<ram:AllowanceTotalAmount>10.00</ram:AllowanceTotalAmount>", "<ram:AllowanceTotalAmount>1O.00</ram:AllowanceTotalAmount>")}, want: []string{RuleSyntax}},
		{name: "syntax charge", muts: []mut{one("<ram:ActualAmount>8.00</ram:ActualAmount>", "<ram:ActualAmount>8,00</ram:ActualAmount>")}, want: []string{RuleSyntax}},
		// A category with one breakdown has none when nothing is in it.
		{name: "BR-AE-01 unused", muts: []mut{one("<ram:SpecifiedTradePaymentTerms>", `<ram:ApplicableTradeTax><ram:CalculatedAmount>0.00</ram:CalculatedAmount><ram:TypeCode>VAT</ram:TypeCode><ram:BasisAmount>0.00</ram:BasisAmount><ram:CategoryCode>AE</ram:CategoryCode><ram:RateApplicablePercent>0</ram:RateApplicablePercent><ram:ExemptionReason>Reverse charge</ram:ExemptionReason></ram:ApplicableTradeTax><ram:SpecifiedTradePaymentTerms>`)}, want: []string{"BR-AE-01"}},
	})
}

// Paths into not-subject.xml.
const (
	categoryO = "<ram:CategoryCode>O</ram:CategoryCode>"
	exemptO   = "<ram:ExemptionReason>Not subject to VAT</ram:ExemptionReason>"
	basisO    = "<ram:BasisAmount>57.00</ram:BasisAmount>"
	taxO      = "<ram:CalculatedAmount>0.00</ram:CalculatedAmount>"
	rate0     = "<ram:RateApplicablePercent>0</ram:RateApplicablePercent>"
	// breakdownO starts the VAT breakdown, not the line's tax.
	breakdownO  = "<ram:ApplicableTradeTax>\n        <ram:CalculatedAmount>"
	addressO    = "</ram:PostalTradeAddress>" // the seller's first, then the buyer's
	sellerVAO   = `</ram:PostalTradeAddress><ram:SpecifiedTaxRegistration><ram:ID schemeID="VA">DE999999999</ram:ID></ram:SpecifiedTaxRegistration>`
	buyerVAO    = `</ram:PostalTradeAddress><ram:SpecifiedTaxRegistration><ram:ID schemeID="VA">FR99999999999</ram:ID></ram:SpecifiedTaxRegistration>`
	delivery    = "<ram:ApplicableHeaderTradeDelivery/>"
	shipToAT    = "<ram:ApplicableHeaderTradeDelivery><ram:ShipToTradeParty><ram:PostalTradeAddress><ram:CountryID>AT</ram:CountryID></ram:PostalTradeAddress></ram:ShipToTradeParty>"
	deliveredOn = `<ram:ActualDeliverySupplyChainEvent><ram:OccurrenceDateTime><udt:DateTimeString format="102">20261201</udt:DateTimeString></ram:OccurrenceDateTime></ram:ActualDeliverySupplyChainEvent>`
	period      = `<ram:BillingSpecifiedPeriod><ram:StartDateTime><udt:DateTimeString format="102">20261101</udt:DateTimeString></ram:StartDateTime></ram:BillingSpecifiedPeriod>`
	// The category codes in not-subject.xml come in this order: the line,
	// the VAT breakdown, the allowance, the charge.
	lineN, breakdownN, allowanceN, chargeN = 1, 2, 3, 4
)

// asCategory turns not-subject.xml into an invoice wholly in VAT category
// code at rate 0, with a seller VAT identifier, a buyer VAT identifier
// when buyerVAT, and the exemption reason only when exemption.
func asCategory(code string, buyerVAT, exemption bool) []mut {
	m := []mut{
		all(categoryO, "<ram:CategoryCode>"+code+"</ram:CategoryCode>"+rate0),
		nth(1, addressO, sellerVAO),
	}
	if buyerVAT {
		m = append(m, nth(2, addressO, buyerVAO))
	}
	if !exemption {
		m = append(m, one(exemptO, ""))
	}
	return m
}

func with(base []mut, more ...mut) []mut {
	return append(append([]mut(nil), base...), more...)
}

// TestRulesZeroRated judges the rules of the categories taxed at 0%: Z, E,
// AE, K and G, numbered alike.
func TestRulesZeroRated(t *testing.T) {
	for _, cat := range []struct {
		code, prefix        string
		buyerVAT, exemption bool
	}{
		{"Z", "BR-Z", false, false},
		{"E", "BR-E", false, true},
		{"AE", "BR-AE", true, true},
		{"K", "BR-IC", true, true},
		{"G", "BR-G", false, true},
	} {
		t.Run(cat.code, func(t *testing.T) {
			base := asCategory(cat.code, cat.buyerVAT, cat.exemption)
			if cat.code == "K" {
				// An intra-community supply says when and whither.
				base = with(base, one(delivery, shipToAT+deliveredOn+"</ram:ApplicableHeaderTradeDelivery>"))
			}
			r := func(n int) string { return fmt.Sprintf("%s-%02d", cat.prefix, n) }
			elem := "<ram:CategoryCode>" + cat.code + "</ram:CategoryCode>"
			ten := one(exemptO, "")
			if !cat.exemption {
				ten = one(taxO, taxO+exemptO)
			}
			cases := []ruleCase{
				{name: "valid", muts: base},
				{name: "01", muts: with(base, nth(breakdownN, elem, "<ram:CategoryCode>AA</ram:CategoryCode>")), want: []string{r(1), "BR-CL-18"}},
				{name: "02 to 04 seller", muts: with(base, one(`schemeID="VA">DE999999999`, `schemeID="XY">DE999999999`)), want: []string{r(2), r(3), r(4)}},
				{name: "05 to 07", muts: with(base,
					nth(chargeN, rate0, "<ram:RateApplicablePercent>5</ram:RateApplicablePercent>"),
					nth(allowanceN, rate0, "<ram:RateApplicablePercent>5</ram:RateApplicablePercent>"),
					nth(lineN, rate0, "<ram:RateApplicablePercent>5</ram:RateApplicablePercent>"),
				), want: []string{r(5), r(6), r(7)}},
				{name: "05 missing", muts: with(base, nth(lineN, rate0, "")), want: []string{r(5)}},
				{name: "08", muts: with(base, one(basisO, "<ram:BasisAmount>59.00</ram:BasisAmount>")), want: []string{r(8)}},
				{name: "08 within tolerance", warning: true, muts: with(base, one(basisO, "<ram:BasisAmount>57.50</ram:BasisAmount>")), want: []string{r(8)}},
				{name: "09", muts: with(base, one(taxO, "<ram:CalculatedAmount>1.00</ram:CalculatedAmount>")), want: []string{r(9), "BR-CO-14", "BR-CO-17"}},
				{name: "10", muts: with(base, ten), want: []string{r(10)}},
			}
			if cat.buyerVAT {
				cases = append(cases, ruleCase{name: "02 to 04 buyer", muts: with(base, one(`schemeID="VA">FR99999999999`, `schemeID="XY">FR99999999999`)), want: []string{r(2), r(3), r(4)}})
			}
			if cat.code == "E" {
				// A second breakdown in E breaks 01, and its taxable
				// amount of 0.00 is not the category's 57.00.
				extra := "<ram:ApplicableTradeTax><ram:CalculatedAmount>0.00</ram:CalculatedAmount><ram:ExemptionReason>Exempt</ram:ExemptionReason>" +
					"<ram:BasisAmount>0.00</ram:BasisAmount><ram:CategoryCode>E</ram:CategoryCode>" + rate0 + "</ram:ApplicableTradeTax>"
				cases = append(cases, ruleCase{name: "01 twice", muts: with(base, nth(1, "<ram:SpecifiedTradeAllowanceCharge>", extra+"<ram:SpecifiedTradeAllowanceCharge>")), want: []string{r(1), r(8)}})
			}
			if cat.code == "K" {
				cases = append(cases,
					ruleCase{name: "11", muts: with(base, one(deliveredOn, "")), want: []string{"BR-IC-11"}},
					ruleCase{name: "11 invoicing period", muts: with(base, one(deliveredOn, ""), one("<ram:SpecifiedTradeSettlementPaymentMeans>", period+"<ram:SpecifiedTradeSettlementPaymentMeans>"))},
					ruleCase{name: "12", muts: with(base, cut("<ram:ShipToTradeParty>", "</ram:ShipToTradeParty>")), want: []string{"BR-IC-12"}},
				)
			}
			if cat.code == "AE" {
				// A buyer legal registration identifier stands in for the
				// buyer VAT identifier.
				cases = append(cases, ruleCase{name: "02 buyer legal id", muts: with(base,
					one(`<ram:SpecifiedTaxRegistration><ram:ID schemeID="VA">FR99999999999</ram:ID></ram:SpecifiedTaxRegistration>`,
						`<ram:SpecifiedLegalOrganization><ram:ID>RCS 999</ram:ID></ram:SpecifiedLegalOrganization>`))})
			}
			runCases(t, notSubject, cases)
		})
	}
}

// TestRulesNotSubject judges the rules of category O, not subject to VAT.
func TestRulesNotSubject(t *testing.T) {
	withRate := func(n int) mut { return nth(n, categoryO, categoryO+rate0) }
	runCases(t, notSubject, []ruleCase{
		{name: "BR-O-01", muts: []mut{one(breakdownO, "<ram:ApplicableTradeTax>"+taxO+exemptO+basisO+categoryO+"</ram:ApplicableTradeTax>"+breakdownO)}, want: []string{"BR-O-01"}},
		{name: "BR-O-02 to 04 seller", muts: []mut{nth(1, addressO, sellerVAO)}, want: []string{"BR-O-02", "BR-O-03", "BR-O-04"}},
		{name: "BR-O-02 to 04 buyer", muts: []mut{nth(2, addressO, buyerVAO)}, want: []string{"BR-O-02", "BR-O-03", "BR-O-04"}},
		{name: "BR-O-05 to 07", muts: []mut{withRate(chargeN), withRate(allowanceN), withRate(lineN)}, want: []string{"BR-O-05", "BR-O-06", "BR-O-07"}},
		{name: "BR-O-08", muts: []mut{one(basisO, "<ram:BasisAmount>57.01</ram:BasisAmount>")}, want: []string{"BR-O-08"}},
		{name: "BR-O-09", muts: []mut{one(taxO, "<ram:CalculatedAmount>1.00</ram:CalculatedAmount>")}, want: []string{"BR-O-09", "BR-CO-14", "BR-CO-17"}},
		{name: "BR-O-10", muts: []mut{one(exemptO, "")}, want: []string{"BR-O-10"}},
		{name: "BR-O-11", muts: []mut{one(breakdownO, "<ram:ApplicableTradeTax>"+taxO+"<ram:BasisAmount>0.00</ram:BasisAmount><ram:CategoryCode>S</ram:CategoryCode>"+
			"<ram:RateApplicablePercent>19</ram:RateApplicablePercent></ram:ApplicableTradeTax>"+breakdownO)}, want: []string{"BR-O-11"}},
		{name: "BR-O-12", muts: []mut{nth(lineN, categoryO, "<ram:CategoryCode>S</ram:CategoryCode><ram:RateApplicablePercent>19</ram:RateApplicablePercent>")},
			want: []string{"BR-O-08", "BR-O-12", "BR-S-01", "BR-S-02"}},
		{name: "BR-O-13", muts: []mut{nth(allowanceN, categoryO, "<ram:CategoryCode>E</ram:CategoryCode>"+rate0)},
			want: []string{"BR-E-01", "BR-E-03", "BR-O-08", "BR-O-13"}},
		{name: "BR-O-14", muts: []mut{nth(chargeN, categoryO, "<ram:CategoryCode>E</ram:CategoryCode>"+rate0)},
			want: []string{"BR-E-01", "BR-E-04", "BR-O-08", "BR-O-14"}},
		{name: "BR-16", muts: []mut{cut("<ram:IncludedSupplyChainTradeLineItem>", "</ram:IncludedSupplyChainTradeLineItem>")},
			want: []string{"BR-16", "BR-CO-10", "BR-O-08"}},
		{name: "BR-CO-18", muts: []mut{cut(breakdownO, "</ram:ApplicableTradeTax>")},
			want: []string{"BR-CO-18", "BR-O-01"}},
		{name: "BR-CO-26", muts: []mut{one("<ram:ID>VR 1234</ram:ID>", "")}, want: []string{"BR-CO-26"}},
		{name: "BR-49 direct debit", muts: []mut{one("<ram:TypeCode>59</ram:TypeCode>", "")}, want: []string{"BR-49"}},
	})
}

// TestRulesCanaryCeutaMelilla judges the rules of categories L (IGIC) and M
// (IPSI), which follow S: a rate per breakdown, no exemption reason.
func TestRulesCanaryCeutaMelilla(t *testing.T) {
	for _, cat := range []struct{ code, prefix string }{{"L", "BR-IP"}, {"M", "BR-IG"}} {
		t.Run(cat.code, func(t *testing.T) {
			elem := "<ram:CategoryCode>" + cat.code + "</ram:CategoryCode>"
			base := []mut{all(categoryS, elem)}
			r := func(n int) string { return fmt.Sprintf("%s-%02d", cat.prefix, n) }
			allowance := strings.Replace(allowanceRate, categoryS, elem, 1)
			charge := strings.Replace(chargeRate, categoryS, elem, 1)
			negative := "<ram:RateApplicablePercent>-1</ram:RateApplicablePercent></ram:CategoryTradeTax>"
			cases := []ruleCase{
				{name: "valid", muts: base},
				{name: "01", muts: with(base, all("\n        "+elem, "\n        <ram:CategoryCode>AA</ram:CategoryCode>")), want: []string{r(1), "BR-CL-18"}},
				{name: "02 to 04", muts: with(base, one(sellerVA, `<ram:ID schemeID="XY">DE999999999</ram:ID>`)), want: []string{r(2), r(3), r(4)}},
				{name: "05", muts: with(base, one(lineA3Rate, "<ram:RateApplicablePercent>-1</ram:RateApplicablePercent>")), want: []string{r(5), r(8)}},
				{name: "06", muts: with(base, one(allowance, elem+negative)), want: []string{r(6), r(8)}},
				{name: "07", muts: with(base, one(charge, elem+negative)), want: []string{r(7), r(8)}},
				{name: "08", muts: with(base, basis19Plus1...), want: []string{r(8)}},
				{name: "10", muts: with(base, one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>4.90</ram:CalculatedAmount><ram:ExemptionReasonCode>VATEX-EU-79-C</ram:ExemptionReasonCode>")), want: []string{r(10)}},
				// EN 16931 checks no tax amount for these categories; only
				// BR-CO-17 and the totals do.
				{name: "09 unchecked", muts: with(base, one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>6.00</ram:CalculatedAmount>")), want: []string{"BR-CO-14", "BR-CO-17"}},
			}
			// A line at 0% is IGIC's BR-IP-05 but within IPSI's BR-IG-05;
			// either way the 19% breakdown loses the line.
			zero := ruleCase{name: "05 zero", muts: with(base, one(lineA3Rate, "<ram:RateApplicablePercent>0</ram:RateApplicablePercent>")), want: []string{r(8)}}
			if cat.code == "L" {
				zero.want = []string{r(5), r(8)}
			}
			runCases(t, standard, append(cases, zero))
		})
	}
}

func TestRulesReverseCharge(t *testing.T) {
	runCases(t, reverseCharge, []ruleCase{
		{name: "BR-AE-02 and 04", muts: []mut{one(`schemeID="VA">ATU99999999`, `schemeID="XY">ATU99999999`)}, want: []string{"BR-AE-02", "BR-AE-04"}},
		// The VAT identifier is also the seller's only identifier (BR-CO-26).
		{name: "seller", muts: []mut{one(`schemeID="VA">DE999999999`, `schemeID="XY">DE999999999`)}, want: []string{"BR-AE-02", "BR-AE-04", "BR-CO-26", "BR-E-02"}},
		// Each category's taxable amount is its own.
		{name: "BR-AE-08", muts: []mut{one("<ram:BasisAmount>820.00</ram:BasisAmount>", "<ram:BasisAmount>822.00</ram:BasisAmount>")}, want: []string{"BR-AE-08"}},
		{name: "BR-E-08", muts: []mut{one("<ram:BasisAmount>100.00</ram:BasisAmount>", "<ram:BasisAmount>98.00</ram:BasisAmount>")}, want: []string{"BR-E-08"}},
		{name: "BR-61 proprietary", muts: []mut{one("<ram:ProprietaryID>4711-0815</ram:ProprietaryID>", "")}, want: []string{"BR-50", "BR-61", "CII-SR-470"}},
		{name: "BR-CO-09 buyer", muts: []mut{one("ATU99999999", "U99999999")}, want: []string{"BR-CO-09"}},
		{name: "BR-CO-09 tax representative", muts: []mut{one("</ram:BuyerTradeParty>", strings.Replace(taxRep, "NL999999999B01", "999999999B01", 1))}, want: []string{"BR-CO-09"}},
	})
}

func TestRulesOrder(t *testing.T) {
	doc := apply(t, fixture(t, standard), []mut{
		one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>4.91</ram:CalculatedAmount>"),
		one(">35.30<", ">35.31<"),
		one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265.31</ram:GrandTotalAmount>"),
		one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:DuePayableAmount>250.02</ram:DuePayableAmount>"),
		one(sellerVA, `<ram:ID schemeID="VA">XX999999999</ram:ID>`),
		one("<ram:LineID>A3</ram:LineID>", "<ram:LineID/>"),
		one("<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode/>"),
		one("<ram:Reason>Volume discount</ram:Reason>", ""),
	})
	var got []string
	for _, f := range judgeXML(t, doc) {
		got = append(got, f.Rule+" "+f.Severity.String())
	}
	want := []string{"BR-04 fatal", "BR-21 fatal", "BR-42 fatal", "BR-CL-01 fatal", "BR-CO-09 fatal", "BR-CO-16 fatal", "BR-CO-23 fatal", "BR-CO-17 warning"}
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("order %v, want %v", got, want)
	}

	for _, p := range [][2]string{
		{"BR-2", "BR-10"}, {"BR-01", "BR-CO-04"}, {"BR-CO-04", "BR-CO-10"}, {"BR-DEC-23", "BR-E-01"},
		{"BR-S-10", RuleSyntax}, {"BR-65", "BR-AE-01"}, {"BR-IC-01", "BR-IG-01"},
		{"BR-01", "BR-1"}, {"2", "BR-1"},
	} {
		if !lessRule(p[0], p[1]) || lessRule(p[1], p[0]) {
			t.Errorf("%s should sort before %s", p[0], p[1])
		}
	}
}

func TestRulesMessages(t *testing.T) {
	for _, tc := range []struct {
		muts []mut
		want string
	}{
		{[]mut{one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>266.30</ram:GrandTotalAmount>"),
			one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:DuePayableAmount>251.00</ram:DuePayableAmount>")},
			"BR-CO-15 fatal: the invoice total with VAT (BT-112) is 266.30, but the total without VAT plus VAT (BT-109 + BT-110) is 265.30"},
		{[]mut{one("<ram:LineTotalAmount>120.00</ram:LineTotalAmount>", "<ram:LineTotalAmount>12O.00</ram:LineTotalAmount>")},
			`syntax fatal: the net amount (BT-131) of invoice line "A1" is "12O.00", which is not a decimal number`},
		{[]mut{one(lineA3Rate, "<ram:RateApplicablePercent>0</ram:RateApplicablePercent>")},
			`BR-S-05 fatal: invoice line "A3" is in VAT category S (standard rated) with a VAT rate (BT-152) of 0%, which must be greater than zero`},
		{[]mut{one("<ram:CalculatedAmount>4.90</ram:CalculatedAmount>", "<ram:CalculatedAmount>4.91</ram:CalculatedAmount>"),
			one(">35.30<", ">35.31<"),
			one("<ram:GrandTotalAmount>265.30</ram:GrandTotalAmount>", "<ram:GrandTotalAmount>265.31</ram:GrandTotalAmount>"),
			one("<ram:DuePayableAmount>250.00</ram:DuePayableAmount>", "<ram:DuePayableAmount>250.01</ram:DuePayableAmount>")},
			"BR-CO-17 warning: VAT breakdown 2 has the tax amount (BT-117) 4.91, but its taxable amount 70.00 at 7% (BT-116 x BT-119 / 100) gives 4.90"},
	} {
		fs := judgeXML(t, apply(t, fixture(t, standard), tc.muts))
		rule, _, _ := strings.Cut(tc.want, " ")
		var got string
		for _, f := range fs {
			if f.Rule == rule {
				got = f.Rule + " " + f.Severity.String() + ": " + f.Message
				break
			}
		}
		if got != tc.want {
			t.Errorf("got  %s\nwant %s%s", got, tc.want, describe(fs))
		}
	}
}

// TestRulesHostile feeds Rules odd and oversized values; it must not panic.
func TestRulesHostile(t *testing.T) {
	big := strings.Repeat("9", 60)
	for _, doc := range []string{
		apply(t, fixture(t, standard), []mut{all("<ram:RateApplicablePercent>19.00</ram:RateApplicablePercent>", "<ram:RateApplicablePercent>"+big+"."+big[:3]+"</ram:RateApplicablePercent>")}),
		apply(t, fixture(t, standard), []mut{all("<ram:ActualAmount>", "<ram:ActualAmount>-"), all("<ram:BasisAmount>", "<ram:BasisAmount>+")}),
		apply(t, fixture(t, standard), []mut{all("<ram:LineTotalAmount>", "<ram:LineTotalAmount>."), all("<ram:CalculatedAmount>", "<ram:CalculatedAmount>--")}),
		apply(t, fixture(t, notSubject), []mut{all(categoryO, "<ram:CategoryCode></ram:CategoryCode>")}),
		`<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="x"><rsm:SupplyChainTradeTransaction>` +
			strings.Repeat("<ram:IncludedSupplyChainTradeLineItem/>", 200) + `<ram:ApplicableHeaderTradeSettlement>` +
			strings.Repeat("<ram:ApplicableTradeTax><ram:CategoryCode>S</ram:CategoryCode><ram:RateApplicablePercent>1e9</ram:RateApplicablePercent></ram:ApplicableTradeTax>", 50) +
			strings.Repeat("<ram:SpecifiedTradeAllowanceCharge/>", 50) +
			`</ram:ApplicableHeaderTradeSettlement></rsm:SupplyChainTradeTransaction></rsm:CrossIndustryInvoice>`,
	} {
		fs := judgeXML(t, doc)
		if len(fs) == 0 {
			t.Errorf("no findings on a broken invoice")
		}
		again := judgeXML(t, doc)
		if describe(fs) != describe(again) {
			t.Errorf("findings differ between runs")
		}
	}
}
