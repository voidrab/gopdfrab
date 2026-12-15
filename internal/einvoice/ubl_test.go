package einvoice

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The UBL fixtures state the business content of the CII ones.
var ublPairs = []struct{ cii, ubl string }{
	{standard, "ubl-standard.xml"},
	{reverseCharge, "ubl-reverse-charge.xml"},
	{notSubject, "ubl-not-subject.xml"},
	{xrechnungXML, "ubl-xrechnung.xml"},
}

func TestUBLReadsAsCII(t *testing.T) {
	for _, p := range ublPairs {
		t.Run(p.ubl, func(t *testing.T) {
			a, b := readFixture(t, p.cii), readFixture(t, p.ubl)
			if a.Syntax != CII || b.Syntax != UBL {
				t.Fatalf("syntaxes %v and %v, want CII and UBL", a.Syntax, b.Syntax)
			}
			if b.root == nil || b.root.name != "Invoice" {
				t.Errorf("root %+v", b.root)
			}
			a.Syntax, b.Syntax, a.root, b.root = 0, 0, nil, nil
			va, vb := reflect.ValueOf(*a), reflect.ValueOf(*b)
			for i := 0; i < va.NumField(); i++ {
				if !va.Type().Field(i).IsExported() {
					continue // the tree
				}
				if !reflect.DeepEqual(va.Field(i).Interface(), vb.Field(i).Interface()) {
					t.Errorf("%s differs:\n CII %+v\n UBL %+v", va.Type().Field(i).Name, va.Field(i).Interface(), vb.Field(i).Interface())
				}
			}
		})
	}
}

func TestUBLRulesValid(t *testing.T) {
	for _, p := range ublPairs {
		if fs := judgeXML(t, fixture(t, p.ubl)); fs != nil {
			t.Errorf("%s:%s", p.ubl, describe(fs))
		}
	}
}

// creditNote turns the UBL standard invoice into a credit note.
func creditNote() []mut {
	return []mut{
		one(`xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"`, `xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"`),
		one("<Invoice ", "<CreditNote "), one("</Invoice>", "</CreditNote>"),
		one("<cbc:InvoiceTypeCode>380<", "<cbc:CreditNoteTypeCode>381<"), one("/cbc:InvoiceTypeCode>", "/cbc:CreditNoteTypeCode>"),
		one("<cbc:DueDate>2026-12-24</cbc:DueDate>", ""),
		all("cac:InvoiceLine>", "cac:CreditNoteLine>"),
		all("cbc:InvoicedQuantity", "cbc:CreditedQuantity"),
	}
}

