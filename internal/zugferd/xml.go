package zugferd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// The root elements of the two XML syntaxes.
const (
	// ciiNamespace is the namespace of the UN/CEFACT Cross Industry Invoice
	// D16B root, used by ZUGFeRD 2.x and Factur-X.
	ciiNamespace = "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
	ciiRoot      = "CrossIndustryInvoice"
	// zf1Namespace is the namespace of ZUGFeRD 1.0's root.
	zf1Namespace = "urn:ferd:CrossIndustryDocument:invoice:1p0"
	zf1Root      = "CrossIndustryDocument"
)

// ublNamespaces are the namespaces of OASIS UBL 2.1's Invoice and CreditNote
// roots. UBL is a syntax of EN 16931, but neither ZUGFeRD nor Factur-X may
// carry it: both require CII.
var ublNamespaces = map[string]string{
	"urn:oasis:names:specification:ubl:schema:xsd:Invoice-2":    "Invoice",
	"urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2": "CreditNote",
}

// rootProblem says why an unknown root is not an invoice's: it is a UBL
// invoice, which the container does not take, or no invoice syntax at all.
func (x XMLInfo) rootProblem() string {
	if ublNamespaces[x.Namespace] == x.Root && x.Root != "" {
		return fmt.Sprintf("the invoice's root element is the UBL {%s}%s, but ZUGFeRD and Factur-X require a CII CrossIndustryInvoice (or, for ZUGFeRD 1.0, a CrossIndustryDocument); a UBL invoice such as XRechnung UBL or Peppol BIS cannot be embedded as it is", x.Namespace, x.Root)
	}
	return fmt.Sprintf("the invoice's root element is {%s}%s, not a CII CrossIndustryInvoice or ZUGFeRD 1.0 CrossIndustryDocument", x.Namespace, x.Root)
}

// XMLInfo is what Inspect reads from an invoice's XML.
type XMLInfo struct {
	// Root is the root element's local name and Namespace its namespace.
	Root, Namespace string
	// Flavor is the generation the root element belongs to: ZUGFeRD1 for
	// CrossIndustryDocument, FacturX for CrossIndustryInvoice until the
	// guideline says ZUGFeRD 2.0, UnknownFlavor for any other root.
	Flavor Flavor
	// Guideline is the GuidelineSpecifiedDocumentContextParameter ID, and
	// Profile the profile it names, empty when it names none.
	Guideline string
	Profile   Profile
	// ID and TypeCode are the document's number and UNTDID 1001 type
	// (380 invoice, 381 credit note, ...), as the XML gives them.
	ID, TypeCode string
}

// errNotXML wraps the reason data is not well-formed XML.
var errNotXML = errors.New("zugferd: the invoice is not well-formed XML")

// Inspect reads the parts of an invoice's XML that the container depends
// on. It fails only when data is not well-formed XML; an unknown root or
// guideline is reported in the result, for the caller to judge.
//
// encoding/xml resolves no external entity and reads no DTD, so a hostile
// document can cost no more than its own size.
func Inspect(data []byte) (XMLInfo, error) {
	var info XMLInfo
	dec := xml.NewDecoder(bytes.NewReader(data))
	// The specifications require UTF-8, but a declared ISO-8859-1 or
	// Windows-1252 document is read rather than refused here: it is
	// well-formed XML, and the decoder only needs the markup, which is ASCII.
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }

	var path []string
	var text strings.Builder
	rootSeen := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return info, fmt.Errorf("%w: %v", errNotXML, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if !rootSeen {
				rootSeen = true
				info.Root, info.Namespace = t.Name.Local, t.Name.Space
			}
			path = append(path, t.Name.Local)
			text.Reset()
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			v := strings.TrimSpace(text.String())
			switch {
			case info.Guideline == "" && endsWith(path, "GuidelineSpecifiedDocumentContextParameter", "ID"):
				info.Guideline = v
			case info.ID == "" && len(path) == 3 && isHeader(path[1]) && path[2] == "ID":
				info.ID = v
			case info.TypeCode == "" && len(path) == 3 && isHeader(path[1]) && path[2] == "TypeCode":
				info.TypeCode = v
			}
			path = path[:len(path)-1]
			text.Reset()
		}
	}
	if !rootSeen {
		return info, fmt.Errorf("%w: no root element", errNotXML)
	}

	switch {
	case info.Root == zf1Root && info.Namespace == zf1Namespace:
		info.Flavor = ZUGFeRD1
	case info.Root == ciiRoot && info.Namespace == ciiNamespace:
		info.Flavor = FacturX
	}
	if f, p, ok := ProfileOfGuideline(info.Guideline); ok {
		info.Profile = p
		// The guideline refines the flavor only within the root's syntax:
		// a ZUGFeRD 2.0 guideline in CII D16B XML.
		if info.Flavor == FacturX && f == ZUGFeRD2 {
			info.Flavor = ZUGFeRD2
		}
		if info.Flavor != UnknownFlavor && (info.Flavor == ZUGFeRD1) != (f == ZUGFeRD1) {
			// A guideline of one syntax in the other's root names no
			// profile of this document.
			info.Profile = ""
		}
	}
	return info, nil
}

// isHeader reports whether name is the document header element: the
// ExchangedDocument of CII D16B or the HeaderExchangedDocument of 1.0.
func isHeader(name string) bool {
	return name == "ExchangedDocument" || name == "HeaderExchangedDocument"
}

// endsWith reports whether path ends with tail.
func endsWith(path []string, tail ...string) bool {
	if len(path) < len(tail) {
		return false
	}
	for i, t := range tail {
		if path[len(path)-len(tail)+i] != t {
			return false
		}
	}
	return true
}
