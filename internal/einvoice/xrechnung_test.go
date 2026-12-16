package einvoice

import (
	"strings"
	"testing"
)

// More paths into xrechnung.xml.
const (
	sellerContact = "<ram:PersonName>Erika Hase</ram:PersonName>"
	sellerPhone   = "<ram:CompleteNumber>+49 30 1234567</ram:CompleteNumber>"
	sellerEmail   = "<ram:URIID>erika.hase@hopper.example</ram:URIID>"
	skonto        = "Payable within 30 days.\n#SKONTO#TAGE=10#PROZENT=2.00#\n</ram:Description>"
	deliveryEvent = "<ram:ActualDeliverySupplyChainEvent>\n        <ram:OccurrenceDateTime>\n          <udt:DateTimeString format=\"102\">20261205</udt:DateTimeString>\n        </ram:OccurrenceDateTime>\n      </ram:ActualDeliverySupplyChainEvent>"
	timesheetURI  = "<ram:URIID>https://hopper.example/timesheets/117</ram:URIID>"
	paymentTerms  = "<ram:SpecifiedTradePaymentTerms>"
	lineTax2      = "<ram:RateApplicablePercent>19</ram:RateApplicablePercent>\n        </ram:ApplicableTradeTax>\n        <ram:SpecifiedTradeSettlementLineMonetarySummation>\n          <ram:LineTotalAmount>20.00</ram:LineTotalAmount>"
	card          = "<ram:ApplicableTradeSettlementFinancialCard><ram:ID>1111</ram:ID></ram:ApplicableTradeSettlementFinancialCard>"
	creditorRef   = "<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode><ram:CreditorReferenceID>DE98ZZZ09999999999</ram:CreditorReferenceID>"
	debitAccount  = "<ram:PayerPartyDebtorFinancialAccount><ram:IBANID>DE02 1203 0000 0000 2020 51</ram:IBANID></ram:PayerPartyDebtorFinancialAccount>"
	mandate       = "<ram:SpecifiedTradePaymentTerms><ram:DirectDebitMandateID>MANDATE-7</ram:DirectDebitMandateID>"
)

var (
	currencyEUR = "<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>"
	// directDebit turns the credit transfer into a valid SEPA direct debit.
	directDebit = []mut{
		one(typeCode58, "<ram:TypeCode>59</ram:TypeCode>"),
		one(creditAccount, debitAccount),
		one(currencyEUR, creditorRef),
		one(paymentTerms, mandate),
	}
	// cardPayment turns the credit transfer into a valid card payment.
	cardPayment = []mut{
		one(typeCode58, "<ram:TypeCode>48</ram:TypeCode>"),
		one(creditAccount, card),
	}
)

func TestXRechnungMode(t *testing.T) {
	for id, want := range map[string]xrMode{
		"urn:cen.eu:en16931:2017": notXR,
		xrID:                      xrCIUS,
		xrPrefix + "2.3":          xrCIUS,
		xrExtensionID:             xrExtension,
		xrCVDID:                   xrCVD,
	} {
		if got := xrechnungMode(id); got != want {
			t.Errorf("xrechnungMode(%q) = %d, want %d", id, got, want)
		}
	}
}

func TestCheckIBAN(t *testing.T) {
	for iban, want := range map[string]bool{
		"DE02120300000000202051":                 true,
		"DE02 1203 0000 0000 2020 51":            true,
		"GB33BUKB20201555555555":                 true,
		"DE03120300000000202051":                 false,
		"de02120300000000202051":                 false,
		"":                                       false,
		"DE021203000000002020511234567890123456": false,
	} {
		if got := checkIBAN(iban); got != want {
			t.Errorf("checkIBAN(%q) = %v, want %v", iban, got, want)
		}
	}
}

