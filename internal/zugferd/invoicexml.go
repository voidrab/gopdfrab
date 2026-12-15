package zugferd

import (
	"fmt"
	"strings"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

// peppolGuideline is the specification identifier of Peppol BIS Billing 3.0,
// which applies EN 16931 as it is.
const peppolGuideline = "urn:cen.eu:en16931:2017#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0"

// XMLResult is a verdict on a standalone invoice XML, one that is not
// embedded in a PDF.
type XMLResult struct {
	// Valid reports whether no rule is an error.
	Valid bool
	// Data is the invoice's business content.
	Data *einvoice.Content
	// Flavor is the generation the root element and guideline belong to,
	// Profile the conformance level the guideline names, empty when it
	// names none, and Guideline the guideline URN itself. A UBL invoice
	// belongs to none of the container flavors: its Flavor is
	// UnknownFlavor, and its Profile is EN16931 for the plain EN 16931 and
	// Peppol BIS Billing 3.0 guidelines and XRechnung for XRechnung's.
	Flavor    Flavor
	Profile   Profile
	Guideline string
	// Rules are the EN 16931 business rules and code lists the content
	// breaks, and for an XRechnung the rules of the German CIUS, errors
	// first, as in Result.Rules. RulesChecked reports whether they were
	// judged, which rulesApply decides as for an embedded invoice.
	Rules        []Issue
	RulesChecked bool
}

// ReadXML reads the business content of a standalone CII, ZUGFeRD 1.0 or
// UBL 2.1 invoice or credit note. It returns an error matching
// ErrInvalidInvoice when data is not well-formed XML or its root element is
// none of those.
func ReadXML(data []byte) (*einvoice.Content, error) {
	if _, err := inspectInvoice(data); err != nil {
		return nil, err
	}
	c, err := einvoice.Read(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInvoice, err)
	}
	return c, nil
}

// inspectInvoice inspects data and refuses what is not an invoice.
func inspectInvoice(data []byte) (XMLInfo, error) {
	x, err := Inspect(data)
	if err != nil {
		return x, fmt.Errorf("%w: %v", ErrInvalidInvoice, err)
	}
	if x.Flavor == UnknownFlavor && !x.isUBL() {
		return x, fmt.Errorf("%w: the root element is {%s}%s, not a CII CrossIndustryInvoice, ZUGFeRD 1.0 CrossIndustryDocument or UBL Invoice or CreditNote", ErrInvalidInvoice, x.Namespace, x.Root)
	}
	return x, nil
}

// isUBL reports whether the root element is a UBL Invoice or CreditNote.
func (x XMLInfo) isUBL() bool {
	return x.Root != "" && ublNamespaces[x.Namespace] == x.Root
}

// ublProfile returns the profile the specification identifier of a UBL
// invoice names, empty when EN 16931 is not known to govern it: the plain
// EN 16931 identifier and Peppol BIS Billing 3.0's are EN 16931 as it is,
// and XRechnung's is the same URN as XRechnung CII's.
func ublProfile(guideline string) Profile {
	g := strings.ToLower(strings.TrimSpace(guideline))
	switch {
	case g == sharedGuideline || g == peppolGuideline:
		return EN16931
	case strings.HasPrefix(g, xrechnungGuidelinePrefix):
		return XRechnung
	}
	return ""
}

// VerifyXML judges a standalone invoice XML against the same rules Verify
// runs on an embedded one: the EN 16931 business rules when they apply to
// its flavor and profile, and the XRechnung rules for an XRechnung. A UBL
// invoice is judged by the same rules when its specification identifier is
// EN 16931's, Peppol BIS Billing 3.0's or XRechnung's. It returns an error
// matching ErrInvalidInvoice for XML that is not an invoice.
func VerifyXML(data []byte) (XMLResult, error) {
	x, err := inspectInvoice(data)
	if err != nil {
		return XMLResult{}, err
	}
	c, err := einvoice.Read(data)
	if err != nil {
		return XMLResult{}, fmt.Errorf("%w: %v", ErrInvalidInvoice, err)
	}
	if x.isUBL() {
		res := XMLResult{Data: c, Guideline: c.Guideline, Profile: ublProfile(c.Guideline)}
		if res.Profile != "" {
			res.Rules = rulesOf(c)
			res.RulesChecked = true
		}
		res.Valid = ErrorCount(res.Rules) == 0
		return res, nil
	}
	res := XMLResult{Data: c, Flavor: x.Flavor, Profile: x.Profile, Guideline: x.Guideline}
	res.Rules, res.RulesChecked = CheckRules(&Invoice{XML: data, Flavor: x.Flavor, Profile: x.Profile})
	res.Valid = ErrorCount(res.Rules) == 0
	return res, nil
}
