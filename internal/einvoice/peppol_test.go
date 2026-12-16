package einvoice

import "testing"

func TestPeppolCII(t *testing.T) {
	set := func(body string) string {
		return ciiTx(`<ram:ApplicableHeaderTradeSettlement>` + body + `</ram:ApplicableHeaderTradeSettlement>`)
	}
	agr := func(body string) string {
		return ciiTx(`<ram:ApplicableHeaderTradeAgreement>` + body + `</ram:ApplicableHeaderTradeAgreement>`)
	}
	ac := func(body string) string {
		return set(`<ram:SpecifiedTradeAllowanceCharge>` + body + `</ram:SpecifiedTradeAllowanceCharge>`)
	}
	ind := func(v string) string {
		return `<ram:ChargeIndicator><udt:Indicator>` + v + `</udt:Indicator></ram:ChargeIndicator>`
	}
	totals := func(cur, tax string, amounts ...string) string {
		b := `<ram:InvoiceCurrencyCode>` + cur + `</ram:InvoiceCurrencyCode>`
		if tax != "" {
			b += `<ram:TaxCurrencyCode>` + tax + `</ram:TaxCurrencyCode>`
		}
		b += `<ram:SpecifiedTradeSettlementHeaderMonetarySummation>`
		for i := 0; i < len(amounts); i += 2 {
			b += `<ram:TaxTotalAmount currencyID="` + amounts[i] + `">` + amounts[i+1] + `</ram:TaxTotalAmount>`
		}
		return set(b + `</ram:SpecifiedTradeSettlementHeaderMonetarySummation>`)
	}
	period := func(start, end string) string {
		return `<ram:BillingSpecifiedPeriod><ram:StartDateTime><udt:DateTimeString format="102">` + start +
			`</udt:DateTimeString></ram:StartDateTime><ram:EndDateTime><udt:DateTimeString format="102">` + end +
			`</udt:DateTimeString></ram:EndDateTime></ram:BillingSpecifiedPeriod>`
	}
	withPeriods := func(header, line string) string {
		return ciiDoc(`<rsm:SupplyChainTradeTransaction>` +
			ciiLine(`<ram:SpecifiedLineTradeSettlement>`+line+`</ram:SpecifiedLineTradeSettlement>`) +
			`<ram:ApplicableHeaderTradeSettlement>` + header + `</ram:ApplicableHeaderTradeSettlement></rsm:SupplyChainTradeTransaction>`)
	}
	// line writes a line of quantity, net price and net amount, with the
	// agreement's prices and the settlement's allowances or charges.
	line := func(qty, net, amount, prices, acs string) string {
		return ciiTx(ciiLine(`<ram:SpecifiedLineTradeAgreement>` + prices +
			`<ram:NetPriceProductTradePrice><ram:ChargeAmount>` + net + `</ram:ChargeAmount></ram:NetPriceProductTradePrice></ram:SpecifiedLineTradeAgreement>` +
			`<ram:SpecifiedLineTradeDelivery><ram:BilledQuantity unitCode="H87">` + qty + `</ram:BilledQuantity></ram:SpecifiedLineTradeDelivery>` +
			`<ram:SpecifiedLineTradeSettlement>` + acs + `<ram:SpecifiedTradeSettlementLineMonetarySummation><ram:LineTotalAmount>` + amount +
			`</ram:LineTotalAmount></ram:SpecifiedTradeSettlementLineMonetarySummation></ram:SpecifiedLineTradeSettlement>`))
	}
	lineAC := func(v, amount string) string {
		return `<ram:SpecifiedTradeAllowanceCharge>` + ind(v) + `<ram:ActualAmount>` + amount + `</ram:ActualAmount></ram:SpecifiedTradeAllowanceCharge>`
	}
	gross := func(price, discount, net string) string {
		g := `<ram:GrossPriceProductTradePrice><ram:ChargeAmount>` + price + `</ram:ChargeAmount>`
		if discount != "" {
			g += `<ram:AppliedTradeAllowanceCharge>` + ind("false") + `<ram:ActualAmount>` + discount + `</ram:ActualAmount></ram:AppliedTradeAllowanceCharge>`
		}
		g += `</ram:GrossPriceProductTradePrice>`
		if net != "" {
			g += `<ram:NetPriceProductTradePrice><ram:ChargeAmount>` + net + `</ram:ChargeAmount></ram:NetPriceProductTradePrice>`
		}
		return ciiTx(ciiLine(`<ram:SpecifiedLineTradeAgreement>` + g + `</ram:SpecifiedLineTradeAgreement>`))
	}
	const xr = xrCIUS
	runBinding(t, false, true, []bindingCase{
		{name: "R001", doc: ciiDoc(`<rsm:ExchangedDocumentContext><ram:GuidelineSpecifiedDocumentContextParameter><ram:ID>x</ram:ID></ram:GuidelineSpecifiedDocumentContextParameter></rsm:ExchangedDocumentContext>`), xr: xr, has: []string{"PEPPOL-EN16931-R001"}},
		{name: "R001 given", doc: ciiDoc(`<rsm:ExchangedDocumentContext><ram:BusinessProcessSpecifiedDocumentContextParameter><ram:ID>x</ram:ID></ram:BusinessProcessSpecifiedDocumentContextParameter></rsm:ExchangedDocumentContext>`), xr: xr, not: []string{"PEPPOL-EN16931-R001"}},
		{name: "R008", doc: agr(`<ram:BuyerReference> </ram:BuyerReference>`), xr: xr, has: []string{"PEPPOL-EN16931-R008"}},
		{name: "R008 delivery", doc: ciiTx(`<ram:ApplicableHeaderTradeDelivery/>`), xr: xr, not: []string{"PEPPOL-EN16931-R008"}},
		{name: "R005", doc: totals("EUR", " EUR ", "EUR", "1"), xr: xr, has: []string{"PEPPOL-EN16931-R005", "PEPPOL-EN16931-R054", "PEPPOL-EN16931-R055"}, not: []string{"PEPPOL-EN16931-R053"}},
		{name: "R053", doc: totals("EUR", "", "EUR", "1", "EUR", "1"), xr: xr, has: []string{"PEPPOL-EN16931-R053"}, not: []string{"PEPPOL-EN16931-R054", "PEPPOL-EN16931-R055"}},
		{name: "R054", doc: totals("EUR", "", "EUR", "1", "USD", "1"), xr: xr, has: []string{"PEPPOL-EN16931-R054"}},
		{name: "R053 to R055 kept", doc: totals("EUR", "USD", "EUR", "1", "USD", "2"), xr: xr, not: []string{"PEPPOL-EN16931-R005", "PEPPOL-EN16931-R053", "PEPPOL-EN16931-R054", "PEPPOL-EN16931-R055"}},
		{name: "R055 negative", doc: totals("EUR", "USD", "EUR", "-1", "USD", "-2"), xr: xr, not: []string{"PEPPOL-EN16931-R055"}},
		{name: "R055", doc: totals("EUR", "USD", "EUR", "-1", "USD", "2"), xr: xr, has: []string{"PEPPOL-EN16931-R055"}},
		{name: "R055 not a number", doc: totals("EUR", "USD", "EUR", "x", "USD", "2"), xr: xr, has: []string{"PEPPOL-EN16931-R055"}},
		{name: "R010 and R020", doc: agr(`<ram:SellerTradeParty/><ram:BuyerTradeParty/>`), xr: xr, has: []string{"PEPPOL-EN16931-R010", "PEPPOL-EN16931-R020"}},
		{name: "R010 and R020 given", doc: agr(`<ram:SellerTradeParty><ram:URIUniversalCommunication><ram:URIID schemeID="EM">a@b.c</ram:URIID></ram:URIUniversalCommunication></ram:SellerTradeParty><ram:BuyerTradeParty><ram:URIUniversalCommunication><ram:URIID schemeID="EM">a@b.c</ram:URIID></ram:URIUniversalCommunication></ram:BuyerTradeParty>`), xr: xr, not: []string{"PEPPOL-EN16931-R010", "PEPPOL-EN16931-R020"}},
		{name: "R041", doc: ac(ind("x") + `<ram:CalculationPercent>10</ram:CalculationPercent>`), xr: xr, has: []string{"PEPPOL-EN16931-R041"}, not: []string{"PEPPOL-EN16931-R043"}},
		{name: "R042", doc: ac(ind("x") + `<ram:BasisAmount>10</ram:BasisAmount>`), xr: xr, has: []string{"PEPPOL-EN16931-R042"}, not: []string{"PEPPOL-EN16931-R043"}},
		{name: "R040", doc: ac(ind("false") + `<ram:CalculationPercent>10</ram:CalculationPercent><ram:BasisAmount>100</ram:BasisAmount><ram:ActualAmount>10.03</ram:ActualAmount>`), xr: xr, has: []string{"PEPPOL-EN16931-R040"}, not: []string{"PEPPOL-EN16931-R043"}},
		{name: "R040 slack", doc: ac(ind("true") + `<ram:CalculationPercent>10</ram:CalculationPercent><ram:BasisAmount>100</ram:BasisAmount><ram:ActualAmount>10.02</ram:ActualAmount>`), xr: xr, not: []string{"PEPPOL-EN16931-R040"}},
		{name: "R040 no amount", doc: ac(ind("true") + `<ram:CalculationPercent>10</ram:CalculationPercent><ram:BasisAmount>100</ram:BasisAmount>`), xr: xr, has: []string{"PEPPOL-EN16931-R040"}},
		{name: "R040 not a number", doc: ac(ind("true") + `<ram:CalculationPercent>x</ram:CalculationPercent><ram:BasisAmount>100</ram:BasisAmount>`), xr: xr, not: []string{"PEPPOL-EN16931-R040"}},
		{name: "R040 HUF", doc: set(`<ram:InvoiceCurrencyCode>HUF</ram:InvoiceCurrencyCode><ram:SpecifiedTradeAllowanceCharge>` + ind("true") + `<ram:CalculationPercent>10</ram:CalculationPercent><ram:BasisAmount>105</ram:BasisAmount><ram:ActualAmount>11</ram:ActualAmount></ram:SpecifiedTradeAllowanceCharge>`), xr: xr, not: []string{"PEPPOL-EN16931-R040"}},
		{name: "R043", doc: ac(ind("1")), xr: xr, has: []string{"PEPPOL-EN16931-R043"}},
		{name: "R043 price", doc: gross("10", "", "") + ``, xr: xr, not: []string{"PEPPOL-EN16931-R043"}},
		{name: "R043 applied", doc: ciiTx(ciiLine(`<ram:SpecifiedLineTradeAgreement><ram:GrossPriceProductTradePrice><ram:AppliedTradeAllowanceCharge>` + ind("0") + `</ram:AppliedTradeAllowanceCharge></ram:GrossPriceProductTradePrice></ram:SpecifiedLineTradeAgreement>`)), xr: xr, has: []string{"PEPPOL-EN16931-R043"}},
		{name: "R044", doc: ciiTx(ciiLine(`<ram:SpecifiedLineTradeAgreement><ram:GrossPriceProductTradePrice><ram:AppliedTradeAllowanceCharge>` + ind("true") + `<ram:ActualAmount>1</ram:ActualAmount></ram:AppliedTradeAllowanceCharge></ram:GrossPriceProductTradePrice></ram:SpecifiedLineTradeAgreement>`)), xr: xr, has: []string{"PEPPOL-EN16931-R044"}},
		{name: "R044 elsewhere", doc: ciiDoc(`<ram:SpecifiedLineTradeAgreement><ram:GrossPriceProductTradePrice><ram:AppliedTradeAllowanceCharge>` + ind("true") + `<ram:ActualAmount>1</ram:ActualAmount></ram:AppliedTradeAllowanceCharge></ram:GrossPriceProductTradePrice></ram:SpecifiedLineTradeAgreement>`), xr: xr, not: []string{"PEPPOL-EN16931-R044"}},
		{name: "R046", doc: gross("10", "1", "9"), xr: xr, not: []string{"PEPPOL-EN16931-R044", "PEPPOL-EN16931-R046"}},
		{name: "R046 differs", doc: gross("10", "1", "8"), xr: xr, has: []string{"PEPPOL-EN16931-R046"}},
		{name: "R046 no discount", doc: gross("10", "", "10"), xr: xr, not: []string{"PEPPOL-EN16931-R046"}},
		{name: "R046 no net price", doc: gross("10", "", ""), xr: xr, has: []string{"PEPPOL-EN16931-R046"}},
		{name: "R046 not a number", doc: gross("x", "", "10"), xr: xr, not: []string{"PEPPOL-EN16931-R046"}},
		{name: "R061", doc: set(`<ram:SpecifiedTradeSettlementPaymentMeans><ram:TypeCode>59</ram:TypeCode></ram:SpecifiedTradeSettlementPaymentMeans>`), xr: xr, has: []string{"PEPPOL-EN16931-R061"}},
		{name: "R061 mandate", doc: set(`<ram:SpecifiedTradeSettlementPaymentMeans><ram:TypeCode>49</ram:TypeCode></ram:SpecifiedTradeSettlementPaymentMeans><ram:SpecifiedTradePaymentTerms><ram:DirectDebitMandateID>M</ram:DirectDebitMandateID></ram:SpecifiedTradePaymentTerms>`), xr: xr, not: []string{"PEPPOL-EN16931-R061"}},
		{name: "R110 and R111", doc: withPeriods(period("20260101", "20260131"), period("20251231", "20260201")), xr: xr, has: []string{"PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111"}},
		{name: "R110 and R111 within", doc: withPeriods(period("20260101", "20260131"), period("20260101", "20260131")), xr: xr, not: []string{"PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111"}},
		{name: "R110 no header period", doc: withPeriods("", period("20251231", "20260201")), xr: xr, not: []string{"PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111"}},
		{name: "R110 no line date", doc: withPeriods(period("20260101", "20260131"), `<ram:BillingSpecifiedPeriod><ram:StartDateTime/></ram:BillingSpecifiedPeriod>`), xr: xr, has: []string{"PEPPOL-EN16931-R110"}},
		{name: "R110 header period only", doc: set(period("20260101", "20260131")), xr: xr, not: []string{"PEPPOL-EN16931-R110"}},
		{name: "R101", doc: ciiTx(ciiLine(`<ram:SpecifiedLineTradeSettlement><ram:AdditionalReferencedDocument><ram:TypeCode>916</ram:TypeCode></ram:AdditionalReferencedDocument></ram:SpecifiedLineTradeSettlement>`)), xr: xr, has: []string{"PEPPOL-EN16931-R101"}},
		{name: "R101 object", doc: ciiTx(ciiLine(`<ram:SpecifiedLineTradeSettlement><ram:AdditionalReferencedDocument><ram:TypeCode>130</ram:TypeCode></ram:AdditionalReferencedDocument></ram:SpecifiedLineTradeSettlement>`)), xr: xr, not: []string{"PEPPOL-EN16931-R101"}},
		{name: "R120", doc: line("2", "10", "20", "", ""), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R120 broken", doc: line("2", "10", "20.03", "", ""), xr: xr, has: []string{"PEPPOL-EN16931-R120~"}},
		{name: "R120 allowances and charges", doc: line("2", "10", "19.50", "", lineAC("false", "1.004")+lineAC("true", "0.5")+lineAC("x", "100")), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R120 gross base quantity", doc: line("2", "10", "2", `<ram:GrossPriceProductTradePrice><ram:ChargeAmount>10</ram:ChargeAmount><ram:BasisQuantity unitCode="H87">10</ram:BasisQuantity></ram:GrossPriceProductTradePrice>`, ""), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R120 not a number", doc: line("x", "10", "1", "", ""), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R120 allowance not a number", doc: line("1", "10", "1", "", lineAC("false", "x")), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R121 and R130", doc: line("1", "10", "10", `<ram:GrossPriceProductTradePrice><ram:ChargeAmount>10</ram:ChargeAmount><ram:BasisQuantity unitCode="C62">0</ram:BasisQuantity></ram:GrossPriceProductTradePrice>`, ""), xr: xr, has: []string{"PEPPOL-EN16931-R121", "PEPPOL-EN16931-R130"}},
		{name: "R121 and R130 kept", doc: line("1", "10", "10", `<ram:GrossPriceProductTradePrice><ram:ChargeAmount>10</ram:ChargeAmount><ram:BasisQuantity unitCode="H87">1</ram:BasisQuantity></ram:GrossPriceProductTradePrice>`, ""), xr: xr, not: []string{"PEPPOL-EN16931-R121", "PEPPOL-EN16931-R130"}},
		{name: "R130 no line", doc: ciiDoc(`<ram:NetPriceProductTradePrice><ram:BasisQuantity unitCode="H87">1</ram:BasisQuantity></ram:NetPriceProductTradePrice>`), xr: xr, has: []string{"PEPPOL-EN16931-R130"}},
	})
}

func TestPeppolUBL(t *testing.T) {
	party := func(role, body string) string {
		return `<cac:` + role + `><cac:Party>` + body + `</cac:Party></cac:` + role + `>`
	}
	ac := func(ind, body string) string {
		return `<cac:AllowanceCharge><cbc:ChargeIndicator>` + ind + `</cbc:ChargeIndicator>` + body + `</cac:AllowanceCharge>`
	}
	taxTotal := func(cur, amount string, sub bool) string {
		s := ""
		if sub {
			s = `<cac:TaxSubtotal><cbc:Percent>1</cbc:Percent></cac:TaxSubtotal>`
		}
		return `<cac:TaxTotal><cbc:TaxAmount currencyID="` + cur + `">` + amount + `</cbc:TaxAmount>` + s + `</cac:TaxTotal>`
	}
	const doc = `<cbc:ProfileID>p</cbc:ProfileID><cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>`
	invPeriod := func(start, end string) string {
		return `<cac:InvoicePeriod><cbc:StartDate>` + start + `</cbc:StartDate><cbc:EndDate>` + end + `</cbc:EndDate></cac:InvoicePeriod>`
	}
	// line writes an invoice line of quantity, price and amount, with the
	// price's base quantity and allowance and the line's allowances.
	line := func(qty, price, amount, base, priceAC, acs string) string {
		return `<cac:InvoiceLine><cbc:InvoicedQuantity unitCode="H87">` + qty + `</cbc:InvoicedQuantity>` +
			`<cbc:LineExtensionAmount currencyID="EUR">` + amount + `</cbc:LineExtensionAmount>` + acs +
			`<cac:Price><cbc:PriceAmount currencyID="EUR">` + price + `</cbc:PriceAmount>` + base + priceAC + `</cac:Price></cac:InvoiceLine>`
	}
	const xr = xrCIUS
	runBinding(t, false, true, []bindingCase{
		{name: "R001 and R053", doc: ublDoc(`<cbc:ID>1</cbc:ID>`), xr: xr, has: []string{"PEPPOL-EN16931-R001", "PEPPOL-EN16931-R053"}, not: []string{"PEPPOL-EN16931-R054"}},
		{name: "kept", doc: ublDoc(doc + taxTotal("EUR", "1", true)), xr: xr, not: []string{"PEPPOL-EN16931-R001", "PEPPOL-EN16931-R053", "PEPPOL-EN16931-R054", "PEPPOL-EN16931-R055"}},
		{name: "R008", doc: ublDoc(doc + taxTotal("EUR", "1", true) + `<cbc:Note/>`), xr: xr, has: []string{"PEPPOL-EN16931-R008"}},
		{name: "R008 order reference", doc: ublDoc(doc + taxTotal("EUR", "1", true) + `<cac:OrderReference><cbc:ID/><cbc:SalesOrderID>1</cbc:SalesOrderID></cac:OrderReference>`), xr: xr, not: []string{"PEPPOL-EN16931-R008"}},
		{name: "R005 and R054", doc: ublDoc(doc + `<cbc:TaxCurrencyCode>EUR</cbc:TaxCurrencyCode>` + taxTotal("EUR", "1", true)), xr: xr, has: []string{"PEPPOL-EN16931-R005", "PEPPOL-EN16931-R054"}},
		{name: "R005 elsewhere", doc: ublDoc(doc + taxTotal("EUR", "1", true) + `<cac:X><cbc:TaxCurrencyCode>EUR</cbc:TaxCurrencyCode></cac:X>`), xr: xr, not: []string{"PEPPOL-EN16931-R005"}},
		{name: "R054 and R055 kept", doc: ublDoc(doc + `<cbc:TaxCurrencyCode>USD</cbc:TaxCurrencyCode>` + taxTotal("EUR", "1", true) + taxTotal("USD", "2", false)), xr: xr, not: []string{"PEPPOL-EN16931-R005", "PEPPOL-EN16931-R054", "PEPPOL-EN16931-R055"}},
		{name: "R055", doc: ublDoc(doc + `<cbc:TaxCurrencyCode>USD</cbc:TaxCurrencyCode>` + taxTotal("EUR", "-1", true) + taxTotal("USD", "2", false)), xr: xr, has: []string{"PEPPOL-EN16931-R055"}},
		{name: "R055 negative", doc: ublDoc(doc + `<cbc:TaxCurrencyCode>USD</cbc:TaxCurrencyCode>` + taxTotal("EUR", "-1", true) + taxTotal("USD", "-2", false)), xr: xr, not: []string{"PEPPOL-EN16931-R055"}},
		{name: "R010 and R020", doc: ublDoc(doc + party("AccountingSupplierParty", "") + party("AccountingCustomerParty", "")), xr: xr, has: []string{"PEPPOL-EN16931-R010", "PEPPOL-EN16931-R020"}},
		{name: "R010 and R020 given", doc: ublDoc(doc + party("AccountingSupplierParty", `<cbc:EndpointID schemeID="EM">a@b.c</cbc:EndpointID>`) + party("AccountingCustomerParty", `<cbc:EndpointID schemeID="EM">a@b.c</cbc:EndpointID>`)), xr: xr, not: []string{"PEPPOL-EN16931-R010", "PEPPOL-EN16931-R020"}},
		{name: "R040 to R043", doc: ublDoc(doc +
			ac("true", `<cbc:MultiplierFactorNumeric>10</cbc:MultiplierFactorNumeric>`) +
			ac("1", `<cbc:BaseAmount currencyID="EUR">10</cbc:BaseAmount>`) +
			ac("1", `<cbc:Amount currencyID="EUR">5</cbc:Amount><cbc:MultiplierFactorNumeric>10</cbc:MultiplierFactorNumeric><cbc:BaseAmount currencyID="EUR">10</cbc:BaseAmount>`)),
			xr: xr, has: []string{"PEPPOL-EN16931-R040", "PEPPOL-EN16931-R041", "PEPPOL-EN16931-R042", "PEPPOL-EN16931-R043"}},
		{name: "R040 to R043 on a line", doc: ublDoc(doc + line("1", "10", "10", "", "", ac("x", ""))), xr: xr, has: []string{"PEPPOL-EN16931-R043"}},
		{name: "R043 on a credit note line", doc: ublCreditNote(doc + `<cac:CreditNoteLine>` + ac("x", "") + `</cac:CreditNoteLine>`), xr: xr, has: []string{"PEPPOL-EN16931-R043"}},
		{name: "R043 elsewhere", doc: ublDoc(doc + `<cac:X>` + ac("x", "") + `</cac:X>`), xr: xr, not: []string{"PEPPOL-EN16931-R043"}},
		{name: "R044 and R046", doc: ublDoc(doc + line("1", "9", "9", "", ac("true", `<cbc:Amount currencyID="EUR">2</cbc:Amount><cbc:BaseAmount currencyID="EUR">10</cbc:BaseAmount>`), "")), xr: xr, has: []string{"PEPPOL-EN16931-R044", "PEPPOL-EN16931-R046"}},
		{name: "R044 and R046 kept", doc: ublDoc(doc + line("1", "9", "9", "", ac("false", `<cbc:Amount currencyID="EUR">1</cbc:Amount><cbc:BaseAmount currencyID="EUR">10</cbc:BaseAmount>`), "")), xr: xr, not: []string{"PEPPOL-EN16931-R044", "PEPPOL-EN16931-R046", "PEPPOL-EN16931-R043"}},
		{name: "R046 no amount", doc: ublDoc(doc + line("1", "9", "9", "", ac("false", `<cbc:BaseAmount currencyID="EUR">10</cbc:BaseAmount>`), "")), xr: xr, has: []string{"PEPPOL-EN16931-R046"}},
		{name: "R046 not a number", doc: ublDoc(doc + line("1", "9", "9", "", ac("false", `<cbc:Amount currencyID="EUR">x</cbc:Amount><cbc:BaseAmount currencyID="EUR">10</cbc:BaseAmount>`), "")), xr: xr, not: []string{"PEPPOL-EN16931-R046"}},
		{name: "R061", doc: ublDoc(doc + `<cac:PaymentMeans><cbc:PaymentMeansCode>59</cbc:PaymentMeansCode></cac:PaymentMeans>`), xr: xr, has: []string{"PEPPOL-EN16931-R061"}},
		{name: "R061 mandate", doc: ublDoc(doc + `<cac:PaymentMeans><cbc:PaymentMeansCode>49</cbc:PaymentMeansCode><cac:PaymentMandate><cbc:ID>M</cbc:ID></cac:PaymentMandate></cac:PaymentMeans>`), xr: xr, not: []string{"PEPPOL-EN16931-R061"}},
		{name: "R110 and R111", doc: ublDoc(doc + invPeriod("2026-01-01", "2026-01-31") + `<cac:InvoiceLine>` + invPeriod("2025-12-31", "2026-02-01") + `</cac:InvoiceLine>`), xr: xr, has: []string{"PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111"}},
		{name: "R110 and R111 within", doc: ublDoc(doc + invPeriod("2026-01-01", "2026-01-31") + `<cac:InvoiceLine>` + invPeriod("2026-01-01+01:00", "2026-01-31") + `</cac:InvoiceLine>`), xr: xr, not: []string{"PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111"}},
		{name: "R110 no header period", doc: ublDoc(doc + `<cac:InvoiceLine>` + invPeriod("2025-12-31", "2026-02-01") + `</cac:InvoiceLine>`), xr: xr, not: []string{"PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111"}},
		{name: "R110 not a date", doc: ublDoc(doc + invPeriod("2026-01-01", "2026-01-31") + `<cac:InvoiceLine>` + invPeriod("x", "y") + `</cac:InvoiceLine>`), xr: xr, not: []string{"PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111"}},
		{name: "R101", doc: ublDoc(doc + `<cac:InvoiceLine><cac:DocumentReference><cbc:DocumentTypeCode>916</cbc:DocumentTypeCode></cac:DocumentReference></cac:InvoiceLine>`), xr: xr, has: []string{"PEPPOL-EN16931-R101"}},
		{name: "R101 object", doc: ublDoc(doc + `<cac:InvoiceLine><cac:DocumentReference><cbc:DocumentTypeCode>130</cbc:DocumentTypeCode></cac:DocumentReference></cac:InvoiceLine>`), xr: xr, not: []string{"PEPPOL-EN16931-R101"}},
		{name: "R120", doc: ublDoc(doc + line("2", "10", "20", "", "", "")), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R120 broken", doc: ublDoc(doc + line("2", "10", "21", "", "", "")), xr: xr, has: []string{"PEPPOL-EN16931-R120~"}},
		{name: "R120 base quantity and allowances", doc: ublDoc(doc + line("4", "10", "18", `<cbc:BaseQuantity unitCode="H87">2</cbc:BaseQuantity>`, "", ac("false", `<cbc:Amount currencyID="EUR">2</cbc:Amount>`))), xr: xr, not: []string{"PEPPOL-EN16931-R120", "PEPPOL-EN16931-R130"}},
		{name: "R120 HUF", doc: ublDoc(`<cbc:DocumentCurrencyCode>HUF</cbc:DocumentCurrencyCode>` + line("3", "3.33", "10", "", "", "")), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R120 credit note", doc: ublCreditNote(doc + `<cac:CreditNoteLine><cbc:CreditedQuantity unitCode="H87">2</cbc:CreditedQuantity><cbc:LineExtensionAmount currencyID="EUR">20</cbc:LineExtensionAmount><cac:Price><cbc:PriceAmount currencyID="EUR">10</cbc:PriceAmount><cbc:BaseQuantity unitCode="C62">1</cbc:BaseQuantity></cac:Price></cac:CreditNoteLine>`), xr: xr, has: []string{"PEPPOL-EN16931-R130"}, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R120 not a number", doc: ublDoc(doc + line("x", "10", "20", "", "", "")), xr: xr, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R121", doc: ublDoc(doc + line("2", "10", "20", `<cbc:BaseQuantity unitCode="H87">0</cbc:BaseQuantity>`, "", "")), xr: xr, has: []string{"PEPPOL-EN16931-R121"}, not: []string{"PEPPOL-EN16931-R120"}},
		{name: "R121 not a number", doc: ublDoc(doc + line("2", "10", "20", `<cbc:BaseQuantity unitCode="H87">x</cbc:BaseQuantity>`, "", "")), xr: xr, not: []string{"PEPPOL-EN16931-R121", "PEPPOL-EN16931-R120"}},
		{name: "R130", doc: ublDoc(doc + line("2", "10", "20", `<cbc:BaseQuantity unitCode="C62">1</cbc:BaseQuantity>`, "", "")), xr: xr, has: []string{"PEPPOL-EN16931-R130"}},
		{name: "R130 no quantity", doc: ublDoc(doc + `<cac:InvoiceLine><cac:Price><cbc:BaseQuantity unitCode="C62">1</cbc:BaseQuantity></cac:Price></cac:InvoiceLine>`), xr: xr, not: []string{"PEPPOL-EN16931-R130"}},
	})
}