// TestRulesXRechnung judges the rules of XRechnung's CIUS.
func TestRulesXRechnung(t *testing.T) {
	runCases(t, xrechnungXML, []ruleCase{
		{name: "BR-DE-1", muts: []mut{cut("<ram:SpecifiedTradeSettlementPaymentMeans>", "</ram:SpecifiedTradeSettlementPaymentMeans>")}, want: []string{"BR-DE-1"}},
		{name: "BR-DE-2", muts: []mut{cut("<ram:DefinedTradeContact>", "</ram:DefinedTradeContact>")}, want: []string{"BR-DE-2"}},
		{name: "BR-DE-3 and 4", muts: []mut{one("<ram:CityName>Berlin</ram:CityName>", ""), one("<ram:PostcodeCode>10115</ram:PostcodeCode>", "")}, want: []string{"BR-DE-3", "BR-DE-4"}},
		{name: "BR-DE-5", muts: []mut{one(sellerContact, "")}, want: []string{"BR-DE-5"}},
		{name: "BR-DE-5 department", muts: []mut{one(sellerContact, "<ram:DepartmentName>Accounts</ram:DepartmentName>")}},
		{name: "BR-DE-6", muts: []mut{cut("<ram:TelephoneUniversalCommunication>", "</ram:TelephoneUniversalCommunication>")}, want: []string{"BR-DE-6", "BR-DE-27"}, warn: []string{"BR-DE-27"}},
		{name: "BR-DE-7", muts: []mut{cut("<ram:EmailURIUniversalCommunication>", "</ram:EmailURIUniversalCommunication>")}, want: []string{"BR-DE-7", "BR-DE-28"}, warn: []string{"BR-DE-28"}},
		{name: "BR-DE-27", muts: []mut{one(sellerPhone, "<ram:CompleteNumber>+49</ram:CompleteNumber>")}, want: []string{"BR-DE-27"}, warning: true},
		{name: "BR-DE-28", muts: []mut{one(sellerEmail, "<ram:URIID>erika@hopper</ram:URIID>")}, want: []string{"BR-DE-28"}, warning: true},
		{name: "BR-DE-8 and 9", muts: []mut{one("<ram:CityName>Musterhausen</ram:CityName>\n          <ram:CountryID>DE</ram:CountryID>\n        </ram:PostalTradeAddress>\n        <ram:URIUniversalCommunication>", "<ram:CountryID>DE</ram:CountryID></ram:PostalTradeAddress><ram:URIUniversalCommunication>"),
			one("<ram:PostcodeCode>12345</ram:PostcodeCode>", "")}, want: []string{"BR-DE-8", "BR-DE-9"}},
		{name: "BR-DE-10 and 11", muts: []mut{one("<ram:PostcodeCode>12346</ram:PostcodeCode>\n          <ram:LineOne>Werkstrasse 5</ram:LineOne>\n          <ram:CityName>Musterhausen</ram:CityName>", "")}, want: []string{"BR-DE-10", "BR-DE-11"}},
		{name: "BR-DE-10 no deliver to party", muts: []mut{cut("<ram:ShipToTradeParty>", "</ram:ShipToTradeParty>")}},
		{name: "BR-DE-14", muts: []mut{one(vatBreakdownXR, "</ram:ApplicableTradeTax>")}, want: []string{"BR-48", "BR-CO-17", "BR-DE-14"}},
		{name: "BR-DE-15", muts: []mut{one("<ram:BuyerReference>04011000-12345-67</ram:BuyerReference>", "")}, want: []string{"BR-DE-15"}},
		{name: "BR-DE-16", muts: []mut{cut("<ram:SpecifiedTaxRegistration>", "</ram:SpecifiedTaxRegistration>")}, want: []string{"BR-DE-16", "BR-S-02"}},
		{name: "BR-DE-16 tax representative", muts: []mut{cut("<ram:SpecifiedTaxRegistration>", "</ram:SpecifiedTaxRegistration>"), one("</ram:BuyerTradeParty>", taxRep)}},
		{name: "BR-DE-17", muts: []mut{one("<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>383</ram:TypeCode>")}, want: []string{"BR-DE-17"}, warning: true},
		{name: "BR-DE-18 syntax", muts: []mut{one(skonto, "#SKONTO#TAGE=10#PROZENT=2#\n</ram:Description>")}, want: []string{"BR-DE-18"}},
		{name: "BR-DE-18 line break", muts: []mut{one(skonto, "#SKONTO#TAGE=10#PROZENT=2.00#BASISBETRAG=100.00#</ram:Description>")}, want: []string{"BR-DE-18"}},
		{name: "BR-DE-18 plain terms", muts: []mut{one(skonto, "Payable within 30 days.</ram:Description>")}},
		{name: "BR-DE-18 no description", muts: []mut{one(paymentTerms, paymentTerms+"<ram:DueDateDateTime><udt:DateTimeString format=\"102\">20270109</udt:DateTimeString></ram:DueDateDateTime></ram:SpecifiedTradePaymentTerms>"+paymentTerms)},
			want: []string{"CII-SR-452"}},
		{name: "BR-DE-19", muts: []mut{one("<ram:IBANID>DE02120300000000202051</ram:IBANID>", "<ram:IBANID>DE03120300000000202051</ram:IBANID>")}, want: []string{"BR-DE-19"}, warning: true},
		{name: "BR-DE-21", muts: []mut{one(xrGuideline, "<ram:ID>"+xrPrefix+"2.3</ram:ID>")}, want: []string{"BR-DE-21"}, warning: true},
		{name: "BR-DE-22", muts: []mut{one(timesheetURI, timesheetURI+`<ram:AttachmentBinaryObject mimeCode="application/pdf" filename="other.pdf">JVBERi0xLjcK</ram:AttachmentBinaryObject>`+
			`<ram:AttachmentBinaryObject mimeCode="application/pdf" filename="delivery-note.pdf">JVBERi0xLjcK</ram:AttachmentBinaryObject>`)}, want: []string{"BR-DE-22", "BR-TMP-5"}, warn: []string{"BR-TMP-5"}},
		{name: "BR-DE-26", muts: []mut{one("<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>384</ram:TypeCode>")}, want: []string{"BR-DE-26"}, warning: true},
		{name: "BR-DE-26 kept", muts: []mut{one("<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>384</ram:TypeCode>"),
			one(paymentTerms, "<ram:InvoiceReferencedDocument><ram:IssuerAssignedID>HOP-2026-100</ram:IssuerAssignedID></ram:InvoiceReferencedDocument>"+paymentTerms)}},
		{name: "BR-DE-TMP-32", muts: []mut{one(deliveryEvent, ""), one(headerPeriod, "")}, want: []string{"BR-DE-TMP-32"}, warning: true},
		{name: "BR-TMP-2", muts: []mut{one(timesheetURI, "<ram:URIID>hopper.example/timesheets/117</ram:URIID>")}, want: []string{"BR-TMP-2"}},
		{name: "BR-TMP-3", muts: []mut{nth(2, `<ram:BasisQuantity unitCode="H87">1</ram:BasisQuantity>`, `<ram:BasisQuantity unitCode="C62">1</ram:BasisQuantity>`)}, want: []string{"BR-TMP-3", "PEPPOL-EN16931-R130"}},
		{name: "BR-TMP-3 quantity", muts: []mut{nth(2, `<ram:BasisQuantity unitCode="H87">1</ram:BasisQuantity>`, `<ram:BasisQuantity>1.0</ram:BasisQuantity>`)}, want: []string{"BR-TMP-3"}},
		{name: "BR-TMP-4", muts: []mut{one("<ram:Name>Delivery note</ram:Name>", "<ram:Name>Delivery note</ram:Name><ram:Name>Lieferschein</ram:Name>")}, want: []string{"BR-TMP-4"}, warning: true},
		{name: "BR-TMP-7", muts: []mut{one(`<udt:DateTimeString format="102">20270109</udt:DateTimeString>`, `<udt:DateTimeString format="102">2027-01-09</udt:DateTimeString>`)}, want: []string{"BR-TMP-7", "CII-DT-097"}, warn: []string{"BR-TMP-7"}},
		{name: "CII-SR-453", muts: []mut{one(skonto, skonto+"<ram:Description>Thank you.</ram:Description>")}, want: []string{"CII-SR-453"}},
		{name: "CII-SR-454", muts: []mut{one(lineTax2, "<ram:RateApplicablePercent>19</ram:RateApplicablePercent>\n        </ram:ApplicableTradeTax><ram:ApplicableTradeTax><ram:TypeCode>VAT</ram:TypeCode><ram:CategoryCode>S</ram:CategoryCode><ram:RateApplicablePercent>19</ram:RateApplicablePercent></ram:ApplicableTradeTax>"+
			lineTax2[strings.Index(lineTax2, "\n        <ram:SpecifiedTradeSettlementLineMonetarySummation>"):])}, want: []string{"CII-SR-454"}},
		{name: "CII-SR-465", muts: []mut{one(sellerContact, sellerContact+"<ram:DepartmentName>Accounts</ram:DepartmentName>")}, want: []string{"CII-SR-465"}},
		{name: "CII-SR-466", muts: []mut{one("<ram:Name>Stadt Musterhausen</ram:Name>", "<ram:Name>Stadt Musterhausen</ram:Name><ram:DefinedTradeContact><ram:PersonName>Max</ram:PersonName><ram:DepartmentName>Bauamt</ram:DepartmentName></ram:DefinedTradeContact>")}, want: []string{"CII-SR-466"}},
		// Outside XRechnung the CEN schematron flags these as warnings.
		{name: "CII-SR-465 EN 16931", muts: en(one(sellerContact, sellerContact+"<ram:DepartmentName>Accounts</ram:DepartmentName>")), want: []string{"CII-SR-465"}, warning: true},
	})
}

