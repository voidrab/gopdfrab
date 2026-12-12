package einvoice

import (
	"math/big"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Field is one value of the invoice's XML looked for in the text the PDF
// shows. In Germany the XML is the invoice when the two disagree, while
// people read and approve the PDF, so a value the reader cannot see is worth
// a look.
type Field struct {
	// Term is the EN 16931 business term, such as "BT-115".
	Term string `json:"term"`
	// Name says what the value is, such as "amount due for payment".
	Name string `json:"name"`
	// Value is the value as the XML has it.
	Value string `json:"value"`
	// Found reports whether the PDF shows the value, in any of the usual
	// ways of writing it, and Page is the first page it is on, from 1;
	// zero when not found.
	Found bool `json:"found"`
	Page  int  `json:"page,omitempty"`
}

// Match looks for the invoice's key values in pages, the text of each page
// of the PDF in order. It returns the fields it looked for, in a fixed
// order: the invoice number, issue date, due date, totals, the payee's
// IBANs and the seller's VAT identifier, each only when the XML has it.
//
// The search ignores white space and letter case, accepts amounts with a
// decimal point or comma and any of the common thousands separators, and
// dates in the numeric and written forms of English, German and French.
// It is a search of the text, not a reading of its layout: a value is found
// when the same digits stand anywhere on a page with no digit directly
// before or after them.
func Match(c *Content, pages []string) []Field {
	if c == nil {
		return nil
	}
	norm := make([]page, len(pages))
	for i, p := range pages {
		norm[i] = newPage(p)
	}
	var out []Field
	look := func(term, name, value string, candidates []string) {
		if value == "" || len(candidates) == 0 {
			return
		}
		f := Field{Term: term, Name: name, Value: value}
		for i, p := range norm {
			if findAny(p, candidates) {
				f.Found, f.Page = true, i+1
				break
			}
		}
		out = append(out, f)
	}
	look("BT-1", "invoice number", c.ID, []string{normalize(c.ID)})
	if c.IssueDate.Set {
		look("BT-2", "issue date", c.IssueDate.Time.Format("2006-01-02"), dateForms(c.IssueDate.Time))
	}
	if c.DueDate.Set {
		look("BT-9", "payment due date", c.DueDate.Time.Format("2006-01-02"), dateForms(c.DueDate.Time))
	}
	t := c.Totals
	amount := func(term, name string, a Amount, skipZero bool) {
		if !a.Set || (skipZero && a.Sign() == 0) {
			return
		}
		look(term, name, a.Text, amountForms(a.Rat()))
	}
	amount("BT-109", "total without VAT", t.TaxBasis, false)
	amount("BT-110", "VAT total", t.TaxTotal, true)
	amount("BT-112", "total with VAT", t.GrandTotal, false)
	// The amount due is the one paid; when it equals the total it is the
	// same search, so it is left out rather than reported twice.
	if t.DuePayable.Set && !(t.GrandTotal.Set && equal(t.DuePayable.Rat(), t.GrandTotal.Rat())) {
		amount("BT-115", "amount due for payment", t.DuePayable, false)
	}
	seen := map[string]bool{}
	for _, pm := range c.Payments {
		iban := normalize(pm.IBAN)
		if iban == "" || seen[iban] {
			continue
		}
		seen[iban] = true
		look("BT-84", "payee IBAN", pm.IBAN, []string{iban})
	}
	look("BT-31", "seller VAT identifier", c.Seller.VATID, []string{normalize(c.Seller.VATID)})
	return out
}

// page is a page's text folded for searching, as normalize folds it,
// remembering where white space was taken out: a value with white space
// beside it stands on its own whatever the next word is.
type page struct {
	text string
	// gap[i] reports whether white space stood before byte i of text;
	// gap[len(text)] whether it stood at the end.
	gap []bool
}

func newPage(s string) page {
	var b strings.Builder
	b.Grow(len(s))
	gap := make([]bool, 0, len(s)+1)
	pending := false
	for _, r := range s {
		if isSpace(r) {
			pending = true
			continue
		}
		r = unicode.ToLower(r)
		for i := 0; i < utf8.RuneLen(r); i++ {
			gap = append(gap, pending && i == 0)
		}
		pending = false
		b.WriteRune(r)
	}
	gap = append(gap, true)
	return page{text: b.String(), gap: gap}
}

func isSpace(r rune) bool {
	return unicode.IsSpace(r) || r == '\u00a0' || r == '\u202f' || r == '\u2009' || r == '\u200b'
}

// normalize folds s for searching: lower case, with every white space,
// including the no-break spaces typesetting puts in numbers, taken out.
func normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsSpace(r) || r == ' ' || r == ' ' || r == ' ' || r == '​' {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// findAny reports whether the page holds one of candidates standing on its
// own. The text of a PDF often runs words together, so a value's edges are
// judged by kind: a value that starts with a digit must not have a digit
// directly before it, one that starts with a letter no letter, and likewise
// at its end. A separator directly before or after a value that has a digit
// beyond it counts as part of a longer number: "1.119,00" does not show
// "119,00".
func findAny(p page, candidates []string) bool {
	text := p.text
	for _, c := range candidates {
		if c == "" {
			continue
		}
		from := 0
		for {
			i := strings.Index(text[from:], c)
			if i < 0 {
				break
			}
			i += from
			if bounded(p, i, i+len(c)) {
				return true
			}
			from = i + 1
		}
	}
	return false
}

func bounded(p page, start, end int) bool {
	text := p.text
	value := []rune(text[start:end])
	first, last := value[0], value[len(value)-1]
	if first == '-' || first == '\u2212' {
		if len(value) > 1 {
			first = value[1]
		}
	}
	before := []rune(text[:start])
	if n := len(before); n > 0 && !p.gap[start] {
		r := before[n-1]
		if sameKind(r, first) {
			return false
		}
		if isDigitRune(first) && isSeparator(r) && n > 1 && isDigitRune(before[n-2]) {
			return false
		}
	}
	after := []rune(text[end:])
	if len(after) > 0 && !p.gap[end] {
		r := after[0]
		if sameKind(r, last) {
			return false
		}
		if isDigitRune(last) && isSeparator(r) && len(after) > 1 && isDigitRune(after[1]) {
			return false
		}
	}
	return true
}

// sameKind reports whether a and b are both digits or both letters.
func sameKind(a, b rune) bool {
	return (isDigitRune(a) && isDigitRune(b)) || (unicode.IsLetter(a) && unicode.IsLetter(b))
}

func isDigitRune(r rune) bool { return r >= '0' && r <= '9' }

func isSeparator(r rune) bool { return r == '.' || r == ',' || r == '\'' || r == '’' }

// amountForms returns the ways an invoice may print r: two decimals with a
// point or a comma, the integer part plain or grouped in thousands by a
// point, comma or apostrophe (spaces are already gone), with or without a
// minus sign. A whole amount is not looked for without its decimals: "100"
// stands on too many pages for other reasons.
func amountForms(r *big.Rat) []string {
	s := round2(r).FloatString(2)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, frac := s[:len(s)-3], s[len(s)-2:]
	var out []string
	add := func(v string) {
		for _, o := range out {
			if o == v {
				return
			}
		}
		out = append(out, v)
	}
	for _, group := range []string{"", ".", ",", "'", "’"} {
		ip := groupThousands(intPart, group)
		for _, dec := range []string{",", "."} {
			if group != "" && group == dec {
				continue
			}
			v := ip + dec + frac
			add(v)
			if neg {
				add("-" + v)
				add("−" + v)
			}
		}
	}
	return out
}

func groupThousands(digits, sep string) string {
	if sep == "" || len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	head := len(digits) % 3
	if head > 0 {
		b.WriteString(digits[:head])
	}
	for i := head; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteString(sep)
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

var monthNames = [][12]string{
	{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"},
	{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"},
	{"januar", "februar", "märz", "april", "mai", "juni", "juli", "august", "september", "oktober", "november", "dezember"},
	{"jänner", "feber", "märz", "april", "mai", "juni", "juli", "august", "september", "oktober", "november", "dezember"},
	{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
}

// dateForms returns the ways an invoice may print t, already normalized:
// day, month and year in the European, ISO and US orders with the usual
// separators, two- and four-digit years, and the month written out.
func dateForms(t time.Time) []string {
	d, m, y := t.Day(), int(t.Month()), t.Year()
	dd, mm := pad2(d), pad2(m)
	ds, ms := itoa(d), itoa(m)
	yyyy, yy := itoa(y), pad2(y%100)
	var out []string
	add := func(v string) {
		for _, o := range out {
			if o == v {
				return
			}
		}
		out = append(out, v)
	}
	for _, sep := range []string{".", "/", "-"} {
		for _, day := range []string{dd, ds} {
			for _, mon := range []string{mm, ms} {
				for _, year := range []string{yyyy, yy} {
					add(day + sep + mon + sep + year) // 05.03.2026
					add(mon + sep + day + sep + year) // 03/05/2026
				}
			}
		}
	}
	add(yyyy + "-" + mm + "-" + dd)
	add(yyyy + "/" + mm + "/" + dd)
	add(yyyy + "." + mm + "." + dd)
	add(yyyy + mm + dd)
	for _, names := range monthNames {
		name := names[m-1]
		for _, day := range []string{ds, dd} {
			add(day + "." + name + yyyy) // 5. März 2026
			add(day + name + yyyy)       // 5 March 2026
			add(day + "." + name + "," + yyyy)
			add(name + day + "," + yyyy) // March 5, 2026
			add(name + day + yyyy)
		}
	}
	return out
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
