package invoiceexport

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

// CSVOptions controls CSV. The zero value writes what German Excel opens
// directly: semicolons, decimal commas, one row per invoice.
type CSVOptions struct {
	// Separator is the field separator; zero means ';'.
	Separator rune
	// DecimalPoint writes amounts with a point, as the XML has them, instead
	// of a decimal comma.
	DecimalPoint bool
	// Lines writes one row per invoice line, each with the columns of its
	// invoice in front, instead of one row per invoice. An invoice without
	// lines then has no row.
	Lines bool
}

var csvInvoiceColumns = []string{
	"number", "issueDate", "dueDate", "sellerName", "sellerVatId", "buyerName",
	"currency", "netTotal", "vatTotal", "grossTotal", "amountDue", "iban", "buyerReference",
}

var csvLineColumns = []string{
	"lineId", "lineName", "quantity", "unitCode", "netPrice", "vatCategory", "vatRate", "lineNetAmount",
}

// CSV writes a header row and then a row for each invoice in cs, or for each
// of their lines with o.Lines. The columns are number, issueDate, dueDate,
// sellerName, sellerVatId, buyerName, currency, netTotal, vatTotal,
// grossTotal, amountDue, iban (the first payment account's) and
// buyerReference; in lines mode lineId, lineName, quantity, unitCode,
// netPrice, vatCategory, vatRate and lineNetAmount follow. Dates are ISO 8601.
func CSV(cs []*einvoice.Content, w io.Writer, o CSVOptions) error {
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	if o.Separator != 0 {
		cw.Comma = o.Separator
	}
	num := func(a einvoice.Amount) string {
		s := amount(a)
		if !o.DecimalPoint {
			s = strings.ReplaceAll(s, ".", ",")
		}
		return s
	}
	head := csvInvoiceColumns
	if o.Lines {
		head = append(append([]string{}, head...), csvLineColumns...)
	}
	if err := cw.Write(head); err != nil {
		return err
	}
	for _, c := range cs {
		if c == nil {
			return errors.New("invoiceexport: no invoice content")
		}
		iban := ""
		for _, p := range c.Payments {
			if p.IBAN != "" {
				iban = p.IBAN
				break
			}
		}
		row := []string{
			c.ID, isoDate(c.IssueDate), isoDate(c.DueDate), c.Seller.Name, c.Seller.VATID, c.Buyer.Name,
			c.Currency, num(c.Totals.TaxBasis), num(c.Totals.TaxTotal), num(c.Totals.GrandTotal),
			num(c.Totals.DuePayable), iban, c.BuyerRef,
		}
		if !o.Lines {
			if err := cw.Write(row); err != nil {
				return err
			}
			continue
		}
		for _, l := range c.Lines {
			r := append(append([]string{}, row...),
				l.ID, l.Name, num(l.Quantity), l.Unit, num(l.NetPrice), l.VATCategory, num(l.VATRate), num(l.NetAmount))
			if err := cw.Write(r); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}
