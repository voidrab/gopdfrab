package einvoice

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

const ciiNamespaces = `xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" ` +
	`xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100" ` +
	`xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100" ` +
	`xmlns:qdt="urn:un:unece:uncefact:data:standard:QualifiedDataType:100"`

// ciiDoc wraps body in a Cross Industry Invoice.
func ciiDoc(body string) string {
	return `<rsm:CrossIndustryInvoice ` + ciiNamespaces + `>` + body + `</rsm:CrossIndustryInvoice>`
}

// ciiTx wraps body in a CII document's transaction.
func ciiTx(body string) string {
	return ciiDoc(`<rsm:SupplyChainTradeTransaction>` + body + `</rsm:SupplyChainTradeTransaction>`)
}

// ciiLine is a CII line item of body.
func ciiLine(body string) string {
	return `<ram:IncludedSupplyChainTradeLineItem>` + body + `</ram:IncludedSupplyChainTradeLineItem>`
}

const (
	ublCAC = `xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" ` +
		`xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"`
)

// ublDoc wraps body in a UBL Invoice.
func ublDoc(body string) string {
	return `<Invoice xmlns="` + ublInvoiceNS + `" ` + ublCAC + `>` + body + `</Invoice>`
}

// ublCreditNote wraps body in a UBL CreditNote.
func ublCreditNote(body string) string {
	return `<CreditNote xmlns="` + ublCreditNoteNS + `" ` + ublCAC + `>` + body + `</CreditNote>`
}

// judged runs the syntax binding of doc's syntax, and with peppol the
// Peppol rules, as for an invoice of mode xr, and returns the rules broken
// with the severity of their first finding.
func judged(t *testing.T, doc string, xr xrMode, syntax, peppol bool) map[string]Severity {
	t.Helper()
	c, err := Read([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	j := &judge{c: c, xr: xr}
	if syntax {
		if c.Syntax == UBL {
			j.ublSyntax()
		} else {
			j.ciiSyntax()
		}
	}
	if peppol {
		j.peppol()
	}
	out := map[string]Severity{}
	for _, f := range j.out {
		if _, ok := out[f.Rule]; !ok {
			out[f.Rule] = f.Severity
		}
	}
	return out
}

type bindingCase struct {
	name string
	doc  string
	xr   xrMode
	// has are the rules that must be broken, as "RULE" for a fatal finding
	// or "RULE~" for a warning; not are rules that must not be.
	has, not []string
}

func runBinding(t *testing.T, syntax, peppol bool, cases []bindingCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := judged(t, tc.doc, tc.xr, syntax, peppol)
			for _, h := range tc.has {
				rule, warn := strings.CutSuffix(h, "~")
				want := Fatal
				if warn {
					want = Warning
				}
				if sev, ok := got[rule]; !ok || sev != want {
					t.Errorf("%s: want %s, got %v", rule, want, describeSet(got))
				}
			}
			for _, n := range tc.not {
				if _, ok := got[n]; ok {
					t.Errorf("%s is reported: %v", n, describeSet(got))
				}
			}
		})
	}
}

func describeSet(m map[string]Severity) string {
	var out []string
	for r, s := range m {
		out = append(out, r+" "+s.String())
	}
	sort.Strings(out)
	return "[" + strings.Join(out, ", ") + "]"
}

// TestSyntaxTablesResolve checks that every context of the generated
// tables compiles and every custom test has a function, and that no
// custom function or context is left over.
func TestSyntaxTablesResolve(t *testing.T) {
	used := map[string]bool{}
	contexts := map[string]bool{}
	for name, table := range map[string][]syntaxRule{"cii": ciiSyntax, "ubl": ublSyntax} {
		for _, r := range table {
			if _, err := compileContext(r.context); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			contexts[r.context] = true
			for _, a := range r.asserts {
				if a.test == testCustom {
					used[a.id] = true
					if customSyntaxTests[a.id] == nil {
						t.Errorf("%s: no test for %s", name, a.id)
					}
				}
			}
		}
	}
	for id := range customSyntaxTests {
		if !used[id] {
			t.Errorf("customSyntaxTests has %s, which no table uses", id)
		}
	}
	for c := range customContexts {
		if !contexts[c] {
			t.Errorf("customContexts has %q, which no table uses", c)
		}
	}
	if ciiSyntaxRelease != ublSyntaxRelease {
		t.Errorf("the tables come from releases %s and %s", ciiSyntaxRelease, ublSyntaxRelease)
	}
}

func TestCompileSyntaxRefuses(t *testing.T) {
	for _, rules := range [][]syntaxRule{
		{{context: "//ram:X[@a = '1']"}},
		{{context: "/a//b"}},
		{{context: "/rsm:CrossIndustryInvoice", asserts: []syntaxAssert{{id: "CII-SR-999", test: testCustom}}}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("compileSyntax(%v) did not panic", rules)
				}
			}()
			compileSyntax(rules)
		}()
	}
}

