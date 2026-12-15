package zugferd

import (
	"fmt"

	"github.com/voidrab/gopdfrab/internal/einvoice"
)

// XMLResult is a verdict on a standalone invoice XML, one that is not
// embedded in a PDF.
type XMLResult struct {
	// Valid reports whether no rule is an error.
	Valid bool
	// Data is the invoice's business content.
	Data *einvoice.Content
	// Flavor is the generation the root element and guideline belong to,
	// Profile the conformance level the guideline names, empty when it
	// names none, and Guideline the guideline URN itself.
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

// ReadXML reads the business content of a standalone CII or ZUGFeRD 1.0
// invoice. It returns an error matching ErrInvalidInvoice when data is not
// well-formed XML or its root element is not a Cross Industry Invoice.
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
	if x.Flavor == UnknownFlavor {
		return x, fmt.Errorf("%w: the root element is {%s}%s, not a CII CrossIndustryInvoice or ZUGFeRD 1.0 CrossIndustryDocument", ErrInvalidInvoice, x.Namespace, x.Root)
	}
	return x, nil
}

// VerifyXML judges a standalone invoice XML against the same rules Verify
// runs on an embedded one: the EN 16931 business rules when they apply to
// its flavor and profile, and the XRechnung rules for an XRechnung. It
// returns an error matching ErrInvalidInvoice for XML that is not an
// invoice.
func VerifyXML(data []byte) (XMLResult, error) {
	x, err := inspectInvoice(data)
	if err != nil {
		return XMLResult{}, err
	}
	c, err := einvoice.Read(data)
	if err != nil {
		return XMLResult{}, fmt.Errorf("%w: %v", ErrInvalidInvoice, err)
	}
	res := XMLResult{Data: c, Flavor: x.Flavor, Profile: x.Profile, Guideline: x.Guideline}
	res.Rules, res.RulesChecked = CheckRules(&Invoice{XML: data, Flavor: x.Flavor, Profile: x.Profile})
	res.Valid = ErrorCount(res.Rules) == 0
	return res, nil
}
