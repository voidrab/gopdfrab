package invoiceexport

import (
	"errors"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

// ErrBUKeyRequired is returned by DATEV, wrapped, for an invoice whose VAT
// needs a BU key the options do not give: a rate without an entry in
// DATEVOptions.BUKeys, or a reverse charge (AE) or intra-community (K)
// category without an entry in DATEVOptions.CategoryBUKeys. Guessing a key
// there would book the input VAT wrongly, so the export stops instead.
var ErrBUKeyRequired = errors.New("invoiceexport: a BU key is required")

// DATEVOptions controls DATEV. The zero value needs only the two numbers
// that identify the client in DATEV, and writes SKR03 bookings with the
// defaults below. The account numbers and BU keys are starting points to be
// confirmed with the tax advisor; they are not tax advice.
type DATEVOptions struct {
	// ConsultantNumber is the Beraternummer and ClientNumber the
	// Mandantennummer, as the DATEV software knows the client.
	ConsultantNumber, ClientNumber int

	// FiscalYearStart is the first day of the fiscal year. The zero value
	// means 1 January of the year of the earliest invoice.
	FiscalYearStart time.Time
	// AccountLength is the length of the general ledger accounts, 4 to 8;
	// zero means 4.
	AccountLength int
	// Label names the batch in DATEV (Bezeichnung); at most 30 characters
	// are written.
	Label string
	// Currency is the batch's currency code; the zero value takes the first
	// invoice's. Every invoice must be in it.
	Currency string
	// Created is the time written to the header; the zero value means now.
	Created time.Time
	// SKR is the chart of accounts the batch is booked in, "03" or "04";
	// the zero value means "03". It only labels the batch: the defaults
	// below are SKR03 accounts.
	SKR string

	// CreditorAccount is the Gegenkonto, the creditor's account; zero means
	// 70000.
	CreditorAccount int
	// ExpenseAccounts maps a VAT rate, as "19" or "7" (a decimal without
	// trailing zeros), or for a category other than S its code, as "O", to
	// the expense account booked. Entries replace the default.
	ExpenseAccounts map[string]int
	// DefaultExpenseAccount is the expense account for what ExpenseAccounts
	// does not name; zero means 4900 (SKR03: sonstige betriebliche
	// Aufwendungen). Accounts with a tax automatism, such as 3400, refuse a
	// BU key in DATEV, so none of the defaults is one.
	DefaultExpenseAccount int
	// BUKeys maps a VAT rate of category S, spelled like ExpenseAccounts's
	// keys, to its BU key. Entries replace the defaults 19 to 9 and 7 to 8,
	// which are the SKR03 and SKR04 keys for input VAT at 19% and 7%.
	BUKeys map[string]int
	// CategoryBUKeys maps a VAT category other than S to its BU key. A
	// reverse charge (AE) or intra-community (K) invoice cannot be booked
	// without one, because the key decides how the VAT is declared; there is
	// no default. Exempt and not-subject categories (E, Z, G, L, M, O) are
	// booked without a key unless one is given.
	CategoryBUKeys map[string]int
}

// DATEV writes invoices received, as a DATEV Buchungsstapel in the EXTF
// format, category 21, format version 700, in Windows-1252. cs is a list of
// incoming invoices: the seller is the creditor.
//
// The file has the header line, a line of column names, and then one booking
// per VAT category and rate of each invoice (Konto, the expense account, to
// Gegenkonto, the creditor), for the gross amount of that rate: the
// breakdown's basis plus its tax. Rounding and prepayments are not booked.
// A credit note books to the credit side. The record has the first 14 of the
// format's fields: amount, debit or credit, currency, the empty rate and
// base amount fields, Konto, Gegenkonto, BU key, Belegdatum (DDMM), Belegfeld
// 1 (the invoice number, 36 characters at most, with characters DATEV does
// not allow there replaced by '-'), the empty Belegfeld 2 and Skonto, and
// Buchungstext (the seller's name, 60 characters at most). A rate without a
// BU key, and an AE or K invoice without a category key, fail with
// ErrBUKeyRequired; see DATEVOptions.
//
// The layout is DATEV's EXTF format for the Buchungsstapel, format version
// 13. It was written from the format description as remembered, without
// reading the current specification, so check a first export against the
// import of the DATEV software.
func DATEV(cs []*einvoice.Content, w io.Writer, o DATEVOptions) error {
	if len(cs) == 0 {
		return errors.New("invoiceexport: no invoices to export")
	}
	o = o.withDefaults()
	var first, last time.Time
	for _, c := range cs {
		if c == nil {
			return errors.New("invoiceexport: no invoice content")
		}
		if !c.IssueDate.Set {
			return fmt.Errorf("invoiceexport: invoice %q has no issue date", c.ID)
		}
		t := c.IssueDate.Time
		if first.IsZero() || t.Before(first) {
			first = t
		}
		if t.After(last) {
			last = t
		}
		if o.Currency == "" {
			o.Currency = c.Currency
		}
		if c.Currency != o.Currency {
			return fmt.Errorf("invoiceexport: invoice %q is in %q, the batch in %q", c.ID, c.Currency, o.Currency)
		}
	}
	if o.FiscalYearStart.IsZero() {
		o.FiscalYearStart = time.Date(first.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	}

	var b strings.Builder
	writeRecord(&b, []string{
		quote("EXTF"), "700", "21", quote("Buchungsstapel"), "13",
		o.Created.Format("20060102150405") + fmt.Sprintf("%03d", o.Created.Nanosecond()/1e6),
		"", quote("RE"), quote("gopdfrab"), quote(""),
		strconv.Itoa(o.ConsultantNumber), strconv.Itoa(o.ClientNumber),
		o.FiscalYearStart.Format("20060102"), strconv.Itoa(o.AccountLength),
		first.Format("20060102"), last.Format("20060102"),
		quote(truncate(o.Label, 30)), quote(""), "1", "0", "0", quote(o.Currency),
		"", quote(""), "", "", quote(o.SKR), quote(""), "", "", quote(""),
	})
	cols := []string{
		"Umsatz (ohne Soll/Haben-Kz)", "Soll/Haben-Kennzeichen", "WKZ Umsatz", "Kurs",
		"Basis-Umsatz", "WKZ Basis-Umsatz", "Konto", "Gegenkonto (ohne BU-Schlüssel)",
		"BU-Schlüssel", "Belegdatum", "Belegfeld 1", "Belegfeld 2", "Skonto", "Buchungstext",
	}
	for i := range cols {
		cols[i] = quote(cols[i])
	}
	writeRecord(&b, cols)

	for _, c := range cs {
		if err := o.bookings(&b, c); err != nil {
			return err
		}
	}
	_, err := w.Write(encodeCP1252(b.String()))
	return err
}

func (o DATEVOptions) withDefaults() DATEVOptions {
	if o.AccountLength == 0 {
		o.AccountLength = 4
	}
	if o.Created.IsZero() {
		o.Created = time.Now()
	}
	if o.SKR == "" {
		o.SKR = "03"
	}
	if o.CreditorAccount == 0 {
		o.CreditorAccount = 70000
	}
	if o.DefaultExpenseAccount == 0 {
		o.DefaultExpenseAccount = 4900
	}
	bu := map[string]int{"19": 9, "7": 8}
	for k, v := range o.BUKeys {
		bu[k] = v
	}
	o.BUKeys = bu
	return o
}

// creditNotes are the invoice type codes (UNTDID 1001) that reverse an
// invoice: credit notes.
var creditNotes = map[string]bool{"81": true, "83": true, "261": true, "262": true, "296": true, "308": true, "381": true, "532": true}

// bookings writes the bookings of one invoice, one per breakdown.
func (o DATEVOptions) bookings(b *strings.Builder, c *einvoice.Content) error {
	if len(c.VAT) == 0 {
		return fmt.Errorf("invoiceexport: invoice %q has no VAT breakdown to book", c.ID)
	}
	for _, v := range c.VAT {
		if !v.Basis.Set || !v.Tax.Set {
			return fmt.Errorf("invoiceexport: invoice %q has a VAT breakdown without readable amounts", c.ID)
		}
		gross := new(big.Rat).Add(v.Basis.Rat(), v.Tax.Rat())
		rate := rateKey(v.Rate)
		key, account := "", 0
		var bu int
		var ok bool
		if v.Category == "S" {
			account = o.DefaultExpenseAccount
			if a, found := o.ExpenseAccounts[rate]; found {
				account = a
			}
			if bu, ok = o.BUKeys[rate]; !ok {
				return fmt.Errorf("%w: invoice %q has VAT at %s%%; add the rate to BUKeys", ErrBUKeyRequired, c.ID, rate)
			}
		} else {
			account = o.DefaultExpenseAccount
			if a, found := o.ExpenseAccounts[v.Category]; found {
				account = a
			}
			bu, ok = o.CategoryBUKeys[v.Category]
			if !ok && (v.Category == "AE" || v.Category == "K") {
				return fmt.Errorf("%w: invoice %q has VAT category %s; add it to CategoryBUKeys", ErrBUKeyRequired, c.ID, v.Category)
			}
		}
		if ok {
			key = strconv.Itoa(bu)
		}
		side := "S"
		if creditNotes[c.TypeCode] {
			side = "H"
		}
		if gross.Sign() < 0 {
			gross.Neg(gross)
			side = map[string]string{"S": "H", "H": "S"}[side]
		}
		if gross.Sign() == 0 {
			continue
		}
		writeRecord(b, []string{
			strings.Replace(gross.FloatString(2), ".", ",", 1), quote(side), quote(c.Currency),
			"", "", "", strconv.Itoa(account), strconv.Itoa(o.CreditorAccount), key,
			c.IssueDate.Time.Format("0201"), quote(belegfeld(c.ID)), "", "",
			quote(truncate(c.Seller.Name, 60)),
		})
	}
	return nil
}

// rateKey spells a VAT rate as the options key it: a decimal without
// trailing zeros, "19" for 19.00.
func rateKey(a einvoice.Amount) string {
	if !a.Set {
		return strings.TrimSpace(a.Text)
	}
	s := a.Rat().FloatString(4)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// belegfeld returns an invoice number as Belegfeld 1 takes it: letters,
// digits and $ & % * + - / and space, 36 characters at most.
func belegfeld(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == ' ',
			strings.ContainsRune("$&%*+-/", r):
			return r
		}
		return '-'
	}, s)
	return truncate(s, 36)
}

// truncate cuts s to at most n characters, never inside one.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// quote returns s as a DATEV string: in double quotes, with a double quote
// inside doubled and line breaks made spaces.
func quote(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", `"`, `""`).Replace(s)
	return `"` + s + `"`
}

// writeRecord writes fields as one semicolon separated line ending in CRLF.
func writeRecord(b *strings.Builder, fields []string) {
	b.WriteString(strings.Join(fields, ";"))
	b.WriteString("\r\n")
}
