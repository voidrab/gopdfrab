// Package invoiceexport turns the business content of an EN 16931 invoice,
// as internal/einvoice reads it, into the formats bookkeeping software takes:
// a JSON document, a CSV table and a DATEV Buchungsstapel. It reads Content
// and writes bytes; it parses nothing and judges nothing.
package invoiceexport

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

// Invoice is the JSON document JSON writes for one invoice. Keys are
// camelCase and fixed; a text that is empty in the XML is left out, and the
// lists are always present, empty if need be. Dates are ISO 8601 (YYYY-MM-DD,
// or YYYY-MM for a date given as a month). Amounts, quantities and rates are
// strings holding the number as the XML wrote it, never a float.
type Invoice struct {
	Number         string         `json:"number,omitempty"`         // BT-1
	TypeCode       string         `json:"typeCode,omitempty"`       // BT-3
	IssueDate      string         `json:"issueDate,omitempty"`      // BT-2
	DueDate        string         `json:"dueDate,omitempty"`        // BT-9
	Currency       string         `json:"currency,omitempty"`       // BT-5
	BuyerReference string         `json:"buyerReference,omitempty"` // BT-10
	Seller         Party          `json:"seller"`                   // BG-4
	Buyer          Party          `json:"buyer"`                    // BG-7
	Payment        Payment        `json:"payment"`                  // BG-16 and BT-20
	Lines          []Line         `json:"lines"`                    // BG-25
	VATBreakdown   []VATBreakdown `json:"vatBreakdown"`             // BG-23
	Totals         Totals         `json:"totals"`                   // BG-22
}

// Party is a seller or buyer.
type Party struct {
	Name         string  `json:"name,omitempty"`            // BT-27 / BT-44
	VATID        string  `json:"vatId,omitempty"`           // BT-31 / BT-48
	TaxNumber    string  `json:"taxRegistration,omitempty"` // BT-32, the tax registration identifier
	Address      Address `json:"address"`                   // BG-5 / BG-8
	Email        string  `json:"email,omitempty"`           // BT-34 / BT-49, the electronic address
	ContactEmail string  `json:"contactEmail,omitempty"`    // BT-43 / BT-58
}

// Address is a postal address.
type Address struct {
	Line1       string `json:"line1,omitempty"`
	Line2       string `json:"line2,omitempty"`
	Line3       string `json:"line3,omitempty"`
	PostCode    string `json:"postCode,omitempty"`
	City        string `json:"city,omitempty"`
	Subdivision string `json:"subdivision,omitempty"`
	Country     string `json:"country,omitempty"` // ISO 3166-1 alpha-2
}

// Payment is how the invoice is paid. The invoice's account holder name
// (BT-85) is not part of the content internal/einvoice reads, so it has no
// field here.
type Payment struct {
	Terms    string    `json:"terms,omitempty"` // BT-20
	Accounts []Account `json:"accounts"`        // one per payment means
}

// Account is one payment means.
type Account struct {
	TypeCode string `json:"typeCode,omitempty"` // BT-81
	IBAN     string `json:"iban,omitempty"`     // BT-84
	Account  string `json:"account,omitempty"`  // BT-84 when not an IBAN
	BIC      string `json:"bic,omitempty"`      // BT-86
}

// Line is an invoice line.
type Line struct {
	ID          string `json:"id,omitempty"`          // BT-126
	Name        string `json:"name,omitempty"`        // BT-153
	Quantity    string `json:"quantity,omitempty"`    // BT-129
	UnitCode    string `json:"unitCode,omitempty"`    // BT-130
	NetPrice    string `json:"netPrice,omitempty"`    // BT-146
	VATCategory string `json:"vatCategory,omitempty"` // BT-151
	VATRate     string `json:"vatRate,omitempty"`     // BT-152
	NetAmount   string `json:"netAmount,omitempty"`   // BT-131
}

// VATBreakdown is the VAT of one category and rate.
type VATBreakdown struct {
	Category     string `json:"category,omitempty"`     // BT-118
	Rate         string `json:"rate,omitempty"`         // BT-119
	Basis        string `json:"basis,omitempty"`        // BT-116
	Tax          string `json:"tax,omitempty"`          // BT-117
	ExemptReason string `json:"exemptReason,omitempty"` // BT-120
	ExemptCode   string `json:"exemptCode,omitempty"`   // BT-121
}