// TestRulesXRechnungPayments judges the payment rules of XRechnung.
func TestRulesXRechnungPayments(t *testing.T) {
	runCases(t, xrechnungXML, []ruleCase{
		{name: "direct debit", muts: directDebit},
		{name: "card", muts: cardPayment},
		{name: "BR-DE-20", muts: with(directDebit[:3], one(paymentTerms, mandate), one("DE02 1203", "DE03 1203")), want: []string{"BR-DE-20"}, warning: true},
		{name: "BR-DE-23-a", muts: []mut{one(creditAccount, "")}, want: []string{"BR-DE-19", "BR-DE-23-a", "CII-SR-470"}, warn: []string{"BR-DE-19"}},
		{name: "BR-DE-23-b", muts: []mut{one(creditAccount, creditAccount+card)}, want: []string{"BR-DE-23-b"}},
		{name: "BR-DE-23-b direct debit", muts: []mut{one(paymentTerms, mandate)}, want: []string{"BR-DE-23-b", "BR-DE-30", "BR-DE-31"}},
		{name: "BR-DE-24-a", muts: []mut{one(typeCode58, "<ram:TypeCode>54</ram:TypeCode>")}, want: []string{"BR-DE-24-a", "BR-DE-24-b"}},
		{name: "BR-DE-24-b", muts: with(cardPayment, one(card, card+creditAccount)), want: []string{"BR-DE-24-b"}},
		{name: "BR-DE-25-a", muts: []mut{one(typeCode58, "<ram:TypeCode>59</ram:TypeCode>"), one(creditAccount, "")}, want: []string{"BR-DE-20", "BR-DE-25-a", "PEPPOL-EN16931-R061"}, warn: []string{"BR-DE-20"}},
		{name: "BR-DE-25-b", muts: with(directDebit, one(debitAccount, debitAccount+"<ram:PayeeSpecifiedCreditorFinancialInstitution><ram:BICID>BYLADEM1001</ram:BICID></ram:PayeeSpecifiedCreditorFinancialInstitution>")), want: []string{"BR-DE-25-b"}},
		{name: "BR-DE-30", muts: with(directDebit, one(creditorRef, currencyEUR)), want: []string{"BR-DE-30"}},
		{name: "BR-DE-31", muts: with(directDebit, one(debitAccount, "")), want: []string{"BR-DE-20", "BR-DE-31"}, warn: []string{"BR-DE-20"}},
	})
}