func TestLocation(t *testing.T) {
	doc := ciiTx(ciiLine(`<ram:A/>`) + ciiLine(`<ram:A/><ram:A/>`))
	root, err := parseTree([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	root.walk(func(n *node, up []*node) {
		if n.name == "A" {
			got = append(got, location(n, up))
		}
	})
	want := "/CrossIndustryInvoice/SupplyChainTradeTransaction/IncludedSupplyChainTradeLineItem[1]/A " +
		"/CrossIndustryInvoice/SupplyChainTradeTransaction/IncludedSupplyChainTradeLineItem[2]/A[1] " +
		"/CrossIndustryInvoice/SupplyChainTradeTransaction/IncludedSupplyChainTradeLineItem[2]/A[2]"
	if strings.Join(got, " ") != want {
		t.Errorf("locations %v", got)
	}
}

func TestStrValue(t *testing.T) {
	root, err := parseTree([]byte(`<a><b> x </b><c><d>y</d></c></a>`))
	if err != nil {
		t.Fatal(err)
	}
	if v := strValue(root); v != " x y" {
		t.Errorf("strValue %q", v)
	}
	if !xmlFalse(" 0 ") || !xmlTrue("1") || xmlFalse("no") || xmlTrue("yes") {
		t.Error("boolean reading")
	}
	if xmlSpace(" a \n b ") != "a b" {
		t.Error("xmlSpace")
	}
}

func TestBindsCII(t *testing.T) {
	for _, tc := range []struct {
		guideline string
		xr        xrMode
		want      bool
	}{
		{GuidelineEN16931, notXR, true},
		{GuidelineFacturXBasic, notXR, true},
		{GuidelineFacturXExtended, notXR, false},
		{xrExtensionID, xrExtension, true},
		{"", notXR, true},
	} {
		if got := bindsCII(tc.guideline, tc.xr); got != tc.want {
			t.Errorf("bindsCII(%q) = %v", tc.guideline, got)
		}
	}
}

// TestRulesSyntaxGate checks which syntax rules Rules judges: the CII
// binding for an invoice compliant with EN 16931, the five rules of
// syntaxRules for an EXTENDED one, and the UBL binding for UBL.
func TestRulesSyntaxGate(t *testing.T) {
	ctx := func(guideline string) string {
		return `<rsm:ExchangedDocumentContext><ram:TestIndicator><udt:Indicator>true</udt:Indicator></ram:TestIndicator>` +
			`<ram:GuidelineSpecifiedDocumentContextParameter><ram:ID>` + guideline + `</ram:ID></ram:GuidelineSpecifiedDocumentContextParameter></rsm:ExchangedDocumentContext>`
	}
	terms := `<rsm:SupplyChainTradeTransaction><ram:ApplicableHeaderTradeSettlement>` +
		`<ram:SpecifiedTradePaymentTerms><ram:Description>a</ram:Description></ram:SpecifiedTradePaymentTerms>` +
		`<ram:SpecifiedTradePaymentTerms><ram:Description>b</ram:Description></ram:SpecifiedTradePaymentTerms>` +
		`</ram:ApplicableHeaderTradeSettlement></rsm:SupplyChainTradeTransaction>`
	rules := func(doc string) map[string]Severity {
		c, err := Read([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Severity{}
		for _, f := range Rules(c) {
			out[f.Rule] = f.Severity
		}
		return out
	}
	ext := rules(ciiDoc(ctx(GuidelineFacturXExtended) + terms))
	if _, ok := ext["CII-SR-002"]; ok || ext["CII-SR-452"] != Warning || ext["CII-SR-453"] != Warning {
		t.Errorf("EXTENDED: %v", describeSet(ext))
	}
	contact := `<ram:DefinedTradeContact><ram:PersonName>a</ram:PersonName><ram:DepartmentName>b</ram:DepartmentName></ram:DefinedTradeContact>`
	ext = rules(ciiDoc(ctx(GuidelineFacturXExtended) + `<rsm:SupplyChainTradeTransaction>` + ciiLine(``) +
		`<ram:ApplicableHeaderTradeAgreement><ram:SellerTradeParty>` + contact + `</ram:SellerTradeParty></ram:ApplicableHeaderTradeAgreement>` +
		`</rsm:SupplyChainTradeTransaction>`))
	if ext["CII-SR-454"] != Warning || ext["CII-SR-465"] != Warning {
		t.Errorf("EXTENDED: %v", describeSet(ext))
	}
	en := rules(ciiDoc(ctx(GuidelineEN16931) + terms))
	if en["CII-SR-002"] != Warning || en["CII-SR-452"] != Warning {
		t.Errorf("EN 16931: %v", describeSet(en))
	}
	xr := rules(ciiDoc(ctx(xrID) + terms))
	if xr["CII-SR-002"] != Warning || xr["CII-SR-452"] != Fatal || xr["PEPPOL-EN16931-R001"] != Fatal {
		t.Errorf("XRechnung: %v", describeSet(xr))
	}
	u := rules(ublDoc(`<cbc:UBLVersionID>2.0</cbc:UBLVersionID><cbc:CustomizationID>` + xrID + `</cbc:CustomizationID>`))
	if u["UBL-CR-002"] != Warning || u["PEPPOL-EN16931-R001"] != Fatal {
		t.Errorf("UBL XRechnung: %v", describeSet(u))
	}
}

func TestCIISyntax(t *testing.T) {
	agr := func(body string) string {
		return ciiTx(`<ram:ApplicableHeaderTradeAgreement>` + body + `</ram:ApplicableHeaderTradeAgreement>`)
	}
	set := func(body string) string {
		return ciiTx(`<ram:ApplicableHeaderTradeSettlement>` + body + `</ram:ApplicableHeaderTradeSettlement>`)
	}
	product := func(body string) string {
		return ciiTx(ciiLine(`<ram:SpecifiedTradeProduct>` + body + `</ram:SpecifiedTradeProduct>`))
	}
	lineAgr := func(body string) string {
		return ciiTx(ciiLine(`<ram:SpecifiedLineTradeAgreement>` + body + `</ram:SpecifiedLineTradeAgreement>`))
	}
	lineSet := func(body string) string {
		return ciiTx(ciiLine(`<ram:SpecifiedLineTradeSettlement>` + body + `</ram:SpecifiedLineTradeSettlement>`))
	}
	gross := func(body string) string {
		return lineAgr(`<ram:GrossPriceProductTradePrice><ram:AppliedTradeAllowanceCharge>` + body + `</ram:AppliedTradeAllowanceCharge></ram:GrossPriceProductTradePrice>`)
	}
	ard := func(typ, body string) string {
		return `<ram:AdditionalReferencedDocument><ram:IssuerAssignedID>x</ram:IssuerAssignedID><ram:TypeCode>` + typ + `</ram:TypeCode>` + body + `</ram:AdditionalReferencedDocument>`
	}
	pm := func(typ, body string) string {
		return `<ram:SpecifiedTradeSettlementPaymentMeans><ram:TypeCode>` + typ + `</ram:TypeCode>` + body + `</ram:SpecifiedTradeSettlementPaymentMeans>`
	}
	tax := func(body string) string { return `<ram:ApplicableTradeTax>` + body + `</ram:ApplicableTradeTax>` }
	const iban = `<ram:PayeePartyCreditorFinancialAccount><ram:IBANID>DE02120300000000202051</ram:IBANID></ram:PayeePartyCreditorFinancialAccount>`
	runBinding(t, true, false, []bindingCase{
		{name: "absent", doc: ciiDoc(`<rsm:ExchangedDocumentContext><ram:TestIndicator/></rsm:ExchangedDocumentContext>`), has: []string{"CII-SR-002~"}},
		{name: "at most one", doc: ciiDoc(`<rsm:ExchangedDocumentContext><ram:BusinessProcessSpecifiedDocumentContextParameter/><ram:BusinessProcessSpecifiedDocumentContextParameter/></rsm:ExchangedDocumentContext>`), has: []string{"CII-SR-003~", "CII-SR-009"}},
		{name: "exactly one", doc: ciiDoc(`<rsm:ExchangedDocument/>`), has: []string{"CII-SR-014"}},
		{name: "present", doc: agr(`<ram:AdditionalReferencedDocument><ram:AttachmentBinaryObject filename="a.pdf"/></ram:AdditionalReferencedDocument>`), has: []string{"CII-DT-105"}, not: []string{"CII-DT-106"}},
		// The first rule matching an element judges it alone: the
		// document's type code is judged as any TypeCode (CII-DT-008),
		// never by CII-DT-010.
		{name: "first rule only", doc: ciiDoc(`<rsm:ExchangedDocument><ram:TypeCode name="x" listID="y">380</ram:TypeCode></rsm:ExchangedDocument>`), has: []string{"CII-DT-008"}, not: []string{"CII-DT-010"}},
		{name: "suffix context", doc: ciiDoc(`<rsm:ExchangedDocument><ram:ID schemeName="x">1</ram:ID></rsm:ExchangedDocument>`), not: []string{"CII-DT-101"}},
		{name: "suffix context elsewhere", doc: agr(`<ram:SellerTradeParty><ram:ID schemeName="x">1</ram:ID></ram:SellerTradeParty>`), has: []string{"CII-DT-101"}},

		{name: "CII-SR-046", doc: product(`<ram:GlobalID>1</ram:GlobalID>`), has: []string{"CII-SR-046"}},
		{name: "CII-SR-046 scheme", doc: product(`<ram:GlobalID schemeID="0160">1</ram:GlobalID>`), not: []string{"CII-SR-046"}},
		{name: "CII-SR-090", doc: product(`<ram:OriginTradeCountry/>`), has: []string{"CII-SR-090"}},
		{name: "CII-SR-090 ID", doc: product(`<ram:OriginTradeCountry><ram:ID>DE</ram:ID></ram:OriginTradeCountry>`), not: []string{"CII-SR-090"}},
		{name: "CII-SR-119 allowance", doc: gross(`<ram:ChargeIndicator><udt:Indicator>false</udt:Indicator></ram:ChargeIndicator><ram:ActualAmount>1</ram:ActualAmount>`), not: []string{"CII-SR-119"}},
		{name: "CII-SR-119 charge", doc: gross(`<ram:ChargeIndicator><udt:Indicator>true</udt:Indicator></ram:ChargeIndicator><ram:ActualAmount>1</ram:ActualAmount>`), has: []string{"CII-SR-119~"}},
		{name: "CII-SR-119 no amount", doc: gross(`<ram:ChargeIndicator><udt:Indicator>false</udt:Indicator></ram:ChargeIndicator>`), has: []string{"CII-SR-119~"}},
		{name: "CII-SR-475", doc: agr(ard("916", `<ram:Name>a</ram:Name><ram:Name>b</ram:Name>`)), has: []string{"CII-SR-475~"}},
		{name: "CII-SR-476", doc: agr(ard("916", `<ram:AttachmentBinaryObject mimeCode="application/pdf" filename="a"/><ram:AttachmentBinaryObject mimeCode="application/pdf" filename="b"/>`)), has: []string{"CII-SR-476~"}},
		{name: "CII-SR-475 not a supporting document", doc: agr(ard("130", `<ram:Name>a</ram:Name><ram:Name>b</ram:Name>`)), not: []string{"CII-SR-475"}},
		{name: "CII-SR-475 XRechnung", doc: agr(ard("916", `<ram:Name>a</ram:Name><ram:Name>b</ram:Name>`)), xr: xrCIUS, not: []string{"CII-SR-475"}},
		{name: "CII-SR-474", doc: lineSet(ard("130", "") + ard(" 130 ", "")), has: []string{"CII-SR-474~"}},
		{name: "CII-SR-474 one", doc: lineSet(ard("130", "") + ard("916", "")), not: []string{"CII-SR-474"}},
		{name: "CII-SR-449", doc: ciiTx(`<ram:ApplicableHeaderTradeDelivery><ram:ShipToTradeParty><ram:ID>1</ram:ID><ram:GlobalID schemeID="0088">1</ram:GlobalID></ram:ShipToTradeParty></ram:ApplicableHeaderTradeDelivery>`), has: []string{"CII-SR-449~"}},
		{name: "CII-SR-450", doc: agr(`<ram:BuyerTradeParty><ram:ID>1</ram:ID><ram:GlobalID schemeID="0088">1</ram:GlobalID></ram:BuyerTradeParty>`), has: []string{"CII-SR-450~"}},
		{name: "CII-SR-451", doc: set(`<ram:PayeeTradeParty><ram:ID>1</ram:ID><ram:GlobalID schemeID="0088">1</ram:GlobalID></ram:PayeeTradeParty>`), has: []string{"CII-SR-451~"}},
		{name: "CII-SR-450 one", doc: agr(`<ram:BuyerTradeParty><ram:ID>1</ram:ID></ram:BuyerTradeParty>`), not: []string{"CII-SR-450"}},
		{name: "CII-SR-457", doc: agr(ard("50", "") + ard("50", "")), has: []string{"CII-SR-457~"}},
		{name: "CII-SR-458", doc: agr(ard("130", "") + ard("130", "")), has: []string{"CII-SR-458~"}, not: []string{"CII-SR-457"}},
		{name: "CII-SR-465", doc: agr(`<ram:SellerTradeParty><ram:DefinedTradeContact><ram:PersonName>a</ram:PersonName><ram:DepartmentName>b</ram:DepartmentName></ram:DefinedTradeContact></ram:SellerTradeParty>`), has: []string{"CII-SR-465~"}},
		{name: "CII-SR-466 XRechnung", doc: agr(`<ram:BuyerTradeParty><ram:DefinedTradeContact><ram:PersonName>a</ram:PersonName><ram:DepartmentName>b</ram:DepartmentName></ram:DefinedTradeContact></ram:BuyerTradeParty>`), xr: xrCIUS, has: []string{"CII-SR-466"}},
		{name: "CII-SR-462", doc: set(tax(`<ram:DueDateTypeCode>5</ram:DueDateTypeCode>`) + tax(`<ram:DueDateTypeCode>29</ram:DueDateTypeCode>`)), has: []string{"CII-SR-462"}},
		{name: "CII-SR-462 same", doc: set(tax(`<ram:DueDateTypeCode>5</ram:DueDateTypeCode>`) + tax(`<ram:DueDateTypeCode>5</ram:DueDateTypeCode>`)), not: []string{"CII-SR-462"}},
		{name: "CII-SR-470", doc: set(pm("58", "")), has: []string{"CII-SR-470"}},
		{name: "CII-SR-470 account", doc: set(pm("30", iban) + pm("59", "")), not: []string{"CII-SR-470"}},
		{name: "CII-SR-467", doc: set(pm("58", iban) + pm("30", iban)), has: []string{"CII-SR-467"}},
		{name: "CII-SR-467 same", doc: set(pm("58", iban) + pm(" 58 ", iban)), not: []string{"CII-SR-467"}},
		{name: "CII-SR-468", doc: set(pm("58", `<ram:Information>a</ram:Information>`+iban) + pm("58", `<ram:Information>b</ram:Information>`+iban)), has: []string{"CII-SR-468"}},
		{name: "CII-DT-015", doc: set(`<ram:InvoiceReferencedDocument><ram:URIID>x</ram:URIID></ram:InvoiceReferencedDocument>`), has: []string{"CII-DT-015"}},
		{name: "CII-DT-015 supporting document", doc: lineSet(ard("916", `<ram:URIID>x</ram:URIID>`)), not: []string{"CII-DT-015"}},
		{name: "CII-DT-018", doc: lineSet(ard("71", "")), has: []string{"CII-DT-018"}},
		{name: "CII-DT-018 elsewhere", doc: set(`<ram:InvoiceReferencedDocument><ram:TypeCode>380</ram:TypeCode></ram:InvoiceReferencedDocument>`), has: []string{"CII-DT-018"}},
		{name: "CII-DT-021", doc: lineSet(ard("130", `<ram:Name>a</ram:Name>`)), has: []string{"CII-DT-021"}},
		{name: "CII-DT-022", doc: lineSet(ard("130", `<ram:AttachmentBinaryObject/>`)), has: []string{"CII-DT-022"}},
		{name: "CII-DT-024", doc: lineSet(ard("916", `<ram:ReferenceTypeCode>AAA</ram:ReferenceTypeCode>`)), has: []string{"CII-DT-024"}},
		{name: "CII-DT-024 object", doc: lineSet(ard("130", `<ram:ReferenceTypeCode>AAA</ram:ReferenceTypeCode>`)), not: []string{"CII-DT-024"}},
		{name: "CII-DT-027", doc: lineSet(ard("130", `<ram:FormattedIssueDateTime/>`)), has: []string{"CII-DT-027"}},
		{name: "CII-DT-027 preceding invoice", doc: set(`<ram:InvoiceReferencedDocument><ram:FormattedIssueDateTime/></ram:InvoiceReferencedDocument>`), not: []string{"CII-DT-027"}},
		{name: "CII-DT-033", doc: lineAgr(`<ram:NetPriceProductTradePrice><ram:BasisQuantity unitCode="H87">1</ram:BasisQuantity></ram:NetPriceProductTradePrice>`), has: []string{"CII-DT-033"}},
		{name: "CII-DT-033 billed", doc: ciiTx(ciiLine(`<ram:SpecifiedLineTradeDelivery><ram:BilledQuantity unitCode="H87">1</ram:BilledQuantity></ram:SpecifiedLineTradeDelivery>`)), not: []string{"CII-DT-033"}},
		{name: "CII-DT-037", doc: set(tax(`<ram:TypeCode>GST</ram:TypeCode>`)), has: []string{"CII-DT-037"}},
		{name: "CII-DT-037 VAT", doc: set(tax(`<ram:TypeCode>VAT</ram:TypeCode>`)), not: []string{"CII-DT-037"}},
		{name: "CII-DT-041", doc: lineSet(tax(`<ram:BasisAmount>1</ram:BasisAmount>`)), has: []string{"CII-DT-041~"}},
		{name: "CII-DT-041 header", doc: set(tax(`<ram:BasisAmount>1</ram:BasisAmount>`)), not: []string{"CII-DT-041"}},
		{name: "CII-DT-054", doc: lineSet(tax(`<ram:TaxPointDate/>`)), has: []string{"CII-DT-054~"}},
		{name: "CII-DT-058", doc: lineSet(tax(`<ram:DueDateTypeCode>5</ram:DueDateTypeCode>`)), has: []string{"CII-DT-058~"}},
		{name: "CII-DT-052", doc: set(`<ram:SpecifiedTradeAllowanceCharge><ram:CategoryTradeTax><ram:ExemptionReasonCode>x</ram:ExemptionReasonCode></ram:CategoryTradeTax></ram:SpecifiedTradeAllowanceCharge>`), has: []string{"CII-DT-052~"}},
		{name: "CII-DT-098", doc: set(`<ram:SpecifiedTradeAllowanceCharge><ram:CategoryTradeTax><ram:ExemptionReason>x</ram:ExemptionReason></ram:CategoryTradeTax></ram:SpecifiedTradeAllowanceCharge>`), has: []string{"CII-DT-098~"}},
		{name: "CII-DT-052 tax", doc: set(tax(`<ram:ExemptionReasonCode>x</ram:ExemptionReasonCode>`)), not: []string{"CII-DT-052"}},
		{name: "CII-DT-097", doc: ciiDoc(`<rsm:ExchangedDocument><ram:IssueDateTime><udt:DateTimeString format="102">2026-12-01</udt:DateTimeString></ram:IssueDateTime></rsm:ExchangedDocument>`), has: []string{"CII-DT-097"}},
		{name: "CII-DT-097 good", doc: ciiDoc(`<rsm:ExchangedDocument><ram:IssueDateTime><udt:DateTimeString format="102"> 20261201 </udt:DateTimeString></ram:IssueDateTime></rsm:ExchangedDocument>`), not: []string{"CII-DT-097"}},
		{name: "CII-DT-097 qualified", doc: set(`<ram:InvoiceReferencedDocument><ram:FormattedIssueDateTime><qdt:DateTimeString format="102">2026-12-01</qdt:DateTimeString></ram:FormattedIssueDateTime></ram:InvoiceReferencedDocument>`), not: []string{"CII-DT-097"}},
		{name: "CII-DT-031", doc: set(`<ram:SpecifiedTradeSettlementHeaderMonetarySummation><ram:LineTotalAmount currencyID="EUR">1</ram:LineTotalAmount><ram:TaxTotalAmount currencyID="EUR">1</ram:TaxTotalAmount></ram:SpecifiedTradeSettlementHeaderMonetarySummation>`), has: []string{"CII-DT-031"}},
		{name: "CII-DT-031 tax total", doc: set(`<ram:SpecifiedTradeSettlementHeaderMonetarySummation><ram:TaxTotalAmount currencyID="EUR">1</ram:TaxTotalAmount></ram:SpecifiedTradeSettlementHeaderMonetarySummation>`), not: []string{"CII-DT-031"}},
	})
}

func TestUBLSyntax(t *testing.T) {
	party := func(role, body string) string {
		return `<cac:` + role + `><cac:Party>` + body + `</cac:Party></cac:` + role + `>`
	}
	tax := func(scheme, id string) string {
		return `<cac:PartyTaxScheme><cbc:CompanyID>` + id + `</cbc:CompanyID><cac:TaxScheme><cbc:ID>` + scheme + `</cbc:ID></cac:TaxScheme></cac:PartyTaxScheme>`
	}
	adr := func(typ, body string) string {
		t := ""
		if typ != "" {
			t = `<cbc:DocumentTypeCode>` + typ + `</cbc:DocumentTypeCode>`
		}
		return `<cac:AdditionalDocumentReference>` + body + t + `</cac:AdditionalDocumentReference>`
	}
	seller := party("AccountingSupplierParty", `<cac:PartyLegalEntity><cbc:RegistrationName>Seller</cbc:RegistrationName></cac:PartyLegalEntity>`)
	payee := func(body string) string { return seller + `<cac:PayeeParty>` + body + `</cac:PayeeParty>` }
	name := func(n string) string { return `<cac:PartyName><cbc:Name>` + n + `</cbc:Name></cac:PartyName>` }
	pm := func(code, body string) string {
		return `<cac:PaymentMeans><cbc:PaymentMeansCode>` + code + `</cbc:PaymentMeansCode>` + body + `</cac:PaymentMeans>`
	}
	sub := `<cac:InvoiceLine><cac:SubInvoiceLine/></cac:InvoiceLine>`
	subCN := `<cac:CreditNoteLine><cac:SubInvoiceLine/></cac:CreditNoteLine>`
	runBinding(t, true, false, []bindingCase{
		{name: "absent", doc: ublDoc(`<cbc:UBLExtensions/>`), has: []string{"UBL-CR-001~"}},
		{name: "UBL-DT-06 and 07", doc: ublDoc(adr("", `<cac:Attachment><cbc:EmbeddedDocumentBinaryObject/></cac:Attachment>`)), has: []string{"UBL-DT-06", "UBL-DT-07"}},
		{name: "UBL-SR-51", doc: ublDoc(party("AccountingSupplierParty", `<cac:PostalAddress><cac:AddressLine/><cac:AddressLine/></cac:PostalAddress>`)), has: []string{"UBL-SR-51"}},
		{name: "UBL-SR-42", doc: ublDoc(party("AccountingSupplierParty", tax("VAT", "1")+tax("FC", "2")+tax("X", "3"))), has: []string{"UBL-SR-42", "UBL-SR-13"}, not: []string{"UBL-SR-12"}},
		{name: "UBL-SR-12", doc: ublDoc(party("AccountingSupplierParty", tax("VAT", "1")+tax("vat", "2"))), has: []string{"UBL-SR-12"}},
		{name: "UBL-SR-18", doc: ublDoc(party("AccountingCustomerParty", tax("VAT", "1")+tax("VAT", "2"))), has: []string{"UBL-SR-18"}},
		{name: "UBL-SR-53", doc: ublDoc(party("AccountingSupplierParty", `<cac:PartyTaxScheme><cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:PartyTaxScheme>`)), has: []string{"UBL-SR-53"}},
		{name: "UBL-SR-43", doc: ublDoc(adr("916", `<cbc:ID schemeID="ABZ">1</cbc:ID>`)), has: []string{"UBL-SR-43", "UBL-CR-665~"}},
		{name: "UBL-SR-43 object", doc: ublDoc(adr("130", `<cbc:ID schemeID="ABZ">1</cbc:ID>`)), not: []string{"UBL-SR-43", "UBL-CR-665"}},
		{name: "UBL-SR-43 no type", doc: ublDoc(adr("", `<cbc:ID>1</cbc:ID>`)), not: []string{"UBL-SR-43"}},
		{name: "UBL-SR-43 untyped scheme", doc: ublDoc(adr("", `<cbc:ID schemeID="ABZ">1</cbc:ID>`)), has: []string{"UBL-SR-43", "UBL-CR-665~"}},
		{name: "UBL-SR-43 credit note tender", doc: ublCreditNote(adr("50", `<cbc:ID schemeID="ABZ">1</cbc:ID>`)), not: []string{"UBL-SR-43"}},
		{name: "UBL-SR-43 invoice tender", doc: ublDoc(adr("50", `<cbc:ID schemeID="ABZ">1</cbc:ID>`)), has: []string{"UBL-SR-43"}},
		{name: "UBL-CR-666 and 673", doc: ublDoc(adr("130", `<cbc:ID>1</cbc:ID><cbc:DocumentDescription>x</cbc:DocumentDescription><cac:Attachment/>`)), has: []string{"UBL-CR-666", "UBL-CR-673"}},
		{name: "UBL-CR-666 supporting document", doc: ublDoc(adr("916", `<cbc:ID>1</cbc:ID><cbc:DocumentDescription>x</cbc:DocumentDescription><cac:Attachment/>`)), not: []string{"UBL-CR-666", "UBL-CR-673"}},
		{name: "UBL-SR-04", doc: ublDoc(adr("130", `<cbc:ID>1</cbc:ID>`) + adr("130", `<cbc:ID>2</cbc:ID>`)), has: []string{"UBL-SR-04"}},
		{name: "UBL-DT-01", doc: ublDoc(`<cac:LegalMonetaryTotal><cbc:PayableAmount currencyID="EUR">1.234</cbc:PayableAmount></cac:LegalMonetaryTotal>`), has: []string{"UBL-DT-01"}},
		{name: "UBL-DT-01 two decimals", doc: ublDoc(`<cac:LegalMonetaryTotal><cbc:PayableAmount currencyID="EUR">1.23</cbc:PayableAmount><cbc:PrepaidAmount currencyID="EUR">1</cbc:PrepaidAmount></cac:LegalMonetaryTotal>`), not: []string{"UBL-DT-01"}},
		{name: "UBL-DT-01 price", doc: ublDoc(`<cac:InvoiceLine><cac:Price><cbc:PriceAmount currencyID="EUR">1.2345</cbc:PriceAmount><cac:AllowanceCharge><cbc:ChargeIndicator>false</cbc:ChargeIndicator><cbc:Amount currencyID="EUR">0.1234</cbc:Amount></cac:AllowanceCharge></cac:Price></cac:InvoiceLine>`), not: []string{"UBL-DT-01"}},
		{name: "UBL-SR-25", doc: ublDoc(`<cac:Delivery><cac:DeliveryParty/></cac:Delivery>`), has: []string{"UBL-SR-25"}},
		{name: "UBL-SR-30", doc: ublDoc(`<cac:AllowanceCharge><cbc:ChargeIndicator>false</cbc:ChargeIndicator><cbc:AllowanceChargeReason>a</cbc:AllowanceChargeReason><cbc:AllowanceChargeReason>b</cbc:AllowanceChargeReason></cac:AllowanceCharge>`), has: []string{"UBL-SR-30"}},
		{name: "UBL-SR-31", doc: ublDoc(`<cac:AllowanceCharge><cbc:ChargeIndicator>true</cbc:ChargeIndicator><cbc:AllowanceChargeReason>a</cbc:AllowanceChargeReason><cbc:AllowanceChargeReason>b</cbc:AllowanceChargeReason></cac:AllowanceCharge>`), has: []string{"UBL-SR-31"}},
		{name: "UBL-CR-002", doc: ublDoc(`<cbc:UBLVersionID>2.0</cbc:UBLVersionID>`), has: []string{"UBL-CR-002~"}},
		{name: "UBL-CR-002 2.1", doc: ublDoc(`<cbc:UBLVersionID>2.1</cbc:UBLVersionID>`), not: []string{"UBL-CR-002"}},
		{name: "UBL-CR-412", doc: ublDoc(pm("58", `<cbc:PaymentDueDate>2026-01-01</cbc:PaymentDueDate>`)), has: []string{"UBL-CR-412~"}},
		{name: "UBL-CR-412 credit note", doc: ublCreditNote(pm("58", `<cbc:PaymentDueDate>2026-01-01</cbc:PaymentDueDate>`)), not: []string{"UBL-CR-412"}},
		{name: "UBL-DT-18", doc: ublDoc(pm(`58" name="x`, "") + `<cbc:Note name="x">a</cbc:Note>`), has: []string{"UBL-DT-18~"}},
		{name: "UBL-DT-18 payment means", doc: ublDoc(`<cac:PaymentMeans><cbc:PaymentMeansCode name="SEPA">58</cbc:PaymentMeansCode></cac:PaymentMeans>`), not: []string{"UBL-DT-18"}},
		{name: "UBL-SR-29", doc: ublDoc(party("AccountingSupplierParty", `<cac:PartyIdentification><cbc:ID schemeID="SEPA">1</cbc:ID></cac:PartyIdentification><cac:PartyIdentification><cbc:ID schemeID="sepa">2</cbc:ID></cac:PartyIdentification>`)), has: []string{"UBL-SR-29"}},
		{name: "UBL-SR-44", doc: ublDoc(pm("58", `<cbc:PaymentID>a</cbc:PaymentID>`) + pm("58", `<cbc:PaymentID>b</cbc:PaymentID>`)), has: []string{"UBL-SR-44"}, not: []string{"UBL-SR-47"}},
		{name: "UBL-SR-47", doc: ublDoc(pm("58", "") + pm("30", "")), has: []string{"UBL-SR-47"}},
		{name: "UBL-SR-57", doc: ublDoc(party("AccountingCustomerParty", `<cac:PartyLegalEntity/><cac:PartyLegalEntity/>`)), has: []string{"UBL-SR-57"}},
		{name: "UBL-SR-19 to 21", doc: ublDoc(payee(name("A") + name("B") + `<cac:PartyIdentification><cbc:ID>1</cbc:ID></cac:PartyIdentification><cac:PartyIdentification><cbc:ID schemeID="0088">2</cbc:ID></cac:PartyIdentification><cac:PartyLegalEntity><cbc:CompanyID>1</cbc:CompanyID><cbc:CompanyID>2</cbc:CompanyID></cac:PartyLegalEntity>`)), has: []string{"UBL-SR-19", "UBL-SR-20", "UBL-SR-21"}},
		{name: "UBL-SR-19 to 21 payee", doc: ublDoc(payee(name("Payee") + `<cac:PartyIdentification><cbc:ID schemeID="SEPA">1</cbc:ID></cac:PartyIdentification><cac:PartyIdentification><cbc:ID>2</cbc:ID></cac:PartyIdentification>`)), not: []string{"UBL-SR-19", "UBL-SR-20", "UBL-SR-21"}},
		// The CEN test compares the payee's name with the seller's: a payee
		// named like the seller breaks all three.
		{name: "UBL-SR-19 to 21 seller", doc: ublDoc(payee(name("Seller"))), has: []string{"UBL-SR-19", "UBL-SR-20", "UBL-SR-21"}},
		{name: "UBL-SR-58", doc: ublDoc(pm("58", `<cac:PayeeFinancialAccount><cbc:ID>1</cbc:ID><cac:FinancialInstitutionBranch/></cac:PayeeFinancialAccount>`)), has: []string{"UBL-SR-58"}, not: []string{"UBL-SR-59"}},
		{name: "UBL-SR-59", doc: ublDoc(pm("58", `<cac:PayeeFinancialAccount><cac:FinancialInstitutionBranch><cbc:ID>X</cbc:ID></cac:FinancialInstitutionBranch></cac:PayeeFinancialAccount>`)), has: []string{"UBL-SR-59"}, not: []string{"UBL-SR-58"}},

		{name: "UBL-CR-646", doc: ublDoc(sub), has: []string{"UBL-CR-646~"}},
		{name: "UBL-CR-646 XRechnung", doc: ublDoc(sub), xr: xrCIUS, has: []string{"UBL-CR-646"}},
		{name: "UBL-CR-646 XRechnung credit note", doc: ublCreditNote(subCN), xr: xrCIUS, has: []string{"UBL-CR-646~"}},
		{name: "UBL-CR-646 XRechnung CVD credit note", doc: ublCreditNote(subCN), xr: xrCVD, has: []string{"UBL-CR-646"}},
		{name: "UBL-CR-470 and 646 extension", doc: ublDoc(sub + `<cac:PrepaidPayment/>`), xr: xrExtension, not: []string{"UBL-CR-470", "UBL-CR-646"}},
		{name: "UBL-CR-470", doc: ublDoc(`<cac:PrepaidPayment/>`), has: []string{"UBL-CR-470~"}},
	})
}

// TestKoSITSeverities checks the severities of a few of the rules for an
// XRechnung against those of an invoice that is not one.
func TestKoSITSeverities(t *testing.T) {
	terms := ciiTx(`<ram:ApplicableHeaderTradeSettlement><ram:SpecifiedTradePaymentTerms/><ram:SpecifiedTradePaymentTerms/></ram:ApplicableHeaderTradeSettlement>`)
	for _, tc := range []struct {
		xr   xrMode
		want Severity
	}{{notXR, Warning}, {xrCIUS, Fatal}, {xrExtension, Fatal}, {xrCVD, Fatal}} {
		if got := judged(t, terms, tc.xr, true, false)["CII-SR-452"]; got != tc.want {
			t.Errorf("mode %d: CII-SR-452 %s", tc.xr, got)
		}
	}
}

func Example_location() {
	fmt.Println(location(&node{name: "Invoice"}, nil))
	// Output: /Invoice
}
