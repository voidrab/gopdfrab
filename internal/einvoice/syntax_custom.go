package einvoice

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The parts of the syntax binding rules that are not plain paths: the rule
// contexts with predicates, and the tests of other shapes, each written
// out from the XPath in the comment beside its entry in the generated
// table. A comparison of an element with a string literal compares its
// string value as written, as XPath does with untyped values; a comparison
// of node sets holds when one pair of values does.

const qdtNS = "urn:un:unece:uncefact:data:standard:QualifiedDataType:100"

var customContexts = map[string]func(*node, []*node) bool{
	// CII-DT-031, CII-DT-032: every amount but the tax total, which carries
	// a currency.
	"//ram:*[ends-with(name(), 'Amount') and not (self::ram:TaxTotalAmount)]": func(n *node, _ []*node) bool {
		return strings.HasSuffix(n.name, "Amount") && n.name != "TaxTotalAmount"
	},
	// CII-DT-097: the unqualified data type's date, not the qualified one
	// of FormattedIssueDateTime, when it says it is of format 102.
	"//udt:DateTimeString[@format = '102']": func(n *node, _ []*node) bool {
		f, ok := n.attrs["format"]
		return n.name == "DateTimeString" && n.space != qdtNS && ok && f == "102"
	},
	// UBL-DT-01: every amount but prices and the amounts of a price's
	// allowance.
	"//*[ends-with(name(), 'Amount') and not(ends-with(name(),'PriceAmount')) and not(ancestor::cac:Price/cac:AllowanceCharge)]": func(n *node, up []*node) bool {
		if !strings.HasSuffix(n.name, "Amount") || strings.HasSuffix(n.name, "PriceAmount") {
			return false
		}
		for _, a := range up {
			if a.name == "Price" && a.get("AllowanceCharge") != nil {
				return false
			}
		}
		return true
	},
	// UBL-SR-30 and UBL-SR-31: allowances and charges.
	"cac:AllowanceCharge[cbc:ChargeIndicator = false()]": func(n *node, _ []*node) bool {
		return n.name == "AllowanceCharge" && anyValue(n.all("ChargeIndicator"), xmlFalse)
	},
	"cac:AllowanceCharge[cbc:ChargeIndicator = true()]": func(n *node, _ []*node) bool {
		return n.name == "AllowanceCharge" && anyValue(n.all("ChargeIndicator"), xmlTrue)
	},
}

// dateTime102 is CII-DT-097's pattern of a date in format 102.
var dateTime102 = regexp.MustCompile(`^[ \t\n\r]*(\p{Nd}{4})(1[0-2]|0[1-9])(3[01]|[12][0-9]|0[1-9])[ \t\n\r]*$`)

// oneOf returns a test of a string value against the values vs.
func oneOf(vs ...string) func(string) bool {
	return func(s string) bool {
		for _, v := range vs {
			if s == v {
				return true
			}
		}
		return false
	}
}

// whereValue keeps the elements of ns whose child path has a value that
// satisfies f, as a predicate [path = 'v'] does.
func whereValue(ns []*node, path string, f func(string) bool) []*node {
	var out []*node
	for _, n := range ns {
		if anyValue(xnode{n: n}.sel(path), f) {
			out = append(out, n)
		}
	}
	return out
}

// firstNormalized is normalize-space of the first element of path, as a
// string function given a node set reads it.
func (x xnode) firstNormalized(path string) string {
	if ns := x.sel(path); len(ns) > 0 {
		return xmlSpace(strValue(ns[0]))
	}
	return ""
}

// distinct counts the distinct string values of ns.
func distinct(ns []*node) int {
	seen := map[string]bool{}
	for _, n := range ns {
		seen[strValue(n)] = true
	}
	return len(seen)
}

// sameNormalized reports whether every element of ns has the normalized
// value of the first.
func sameNormalized(ns []*node) bool {
	for _, n := range ns {
		if xmlSpace(strValue(n)) != xmlSpace(strValue(ns[0])) {
			return false
		}
	}
	return true
}

// differ is the general comparison a != b: some pair of values differs.
func differ(a, b []*node) bool {
	for _, x := range a {
		for _, y := range b {
			if strValue(x) != strValue(y) {
				return true
			}
		}
	}
	return false
}

