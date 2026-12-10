// Package zugferd holds what gopdfrab knows of the hybrid electronic invoice
// formats ZUGFeRD and Factur-X: a PDF/A-3 document that carries, as an
// associated file, a machine-readable invoice in UN/CEFACT Cross Industry
// Invoice (CII) XML, and says so in its XMP metadata.
//
// The package reads and judges the parts that make a PDF/A-3 file an
// invoice: the XML's root element and guideline, the embedded file's name,
// MIME type and relationship, and the XMP properties with their extension
// schema. Whether the PDF itself is PDF/A-3 is the verifier's business, and
// whether the invoice's content is right (its sums, its EN 16931 business
// rules) is a business-rule validator's: neither is judged here.
package zugferd

import "strings"

// Flavor is the generation of the standard a file follows. The three
// differ in the embedded file's name, the XMP namespace and prefix, and,
// for ZUGFeRD 1.0, the XML syntax.
type Flavor int

const (
	// UnknownFlavor is none of the three.
	UnknownFlavor Flavor = iota
	// ZUGFeRD1 is ZUGFeRD 1.0: ZUGFeRD-invoice.xml, CII 1.0
	// (CrossIndustryDocument), XMP prefix zf.
	ZUGFeRD1
	// ZUGFeRD2 is ZUGFeRD 2.0: zugferd-invoice.xml, CII D16B
	// (CrossIndustryInvoice), XMP prefix zf.
	ZUGFeRD2
	// FacturX is Factur-X 1.0, which ZUGFeRD 2.1 and later are
	// identical to: factur-x.xml (xrechnung.xml for the XRECHNUNG profile),
	// CII D16B, XMP prefix fx.
	FacturX
)

// String names the flavor as its specification does.
func (f Flavor) String() string {
	switch f {
	case ZUGFeRD1:
		return "ZUGFeRD 1.0"
	case ZUGFeRD2:
		return "ZUGFeRD 2.0"
	case FacturX:
		return "Factur-X / ZUGFeRD 2.1+"
	}
	return "unknown"
}

// flavorInfo is what a flavor fixes about the container.
type flavorInfo struct {
	// namespace, prefix and schema are the XMP namespace of the invoice
	// properties, its customary prefix and the name of its extension schema.
	namespace, prefix, schema string
	// fileName is the embedded file's name; Factur-X's XRECHNUNG profile
	// uses xrechnungFileName instead.
	fileName string
	// version is the fx:Version value the flavor's own specification writes.
	version string
}

var flavors = map[Flavor]flavorInfo{
	ZUGFeRD1: {
		namespace: "urn:ferd:pdfa:CrossIndustryDocument:invoice:1p0#",
		prefix:    "zf",
		schema:    "ZUGFeRD PDFA Extension Schema",
		fileName:  "ZUGFeRD-invoice.xml",
		version:   "1.0",
	},
	ZUGFeRD2: {
		namespace: "urn:zugferd:pdfa:CrossIndustryDocument:invoice:2p0#",
		prefix:    "zf",
		schema:    "ZUGFeRD PDFA Extension Schema",
		fileName:  "zugferd-invoice.xml",
		version:   "1.0",
	},
	FacturX: {
		namespace: "urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#",
		prefix:    "fx",
		schema:    "Factur-X PDFA Extension Schema",
		fileName:  "factur-x.xml",
		version:   "1.0",
	},
}

// xrechnungFileName is the embedded file's name under the XRECHNUNG profile
// (ZUGFeRD 2.1.1 and later).
const xrechnungFileName = "xrechnung.xml"

// Namespace returns the XMP namespace of the flavor's invoice properties.
func (f Flavor) Namespace() string { return flavors[f].namespace }

// FileName returns the name the flavor gives the embedded invoice under
// profile p.
func (f Flavor) FileName(p Profile) string {
	if f == FacturX && p == XRechnung {
		return xrechnungFileName
	}
	return flavors[f].fileName
}

// Version returns the value of the flavor's Version property.
func (f Flavor) Version() string { return flavors[f].version }

// flavorOfNamespace returns the flavor whose XMP namespace is ns.
func flavorOfNamespace(ns string) Flavor {
	for f, info := range flavors {
		if info.namespace == ns {
			return f
		}
	}
	return UnknownFlavor
}

