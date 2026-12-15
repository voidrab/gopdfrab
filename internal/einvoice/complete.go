package einvoice

import (
	"fmt"
	"math/big"
	"sort"
)

// Complete fills the amounts of c that follow from others, with the
// rounding EN 16931's calculation rules (BR-CO-10 to BR-CO-17) check:
//
//   - a line's net amount (BT-131) from its quantity, net price, price base
//     quantity and allowances and charges, when it has a quantity and a price;
//   - BT-106, BT-107 and BT-108 from the lines, allowances and charges;
//   - the VAT breakdown (BG-23), one per category and rate of the lines,
//     allowances and charges, when c has none, and the taxable amount
//     (BT-116) and tax amount (BT-117) of a breakdown that lacks them;
//   - BT-109, BT-110, BT-112 and BT-115 from those.
//
// Complete also sets the flags Read derives from which elements are there
// (Party.Given, Address.Given, Contact.Given, EmailGiven, Period.Given,
// PaymentMeans.AccountGiven, CardGiven and PayeeBankGiven, Line.Taxes), for
// the parts a caller filled in, so that Rules judges a Content made in code
// as it would judge the XML WriteCII writes from it.
//
// A value that is present is never changed, whether it is right or not;
// Rules judges it. A value whose inputs are absent stays absent. Complete
// fails, leaving c as it was, when an amount it would compute with is not a
// decimal. The VAT breakdowns it makes carry no exemption reason; a caller
// with category E, AE, K, G or O sets BT-120 or BT-121 afterwards.
func Complete(c *Content) error {
	if c == nil {
		return fmt.Errorf("einvoice: no invoice to complete")
	}
	d := *c
	d.Lines = append([]Line(nil), c.Lines...)
	d.VAT = append([]VATBreakdown(nil), c.VAT...)
	d.Payments = append([]PaymentMeans(nil), c.Payments...)
	setGiven(&d)
	if err := complete(&d); err != nil {
		return err
	}
	c.Seller, c.Buyer, c.Payee, c.TaxRep, c.ShipTo = d.Seller, d.Buyer, d.Payee, d.TaxRep, d.ShipTo
	c.InvoicePeriod, c.Payments = d.InvoicePeriod, d.Payments
	c.Lines, c.VAT, c.Totals = d.Lines, d.VAT, d.Totals
	return nil
}

// setGiven sets the flags that say which elements WriteCII will write.
func setGiven(c *Content) {
	for _, p := range []*Party{&c.Seller, &c.Buyer, &c.Payee, &c.TaxRep, &c.ShipTo} {
		a, k := &p.Address, &p.Contact
		a.Given = a.Given || a.Line1 != "" || a.Line2 != "" || a.Line3 != "" || a.City != "" || a.PostCode != "" || a.Subdivision != "" || a.Country != ""
		k.Given = k.Given || k.Name != "" || k.Department != "" || k.Phone != "" || k.Email != ""
		k.Both = k.Both || k.Name != "" && k.Department != ""
		p.EmailGiven = p.EmailGiven || p.Email != ""
		p.Given = p.Given || a.Given || k.Given || p.EmailGiven || len(p.IDs) > 0 || p.Name != "" || p.TradingName != "" ||
			p.LegalID != "" || p.VATID != "" || p.TaxNumber != ""
	}
	pr := &c.InvoicePeriod
	pr.StartGiven = pr.StartGiven || pr.Start.Text != ""
	pr.EndGiven = pr.EndGiven || pr.End.Text != ""
	pr.Given = pr.Given || pr.StartGiven || pr.EndGiven
	for i := range c.Payments {
		p := &c.Payments[i]
		p.AccountGiven = p.AccountGiven || p.IBAN != "" || p.Account != ""
		p.CardGiven = p.CardGiven || p.CardID != ""
		p.PayeeBankGiven = p.PayeeBankGiven || p.BIC != ""
	}
	for i := range c.Lines {
		l := &c.Lines[i]
		if l.Taxes == 0 && (l.VATCategory != "" || l.VATRate.Text != "") {
			l.Taxes = 1
		}
	}
}

// amountOf returns the amount r, written with two decimals.
func amountOf(r *big.Rat) Amount { return parseAmount(r.FloatString(2)) }

// check fails when an amount Complete reads is present but not a decimal.
func check(c *Content) error {
	var as []Amount
	for _, l := range c.Lines {
		as = append(as, l.Quantity, l.NetPrice, l.BaseQty, l.NetAmount, l.VATRate)
		for _, a := range append(append([]AllowanceCharge(nil), l.Allowances...), l.Charges...) {
			as = append(as, a.Amount)
		}
	}
	for _, a := range append(append([]AllowanceCharge(nil), c.Allowances...), c.Charges...) {
		as = append(as, a.Amount, a.VATRate)
	}
	for _, v := range c.VAT {
		as = append(as, v.Rate, v.Basis, v.Tax)
	}
	t := c.Totals
	as = append(as, t.LineTotal, t.AllowanceTotal, t.ChargeTotal, t.TaxBasis, t.TaxTotal, t.GrandTotal, t.Prepaid, t.Rounding, t.DuePayable)
	for _, a := range as {
		if unreadable(a) {
			return fmt.Errorf("einvoice: %q is not a decimal amount", a.Text)
		}
	}
	return nil
}