// notBoth is the test CII-SR-449 to 451 write out: not both an ID and a
// GlobalID.
func notBoth(party string) func(xnode) bool {
	return func(x xnode) bool { return !(x.has(party+"/ID") && x.has(party+"/GlobalID")) }
}

// notPersonAndDepartment is CII-SR-465 and 466.
func notPersonAndDepartment(party string) func(xnode) bool {
	return func(x xnode) bool {
		return !(x.has(party+"/DefinedTradeContact/PersonName") && x.has(party+"/DefinedTradeContact/DepartmentName"))
	}
}

// onlyOnDocument is CII-DT-015 to 024: an element a referenced document may
// carry only as an additional referenced document of the given types.
func onlyOnDocument(child string, types ...string) func(xnode) bool {
	return func(x xnode) bool {
		return !x.has(child) || x.n.name == "AdditionalReferencedDocument" && anyValue(x.sel("TypeCode"), oneOf(types...))
	}
}

// onlyInHeader is CII-DT-041, 054 and 058: a tax element only in the
// header's settlement.
func onlyInHeader(child string) func(xnode) bool {
	return func(x xnode) bool { return !x.has(child) || under(x.up, "ApplicableHeaderTradeSettlement") }
}

// onlyOnTax is CII-DT-052 and 098: an exemption only on an ApplicableTradeTax.
func onlyOnTax(child string) func(xnode) bool {
	return func(x xnode) bool { return !x.has(child) || x.n.name == "ApplicableTradeTax" }
}

// atMostOneIf is CII-SR-475 and 476: a supporting document (916) has at
// most one of child.
func atMostOneIf(child string) func(xnode) bool {
	return func(x xnode) bool { return x.firstNormalized("TypeCode") != "916" || x.count(child) <= 1 }
}

// taxSchemeIDs counts the CompanyID of party's PartyTaxScheme whose
// TaxScheme ID, upper-cased, satisfies f.
func taxSchemeIDs(x xnode, party string, f func(string) bool) int {
	n := 0
	for _, s := range x.sel(party + "/PartyTaxScheme") {
		if anyValue(xnode{n: s}.sel("TaxScheme/ID"), func(v string) bool { return f(strings.ToUpper(v)) }) {
			n += xnode{n: s}.count("CompanyID")
		}
	}
	return n
}

// payeeNotSeller is the second half of UBL-SR-19 to 21: the payee's name
// differs from the seller's registration name.
func payeeNotSeller(x xnode) bool {
	parent := xnode{n: x.up[len(x.up)-1], root: x.root}
	return differ(x.sel("PartyName/Name"), parent.sel("AccountingSupplierParty/Party/PartyLegalEntity/RegistrationName"))
}

// schemeIDs counts the IDs at path whose schemeID, upper-cased, satisfies f;
// a missing schemeID is the empty string, as upper-case(()) is.
func schemeIDs(ns []*node, f func(string) bool) int {
	n := 0
	for _, id := range ns {
		if f(strings.ToUpper(id.attrs["schemeID"])) {
			n++
		}
	}
	return n
}

// typed130 keeps the additional document references of type 130.
func typed130(ns []*node) []*node { return whereValue(ns, "DocumentTypeCode", is("130")) }

