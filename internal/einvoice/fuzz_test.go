package einvoice

import (
	"os"
	"testing"
)

// FuzzContent feeds arbitrary CII or UBL XML to Read, Rules and Match, which must not
// panic and must give the same answer twice.
func FuzzContent(f *testing.F) {
	for _, name := range []string{"standard.xml", "reverse-charge.xml", "not-subject.xml",
		"ubl-standard.xml", "ubl-xrechnung.xml"} {
		if data, err := os.ReadFile("testdata/" + name); err == nil {
			f.Add(data, "Rechnung 1.234,56 EUR")
		}
	}
	f.Add([]byte("<CrossIndustryInvoice/>"), "")
	f.Add([]byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`), "")
	f.Fuzz(func(t *testing.T, data []byte, text string) {
		c, err := Read(data)
		if err != nil {
			return
		}
		a, b := Rules(c), Rules(c)
		if len(a) != len(b) {
			t.Fatalf("Rules differs between runs: %d and %d findings", len(a), len(b))
		}
		Match(c, []string{text, ""})
	})
}