// TestRulesXRechnungExtension judges the rules of XRechnung's extension,
// which lets identifiers use KoSIT's schemes XR01 to XR03 and attachments
// be XML.
func TestRulesXRechnungExtension(t *testing.T) {
	ext := one(xrGuideline, "<ram:ID>"+xrExtensionID+"</ram:ID>")
	x := func(more ...mut) []mut { return with([]mut{ext}, more...) }
	runCases(t, xrechnungXML, []ruleCase{
		{name: "valid", muts: x(
			one("<ram:ID>SUP-88</ram:ID>", `<ram:ID>SUP-88</ram:ID><ram:GlobalID schemeID="XR01">1</ram:GlobalID>`),
			one(sellerLegalID, `<ram:ID schemeID="XR02">HRB 9876</ram:ID>`),
			one(productGlobalID, `<ram:GlobalID schemeID="XR03">4000001000005</ram:GlobalID>`),
			one(sellerURI, `<ram:URIID schemeID="XR01">invoices@hopper.example</ram:URIID>`),
			one(shipToName, `<ram:GlobalID schemeID="XR01">1</ram:GlobalID>`+shipToName),
			one(`mimeCode="application/pdf"`, `mimeCode="application/xml"`),
		)},
		{name: "BR-DEX-01", muts: x(one(`mimeCode="application/pdf"`, `mimeCode="text/html"`)), want: []string{"BR-DEX-01"}},
		{name: "BR-DEX-01 no MIME type", muts: x(one(`mimeCode="application/pdf" `, "")), want: []string{"BR-DEX-01", "CII-DT-105"}},
		{name: "BR-DEX-04", muts: x(one("<ram:ID>SUP-88</ram:ID>", `<ram:ID>SUP-88</ram:ID><ram:GlobalID schemeID="XR04">1</ram:GlobalID>`)), want: []string{"BR-DEX-04"}},
		{name: "BR-DEX-05", muts: x(one(sellerLegalID, `<ram:ID schemeID="XR04">HRB 9876</ram:ID>`)), want: []string{"BR-DEX-05"}},
		{name: "BR-DEX-06", muts: x(one(productGlobalID, `<ram:GlobalID schemeID="XR04">4000001000005</ram:GlobalID>`)), want: []string{"BR-DEX-06"}},
		{name: "BR-DEX-07", muts: x(one(sellerURI, `<ram:URIID schemeID="XR04">invoices@hopper.example</ram:URIID>`)), want: []string{"BR-DEX-07"}},
		{name: "BR-DEX-08", muts: x(one(shipToName, `<ram:GlobalID schemeID="XR04">1</ram:GlobalID>`+shipToName)), want: []string{"BR-DEX-08"}},
		{name: "BR-DEX-15", muts: x(one("<ram:LineID>2</ram:LineID>", "<ram:LineID>2</ram:LineID><ram:ParentLineID>1</ram:ParentLineID>")), want: []string{"BR-DEX-15", "CII-SR-036"}, warning: true},
	})
}

