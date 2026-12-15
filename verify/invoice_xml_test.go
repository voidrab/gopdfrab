package verify

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestInvoiceXML(t *testing.T) {
	data, err := os.ReadFile("../testdata/invoice/factur-x-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	res, err := VerifyInvoiceXML(data)
	if err != nil || !res.Valid || !res.RulesChecked || res.Profile != InvoiceEN16931 {
		t.Fatalf("VerifyInvoiceXML: %v, %+v", err, res)
	}
	out, err := RenderInvoiceHTML(res.Data, "en")
	if err != nil || !strings.Contains(string(out), res.Data.ID) {
		t.Errorf("RenderInvoiceHTML: %v", err)
	}
	if _, err := ReadInvoiceXML([]byte("<a/>")); !errors.Is(err, ErrInvalidInvoice) {
		t.Errorf("ReadInvoiceXML of a non-invoice: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := VerifyInvoiceXMLContext(ctx, data); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled context: %v", err)
	}
}
