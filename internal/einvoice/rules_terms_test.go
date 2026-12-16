package einvoice

import "testing"

// Paths into xrechnung.xml that the cases below change.
const (
	xrGuideline = "<ram:ID>urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0</ram:ID>"
	payeeName   = "<ram:Name>Hopper Factoring AG</ram:Name>"
	// headerPeriodEnd and linePeriodEnd are the ends of the invoicing
	// period and of line 1's period, told apart by their indentation.
	headerPeriodEnd = "        <ram:EndDateTime>\n          <udt:DateTimeString format=\"102\">20261205</udt:DateTimeString>\n        </ram:EndDateTime>"
	linePeriodEnd   = "          <ram:EndDateTime>\n            <udt:DateTimeString format=\"102\">20261205</udt:DateTimeString>\n          </ram:EndDateTime>"
	headerPeriod    = "      <ram:BillingSpecifiedPeriod>\n        <ram:StartDateTime>\n          <udt:DateTimeString format=\"102\">20261201</udt:DateTimeString>\n        </ram:StartDateTime>\n" + headerPeriodEnd + "\n      </ram:BillingSpecifiedPeriod>"
	linePeriod      = "        <ram:BillingSpecifiedPeriod>\n          <ram:StartDateTime>\n            <udt:DateTimeString format=\"102\">20261201</udt:DateTimeString>\n          </ram:StartDateTime>\n" + linePeriodEnd + "\n        </ram:BillingSpecifiedPeriod>"
	creditAccount   = "<ram:PayeePartyCreditorFinancialAccount>\n          <ram:IBANID>DE02120300000000202051</ram:IBANID>\n        </ram:PayeePartyCreditorFinancialAccount>"
	typeCode58      = "<ram:TypeCode>58</ram:TypeCode>"
	vatBreakdownXR  = "<ram:RateApplicablePercent>19</ram:RateApplicablePercent>\n      </ram:ApplicableTradeTax>"
	sellerURI       = `<ram:URIID schemeID="EM">invoices@hopper.example</ram:URIID>`
	sellerLegalID   = `<ram:ID schemeID="0002">HRB 9876</ram:ID>`
	productGlobalID = `<ram:GlobalID schemeID="0160">4000001000005</ram:GlobalID>`
	shipToName      = "<ram:Name>Bauhof Musterhausen</ram:Name>"
	attachment      = `<ram:AttachmentBinaryObject mimeCode="application/pdf" filename="delivery-note.pdf">JVBERi0xLjcK</ram:AttachmentBinaryObject>`
	classCode       = `<ram:ClassCode listID="STI">44111515</ram:ClassCode>`
	noteSubject     = "<ram:SubjectCode>AAI</ram:SubjectCode>"
)

// asEN turns xrechnung.xml into a plain EN 16931 invoice, so that only
// EN 16931's rules apply.
var asEN = one(xrGuideline, "<ram:ID>urn:cen.eu:en16931:2017</ram:ID>")

func en(more ...mut) []mut { return with([]mut{asEN}, more...) }