// TestRulesXRechnungCVD judges the rules of XRechnung CVD, for clean
// vehicles.
func TestRulesXRechnungCVD(t *testing.T) {
	vehicle := `<ram:ClassCode listID="CVD">M1</ram:ClassCode>`
	cva := "<ram:Description>cva</ram:Description>\n          <ram:Value>clean</ram:Value>"
	tender := "<ram:AdditionalReferencedDocument><ram:IssuerAssignedID>LOT-3</ram:IssuerAssignedID><ram:TypeCode>50</ram:TypeCode></ram:AdditionalReferencedDocument>"
	base := []mut{
		one(xrGuideline, "<ram:ID>"+xrCVDID+"</ram:ID>"),
		one(classCode, vehicle),
		one("<ram:Description>Colour</ram:Description>\n          <ram:Value>Natural</ram:Value>", cva),
		one("</ram:ContractReferencedDocument>", "</ram:ContractReferencedDocument>"+tender),
	}
	runCases(t, xrechnungXML, []ruleCase{
		{name: "valid", muts: base},
		{name: "BR-DE-CVD-01", muts: with(base, cut("<ram:ContractReferencedDocument>", "</ram:ContractReferencedDocument>")), want: []string{"BR-DE-CVD-01"}},
		{name: "BR-DE-CVD-02", muts: with(base, one(tender, "")), want: []string{"BR-DE-CVD-02"}},
		{name: "BR-DE-CVD-03 and 06-a", muts: with(base, one("<ram:Description>cva</ram:Description>", "<ram:Description>cvb</ram:Description>")), want: []string{"BR-DE-CVD-03", "BR-DE-CVD-06-a"}},
		{name: "BR-DE-CVD-04", muts: with(base, one(vehicle, `<ram:ClassCode listID="CVD">X9</ram:ClassCode>`)), want: []string{"BR-DE-CVD-04"}},
		{name: "BR-DE-CVD-05", muts: with(base, one("<ram:Value>clean</ram:Value>", "<ram:Value>dirty</ram:Value>")), want: []string{"BR-DE-CVD-05"}},
		{name: "BR-DE-CVD-06-b", muts: with(base, one(vehicle, `<ram:ClassCode listID="STI">44111515</ram:ClassCode>`)), want: []string{"BR-DE-CVD-03", "BR-DE-CVD-06-b"}},
		{name: "BR-TMP-CVD-01", muts: with(base, one(vehicle, vehicle+`</ram:DesignatedProductClassification><ram:DesignatedProductClassification><ram:ClassCode listID="QQ">1</ram:ClassCode>`)), want: []string{"BR-TMP-CVD-01"}},
	})
}
