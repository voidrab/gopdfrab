package einvoice

import (
	"os"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) *Content {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// found returns the terms found and not found, in Match's order.
func found(fields []Field) (yes, no []string) {
	for _, f := range fields {
		if f.Found {
			yes = append(yes, f.Term)
		} else {
			no = append(no, f.Term)
		}
	}
	return yes, no
}

func TestMatchFindsValuesInTheirPrintedForms(t *testing.T) {
	c := readFixture(t, "standard.xml")
	fields := Match(c, nil)
	if len(fields) == 0 {
		t.Fatal("no fields looked for")
	}
	// Build a page that prints every value the way a German invoice would,
	// and one that prints them the English way.
	for _, style := range []string{"de", "en"} {
		var b strings.Builder
		b.WriteString("Rechnung Nr. " + c.ID + "\n")
		for _, f := range fields {
			switch f.Term {
			case "BT-2", "BT-9":
				var d Date
				if f.Term == "BT-2" {
					d = c.IssueDate
				} else {
					d = c.DueDate
				}
				if style == "de" {
					b.WriteString(d.Time.Format("02.01.2006") + "\n")
				} else {
					b.WriteString(d.Time.Format("January 2, 2006") + "\n")
				}
			case "BT-109", "BT-110", "BT-112", "BT-115":
				v := amountForms(parseAmount(f.Value).Rat())
				pick := v[0] // plain with a comma
				if style == "en" {
					pick = v[1] // plain with a point
				}
				b.WriteString("EUR " + pick + "\n")
			case "BT-84":
				// Printed in groups of four.
				iban := f.Value
				for i := 0; i < len(iban); i += 4 {
					end := i + 4
					if end > len(iban) {
						end = len(iban)
					}
					b.WriteString(iban[i:end] + " ")
				}
				b.WriteString("\n")
			case "BT-31":
				b.WriteString("USt-IdNr.: " + f.Value + "\n")
			}
		}
		got := Match(c, []string{"cover page", b.String()})
		_, no := found(got)
		if len(no) > 0 {
			t.Errorf("%s: not found: %v\npage:\n%s", style, no, b.String())
		}
		for _, f := range got {
			if f.Page != 2 {
				t.Errorf("%s: %s found on page %d, want 2", style, f.Term, f.Page)
			}
		}
	}
}

func TestMatchReportsMissingAndDifferentValues(t *testing.T) {
	c := readFixture(t, "standard.xml")
	got := Match(c, []string{"An invoice whose text shows nothing of its XML."})
	yes, no := found(got)
	if len(yes) != 0 || len(no) != len(got) {
		t.Fatalf("found %v on a page that shows none of them", yes)
	}
}

func TestMatchBoundaries(t *testing.T) {
	cases := []struct {
		text, value string
		want        bool
	}{
		{"Summe 119,00 EUR", "119.00", true},
		{"Summe 1.119,00 EUR", "119.00", false},
		{"Summe 1,119.00 USD", "119.00", false},
		{"Summe 1119,00", "119.00", false},
		{"Summe 119,005", "119.00", false},
		{"Total: 1 234,56", "1234.56", true},
		{"Total: 1.234,56", "1234.56", true},
		{"Total: 1,234.56", "1234.56", true},
		{"Total: 1'234.56", "1234.56", true},
		{"Gutschrift -50,00", "-50.00", true},
		{"Betrag 50,00", "-50.00", true},
		{"Betrag 50", "50.00", false},
	}
	for _, tc := range cases {
		got := findAny(newPage(tc.text), amountForms(parseAmount(tc.value).Rat()))
		if got != tc.want {
			t.Errorf("%q in %q: got %v, want %v", tc.value, tc.text, got, tc.want)
		}
	}
	if findAny(newPage("Rechnung R-2026-0011"), []string{normalize("R-2026-001")}) {
		t.Error("R-2026-001 found inside R-2026-0011")
	}
	if !findAny(newPage("Rechnung: R-2026-001."), []string{normalize("R-2026-001")}) {
		t.Error("R-2026-001 not found before a full stop")
	}
}

func TestMatchDates(t *testing.T) {
	d := parseDate("20260305", "102").Time
	for _, text := range []string{"05.03.2026", "5.3.2026", "05.03.26", "2026-03-05", "03/05/2026", "5. März 2026", "5 March 2026", "March 5, 2026", "5 mars 2026", "05. Mar 2026"} {
		if !findAny(newPage("vom "+text+" an"), dateForms(d)) {
			t.Errorf("date %q not found", text)
		}
	}
	for _, text := range []string{"15.03.2026", "05.03.2027", "06.03.2026"} {
		if findAny(newPage("vom "+text), dateForms(d)) {
			t.Errorf("date found in %q", text)
		}
	}
}

func TestMatchSkipsAbsentValues(t *testing.T) {
	got := Match(&Content{ID: "A-1"}, []string{"A-1"})
	if len(got) != 1 || !got[0].Found || got[0].Term != "BT-1" {
		t.Fatalf("got %+v, want only BT-1 found", got)
	}
	if Match(nil, nil) != nil {
		t.Error("Match(nil) is not nil")
	}
}

func TestMatchNegativeAndSpacedValues(t *testing.T) {
	c := &Content{
		ID:       "​", // nothing to look for once folded
		Payments: []PaymentMeans{{IBAN: "DE02 1203 0000 0000 2020 51"}},
		Totals:   Totals{GrandTotal: parseAmount("-1234.50")},
	}
	got := Match(c, []string{"Gutschrift: −1.234,50 EUR auf DE02120300000000202051"})
	yes, no := found(got)
	if strings.Join(yes, " ") != "BT-112 BT-84" || strings.Join(no, " ") != "BT-1" {
		t.Errorf("found %v, not found %v", yes, no)
	}
	if !findAny(newPage("-"), []string{"-"}) {
		t.Error("a lone minus is not found")
	}
	// A leading minus is judged by the digit after it.
	if findAny(newPage("3-5"), []string{"-5"}) || !findAny(newPage("x-5"), []string{"-5"}) {
		t.Error("-5 judged by its minus rather than its digit")
	}
	if findAny(newPage("R-1.5"), []string{"r-1"}) {
		t.Error("R-1 found inside R-1.5")
	}
}

func TestDateFormsInYearTwoThousand(t *testing.T) {
	d := parseDate("20000105", "102")
	if !findAny(newPage("Datum: 05.01.00"), dateForms(d.Time)) {
		t.Error("05.01.00 is not found for 2000-01-05")
	}
}