var customSyntaxTests = map[string]func(xnode) bool{
	"CII-SR-046": func(x xnode) bool { return !x.has("GlobalID") || x.has("GlobalID/@schemeID") },
	"CII-SR-090": func(x xnode) bool { return !x.has("OriginTradeCountry") || x.count("OriginTradeCountry/ID") == 1 },
	"CII-SR-119": func(x xnode) bool {
		const g = "GrossPriceProductTradePrice/AppliedTradeAllowanceCharge"
		falseIndicator := false
		for _, ci := range x.sel(g + "/ChargeIndicator") {
			falseIndicator = falseIndicator || anyValue(ci.all("Indicator"), xmlFalse)
		}
		return falseIndicator && x.has(g+"/ActualAmount") || !x.has(g+"/ChargeIndicator") && !x.has(g+"/ActualAmount")
	},
	"CII-SR-475": atMostOneIf("Name"),
	"CII-SR-476": atMostOneIf("AttachmentBinaryObject"),
	"CII-SR-474": func(x xnode) bool {
		n := 0
		for _, d := range x.sel("AdditionalReferencedDocument") {
			if (xnode{n: d}).firstNormalized("TypeCode") == "130" {
				n++
			}
		}
		return n <= 1
	},
	"CII-SR-449": notBoth("ShipToTradeParty"),
	"CII-SR-450": notBoth("BuyerTradeParty"),
	"CII-SR-451": notBoth("PayeeTradeParty"),
	"CII-SR-457": func(x xnode) bool {
		return len(whereValue(x.sel("AdditionalReferencedDocument"), "TypeCode", is("50"))) <= 1
	},
	"CII-SR-458": func(x xnode) bool {
		return len(whereValue(x.sel("AdditionalReferencedDocument"), "TypeCode", is("130"))) <= 1
	},
	"CII-SR-465": notPersonAndDepartment("SellerTradeParty"),
	"CII-SR-466": notPersonAndDepartment("BuyerTradeParty"),
	"CII-SR-462": func(x xnode) bool { return distinct(x.sel("//ApplicableTradeTax/DueDateTypeCode")) <= 1 },
	"CII-SR-470": func(x xnode) bool {
		for _, pm := range x.sel("SpecifiedTradeSettlementPaymentMeans") {
			p := xnode{n: pm}
			if t := p.firstNormalized("TypeCode"); (t == "30" || t == "58") &&
				!p.has("PayeePartyCreditorFinancialAccount/IBANID") && !p.has("PayeePartyCreditorFinancialAccount/ProprietaryID") {
				return false
			}
		}
		return true
	},
	"CII-SR-467": func(x xnode) bool { return sameNormalized(x.sel("//SpecifiedTradeSettlementPaymentMeans/TypeCode")) },
	"CII-SR-468": func(x xnode) bool { return sameNormalized(x.sel("//SpecifiedTradeSettlementPaymentMeans/Information")) },
	"CII-DT-015": onlyOnDocument("URIID", "916"),
	"CII-DT-018": onlyOnDocument("TypeCode", "50", "130", "916"),
	"CII-DT-021": onlyOnDocument("Name", "916"),
	"CII-DT-022": onlyOnDocument("AttachmentBinaryObject", "916"),
	"CII-DT-024": onlyOnDocument("ReferenceTypeCode", "130"),
	"CII-DT-027": func(x xnode) bool { return !x.has("FormattedIssueDateTime") || x.n.name == "InvoiceReferencedDocument" },
	"CII-DT-033": func(x xnode) bool {
		_, unit := x.n.attrs["unitCode"]
		return !unit || x.has("//CrossIndustryInvoice/SupplyChainTradeTransaction/IncludedSupplyChainTradeLineItem/SpecifiedLineTradeDelivery/BilledQuantity/@unitCode") && x.root.name == "CrossIndustryInvoice"
	},
	"CII-DT-037": func(x xnode) bool { return !x.has("TypeCode") || anyValue(x.sel("TypeCode"), is("VAT")) },
	"CII-DT-041": onlyInHeader("BasisAmount"),
	"CII-DT-054": onlyInHeader("TaxPointDate"),
	"CII-DT-058": onlyInHeader("DueDateTypeCode"),
	"CII-DT-052": onlyOnTax("ExemptionReasonCode"),
	"CII-DT-098": onlyOnTax("ExemptionReason"),
	"CII-DT-097": func(x xnode) bool { return dateTime102.MatchString(strValue(x.n)) },

	"UBL-SR-51": func(x xnode) bool { return x.count("AddressLine") <= 1 },
	"UBL-SR-42": func(x xnode) bool { return x.count("PartyTaxScheme") <= 2 },
	"UBL-SR-43": func(x xnode) bool {
		types := x.sel("DocumentTypeCode")
		return anyValue(types, is("130")) || x.root.name == "CreditNote" && anyValue(types, is("50")) ||
			!x.has("ID/@schemeID") && len(types) == 0
	},
	"UBL-DT-01": func(x xnode) bool {
		v := strValue(x.n)
		i := strings.IndexByte(v, '.')
		return i < 0 || utf8.RuneCountInString(v[i+1:]) <= 2
	},
	"UBL-SR-25":  func(x xnode) bool { return !x.has("DeliveryParty") || x.count("DeliveryParty/PartyName/Name") == 1 },
	"UBL-SR-53":  func(x xnode) bool { return x.has("TaxScheme/ID") && x.has("CompanyID") },
	"UBL-CR-002": func(x xnode) bool { return !x.has("UBLVersionID") || anyValue(x.sel("UBLVersionID"), is("2.1")) },
	"UBL-CR-412": func(x xnode) bool { return !x.has("PaymentMeans/PaymentDueDate") || x.root.name == "CreditNote" },
	"UBL-CR-665": func(x xnode) bool {
		for _, d := range x.sel("//AdditionalDocumentReference") {
			types := d.all("DocumentTypeCode")
			if (anyValue(types, func(s string) bool { return s != "130" }) || len(types) == 0) && (xnode{n: d}).has("ID/@schemeID") {
				return false
			}
		}
		return true
	},
	"UBL-CR-666": func(x xnode) bool {
		for _, d := range typed130(x.sel("//AdditionalDocumentReference")) {
			if d.get("Attachment") != nil {
				return false
			}
		}
		return true
	},
	"UBL-CR-673": func(x xnode) bool {
		for _, d := range typed130(x.sel("//AdditionalDocumentReference")) {
			if d.get("DocumentDescription") != nil {
				return false
			}
		}
		return true
	},
	"UBL-DT-18": func(x xnode) bool { return x.count("//@name") <= x.count("//PaymentMeansCode/@name") },
	"UBL-SR-04": func(x xnode) bool {
		n := 0
		for _, d := range typed130(x.sel("AdditionalDocumentReference")) {
			n += len(d.all("ID"))
		}
		return n <= 1
	},
	"UBL-SR-12": func(x xnode) bool { return taxSchemeIDs(x, "AccountingSupplierParty/Party", is("VAT")) <= 1 },
	"UBL-SR-13": func(x xnode) bool {
		return taxSchemeIDs(x, "AccountingSupplierParty/Party", func(s string) bool { return s != "VAT" }) <= 1
	},
	"UBL-SR-18": func(x xnode) bool { return taxSchemeIDs(x, "AccountingCustomerParty/Party", is("VAT")) <= 1 },
	"UBL-SR-29": func(x xnode) bool { return schemeIDs(x.sel("//PartyIdentification/ID"), is("SEPA")) <= 1 },
	"UBL-SR-44": func(x xnode) bool { return distinct(x.sel("//PaymentID")) <= 1 },
	"UBL-SR-47": func(x xnode) bool { return distinct(x.sel("//PaymentMeansCode")) <= 1 },
	"UBL-SR-57": func(x xnode) bool {
		return x.count("AccountingSupplierParty/Party/PartyLegalEntity") <= 1 && x.count("AccountingCustomerParty/Party/PartyLegalEntity") <= 1 &&
			x.count("PayeeParty/PartyLegalEntity") <= 1 && x.count("TaxRepresentativeParty/PartyLegalEntity") <= 1
	},
	"UBL-SR-19": func(x xnode) bool { return x.count("PartyName/Name") <= 1 && payeeNotSeller(x) },
	"UBL-SR-20": func(x xnode) bool {
		return schemeIDs(x.sel("PartyIdentification/ID"), func(s string) bool { return s != "SEPA" }) <= 1 && payeeNotSeller(x)
	},
	"UBL-SR-21": func(x xnode) bool { return x.count("PartyLegalEntity/CompanyID") <= 1 && payeeNotSeller(x) },
	"UBL-SR-58": func(x xnode) bool {
		return !x.has("PayeeFinancialAccount/FinancialInstitutionBranch") || x.count("PayeeFinancialAccount/FinancialInstitutionBranch/ID") == 1
	},
	"UBL-SR-59": func(x xnode) bool { return !x.has("PayeeFinancialAccount") || x.count("PayeeFinancialAccount/ID") == 1 },
}
