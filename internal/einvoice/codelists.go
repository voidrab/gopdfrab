package einvoice

import (
	"fmt"
	"strings"
)

// The code list sets, read from the lists in codes.go.
var (
	untdid1001 = codeSet(untdid1001Codes)
	iso4217    = codeSet(iso4217Codes)
	untdid2475 = codeSet(untdid2475Codes)
	untdid1153 = codeSet(untdid1153Codes)
	untdid4451 = codeSet(untdid4451Codes)
	iso6523    = codeSet(iso6523Codes)
	untdid7143 = codeSet(untdid7143Codes)
	iso3166    = codeSet(iso3166Codes)
	untdid4461 = codeSet(untdid4461Codes)
	untdid5305 = codeSet(untdid5305Codes)
	untdid5189 = codeSet(untdid5189Codes)
	untdid7161 = codeSet(untdid7161Codes)
	vatex      = codeSet(vatexCodes)
	rec20      = codeSet(rec20Codes)
	mimeTypes  = codeSet(mimeCodes)
	eas        = codeSet(easCodes)

	// XRechnung's extension adds its own schemes XR01 to XR03 to the
	// identifier and address schemes (BR-DEX-04 to BR-DEX-08) and XML to
	// the attachments (BR-DEX-01); its CVD variant adds the scheme CVD to
	// the item classifications (BR-TMP-CVD-01).
	iso6523XR = codeSet(iso6523Codes + " XR01 XR02 XR03")
	easXR     = codeSet(easCodes + " XR01 XR02 XR03")

	// UBL's own lists: the types of an invoice and of a credit note, and
	// the value added tax point date code.
	untdid1001Invoice    = codeSet(untdid1001InvoiceCodes)
	untdid1001CreditNote = codeSet(untdid1001CreditNoteCodes)
	untdid2005           = codeSet(untdid2005Codes)
	mimeXR               = codeSet(mimeCodes + " application/xml")
	untdid7143CVD        = codeSet(untdid7143Codes + " CVD")
)

// codeSet reads a space-separated list of codes into a set.
func codeSet(list string) map[string]bool {
	m := map[string]bool{}
	for _, c := range strings.Fields(list) {
		m[c] = true
	}
	return m
}

// inList reports whether v, its white space normalized, is one code of set,
// as the CEN schematron tests it.
func inList(set map[string]bool, v string) bool {
	v = normalizeSpace(v)
	return !strings.Contains(v, " ") && set[v]
}