// total sums the amounts of list that are set.
func total(list []AllowanceCharge) *big.Rat {
	t := new(big.Rat)
	for _, a := range list {
		t.Add(t, a.Amount.Rat())
	}
	return t
}

func complete(c *Content) error {
	if err := check(c); err != nil {
		return err
	}
	for i := range c.Lines {
		completeLine(&c.Lines[i])
	}
	t := &c.Totals

	lines := new(big.Rat)
	netsKnown := len(c.Lines) > 0
	for _, l := range c.Lines {
		lines.Add(lines, l.NetAmount.Rat())
		netsKnown = netsKnown && l.NetAmount.Set
	}
	if !present(t.LineTotal) && netsKnown {
		t.LineTotal = amountOf(round2(lines))
	}
	if !present(t.AllowanceTotal) && len(c.Allowances) > 0 {
		t.AllowanceTotal = amountOf(round2(total(c.Allowances)))
	}
	if !present(t.ChargeTotal) && len(c.Charges) > 0 {
		t.ChargeTotal = amountOf(round2(total(c.Charges)))
	}

	completeVAT(c)

	// BT-109, BT-110, BT-112, BT-115, each from the figures before it.
	if !present(t.TaxBasis) && t.LineTotal.Set {
		t.TaxBasis = amountOf(round2(sum(t.LineTotal.Rat(), new(big.Rat).Neg(t.AllowanceTotal.Rat()), t.ChargeTotal.Rat())))
	}
	taxes, taxesKnown := new(big.Rat), len(c.VAT) > 0
	for _, v := range c.VAT {
		taxes.Add(taxes, v.Tax.Rat())
		taxesKnown = taxesKnown && v.Tax.Set
	}
	if !present(t.TaxTotal) && taxesKnown {
		t.TaxTotal = amountOf(round2(taxes))
	}
	if !present(t.GrandTotal) && t.TaxBasis.Set {
		t.GrandTotal = amountOf(round2(sum(t.TaxBasis.Rat(), t.TaxTotal.Rat())))
	}
	if !present(t.DuePayable) && t.GrandTotal.Set {
		t.DuePayable = amountOf(sum(t.GrandTotal.Rat(), new(big.Rat).Neg(t.Prepaid.Rat()), t.Rounding.Rat()))
	}
	return nil
}

// completeLine fills BT-131 of l: quantity x net price / base quantity,
// plus charges, less allowances, to two decimals.
func completeLine(l *Line) {
	if present(l.NetAmount) || !l.Quantity.Set || !l.NetPrice.Set {
		return
	}
	net := mul(l.Quantity.Rat(), l.NetPrice.Rat())
	if l.BaseQty.Set && l.BaseQty.Sign() != 0 {
		net = mul(net, new(big.Rat).Inv(l.BaseQty.Rat()))
	}
	l.NetAmount = amountOf(round2(sum(net, total(l.Charges), new(big.Rat).Neg(total(l.Allowances)))))
}

// vatKey names a VAT category and rate, as the rules group them.
type vatKey struct{ cat, rate string }

func keyOf(cat string, rate Amount) vatKey {
	if rate.Set {
		return vatKey{cat, rate.Rat().RatString()}
	}
	return vatKey{cat: cat}
}

// completeVAT makes the VAT breakdown, or fills the amounts missing from
// the one c has, as BR-S-08 and the like expect them: per category and
// rate, each of the lines, charges and allowances rounded to two decimals.
func completeVAT(c *Content) {
	sums := map[vatKey]*catSum{}
	rates := map[vatKey]Amount{}
	add := func(cat string, rate, amt Amount, pick func(*catSum) *[]*big.Rat) {
		if cat == "" || !amt.Set {
			return
		}
		k := keyOf(cat, rate)
		if sums[k] == nil {
			sums[k], rates[k] = &catSum{}, rate
		}
		*pick(sums[k]) = append(*pick(sums[k]), amt.Rat())
	}
	for _, l := range c.Lines {
		add(l.VATCategory, l.VATRate, l.NetAmount, func(s *catSum) *[]*big.Rat { return &s.lines })
	}
	for _, a := range c.Charges {
		add(a.VATCategory, a.VATRate, a.Amount, func(s *catSum) *[]*big.Rat { return &s.charges })
	}
	for _, a := range c.Allowances {
		add(a.VATCategory, a.VATRate, a.Amount, func(s *catSum) *[]*big.Rat { return &s.allowances })
	}
	if len(c.VAT) == 0 {
		var keys []vatKey
		for k := range sums {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].cat != keys[j].cat {
				return keys[i].cat < keys[j].cat
			}
			return rates[keys[i]].Rat().Cmp(rates[keys[j]].Rat()) < 0
		})
		for _, k := range keys {
			c.VAT = append(c.VAT, VATBreakdown{Category: k.cat, Rate: rates[k]})
		}
	}
	for i := range c.VAT {
		v := &c.VAT[i]
		s := sums[keyOf(v.Category, v.Rate)]
		if s == nil {
			continue
		}
		if !present(v.Basis) {
			v.Basis = amountOf(s.taxable())
		}
		if !present(v.Tax) {
			v.Tax = amountOf(round2(mul(v.Basis.Rat(), v.Rate.Rat(), big.NewRat(1, 100))))
		}
	}
}
