// Package invoicehtml renders an invoice's business content as a readable,
// self-contained HTML document, in German or English.
//
// The page has its own CSS and no script, font, image or link to anywhere
// else, and a content security policy that forbids loading any. Every value
// from the invoice is escaped.
package invoicehtml

import (
	"errors"
	"fmt"
	"html"
	"math/big"
	"strings"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

// ErrLanguage is returned by Render for a language other than "de" or "en".
var ErrLanguage = errors.New("invoicehtml: the language is not de or en")

// Render returns c as an HTML document in language lang, "de" or "en".
func Render(c *einvoice.Content, lang string) ([]byte, error) {
	if c == nil {
		return nil, errors.New("invoicehtml: no invoice")
	}
	var t *text
	switch lang {
	case "de":
		t = &german
	case "en":
		t = &english
	default:
		return nil, fmt.Errorf("%w: %q", ErrLanguage, lang)
	}
	w := &writer{t: t, cur: c.Currency}
	w.document(c)
	return []byte(w.b.String()), nil
}

// writer builds one document.
type writer struct {
	b   strings.Builder
	t   *text
	cur string // the invoice currency
}

func (w *writer) raw(s string)                { w.b.WriteString(s) }
func (w *writer) rawf(f string, a ...any)     { fmt.Fprintf(&w.b, f, a...) }
func esc(s string) string                     { return html.EscapeString(s) }
func (w *writer) heading(level int, s string) { w.rawf("<h%d>%s</h%d>\n", level, esc(s), level) }
func (w *writer) cell(tag, class, s string)   { w.rawf("<%s%s>%s</%s>", tag, classAttr(class), s, tag) }
func (w *writer) row(label, value string) {
	w.rawf("<tr><th>%s</th><td>%s</td></tr>\n", esc(label), value)
}
func (w *writer) rowIf(label, value string) {
	if value != "" {
		w.row(label, esc(value))
	}
}
func classAttr(c string) string {
	if c == "" {
		return ""
	}
	return ` class="` + c + `"`
}

const style = `
body{font-family:system-ui,-apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;color:#1c1c1c;background:#f4f4f2;margin:0;padding:24px;line-height:1.4}
main{max-width:960px;margin:0 auto;background:#fff;padding:32px 40px;border:1px solid #d8d8d4;border-radius:4px}
h1{font-size:1.6em;margin:0 0 4px}
h2{font-size:1.1em;margin:28px 0 8px;padding-bottom:4px;border-bottom:1px solid #d8d8d4}
h3{font-size:1em;margin:0 0 6px;color:#555;text-transform:uppercase;letter-spacing:.04em}
.sub{color:#555;margin:0 0 16px}
.parties{display:flex;flex-wrap:wrap;gap:24px}
.party{flex:1 1 280px}
.party p{margin:0 0 2px}
table{border-collapse:collapse;width:100%}
th,td{padding:5px 8px;text-align:left;vertical-align:top}
.meta th{width:34%;font-weight:600;color:#555;padding-left:0}
.grid th{background:#efefeb;border-bottom:1px solid #c8c8c2;font-size:.9em}
.grid td{border-bottom:1px solid #e6e6e2}
.num{text-align:right;white-space:nowrap}
.totals{max-width:520px;margin-left:auto}
.totals th{font-weight:400}
.totals td{text-align:right;white-space:nowrap}
.totals tr.due th,.totals tr.due td{font-weight:700;border-top:2px solid #1c1c1c}
.note{white-space:pre-wrap}
.foot{margin-top:32px;color:#777;font-size:.85em}
`

func (w *writer) document(c *einvoice.Content) {
	t := w.t
	title := w.typeName(c.TypeCode)
	if c.ID != "" {
		title += " " + c.ID
	}
	w.rawf("<!DOCTYPE html>\n<html lang=%q>\n<head>\n<meta charset=\"utf-8\">\n", t.lang)
	w.raw("<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'\">\n")
	w.raw("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	w.rawf("<title>%s</title>\n<style>%s</style>\n</head>\n<body>\n<main>\n", esc(title), style)

	w.rawf("<h1>%s</h1>\n", esc(title))
	if c.Seller.Name != "" {
		w.rawf("<p class=\"sub\">%s</p>\n", esc(c.Seller.Name))
	}

	w.raw("<table class=\"meta\">\n")
	w.rowIf(t.number, c.ID)
	w.row(t.typ, esc(w.typeName(c.TypeCode)))
	w.rowIf(t.issueDate, t.day(c.IssueDate))
	w.rowIf(t.deliveryDate, t.day(c.DeliveryDate))
	if p := c.InvoicePeriod; p.Given && (t.day(p.Start) != "" || t.day(p.End) != "") {
		w.row(t.period, esc(t.fromTo(t.day(p.Start), t.day(p.End))))
	}
	w.rowIf(t.dueDate, t.day(c.DueDate))
	w.rowIf(t.buyerRef, c.BuyerRef)
	w.rowIf(t.contractRef, c.ContractRef)
	for _, ref := range c.PrecedingRefs {
		w.rowIf(t.preceding, ref)
	}
	w.rowIf(t.currency, c.Currency)
	w.rowIf(t.guideline, c.Guideline)
	w.raw("</table>\n")

	w.raw("<div class=\"parties\">\n")
	w.party(t.seller, c.Seller)
	w.party(t.buyer, c.Buyer)
	w.party(t.shipTo, c.ShipTo)
	w.party(t.payee, c.Payee)
	w.party(t.taxRep, c.TaxRep)
	w.raw("</div>\n")

	w.lines(c)
	w.allowanceCharges(t.allowances, c.Allowances)
	w.allowanceCharges(t.charges, c.Charges)
	w.vat(c)
	w.totals(c)
	w.payment(c)

	if len(c.Notes) > 0 {
		w.heading(2, t.notes)
		for _, n := range c.Notes {
			w.rawf("<p class=\"note\">%s</p>\n", esc(n))
		}
	}
	w.rawf("<p class=\"foot\">%s</p>\n</main>\n</body>\n</html>\n", esc(t.generated))
}

// typeName names a UNTDID 1001 document type code.
func (w *writer) typeName(code string) string {
	if n, ok := w.t.types[code]; ok {
		return n
	}
	if code == "" {
		return w.t.invoice
	}
	return w.t.unknownType + " " + code
}

// party writes a party's block, or nothing for one the invoice lacks.
func (w *writer) party(label string, p einvoice.Party) {
	a := p.Address
	empty := p.Name == "" && p.VATID == "" && a.Line1 == "" && a.City == "" && p.Email == ""
	if !p.Given || empty {
		return
	}
	t := w.t
	w.rawf("<section class=\"party\">\n<h3>%s</h3>\n", esc(label))
	line := func(s string) {
		if s != "" {
			w.rawf("<p>%s</p>\n", esc(s))
		}
	}
	if p.Name != "" {
		w.rawf("<p><strong>%s</strong></p>\n", esc(p.Name))
	}
	if p.TradingName != "" && p.TradingName != p.Name {
		line(p.TradingName)
	}
	line(a.Line1)
	line(a.Line2)
	line(a.Line3)
	line(strings.TrimSpace(a.PostCode + " " + a.City))
	line(a.Subdivision)
	line(a.Country)
	labelled := func(label, v string) {
		if v != "" {
			w.rawf("<p>%s: %s</p>\n", esc(label), esc(v))
		}
	}
	labelled(t.vatID, p.VATID)
	labelled(t.taxNumber, p.TaxNumber)
	labelled(t.legalID, p.LegalID)
	// BT-34 and BT-49 are electronic addresses: an email address only
	// under scheme EM, otherwise a Leitweg-ID, a Peppol ID and the like.
	if p.EmailScheme == "EM" || p.EmailScheme == "" {
		labelled(t.email, p.Email)
	} else {
		labelled(t.endpoint, p.Email)
	}
	if c := p.Contact; c.Name != "" || c.Department != "" || c.Phone != "" || c.Email != "" {
		who := c.Name
		if who == "" {
			who = c.Department
		}
		labelled(t.contact, who)
		labelled(t.phone, c.Phone)
		if c.Email != p.Email {
			labelled(t.email, c.Email)
		}
	}
	w.raw("</section>\n")
}

func (w *writer) lines(c *einvoice.Content) {
	if len(c.Lines) == 0 {
		return
	}
	t := w.t
	w.heading(2, t.lines)
	w.raw("<table class=\"grid\">\n<thead><tr>")
	w.cell("th", "", esc(t.pos))
	w.cell("th", "", esc(t.item))
	w.cell("th", "num", esc(t.qty))
	w.cell("th", "num", esc(t.price))
	w.cell("th", "num", esc(t.vat))
	w.cell("th", "num", esc(t.lineNet))
	w.raw("</tr></thead>\n<tbody>\n")
	for _, l := range c.Lines {
		w.raw("<tr>")
		w.cell("td", "", esc(l.ID))
		item := esc(l.Name)
		if p := l.Period; p.Given && (t.day(p.Start) != "" || t.day(p.End) != "") {
			item += "<br><small>" + esc(t.fromTo(t.day(p.Start), t.day(p.End))) + "</small>"
		}
		for _, ac := range l.Allowances {
			item += "<br><small>" + esc(w.acText(ac, false)) + "</small>"
		}
		for _, ac := range l.Charges {
			item += "<br><small>" + esc(w.acText(ac, true)) + "</small>"
		}
		w.cell("td", "", item)
		w.cell("td", "num", w.quantity(l))
		price := w.money(l.NetPrice, 2)
		if l.BaseQty.Set && l.BaseQty.Rat().Cmp(big.NewRat(1, 1)) != 0 {
			price += " / " + esc(number(l.BaseQty, 0, t.lang)) + " " + w.unit(l.BaseUnit)
		}
		w.cell("td", "num", price)
		w.cell("td", "num", w.percent(l.VATRate))
		w.cell("td", "num", w.money(l.NetAmount, 2))
		w.raw("</tr>\n")
	}
	w.raw("</tbody>\n</table>\n")
}

// acText describes a line allowance or charge in one phrase.
func (w *writer) acText(ac einvoice.AllowanceCharge, charge bool) string {
	label := w.t.allowances
	sign := "-"
	if charge {
		label, sign = w.t.charges, "+"
	}
	s := label
	if ac.Reason != "" {
		s = ac.Reason
	}
	return s + ": " + sign + plain(w.money(ac.Amount, 2))
}

// plain undoes the escaping money applies, for text that is escaped again.
func plain(s string) string {
	return html.UnescapeString(strings.ReplaceAll(strings.ReplaceAll(s, "&nbsp;", " "), "</span>", ""))
}

func (w *writer) quantity(l einvoice.Line) string {
	if !l.Quantity.Set && l.Quantity.Text == "" {
		return ""
	}
	return esc(number(l.Quantity, 0, w.t.lang)) + " " + w.unit(l.Unit)
}

// unit returns a unit code's label, with the code as its tooltip, or just
// the escaped code when it has no label.
func (w *writer) unit(code string) string {
	if code == "" {
		return ""
	}
	if n, ok := w.t.units[code]; ok {
		return `<abbr title="` + esc(code) + `">` + esc(n) + `</abbr>`
	}
	return esc(code)
}

func (w *writer) percent(a einvoice.Amount) string {
	if !a.Set && a.Text == "" {
		return ""
	}
	if w.t.lang == "de" {
		return esc(number(a, 0, "de")) + "&nbsp;%"
	}
	return esc(number(a, 0, "en")) + "%"
}

// money formats a as an amount of the invoice currency, escaped.
func (w *writer) money(a einvoice.Amount, minDec int) string {
	if !a.Set && a.Text == "" {
		return ""
	}
	n := number(a, minDec, w.t.lang)
	if !a.Set {
		return esc(n)
	}
	sym := currencySymbol(w.cur)
	switch {
	case w.cur == "":
		return esc(n)
	case w.t.lang == "de":
		return esc(n) + "&nbsp;" + esc(sym)
	case sym != w.cur: // a symbol goes before the number
		return esc(sym) + esc(n)
	default:
		return esc(sym) + "&nbsp;" + esc(n)
	}
}

func currencySymbol(code string) string {
	switch code {
	case "EUR":
		return "€"
	case "USD":
		return "$"
	case "GBP":
		return "£"
	case "JPY":
		return "¥"
	}
	return code
}

// number formats a with the separators of lang. It shows at least minDec
// decimals, and more when the value as written has them, up to eight; a
// value that is not a number is shown as written.
func number(a einvoice.Amount, minDec int, lang string) string {
	if !a.Set {
		return a.Text
	}
	dec := a.Decimals()
	if dec > 8 {
		dec = 8
	}
	s := a.Rat().FloatString(dec)
	frac := ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s, frac = s[:i], s[i+1:]
	}
	for len(frac) > minDec && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
	}
	for len(frac) < minDec {
		frac += "0"
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	group, point := ",", "."
	if lang == "de" {
		group, point = ".", ","
	}
	var b strings.Builder
	if neg {
		b.WriteString("-")
	}
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteString(group)
		}
		b.WriteRune(r)
	}
	if frac != "" {
		b.WriteString(point + frac)
	}
	return b.String()
}