// TestRulesTerms judges the EN 16931 rules on payees, periods, references,
// payment cards and item details.
func TestRulesTerms(t *testing.T) {
	runCases(t, xrechnungXML, []ruleCase{
		{name: "valid as EN 16931", muts: en()},
		{name: "BR-17 no name", muts: en(one(payeeName, "")), want: []string{"BR-17"}},
		{name: "BR-17 seller name", muts: en(one(payeeName, "<ram:Name>Hopper Woodworks GmbH</ram:Name>")), want: []string{"BR-17"}},
		{name: "BR-17 seller identifier", muts: en(one(payeeName, "<ram:ID/><ram:ID>SUP-88</ram:ID>"+payeeName)), want: []string{"BR-17"}},
		{name: "BR-17 other identifier", muts: en(one(payeeName, "<ram:ID/><ram:ID>PAY-1</ram:ID>"+payeeName))},
		{name: "BR-17 seller legal identifier", muts: en(one(payeeName, payeeName+"<ram:SpecifiedLegalOrganization>"+sellerLegalID+"</ram:SpecifiedLegalOrganization>")), want: []string{"BR-17"}},
		{name: "BR-29", muts: en(one(headerPeriodEnd, "        <ram:EndDateTime><udt:DateTimeString format=\"102\">20261130</udt:DateTimeString></ram:EndDateTime>")), want: []string{"BR-29"}},
		{name: "BR-29 format", muts: en(one(headerPeriodEnd, "        <ram:EndDateTime><udt:DateTimeString format=\"610\">202612</udt:DateTimeString></ram:EndDateTime>")), want: []string{"BR-29"}},
		{name: "BR-29 start only", muts: en(one(headerPeriodEnd, ""))},
		{name: "BR-CO-19", muts: en(one(headerPeriod, "<ram:BillingSpecifiedPeriod/>")), want: []string{"BR-CO-19"}},
		{name: "BR-30", muts: en(one(linePeriodEnd, "<ram:EndDateTime><udt:DateTimeString format=\"102\">20261130</udt:DateTimeString></ram:EndDateTime>")), want: []string{"BR-30"}},
		{name: "BR-CO-20", muts: en(one(linePeriod, "<ram:BillingSpecifiedPeriod/>")), want: []string{"BR-CO-20"}},
		{name: "BR-51", muts: en(one(creditAccount, creditAccount+"<ram:ApplicableTradeSettlementFinancialCard><ram:ID>4111 1111 1111 1111</ram:ID></ram:ApplicableTradeSettlementFinancialCard>")), want: []string{"BR-51"}},
		{name: "BR-51 last digits", muts: en(one(creditAccount, creditAccount+"<ram:ApplicableTradeSettlementFinancialCard><ram:ID>1111</ram:ID></ram:ApplicableTradeSettlementFinancialCard>"))},
		{name: "BR-52", muts: en(one("<ram:IssuerAssignedID>DELIVERY-NOTE-117</ram:IssuerAssignedID>", "")), want: []string{"BR-52"}},
		{name: "BR-52 line", muts: en(one("<ram:IssuerAssignedID>HUTCH-7</ram:IssuerAssignedID>", "")), want: []string{"BR-52"}},
		{name: "BR-54", muts: en(one("<ram:Value>Natural</ram:Value>", "")), want: []string{"BR-54", "CII-SR-072"}},
		{name: "BR-55", muts: en(one("<ram:SpecifiedTradePaymentTerms>", "<ram:InvoiceReferencedDocument><ram:IssuerAssignedID>HOP-2026-100</ram:IssuerAssignedID></ram:InvoiceReferencedDocument><ram:InvoiceReferencedDocument/><ram:SpecifiedTradePaymentTerms>")), want: []string{"BR-55"}},
		{name: "BR-57", muts: en(nth(3, "<ram:CountryID>DE</ram:CountryID>", "")), want: []string{"BR-57"}},
		{name: "BR-62", muts: en(one(sellerURI, "<ram:URIID>invoices@hopper.example</ram:URIID>")), want: []string{"BR-62"}},
		{name: "BR-63", muts: en(one(`<ram:URIID schemeID="0204">`, "<ram:URIID>")), want: []string{"BR-63"}},
		{name: "BR-64", muts: en(one(productGlobalID, "<ram:GlobalID>4000001000005</ram:GlobalID>")), want: []string{"BR-64", "CII-SR-046"}},
		{name: "BR-65", muts: en(one(classCode, "<ram:ClassCode>44111515</ram:ClassCode>")), want: []string{"BR-65"}},
		{name: "BR-CO-03", muts: en(one(vatBreakdownXR, vatBreakdownXR[:len(vatBreakdownXR)-len("\n      </ram:ApplicableTradeTax>")]+
			"<ram:TaxPointDate><udt:DateString format=\"102\">20261205</udt:DateString></ram:TaxPointDate><ram:DueDateTypeCode>5</ram:DueDateTypeCode></ram:ApplicableTradeTax>")), want: []string{"BR-CO-03"}},
		{name: "BR-CO-03 code only", muts: en(one(vatBreakdownXR, "<ram:RateApplicablePercent>19</ram:RateApplicablePercent><ram:DueDateTypeCode>5</ram:DueDateTypeCode></ram:ApplicableTradeTax>"))},
		// A line in B leaves S short, and B asks for an Italian invoice
		// without S.
		{name: "BR-B-01 and 02", muts: en(nth(2, "<ram:CategoryCode>S</ram:CategoryCode>", "<ram:CategoryCode>B</ram:CategoryCode>")), want: []string{"BR-B-01", "BR-B-02", "BR-S-08"}},
	})
}