// FlavorOfFileName returns the flavor an embedded file's name marks it as,
// compared without regard to case, as readers do.
func FlavorOfFileName(name string) Flavor {
	switch strings.ToLower(name) {
	case "zugferd-invoice.xml":
		return ZUGFeRD2 // also ZUGFeRD-invoice.xml of 1.0; the XML decides
	case "factur-x.xml", xrechnungFileName:
		return FacturX
	}
	return UnknownFlavor
}

// IsInvoiceFileName reports whether name is the name of an embedded invoice
// under some flavor.
func IsInvoiceFileName(name string) bool { return FlavorOfFileName(name) != UnknownFlavor }

// Profile is an invoice's conformance level, spelled as the XMP
// ConformanceLevel property spells it.
type Profile string

// The profiles. COMFORT is ZUGFeRD 1.0's name for what became EN 16931;
// XRECHNUNG is ZUGFeRD 2.1.1's profile for the German CIUS.
const (
	Minimum   Profile = "MINIMUM"
	BasicWL   Profile = "BASIC WL"
	Basic     Profile = "BASIC"
	Comfort   Profile = "COMFORT"
	EN16931   Profile = "EN 16931"
	Extended  Profile = "EXTENDED"
	XRechnung Profile = "XRECHNUNG"
)

// DefaultRelationship is the AFRelationship given to an invoice embedded
// without one. The specifications allow Data, Source and Alternative;
// FeRD's own ZUGFeRD 2.5.2 samples use Data for every profile, MINIMUM to
// EN 16931, so that is the default.
const DefaultRelationship = "Data"

// guideline maps a lower-cased guideline URN to its flavor and profile.
var guidelines = map[string]struct {
	flavor  Flavor
	profile Profile
}{
	"urn:ferd:crossindustrydocument:invoice:1p0:basic":    {ZUGFeRD1, Basic},
	"urn:ferd:crossindustrydocument:invoice:1p0:comfort":  {ZUGFeRD1, Comfort},
	"urn:ferd:crossindustrydocument:invoice:1p0:extended": {ZUGFeRD1, Extended},

	"urn:zugferd.de:2p0:minimum":                                     {ZUGFeRD2, Minimum},
	"urn:zugferd.de:2p0:basicwl":                                     {ZUGFeRD2, BasicWL},
	"urn:cen.eu:en16931:2017#compliant#urn:zugferd.de:2p0:basic":     {ZUGFeRD2, Basic},
	"urn:cen.eu:en16931:2017#conformant#urn:zugferd.de:2p0:extended": {ZUGFeRD2, Extended},

	"urn:factur-x.eu:1p0:minimum":                                     {FacturX, Minimum},
	"urn:factur-x.eu:1p0:basicwl":                                     {FacturX, BasicWL},
	"urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic":     {FacturX, Basic},
	"urn:cen.eu:en16931:2017":                                         {FacturX, EN16931},
	"urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended": {FacturX, Extended},
}

// sharedGuideline is the plain EN 16931 guideline, which ZUGFeRD 2.0 and
// Factur-X both use for the EN 16931 profile: the container, not the XML,
// says which of the two a document with it follows.
const sharedGuideline = "urn:cen.eu:en16931:2017"

// flavorProfiles are the profiles each flavor defines.
var flavorProfiles = map[Flavor][]Profile{
	ZUGFeRD1: {Basic, Comfort, Extended},
	ZUGFeRD2: {Minimum, BasicWL, Basic, EN16931, Extended},
	FacturX:  {Minimum, BasicWL, Basic, EN16931, Extended, XRechnung},
}

// HasProfile reports whether p is a profile of the flavor.
func (f Flavor) HasProfile(p Profile) bool {
	for _, q := range flavorProfiles[f] {
		if q == p {
			return true
		}
	}
	return false
}

// xrechnungGuidelinePrefix starts the guideline of every XRechnung version.
const xrechnungGuidelinePrefix = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_"

// ProfileOfGuideline returns the flavor and profile a guideline URN (the
// GuidelineSpecifiedDocumentContextParameter ID of the XML) names. The
// plain EN 16931 URN is shared by ZUGFeRD 2.0 and Factur-X; it is reported
// as Factur-X, the current generation.
func ProfileOfGuideline(id string) (Flavor, Profile, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if g, ok := guidelines[id]; ok {
		return g.flavor, g.profile, true
	}
	if strings.HasPrefix(id, xrechnungGuidelinePrefix) {
		return FacturX, XRechnung, true
	}
	return UnknownFlavor, "", false
}