func (w *writer) allowanceCharges(title string, list []einvoice.AllowanceCharge) {
	if len(list) == 0 {
		return
	}
	t := w.t
	w.heading(2, title)
	w.raw("<table class=\"grid\">\n<thead><tr>")
	w.cell("th", "", esc(t.reason))
	w.cell("th", "num", esc(t.base))
	w.cell("th", "num", esc(t.percent))
	w.cell("th", "num", esc(t.vat))
	w.cell("th", "num", esc(t.amount))
	w.raw("</tr></thead>\n<tbody>\n")
	for _, ac := range list {
		w.raw("<tr>")
		reason := ac.Reason
		if ac.ReasonCode != "" {
			reason = strings.TrimSpace(reason + " (" + ac.ReasonCode + ")")
		}
		w.cell("td", "", esc(reason))
		w.cell("td", "num", w.money(ac.BaseAmount, 2))
		w.cell("td", "num", w.percent(ac.Percent))
		w.cell("td", "num", w.categoryRate(ac.VATCategory, ac.VATRate))
		w.cell("td", "num", w.money(ac.Amount, 2))
		w.raw("</tr>\n")
	}
	w.raw("</tbody>\n</table>\n")
}

// categoryRate writes a VAT category and rate as "S 19 %".
func (w *writer) categoryRate(cat string, rate einvoice.Amount) string {
	s := esc(cat)
	if r := w.percent(rate); r != "" {
		if s != "" {
			s += " "
		}
		s += r
	}
	return s
}