// TestCodeLists judges the code lists, on a plain EN 16931 invoice and as
// XRechnung changes them.
func TestCodeLists(t *testing.T) {
	runCases(t, xrechnungXML, []ruleCase{
		{name: "BR-CL-01", muts: en(one("<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>999</ram:TypeCode>")), want: []string{"BR-CL-01"}},
		{name: "BR-CL-03 and BR-CL-05", muts: en(
			one("<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>", "<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode><ram:TaxCurrencyCode>EUX</ram:TaxCurrencyCode>"),
			one(`<ram:TaxTotalAmount currencyID="EUR">22.80</ram:TaxTotalAmount>`, `<ram:TaxTotalAmount currencyID="EUR">22.80</ram:TaxTotalAmount><ram:TaxTotalAmount currencyID="EUX">22.80</ram:TaxTotalAmount>`),
		), want: []string{"BR-CL-03", "BR-CL-05"}},
		// The VAT total is in the invoice currency, which no longer is EUR.
		{name: "BR-CL-04", muts: en(one("<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>", "<ram:InvoiceCurrencyCode>EURO</ram:InvoiceCurrencyCode>")), want: []string{"BR-CL-04", "BR-CO-15"}},
		{name: "BR-CL-06", muts: en(one(vatBreakdownXR, "<ram:RateApplicablePercent>19</ram:RateApplicablePercent><ram:DueDateTypeCode>7</ram:DueDateTypeCode></ram:ApplicableTradeTax>")), want: []string{"BR-CL-06"}},
		{name: "BR-CL-07", muts: en(one("<ram:ReferenceTypeCode>AWV</ram:ReferenceTypeCode>", "<ram:ReferenceTypeCode>A W</ram:ReferenceTypeCode>")), want: []string{"BR-CL-07"}},
		{name: "BR-CL-08", muts: en(one(noteSubject, "<ram:SubjectCode>QQQ</ram:SubjectCode>")), want: []string{"BR-CL-08"}},
		{name: "BR-CL-10", muts: en(one("<ram:ID>SUP-88</ram:ID>", `<ram:ID>SUP-88</ram:ID><ram:GlobalID schemeID="9999">1</ram:GlobalID><ram:GlobalID>2</ram:GlobalID>`)), want: []string{"BR-CL-10"}},
		{name: "BR-CL-11", muts: en(one(sellerLegalID, `<ram:ID schemeID="XR01">HRB 9876</ram:ID>`)), want: []string{"BR-CL-11"}},
		{name: "BR-CL-13", muts: en(one(classCode, `<ram:ClassCode listID="QQ">44111515</ram:ClassCode>`)), want: []string{"BR-CL-13"}},
		{name: "BR-CL-14", muts: en(nth(2, "<ram:CountryID>DE</ram:CountryID>", "<ram:CountryID>XX</ram:CountryID>")), want: []string{"BR-CL-14"}},
		{name: "BR-CL-15", muts: en(one("<ram:ID>DE</ram:ID>", "<ram:ID>XX</ram:ID>")), want: []string{"BR-CL-15"}},
		{name: "BR-CL-16", muts: en(one(typeCode58, "<ram:TypeCode>99</ram:TypeCode>")), want: []string{"BR-CL-16"}},
		{name: "BR-CL-18", muts: en(nth(3, "<ram:CategoryCode>S</ram:CategoryCode>", "<ram:CategoryCode>Q</ram:CategoryCode>")), want: []string{"BR-CL-18", "BR-S-01"}},
		{name: "BR-CL-21", muts: en(one(productGlobalID, `<ram:GlobalID schemeID="9999">4000001000005</ram:GlobalID>`)), want: []string{"BR-CL-21"}},
		{name: "BR-CL-21 XRechnung", muts: []mut{one(productGlobalID, `<ram:GlobalID schemeID="9999">4000001000005</ram:GlobalID>`)}, want: []string{"BR-CL-21"}, warning: true},
		{name: "BR-CL-22", muts: en(one(vatBreakdownXR, "<ram:RateApplicablePercent>19</ram:RateApplicablePercent><ram:ExemptionReasonCode>vatex-eu-132</ram:ExemptionReasonCode></ram:ApplicableTradeTax>")), want: []string{"BR-CL-22", "BR-S-10"}},
		{name: "BR-CL-23", muts: en(one(`<ram:BilledQuantity unitCode="HUR">`, `<ram:BilledQuantity unitCode="HOUR">`)), want: []string{"BR-CL-23"}},
		{name: "BR-CL-23 XRechnung", muts: []mut{one(`<ram:BilledQuantity unitCode="HUR">`, `<ram:BilledQuantity unitCode="HOUR">`)}, want: []string{"BR-CL-23"}, warning: true},
		{name: "BR-CL-24", muts: en(one(`mimeCode="application/pdf"`, `mimeCode="application/xml"`)), want: []string{"BR-CL-24"}},
		{name: "BR-CL-25", muts: en(one(sellerURI, `<ram:URIID schemeID="XR01">invoices@hopper.example</ram:URIID>`)), want: []string{"BR-CL-25"}},
		{name: "BR-CL-26", muts: en(one(shipToName, `<ram:GlobalID schemeID="9999">1</ram:GlobalID>`+shipToName)), want: []string{"BR-CL-26"}},
		// A GlobalID below a product or deliver to party other than the
		// two the rules name is judged by none of the business rules; the
		// CII binding warns of a line's deliver to party.
		{name: "GlobalID elsewhere", muts: en(one("<ram:BilledQuantity unitCode=\"HUR\">1</ram:BilledQuantity>", "<ram:BilledQuantity unitCode=\"HUR\">1</ram:BilledQuantity>"+
			`<ram:ShipToTradeParty><ram:GlobalID schemeID="9999">1</ram:GlobalID></ram:ShipToTradeParty>`)), want: []string{"CII-SR-164"}, warning: true},
		{name: "ReasonCode elsewhere", muts: en(one(noteSubject, noteSubject+"<ram:ReasonCode>QQ</ram:ReasonCode>"))},
	})
	runCases(t, standard, []ruleCase{
		{name: "BR-CL-17", muts: []mut{one(allowanceRate, "<ram:CategoryCode>Q</ram:CategoryCode><ram:RateApplicablePercent>19.00</ram:RateApplicablePercent></ram:CategoryTradeTax>")}, want: []string{"BR-CL-17", "BR-S-08"}},
		{name: "BR-CL-19", muts: []mut{one("<ram:Reason>Loyalty discount</ram:Reason>", "<ram:ReasonCode>999</ram:ReasonCode>")}, want: []string{"BR-CL-19"}},
		{name: "BR-CL-19 indicator 0", muts: []mut{
			one("<udt:Indicator>false</udt:Indicator>\n        </ram:ChargeIndicator>\n        <ram:ActualAmount>10.00</ram:ActualAmount>", "<udt:Indicator>0</udt:Indicator>\n        </ram:ChargeIndicator>\n        <ram:ActualAmount>10.00</ram:ActualAmount>"),
			one("<ram:Reason>Loyalty discount</ram:Reason>", "<ram:ReasonCode>95</ram:ReasonCode>"),
		}},
		{name: "BR-CL-20", muts: []mut{one("<ram:ReasonCode>FC</ram:ReasonCode>", "<ram:ReasonCode>FCX</ram:ReasonCode>")}, want: []string{"BR-CL-20"}},
	})
}
