package einvoice

import (
	"math/big"
	"strings"
)

// Amount is a decimal from the XML, kept exactly as written: Text is the
// lexical value and Set reports whether the element was present with a
// readable number. EN 16931 amounts carry at most two decimals; prices
// and quantities may carry more.
type Amount struct {
	Text string
	Set  bool
	r    big.Rat
}

// parseAmount reads an xs:decimal: an optional sign, digits and at most
// one point. Anything else, including an exponent, leaves Set false with
// Text kept, so a rule can say the value is unreadable.
func parseAmount(s string) Amount {
	a := Amount{Text: s}
	t := strings.TrimSpace(s)
	if t == "" || len(t) > 64 {
		return a
	}
	body := strings.TrimLeft(t, "+-")
	if len(t)-len(body) > 1 || body == "" || body == "." {
		return a
	}
	if strings.Count(body, ".") > 1 || strings.Trim(body, "0123456789.") != "" {
		return a
	}
	if _, ok := a.r.SetString(t); !ok {
		return a
	}
	a.Set = true
	return a
}

// Rat returns the value; zero when not Set.
func (a Amount) Rat() *big.Rat { return new(big.Rat).Set(&a.r) }

// Decimals returns how many digits follow the point in Text.
func (a Amount) Decimals() int {
	t := strings.TrimSpace(a.Text)
	if i := strings.IndexByte(t, '.'); i >= 0 {
		return len(t) - i - 1
	}
	return 0
}

// Sign returns -1, 0 or +1.
func (a Amount) Sign() int { return a.r.Sign() }

// String returns the value with two decimals, for messages.
func (a Amount) String() string {
	if !a.Set {
		return a.Text
	}
	return a.r.FloatString(2)
}

// ratString formats r with two decimals.
func ratString(r *big.Rat) string { return r.FloatString(2) }

// round2 rounds r half away from zero to two decimals, as EN 16931 rounds
// its calculated amounts.
func round2(r *big.Rat) *big.Rat {
	h := new(big.Rat).Mul(r, big.NewRat(100, 1))
	num, den := h.Num(), h.Denom()
	q, m := new(big.Int).QuoRem(num, den, new(big.Int))
	// Compare 2|m| with den to round half away from zero.
	twice := new(big.Int).Mul(new(big.Int).Abs(m), big.NewInt(2))
	if twice.Cmp(den) >= 0 {
		if num.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return new(big.Rat).SetFrac(q, big.NewInt(100))
}

// sum adds rs.
func sum(rs ...*big.Rat) *big.Rat {
	t := new(big.Rat)
	for _, r := range rs {
		t.Add(t, r)
	}
	return t
}

// equal reports whether a and b are the same value.
func equal(a, b *big.Rat) bool { return a.Cmp(b) == 0 }