func (w *writer) vat(c *einvoice.Content) {
	if len(c.VAT) == 0 {
		return
	}
	t := w.t
	w.heading(2, t.vatBreakdown)
	w.raw("<table class=\"grid\">\n<thead><tr>")
	w.cell("th", "", esc(t.category))
	w.cell("th", "num", esc(t.rate))
	w.cell("th", "num", esc(t.basis))
	w.cell("th", "num", esc(t.tax))
	w.raw("</tr></thead>\n<tbody>\n")
	for _, v := range c.VAT {
		w.raw("<tr>")
		cat := esc(v.Category)
		if n, ok := t.categories[v.Category]; ok {
			cat = esc(v.Category + " " + n)
		}
		if v.ExemptReason != "" || v.ExemptCode != "" {
			cat += "<br><small>" + esc(strings.TrimSpace(v.ExemptReason+" "+v.ExemptCode)) + "</small>"
		}
		w.cell("td", "", cat)
		w.cell("td", "num", w.percent(v.Rate))
		w.cell("td", "num", w.money(v.Basis, 2))
		w.cell("td", "num", w.money(v.Tax, 2))
		w.raw("</tr>\n")
	}
	w.raw("</tbody>\n</table>\n")
}

func (w *writer) totals(c *einvoice.Content) {
	t, s := w.t, c.Totals
	w.heading(2, t.totals)
	w.raw("<table class=\"totals\">\n")
	row := func(class, label string, a einvoice.Amount, always bool) {
		if !always && !a.Set && a.Text == "" {
			return
		}
		w.rawf("<tr%s><th>%s</th><td>%s</td></tr>\n", classAttr(class), esc(label), w.money(a, 2))
	}
	row("", t.lineTotal, s.LineTotal, true)
	row("", t.allowanceTotal, s.AllowanceTotal, false)
	row("", t.chargeTotal, s.ChargeTotal, false)
	row("", t.taxBasis, s.TaxBasis, true)
	row("", t.taxTotal, s.TaxTotal, true)
	if a := s.TaxTotalAcct; a.Set || a.Text != "" {
		// BT-111 is in the VAT accounting currency, not the invoice's.
		w.rawf("<tr><th>%s</th><td>%s %s</td></tr>\n", esc(t.taxTotalAcct), esc(number(a, 2, t.lang)), esc(c.TaxCurrency))
	}
	row("", t.grandTotal, s.GrandTotal, true)
	row("", t.prepaid, s.Prepaid, false)
	row("", t.rounding, s.Rounding, false)
	row("due", t.duePayable, s.DuePayable, true)
	w.raw("</table>\n")
}

