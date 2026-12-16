package gopdfrab_test

import (
	"fmt"
	"time"

	"github.com/voidrab/gopdfrab"
)

// amount returns the amount written as s, which the example knows is one.
func amount(s string) gopdfrab.InvoiceAmount {
	a, err := gopdfrab.NewInvoiceAmount(s)
	if err != nil {
		panic(err)
	}
	return a
}

// ExampleBuildInvoiceXML builds a small XRechnung in Go, lets
// CompleteInvoice work out its amounts, writes the XML, judges it, and
// embeds it in a PDF as a PDF/A-3b invoice.
func ExampleBuildInvoiceXML() {
	inv := &gopdfrab.InvoiceData{
		ID:           "RE-2026-0001",
		TypeCode:     "380",
		IssueDate:    gopdfrab.NewInvoiceDate(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)),
		Currency:     "EUR",
		BuyerRef:     "04011000-12345-67", // the Leitweg-ID
		DeliveryDate: gopdfrab.NewInvoiceDate(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)),
		DueDate:      gopdfrab.NewInvoiceDate(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)),
		Seller: gopdfrab.InvoiceParty{
			Name:    "Hopper Woodworks GmbH",
			VATID:   "DE999999999",
			Address: gopdfrab.InvoiceAddress{Line1: "Burrow Lane 3", PostCode: "10115", City: "Berlin", Country: "DE"},
			Contact: gopdfrab.InvoiceContact{Name: "Erika Hase", Phone: "+49 30 1234567", Email: "erika.hase@hopper.example"},
			Email:   "invoices@hopper.example", EmailScheme: "EM",
		},
		Buyer: gopdfrab.InvoiceParty{
			Name:    "Stadt Musterhausen",
			Address: gopdfrab.InvoiceAddress{Line1: "Rathausplatz 1", PostCode: "12345", City: "Musterhausen", Country: "DE"},
			Email:   "rechnung@musterhausen.example", EmailScheme: "EM",
		},
		Payments: []gopdfrab.InvoicePaymentMeans{{TypeCode: "58", IBAN: "DE02120300000000202051"}},
		Lines: []gopdfrab.InvoiceLine{{
			ID: "1", Name: "Rabbit hutch, oak",
			Quantity: amount("2"), Unit: "H87", NetPrice: amount("50.00"),
			VATCategory: "S", VATRate: amount("19"),
		}},
	}

	// The line's net amount, the totals and the VAT breakdown follow from
	// the quantity, the price and the rate.
	if err := gopdfrab.CompleteInvoice(inv); err != nil {
		fmt.Println("complete:", err)
		return
	}
	fmt.Println("due:", inv.Totals.DuePayable.String(), inv.Currency)

	xml, err := gopdfrab.BuildInvoiceXML(inv, gopdfrab.InvoiceGuidelineXRechnung)
	if err != nil {
		fmt.Println("build:", err)
		return
	}
	res, err := gopdfrab.VerifyInvoiceXML(xml)
	if err != nil {
		fmt.Println("verify:", err)
		return
	}
	fmt.Println("xml:", res.Profile, "valid:", res.Valid, "rules:", len(res.Rules))

	// Embed the XML in a PDF; the result is a PDF/A-3b invoice.
	cr, err := gopdfrab.ConvertInvoiceBytes([]byte(plainPDF), gopdfrab.Invoice{XML: xml})
	if err != nil {
		fmt.Println("convert:", err)
		return
	}
	defer cr.Close()
	fmt.Println("pdf conformant:", cr.Result.Valid)

	// Output:
	// due: 119.00 EUR
	// xml: XRECHNUNG valid: true rules: 0
	// pdf conformant: true
}