// Totals are the document totals.
type Totals struct {
	LineTotal      string `json:"lineTotal,omitempty"`      // BT-106
	AllowanceTotal string `json:"allowanceTotal,omitempty"` // BT-107
	ChargeTotal    string `json:"chargeTotal,omitempty"`    // BT-108
	NetTotal       string `json:"netTotal,omitempty"`       // BT-109, total without VAT
	VATTotal       string `json:"vatTotal,omitempty"`       // BT-110
	GrossTotal     string `json:"grossTotal,omitempty"`     // BT-112, total with VAT
	Prepaid        string `json:"prepaid,omitempty"`        // BT-113
	Rounding       string `json:"rounding,omitempty"`       // BT-114
	AmountDue      string `json:"amountDue,omitempty"`      // BT-115
}

// Document returns the JSON document's Go form for c.
func Document(c *einvoice.Content) Invoice {
	inv := Invoice{
		Number:         c.ID,
		TypeCode:       c.TypeCode,
		IssueDate:      isoDate(c.IssueDate),
		DueDate:        isoDate(c.DueDate),
		Currency:       c.Currency,
		BuyerReference: c.BuyerRef,
		Seller:         party(c.Seller),
		Buyer:          party(c.Buyer),
		Payment:        Payment{Terms: c.PaymentTerms, Accounts: []Account{}},
		Lines:          []Line{},
		VATBreakdown:   []VATBreakdown{},
		Totals: Totals{
			LineTotal:      amount(c.Totals.LineTotal),
			AllowanceTotal: amount(c.Totals.AllowanceTotal),
			ChargeTotal:    amount(c.Totals.ChargeTotal),
			NetTotal:       amount(c.Totals.TaxBasis),
			VATTotal:       amount(c.Totals.TaxTotal),
			GrossTotal:     amount(c.Totals.GrandTotal),
			Prepaid:        amount(c.Totals.Prepaid),
			Rounding:       amount(c.Totals.Rounding),
			AmountDue:      amount(c.Totals.DuePayable),
		},
	}
	for _, p := range c.Payments {
		inv.Payment.Accounts = append(inv.Payment.Accounts, Account{
			TypeCode: p.TypeCode, IBAN: p.IBAN, Account: p.Account, BIC: p.BIC,
		})
	}
	for _, l := range c.Lines {
		inv.Lines = append(inv.Lines, Line{
			ID:          l.ID,
			Name:        l.Name,
			Quantity:    amount(l.Quantity),
			UnitCode:    l.Unit,
			NetPrice:    amount(l.NetPrice),
			VATCategory: l.VATCategory,
			VATRate:     amount(l.VATRate),
			NetAmount:   amount(l.NetAmount),
		})
	}
	for _, v := range c.VAT {
		inv.VATBreakdown = append(inv.VATBreakdown, VATBreakdown{
			Category:     v.Category,
			Rate:         amount(v.Rate),
			Basis:        amount(v.Basis),
			Tax:          amount(v.Tax),
			ExemptReason: v.ExemptReason,
			ExemptCode:   v.ExemptCode,
		})
	}
	return inv
}

func party(p einvoice.Party) Party {
	return Party{
		Name:      p.Name,
		VATID:     p.VATID,
		TaxNumber: p.TaxNumber,
		Address: Address{
			Line1:       p.Address.Line1,
			Line2:       p.Address.Line2,
			Line3:       p.Address.Line3,
			PostCode:    p.Address.PostCode,
			City:        p.Address.City,
			Subdivision: p.Address.Subdivision,
			Country:     p.Address.Country,
		},
		Email:        p.Email,
		ContactEmail: p.Contact.Email,
	}
}

// JSON returns c as an indented JSON document of the Invoice shape, ending in
// a newline. It fails only for a nil c.
func JSON(c *einvoice.Content) ([]byte, error) {
	if c == nil {
		return nil, errors.New("invoiceexport: no invoice content")
	}
	// Document holds only strings, slices and structs, which always marshal.
	b, _ := json.MarshalIndent(Document(c), "", "  ")
	return append(b, '\n'), nil
}

// amount returns an amount as the XML wrote it, without surrounding space.
func amount(a einvoice.Amount) string { return strings.TrimSpace(a.Text) }

// isoDate returns d as ISO 8601, or "" when it was not read as a date.
func isoDate(d einvoice.Date) string {
	switch {
	case !d.Set:
		return ""
	case d.Format == "610":
		return d.Time.Format("2006-01")
	}
	return d.Time.Format("2006-01-02")
}