func (w *writer) payment(c *einvoice.Content) {
	t := w.t
	shown := len(c.Payments) > 0 || len(c.Terms) > 0 || c.PaymentTerms != "" || c.CreditorRef != ""
	if !shown {
		return
	}
	w.heading(2, t.payment)
	for _, p := range c.Payments {
		w.raw("<table class=\"meta\">\n")
		name := p.TypeCode
		if n, ok := t.means58[p.TypeCode]; ok {
			name = p.TypeCode + " " + n
		}
		w.rowIf(t.means, name)
		w.rowIf(t.accName, p.AccName)
		w.rowIf(t.iban, p.IBAN)
		w.rowIf(t.account, p.Account)
		w.rowIf(t.bic, p.BIC)
		w.rowIf(t.debitIBAN, p.DebitIBAN)
		w.rowIf(t.mandate, p.Mandate)
		w.rowIf(t.card, p.CardID)
		w.raw("</table>\n")
	}
	if c.CreditorRef != "" {
		w.raw("<table class=\"meta\">\n")
		w.rowIf(t.creditorRef, c.CreditorRef)
		w.raw("</table>\n")
	}
	if len(c.Terms) > 0 {
		w.heading(3, t.terms)
		for _, tm := range c.Terms {
			for _, d := range tm.Descriptions {
				if d = strings.TrimSpace(d); d != "" {
					w.rawf("<p class=\"note\">%s</p>\n", esc(d))
				}
			}
		}
	} else if c.PaymentTerms != "" {
		w.heading(3, t.terms)
		w.rawf("<p class=\"note\">%s</p>\n", esc(c.PaymentTerms))
	}
}