func TestUBLCreditNote(t *testing.T) {
	doc := apply(t, fixture(t, "ubl-standard.xml"), creditNote())
	c, err := Read([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if c.Syntax != UBL || c.root.name != "CreditNote" || c.TypeCode != "381" || len(c.Lines) != 3 ||
		c.Lines[0].Quantity.Text != "10" || c.Lines[0].Unit != "H87" {
		t.Errorf("read %+v", c)
	}
	if fs := Rules(c); fs != nil {
		t.Errorf("credit note:%s", describe(fs))
	}
	// A credit note's due date is its payment means' PaymentDueDate.
	doc = apply(t, doc, []mut{one("<cbc:PaymentMeansCode>", "<cbc:PaymentDueDate>2026-12-24</cbc:PaymentDueDate>\n    <cbc:PaymentMeansCode>")})
	if c, _ := Read([]byte(doc)); c.DueDate.Text != "20261224" || !c.DueDate.Set {
		t.Errorf("due date %+v", c.DueDate)
	}
}

func TestUBLRules(t *testing.T) {
	ubl := "ubl-standard.xml"
	xr := "ubl-xrechnung.xml"
	runCases(t, ubl, []ruleCase{
		{name: "totals do not add up (BR-CO-15)", muts: []mut{
			one(`<cbc:TaxInclusiveAmount currencyID="EUR">265.30<`, `<cbc:TaxInclusiveAmount currencyID="EUR">265.31<`)},
			want: []string{"BR-CO-15", "BR-CO-16"}},
		{name: "no payment means in an XRechnung (BR-DE-1)", fixture: xr, muts: []mut{
			cut("<cac:PaymentMeans>", "</cac:PaymentMeans>")}, want: []string{"BR-DE-1"}},
		{name: "unknown currency (BR-CL-04)", muts: []mut{
			one("<cbc:DocumentCurrencyCode>EUR<", "<cbc:DocumentCurrencyCode>EUX<")}, want: []string{"BR-CL-04", "BR-CO-15"}},
		{name: "unknown currencyID (BR-CL-03)", muts: []mut{
			one(`<cbc:PayableAmount currencyID="EUR">`, `<cbc:PayableAmount currencyID="EUX">`)}, want: []string{"BR-CL-03"}},
		{name: "an invoice type code of credit notes (BR-CL-01)", muts: []mut{
			one("<cbc:InvoiceTypeCode>380<", "<cbc:InvoiceTypeCode>381<")}, want: []string{"BR-CL-01"}},
		{name: "a credit note type code of invoices (BR-CL-01)", muts: append(creditNote(),
			one("<cbc:CreditNoteTypeCode>381<", "<cbc:CreditNoteTypeCode>380<")), want: []string{"BR-CL-01"}},
		{name: "a unit code not in Recommendation 20 (BR-CL-23)", muts: []mut{
			one(`unitCode="C62"`, `unitCode="ZZZZ"`)}, want: []string{"BR-CL-23"}},
		{name: "a VAT category not in UNTDID 5305 (BR-CL-17)", muts: []mut{
			nth(1, "<cbc:ID>S</cbc:ID>", "<cbc:ID>Q</cbc:ID>")}, want: []string{"BR-CL-17", "BR-S-08"}},
		{name: "country code (BR-CL-14)", muts: []mut{
			nth(1, "<cbc:IdentificationCode>FR<", "<cbc:IdentificationCode>XX<")}, want: []string{"BR-CL-14"}},
		{name: "an issue date that is not a date (BR-03)", muts: []mut{
			one("<cbc:IssueDate>2026-12-10<", "<cbc:IssueDate>10.12.2026<")}, want: []string{"BR-03"}},
		{name: "a payee with the seller's trading name (BR-17)", muts: []mut{
			one("<cac:PartyLegalEntity>\n        <cbc:RegistrationName>Warren", "<cac:PartyName><cbc:Name>Warren Co</cbc:Name></cac:PartyName>\n      <cac:PartyLegalEntity>\n        <cbc:RegistrationName>Warren"),
			one("<cac:AccountingCustomerParty>", "<cac:PayeeParty><cac:PartyName><cbc:Name>Warren Co</cbc:Name></cac:PartyName></cac:PayeeParty>\n  <cac:AccountingCustomerParty>")},
			want: []string{"BR-17"}},
		{name: "the same file name twice (BR-DE-22)", fixture: xr, muts: []mut{
			one("<cbc:ID>TIMESHEET-117</cbc:ID>", `<cbc:ID>TIMESHEET-117</cbc:ID><cac:Attachment><cbc:EmbeddedDocumentBinaryObject mimeCode="application/pdf" filename="delivery-note.pdf">JVBERi0xLjcK</cbc:EmbeddedDocumentBinaryObject></cac:Attachment>`)},
			want: []string{"BR-DE-22"}},
		{name: "a scheme of the XRechnung extension is no ISO 6523 code (BR-CL-11)", fixture: xr, muts: []mut{
			one(`<cbc:CompanyID schemeID="0002">`, `<cbc:CompanyID schemeID="XR01">`)}, want: []string{"BR-CL-11"}},
		{name: "a unit code outside Recommendation 20 is a warning in an XRechnung (BR-CL-23)", fixture: xr, warning: true, muts: []mut{
			nth(1, `unitCode="H87"`, `unitCode="ZZZZ"`), nth(1, `unitCode="H87"`, `unitCode="ZZZZ"`)}, want: []string{"BR-CL-23"}},
	})
}

func TestUBLReadRejects(t *testing.T) {
	for name, doc := range map[string]string{
		"invoice in no namespace":        `<Invoice/>`,
		"invoice in the credit note's":   `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"/>`,
		"credit note in the invoice's":   `<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
		"another UBL document":           `<Order xmlns="urn:oasis:names:specification:ubl:schema:xsd:Order-2"/>`,
		"a UBL namespace on another one": `<ApplicationResponse xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`,
	} {
		if _, err := Read([]byte(doc)); !errors.Is(err, errNotXML) {
			t.Errorf("%s: err %v, want errNotXML", name, err)
		}
	}
}

func TestUBLReadDetails(t *testing.T) {
	c := readFixture(t, "ubl-xrechnung.xml")
	if got := strings.Join(c.Notes, "|"); got != "Thank you for your order." {
		t.Errorf("notes %q: the subject code is not part of the text", got)
	}
	if c.Seller.Contact.Name != "Erika Hase" || c.Seller.Contact.Both || c.ShipTo.Name != "Bauhof Musterhausen" {
		t.Errorf("contact %+v, ship to %+v", c.Seller.Contact, c.ShipTo)
	}
	// The SEPA identifier is the creditor reference, not a party identifier.
	doc := apply(t, fixture(t, "ubl-xrechnung.xml"), []mut{one("<cbc:ID>SUP-88</cbc:ID>", `<cbc:ID>SUP-88</cbc:ID></cac:PartyIdentification><cac:PartyIdentification><cbc:ID schemeID="SEPA">DE98ZZZ09999999999</cbc:ID>`)})
	c, _ = Read([]byte(doc))
	if c.CreditorRef != "DE98ZZZ09999999999" || strings.Join(c.Seller.IDs, "|") != "SUP-88" {
		t.Errorf("creditor %q, seller identifiers %q", c.CreditorRef, c.Seller.IDs)
	}
	// An invoice period with only a tax point code is no invoicing period.
	doc = apply(t, fixture(t, "ubl-standard.xml"), []mut{one("<cac:AccountingSupplierParty>", "<cac:InvoicePeriod><cbc:DescriptionCode>35</cbc:DescriptionCode></cac:InvoicePeriod>\n  <cac:AccountingSupplierParty>")})
	c, _ = Read([]byte(doc))
	if c.InvoicePeriod.Given || c.VAT[0].TaxPointCode != "35" {
		t.Errorf("period %+v, tax point code %q", c.InvoicePeriod, c.VAT[0].TaxPointCode)
	}
	if fs := Rules(c); fs != nil {
		t.Errorf("a tax point code alone:%s", describe(fs))
	}
	// Preceding invoices, an empty note and a subject code alone, a tax
	// number and a second VAT total in the accounting currency.
	doc = apply(t, fixture(t, "ubl-standard.xml"), []mut{
		one("<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>", `<cbc:Note/><cbc:Note>#AAI#</cbc:Note><cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode><cbc:TaxCurrencyCode>SEK</cbc:TaxCurrencyCode>`),
		one("<cac:AccountingSupplierParty>", `<cac:BillingReference><cac:InvoiceDocumentReference><cbc:ID>RAB-2026-0001</cbc:ID></cac:InvoiceDocumentReference></cac:BillingReference>
  <cac:BillingReference><cac:InvoiceDocumentReference/></cac:BillingReference>
  <cac:AccountingSupplierParty>`),
		one("<cac:TaxTotal>", `<cac:TaxTotal><cbc:TaxAmount currencyID="SEK">400.00</cbc:TaxAmount></cac:TaxTotal><cac:TaxTotal/><cac:TaxTotal>`),
		one("<cac:PartyLegalEntity>\n        <cbc:RegistrationName>Warren", "<cac:PartyTaxScheme><cbc:CompanyID>12/345/6789</cbc:CompanyID><cac:TaxScheme><cbc:ID>FC</cbc:ID></cac:TaxScheme></cac:PartyTaxScheme>\n<cac:PartyLegalEntity>\n        <cbc:RegistrationName>Warren"),
	})
	c, _ = Read([]byte(doc))
	if len(c.Notes) != 0 || strings.Join(c.PrecedingRefs, ",") != "RAB-2026-0001," || c.Totals.TaxTotalAcct.Text != "400.00" ||
		c.Totals.TaxTotal.Text != "35.30" || c.Seller.TaxNumber != "12/345/6789" || c.Seller.VATID != "DE999999999" {
		t.Errorf("notes %q, preceding %q, VAT totals %q and %q, seller %+v", c.Notes, c.PrecedingRefs, c.Totals.TaxTotal.Text, c.Totals.TaxTotalAcct.Text, c.Seller)
	}
}

func TestUBLSplitPayment(t *testing.T) {
	// BR-B-01 and BR-B-02 look at the UBL country and category elements.
	doc := apply(t, fixture(t, "ubl-standard.xml"), []mut{nth(5, "<cbc:ID>S</cbc:ID>", "<cbc:ID>B</cbc:ID>")})
	rules := ruleSet(judgeXML(t, doc))
	for _, want := range []string{"BR-B-01", "BR-B-02"} {
		if !slices.Contains(rules, want) {
			t.Errorf("rules %v, want %s", rules, want)
		}
	}
}

// The code lists, by the UBL elements the CEN schematron checks them on.
func TestUBLCodeLists(t *testing.T) {
	cen := one("<cbc:CustomizationID>urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0<", "<cbc:CustomizationID>urn:cen.eu:en16931:2017<")
	runCases(t, "ubl-xrechnung.xml", []ruleCase{
		{name: "VAT accounting currency", muts: []mut{cen, one("<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>", "<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode><cbc:TaxCurrencyCode>EUX</cbc:TaxCurrencyCode>")},
			want: []string{"BR-CL-05", "BR-53"}},
		{name: "VAT point date code", muts: []mut{cen, nth(1, "</cac:InvoicePeriod>", "<cbc:DescriptionCode>5</cbc:DescriptionCode></cac:InvoicePeriod>")},
			want: []string{"BR-CL-06"}},
		{name: "party identifier scheme", muts: []mut{cen, one("<cbc:ID>SUP-88<", `<cbc:ID schemeID="XXXX">SUP-88<`)}, want: []string{"BR-CL-10"}},
		{name: "legal registration scheme", muts: []mut{cen, one(`schemeID="0002"`, `schemeID="XXXX"`)}, want: []string{"BR-CL-11"}},
		{name: "item standard identifier scheme", muts: []mut{cen, one(`schemeID="0160"`, `schemeID="XXXX"`)}, want: []string{"BR-CL-21"}},
		{name: "delivery location scheme", muts: []mut{cen, one("<cac:DeliveryLocation>", `<cac:DeliveryLocation><cbc:ID schemeID="XXXX">L1</cbc:ID>`)}, want: []string{"BR-CL-26"}},
		{name: "object identifier scheme", muts: []mut{cen, one(`schemeID="AWV"`, `schemeID="XXXX"`)}, want: []string{"BR-CL-07"}},
		{name: "item classification scheme", muts: []mut{cen, one(`listID="STI"`, `listID="XXXX"`)}, want: []string{"BR-CL-13"}},
		{name: "item country of origin", muts: []mut{cen, one("<cac:OriginCountry>\n        <cbc:IdentificationCode>DE", "<cac:OriginCountry>\n        <cbc:IdentificationCode>XX")}, want: []string{"BR-CL-15"}},
		{name: "payment means", muts: []mut{cen, one("<cbc:PaymentMeansCode>58<", "<cbc:PaymentMeansCode>99999<")}, want: []string{"BR-CL-16"}},
		{name: "electronic address scheme", muts: []mut{cen, one(`schemeID="EM"`, `schemeID="XXXX"`)}, want: []string{"BR-CL-25"}},
		{name: "attachment MIME type", muts: []mut{cen, one(`mimeCode="application/pdf"`, `mimeCode="application/xml"`)}, want: []string{"BR-CL-24"}},
		{name: "line VAT category", muts: []mut{cen, nth(1, "<cac:ClassifiedTaxCategory>\n        <cbc:ID>S<", "<cac:ClassifiedTaxCategory>\n        <cbc:ID>Q<")},
			want: []string{"BR-CL-18", "BR-S-08"}},
		{name: "allowance reason", fixture: "ubl-standard.xml", muts: []mut{one("<cbc:AllowanceChargeReason>Loyalty", "<cbc:AllowanceChargeReasonCode>999</cbc:AllowanceChargeReasonCode><cbc:AllowanceChargeReason>Loyalty")},
			want: []string{"BR-CL-19"}},
		{name: "charge reason", fixture: "ubl-standard.xml", muts: []mut{one("<cbc:AllowanceChargeReasonCode>ABK<", "<cbc:AllowanceChargeReasonCode>999<")},
			want: []string{"BR-CL-20"}},
		{name: "VAT exemption reason", fixture: "ubl-reverse-charge.xml", muts: []mut{one("VATEX-EU-AE", "VATEX-XX")}, want: []string{"BR-CL-22"}},
	})
	ext := one("<cbc:CustomizationID>urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0<",
		"<cbc:CustomizationID>"+xrExtensionID+"<")
	runCases(t, "ubl-xrechnung.xml", []ruleCase{
		{name: "extension: attachment MIME type", muts: []mut{ext, one(`mimeCode="application/pdf"`, `mimeCode="text/plain"`)}, want: []string{"BR-DEX-01"}},
		{name: "extension: party identifier scheme", muts: []mut{ext, one("<cbc:ID>SUP-88<", `<cbc:ID schemeID="XXXX">SUP-88<`)}, want: []string{"BR-DEX-04"}},
		{name: "extension: legal registration scheme", muts: []mut{ext, one(`schemeID="0002"`, `schemeID="XXXX"`)}, want: []string{"BR-DEX-05"}},
		{name: "extension: item standard identifier scheme", muts: []mut{ext, one(`schemeID="0160"`, `schemeID="XXXX"`)}, want: []string{"BR-DEX-06"}},
		{name: "extension: electronic address scheme", muts: []mut{ext, one(`schemeID="EM"`, `schemeID="XXXX"`)}, want: []string{"BR-DEX-07"}},
		{name: "extension: delivery location scheme", muts: []mut{ext, one("<cac:DeliveryLocation>", `<cac:DeliveryLocation><cbc:ID schemeID="XXXX">L1</cbc:ID>`)}, want: []string{"BR-DEX-08"}},
		{name: "extension: XR01 is a scheme", muts: []mut{ext, one(`schemeID="0002"`, `schemeID="XR01"`)}},
		{name: "extension: application/xml is a MIME type", muts: []mut{ext, one(`mimeCode="application/pdf"`, `mimeCode="application/xml"`)}},
		{name: "CVD: item classification scheme", muts: []mut{
			one("<cbc:CustomizationID>urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0<", "<cbc:CustomizationID>"+xrCVDID+"<"),
			one(`listID="STI"`, `listID="XXXX"`)},
			want: []string{"BR-TMP-CVD-01", "BR-DE-CVD-02", "BR-DE-CVD-03"}},
	})
}