// codeLists judges the code lists, as the CEN schematron's codes pattern
// does: by element name, wherever the element is. XRechnung lowers BR-CL-21
// and BR-CL-23 to warnings; its extension replaces BR-CL-10, 11, 21, 24, 25
// and 26 with BR-DEX-04, 05, 06, 01, 07 and 08, and its CVD variant BR-CL-13
// with BR-TMP-CVD-01.
func (j *judge) codeLists() {
	ext, cvd := j.xr == xrExtension, j.xr == xrCVD
	// relaxed is the severity of a code list XRechnung lowers to a warning.
	relaxed := Fatal
	if j.xr != notXR {
		relaxed = Warning
	}
	j.c.root.walk(func(n *node, up []*node) {
		parent, grand := nameAt(up, 1), nameAt(up, 2)
		check := func(rule string, sev Severity, set map[string]bool, v, what, list string) {
			if !inList(set, v) {
				j.add(rule, sev, "%s %q is not a code of %s", what, normalizeSpace(v), list)
			}
		}
		scheme, hasScheme := n.attrs["schemeID"]
		where := parent + "/" + n.name
		switch n.name {
		case "TypeCode":
			switch parent {
			case "ExchangedDocument":
				check("BR-CL-01", Fatal, untdid1001, n.text, "the invoice type code (BT-3)", "UNTDID 1001 for invoices and credit notes")
			case "SpecifiedTradeSettlementPaymentMeans":
				check("BR-CL-16", Fatal, untdid4461, n.text, "the payment means type code (BT-81)", "UNTDID 4461")
			}
		case "TaxTotalAmount":
			if cur, ok := n.attrs["currencyID"]; ok {
				check("BR-CL-03", Fatal, iso4217, cur, "the currencyID of a TaxTotalAmount", "ISO 4217")
			}
		case "InvoiceCurrencyCode":
			check("BR-CL-04", Fatal, iso4217, n.text, "the invoice currency code (BT-5)", "ISO 4217")
		case "TaxCurrencyCode":
			check("BR-CL-05", Fatal, iso4217, n.text, "the VAT accounting currency code (BT-6)", "ISO 4217")
		case "DueDateTypeCode":
			check("BR-CL-06", Fatal, untdid2475, n.text, "the value added tax point date code (BT-8)", "UNTDID 2475 as EN 16931 restricts it (5, 29, 72)")
		case "ReferenceTypeCode":
			check("BR-CL-07", Fatal, untdid1153, n.text, "the reference type code (BT-18-1, BT-128-1)", "UNTDID 1153")
		case "SubjectCode":
			check("BR-CL-08", Fatal, untdid4451, n.text, "the invoice note subject code (BT-21)", "UNTDID 4451")
		case "GlobalID":
			if !hasScheme {
				break
			}
			what := "the scheme identifier of " + where
			switch {
			case parent == "SpecifiedTradeProduct" && ext:
				check("BR-DEX-06", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			case parent == "SpecifiedTradeProduct":
				check("BR-CL-21", relaxed, iso6523, scheme, what, "ISO 6523 ICD")
			case parent == "ShipToTradeParty" && grand == "ApplicableHeaderTradeDelivery" && ext:
				check("BR-DEX-08", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			case parent == "ShipToTradeParty" && grand == "ApplicableHeaderTradeDelivery":
				check("BR-CL-26", Fatal, iso6523, scheme, what, "ISO 6523 ICD")
			case under(up, "SpecifiedTradeProduct") || under(up, "ShipToTradeParty"):
			case ext:
				check("BR-DEX-04", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			default:
				check("BR-CL-10", Fatal, iso6523, scheme, what, "ISO 6523 ICD")
			}
		case "ID":
			if parent == "OriginTradeCountry" {
				check("BR-CL-15", Fatal, iso3166, n.text, "the item country of origin (BT-159)", "ISO 3166-1 alpha-2")
			}
			if !hasScheme || under(up, "SpecifiedTaxRegistration") {
				break
			}
			what := "the scheme identifier of " + where
			if ext {
				check("BR-DEX-05", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			} else {
				check("BR-CL-11", Fatal, iso6523, scheme, what, "ISO 6523 ICD")
			}
		case "ClassCode":
			list, hasList := n.attrs["listID"]
			switch {
			case cvd && parent == "DesignatedProductClassification" && grand == "SpecifiedTradeProduct" && nameAt(up, 3) == "IncludedSupplyChainTradeLineItem":
				check("BR-TMP-CVD-01", Fatal, untdid7143CVD, list, "the scheme identifier (BT-158-1) of an item classification", "UNTDID 7143 or CVD")
			case hasList && !cvd:
				check("BR-CL-13", Fatal, untdid7143, list, "the scheme identifier (BT-158-1) of an item classification", "UNTDID 7143")
			}
		case "CountryID":
			check("BR-CL-14", Fatal, iso3166, n.text, "the country code in "+parent, "ISO 3166-1 alpha-2")
		case "CategoryCode":
			switch parent {
			case "CategoryTradeTax":
				check("BR-CL-17", Fatal, untdid5305, n.text, "the VAT category code of an allowance or charge", "UNTDID 5305 as EN 16931 restricts it")
			case "ApplicableTradeTax":
				check("BR-CL-18", Fatal, untdid5305, n.text, "the VAT category code", "UNTDID 5305 as EN 16931 restricts it")
			}
		case "ReasonCode":
			if parent != "SpecifiedTradeAllowanceCharge" {
				break
			}
			switch up[len(up)-1].str("ChargeIndicator", "Indicator") {
			case "false", "0":
				check("BR-CL-19", Fatal, untdid5189, n.text, "the allowance reason code (BT-98, BT-140)", "UNTDID 5189")
			case "true", "1":
				check("BR-CL-20", Fatal, untdid7161, n.text, "the charge reason code (BT-105, BT-145)", "UNTDID 7161")
			}
		case "ExemptionReasonCode":
			check("BR-CL-22", Fatal, vatex, n.text, "the VAT exemption reason code (BT-121)", "the CEF VATEX list")
		case "BasisQuantity", "BilledQuantity":
			if unit, ok := n.attrs["unitCode"]; ok {
				check("BR-CL-23", relaxed, rec20, unit, "the unit code of "+where, "UN/ECE Recommendation 20 with Recommendation 21")
			}
		case "AttachmentBinaryObject":
			mime, ok := n.attrs["mimeCode"]
			switch {
			case ext && !mimeXR[mime]:
				j.fatal("BR-DEX-01", "the attached document (BT-125) has the MIME type %q; the XRechnung extension allows %s", mime, strings.ReplaceAll(mimeCodes+" application/xml", " ", ", "))
			case !ext && ok && !mimeTypes[mime]:
				j.fatal("BR-CL-24", "the attached document (BT-125) has the MIME type %q; EN 16931 allows %s", mime, strings.ReplaceAll(mimeCodes, " ", ", "))
			}
		case "URIID":
			if parent != "URIUniversalCommunication" || !hasScheme {
				break
			}
			what := "the scheme identifier of the electronic address " + fmt.Sprintf("%q", n.text)
			if ext {
				check("BR-DEX-07", Fatal, easXR, scheme, what, "the CEF EAS list or XR01 to XR03")
			} else {
				check("BR-CL-25", Fatal, eas, scheme, what, "the CEF EAS list")
			}
		}
	})
}

// nameAt returns the name of the ancestor k levels up, 1 for the parent,
// or "".
func nameAt(up []*node, k int) string {
	if len(up) < k {
		return ""
	}
	return up[len(up)-k].name
}

// under reports whether an ancestor in up has the name.
func under(up []*node, name string) bool {
	for _, a := range up {
		if a.name == name {
			return true
		}
	}
	return false
}

// ublCurrencyAmounts are the elements whose currencyID BR-CL-03 of the UBL
// schematron checks.
var ublCurrencyAmounts = codeSet("Amount BaseAmount PriceAmount TaxAmount TaxableAmount LineExtensionAmount " +
	"TaxExclusiveAmount TaxInclusiveAmount AllowanceTotalAmount ChargeTotalAmount PrepaidAmount " +
	"PayableRoundingAmount PayableAmount")

// ublCodeLists judges the code lists as the CEN schematron for UBL does:
// by the element's name and parent, wherever it is. It follows codeLists,
// with the differences of the UBL schematron: the type code list is the
// element's own, BR-CL-03 covers every amount, BR-CL-06 uses UNTDID 2005,
// BR-CL-07 judges the scheme identifier of an object identifier, and there
// is no rule on the note subject code (BR-CL-08). XRechnung's changes
// apply as they do to CII.
func (j *judge) ublCodeLists() {
	ext, cvd := j.xr == xrExtension, j.xr == xrCVD
	relaxed := Fatal
	if j.xr != notXR {
		relaxed = Warning
	}
	j.c.root.walk(func(n *node, up []*node) {
		parent := nameAt(up, 1)
		check := func(rule string, sev Severity, set map[string]bool, v, what, list string) {
			if !inList(set, v) {
				j.add(rule, sev, "%s %q is not a code of %s", what, normalizeSpace(v), list)
			}
		}
		scheme, hasScheme := n.attrs["schemeID"]
		where := parent + "/" + n.name
		what := "the scheme identifier of " + where
		switch n.name {
		case "InvoiceTypeCode":
			check("BR-CL-01", Fatal, untdid1001Invoice, n.text, "the invoice type code (BT-3)", "UNTDID 1001 for invoices")
		case "CreditNoteTypeCode":
			check("BR-CL-01", Fatal, untdid1001CreditNote, n.text, "the credit note type code (BT-3)", "UNTDID 1001 for credit notes")
		case "DocumentCurrencyCode":
			check("BR-CL-04", Fatal, iso4217, n.text, "the invoice currency code (BT-5)", "ISO 4217")
		case "TaxCurrencyCode":
			check("BR-CL-05", Fatal, iso4217, n.text, "the VAT accounting currency code (BT-6)", "ISO 4217")
		case "DescriptionCode":
			if parent == "InvoicePeriod" {
				check("BR-CL-06", Fatal, untdid2005, n.text, "the value added tax point date code (BT-8)", "UNTDID 2005 as EN 16931 restricts it (3, 35, 432)")
			}
		case "ID":
			switch {
			case parent == "PartyIdentification" && hasScheme && ext:
				check("BR-DEX-04", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			case parent == "PartyIdentification" && hasScheme:
				check("BR-CL-10", Fatal, iso6523, scheme, what, "ISO 6523 ICD")
			case parent == "StandardItemIdentification" && hasScheme && ext:
				check("BR-DEX-06", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			case parent == "StandardItemIdentification" && hasScheme:
				check("BR-CL-21", relaxed, iso6523, scheme, what, "ISO 6523 ICD")
			case parent == "DeliveryLocation" && hasScheme && ext:
				check("BR-DEX-08", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			case parent == "DeliveryLocation" && hasScheme:
				check("BR-CL-26", Fatal, iso6523, scheme, what, "ISO 6523 ICD")
			case (parent == "AdditionalDocumentReference" || parent == "DocumentReference") && hasScheme &&
				up[len(up)-1].str("DocumentTypeCode") == "130":
				check("BR-CL-07", Fatal, untdid1153, scheme, "the scheme identifier (BT-18-1, BT-128-1) of "+where, "UNTDID 1153")
			case parent == "TaxCategory":
				check("BR-CL-17", Fatal, untdid5305, n.text, "the VAT category code of a tax category", "UNTDID 5305 as EN 16931 restricts it")
			case parent == "ClassifiedTaxCategory":
				check("BR-CL-18", Fatal, untdid5305, n.text, "the VAT category code", "UNTDID 5305 as EN 16931 restricts it")
			}
		case "CompanyID":
			if parent != "PartyLegalEntity" || !hasScheme {
				break
			}
			if ext {
				check("BR-DEX-05", Fatal, iso6523XR, scheme, what, "ISO 6523 ICD or XR01 to XR03")
			} else {
				check("BR-CL-11", Fatal, iso6523, scheme, what, "ISO 6523 ICD")
			}
		case "ItemClassificationCode":
			list, hasList := n.attrs["listID"]
			switch {
			case cvd && parent == "CommodityClassification" && nameAt(up, 2) == "Item" &&
				(nameAt(up, 3) == "InvoiceLine" || nameAt(up, 3) == "CreditNoteLine"):
				check("BR-TMP-CVD-01", Fatal, untdid7143CVD, list, "the scheme identifier (BT-158-1) of an item classification", "UNTDID 7143 or CVD")
			case hasList && !cvd && parent == "CommodityClassification":
				check("BR-CL-13", Fatal, untdid7143, list, "the scheme identifier (BT-158-1) of an item classification", "UNTDID 7143")
			}
		case "IdentificationCode":
			switch parent {
			case "Country":
				check("BR-CL-14", Fatal, iso3166, n.text, "the country code in "+nameAt(up, 2), "ISO 3166-1 alpha-2")
			case "OriginCountry":
				check("BR-CL-15", Fatal, iso3166, n.text, "the item country of origin (BT-159)", "ISO 3166-1 alpha-2")
			}
		case "PaymentMeansCode":
			if parent == "PaymentMeans" {
				check("BR-CL-16", Fatal, untdid4461, n.text, "the payment means type code (BT-81)", "UNTDID 4461")
			}
		case "AllowanceChargeReasonCode":
			switch up[len(up)-1].str("ChargeIndicator") {
			case "false", "0":
				check("BR-CL-19", Fatal, untdid5189, n.text, "the allowance reason code (BT-98, BT-140)", "UNTDID 5189")
			case "true", "1":
				check("BR-CL-20", Fatal, untdid7161, n.text, "the charge reason code (BT-105, BT-145)", "UNTDID 7161")
			}
		case "TaxExemptionReasonCode":
			check("BR-CL-22", Fatal, vatex, n.text, "the VAT exemption reason code (BT-121)", "the CEF VATEX list")
		case "InvoicedQuantity", "CreditedQuantity", "BaseQuantity":
			if unit, ok := n.attrs["unitCode"]; ok {
				check("BR-CL-23", relaxed, rec20, unit, "the unit code of "+where, "UN/ECE Recommendation 20 with Recommendation 21")
			}
		case "EmbeddedDocumentBinaryObject":
			mime, ok := n.attrs["mimeCode"]
			switch {
			case ext && !mimeXR[mime]:
				j.fatal("BR-DEX-01", "the attached document (BT-125) has the MIME type %q; the XRechnung extension allows %s", mime, strings.ReplaceAll(mimeCodes+" application/xml", " ", ", "))
			case !ext && ok && !mimeTypes[mime]:
				j.fatal("BR-CL-24", "the attached document (BT-125) has the MIME type %q; EN 16931 allows %s", mime, strings.ReplaceAll(mimeCodes, " ", ", "))
			}
		case "EndpointID":
			what := "the scheme identifier of the electronic address " + fmt.Sprintf("%q", n.text)
			switch {
			case hasScheme && ext:
				check("BR-DEX-07", Fatal, easXR, scheme, what, "the CEF EAS list or XR01 to XR03")
			case hasScheme:
				check("BR-CL-25", Fatal, eas, scheme, what, "the CEF EAS list")
			}
		}
		if ublCurrencyAmounts[n.name] {
			check("BR-CL-03", Fatal, iso4217, n.attrs["currencyID"], "the currencyID of "+where, "ISO 4217")
		}
	})
}
