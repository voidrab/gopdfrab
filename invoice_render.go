package gopdfrab

import "github.com/voidrab/gopdfrab/internal/invoicehtml"

// ErrInvoiceLanguage is returned by RenderInvoiceHTML for a language other
// than "de" or "en", for errors.Is.
var ErrInvoiceLanguage = invoicehtml.ErrLanguage

// RenderInvoiceHTML renders an invoice's content as a self-contained HTML
// document for people to read: the seller and buyer, the dates and
// references, the lines, allowances and charges, the VAT breakdown, the
// totals, the payment means and terms, and the notes. lang is "de" for
// German or "en" for English, which also sets the number format: 1.234,56 €
// or €1,234.56. Any other language is an error matching ErrInvoiceLanguage.
//
// The page carries its own CSS and nothing else: no script, font, image or
// link to another resource, and every value from the invoice is escaped, so
// the result is safe to show for an invoice from an unknown sender. It
// shows the content as the XML states it and does not judge it.
func RenderInvoiceHTML(data *InvoiceData, lang string) ([]byte, error) {
	return invoicehtml.Render(data, lang)
}
