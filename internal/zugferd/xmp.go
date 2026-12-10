package zugferd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
)

// Namespaces of the XMP the package reads and writes.
const (
	rdfNamespace          = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	extensionNamespace    = "http://www.aiim.org/pdfa/ns/extension/"
	schemaNamespace       = "http://www.aiim.org/pdfa/ns/schema#"
	propertyNamespace     = "http://www.aiim.org/pdfa/ns/property#"
	pdfaidNamespace       = "http://www.aiim.org/pdfa/ns/id/"
	invoicePropertyCount  = 4
	documentTypeInvoice   = "INVOICE"
	conformanceLevelLocal = "ConformanceLevel"
)

// XMPInfo is what a document's XMP says about its invoice.
type XMPInfo struct {
	// Flavor is the flavor whose namespace the properties are in,
	// UnknownFlavor when the packet has none.
	Flavor Flavor
	// The four properties, empty when absent.
	DocumentType, DocumentFileName, Version, ConformanceLevel string
	// Declared reports whether a PDF/A extension schema of the packet
	// declares the flavor's namespace.
	Declared bool
	// PDFAPart is the packet's pdfaid:part, empty when absent.
	PDFAPart string
}

// ReadXMP reads the invoice properties of a document's XMP packet, in
// UTF-8. When properties of more than one flavor are present, those of the
// newest win. It fails only when the packet is not well-formed XML.
func ReadXMP(packet []byte) (XMPInfo, error) {
	props := map[Flavor]map[string]string{}
	declared := map[string]bool{}
	var info XMPInfo

	set := func(space, local, value string) {
		f := flavorOfNamespace(space)
		if f == UnknownFlavor {
			return
		}
		if props[f] == nil {
			props[f] = map[string]string{}
		}
		props[f][local] = strings.TrimSpace(value)
	}

	dec := xml.NewDecoder(bytes.NewReader(packet))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return XMPInfo{}, err
		}
		t, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		for _, a := range t.Attr {
			set(a.Name.Space, a.Name.Local, a.Value)
			if a.Name.Space == schemaNamespace && a.Name.Local == "namespaceURI" {
				declared[strings.TrimSpace(a.Value)] = true
			}
			if a.Name.Space == pdfaidNamespace && a.Name.Local == "part" {
				info.PDFAPart = strings.TrimSpace(a.Value)
			}
		}
		switch {
		case flavorOfNamespace(t.Name.Space) != UnknownFlavor,
			t.Name.Space == schemaNamespace && t.Name.Local == "namespaceURI",
			t.Name.Space == pdfaidNamespace && t.Name.Local == "part":
			var v string
			if err := dec.DecodeElement(&v, &t); err != nil {
				return XMPInfo{}, err
			}
			switch t.Name.Space {
			case schemaNamespace:
				declared[strings.TrimSpace(v)] = true
			case pdfaidNamespace:
				info.PDFAPart = strings.TrimSpace(v)
			default:
				set(t.Name.Space, t.Name.Local, v)
			}
		}
	}

	for _, f := range []Flavor{FacturX, ZUGFeRD2, ZUGFeRD1} {
		p, ok := props[f]
		if !ok {
			continue
		}
		info.Flavor = f
		info.DocumentType = p["DocumentType"]
		info.DocumentFileName = p["DocumentFileName"]
		info.Version = p["Version"]
		info.ConformanceLevel = p[conformanceLevelLocal]
		break
	}
	for _, f := range []Flavor{FacturX, ZUGFeRD2, ZUGFeRD1} {
		if info.Flavor == UnknownFlavor || info.Flavor == f {
			if declared[f.Namespace()] {
				info.Declared = true
				if info.Flavor == UnknownFlavor {
					info.Flavor = f
				}
				break
			}
		}
	}
	return info, nil
}

// Metadata is what PatchXMP writes: the four invoice properties, in the
// namespace of Flavor.
type Metadata struct {
	Flavor           Flavor
	DocumentType     string
	DocumentFileName string
	Version          string
	ConformanceLevel Profile
}

// NewMetadata returns the metadata of an invoice of flavor f and profile p
// as that flavor's specification writes it.
func NewMetadata(f Flavor, p Profile) Metadata {
	return Metadata{
		Flavor:           f,
		DocumentType:     documentTypeInvoice,
		DocumentFileName: f.FileName(p),
		Version:          f.Version(),
		ConformanceLevel: p,
	}
}

// splice replaces packet[start:end] with text.
type splice struct {
	start, end int
	text       string
}

// applySplices applies edits to data. PatchXMP's edits never overlap: an
// element it removes is skipped whole, so nothing inside it is edited.
func applySplices(data []byte, edits []splice) []byte {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var b bytes.Buffer
	pos := 0
	for _, e := range edits {
		b.Write(data[pos:e.start])
		b.WriteString(e.text)
		pos = e.end
	}
	b.Write(data[pos:])
	return b.Bytes()
}

// namespaceURIRe finds the namespace URI an extension schema entry declares,
// in either element or attribute form.
var namespaceURIRe = regexp.MustCompile(`namespaceURI\s*(?:>|=\s*["'])\s*([^<"']*)`)

// PatchXMP returns packet, a document's XMP in UTF-8, with the invoice
// properties of m and their extension schema. Any invoice property already
// there, of any flavor, is removed with the extension schema entry that
// declares it, so the result describes one invoice. The packet's bytes are
// edited rather than re-serialized, so everything else stays as written.
// The schema entry joins the packet's pdfaExtension:schemas bag when it has
// one, since a second schemas property would be a duplicate; otherwise it
// comes in a new rdf:Description, as do the properties.
func PatchXMP(packet []byte, m Metadata) ([]byte, error) {
	var edits []splice
	prefixes := map[string]bool{}
	about, rdfPrefix := "", ""
	bagEnd := -1 // where the existing schemas bag closes
	// bagOpen is the existing schemas bag's start tag, and bagEmpty reports
	// that it is self-closed, <rdf:Bag/>, so the entry needs a bag of its own.
	var bagOpen [2]int
	bagEmpty := false
	rdfClosed := false

	type frame struct{ space, local string }
	var stack []frame
	inSchemasBag := func() bool {
		n := len(stack)
		return n >= 2 && stack[n-1] == frame{rdfNamespace, "Bag"} &&
			stack[n-2] == frame{extensionNamespace, "schemas"}
	}

	dec := xml.NewDecoder(bytes.NewReader(packet))
	for {
		start := int(dec.InputOffset())
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		end := int(dec.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" && flavorOfNamespace(a.Value) != UnknownFlavor {
					prefixes[a.Name.Local] = true
				}
				if about == "" && a.Name.Space == rdfNamespace && a.Name.Local == "about" {
					about = a.Value
				}
			}
			switch {
			case flavorOfNamespace(t.Name.Space) != UnknownFlavor:
				if err := dec.Skip(); err != nil {
					return nil, err
				}
				edits = append(edits, splice{start, int(dec.InputOffset()), ""})
				continue
			case inSchemasBag() && t.Name.Space == rdfNamespace && t.Name.Local == "li":
				var inner struct {
					XML string `xml:",innerxml"`
				}
				raw := string(packet[start:end])
				if err := dec.DecodeElement(&inner, &t); err != nil {
					return nil, err
				}
				if declaresInvoiceNamespace(raw + inner.XML) {
					edits = append(edits, splice{start, int(dec.InputOffset()), ""})
				}
				continue
			}
			if n := len(stack); n >= 1 && stack[n-1] == (frame{extensionNamespace, "schemas"}) &&
				t.Name.Space == rdfNamespace && t.Name.Local == "Bag" && bagEnd < 0 {
				bagOpen = [2]int{start, end}
			}
			if hasInvoiceAttr(t) {
				edits = append(edits, splice{start, end, stripAttrs(string(packet[start:end]), prefixes)})
			}
			stack = append(stack, frame{t.Name.Space, t.Name.Local})
		case xml.EndElement:
			if inSchemasBag() && t.Name.Space == rdfNamespace && t.Name.Local == "Bag" && bagEnd < 0 {
				bagEnd = start
				if start == end {
					// The end of <rdf:Bag/>, which the decoder makes up.
					bagEmpty = true
					rdfPrefix = startTagPrefix(packet[bagOpen[0]:bagOpen[1]])
				} else {
					rdfPrefix = endTagPrefix(packet[start:end])
				}
			}
			if t.Name.Space == rdfNamespace && t.Name.Local == "RDF" {
				p := endTagPrefix(packet[start:end])
				if p == "" {
					return nil, errors.New("zugferd: rdf:RDF has no namespace prefix")
				}
				if rdfPrefix == "" {
					rdfPrefix = p
				}
				if rdfClosed {
					break
				}
				rdfClosed = true
				var b strings.Builder
				writePropertiesDescription(&b, p, about, m, bagEnd < 0)
				edits = append(edits, splice{start, start, b.String()})
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if bagEnd >= 0 {
		var b strings.Builder
		if bagEmpty {
			b.WriteString("<" + rdfPrefix + ":Bag>\n")
		}
		writeSchemaEntry(&b, rdfPrefix, m.Flavor, true)
		if bagEmpty {
			b.WriteString("</" + rdfPrefix + ":Bag>")
			edits = append(edits, splice{bagOpen[0], bagOpen[1], b.String()})
		} else {
			edits = append(edits, splice{bagEnd, bagEnd, b.String()})
		}
	}
	if !rdfClosed {
		return nil, errors.New("zugferd: XMP packet has no rdf:RDF element")
	}
	return applySplices(packet, edits), nil
}

// declaresInvoiceNamespace reports whether an extension schema entry, as
// XML text, declares the namespace of an invoice flavor.
func declaresInvoiceNamespace(entry string) bool {
	for _, m := range namespaceURIRe.FindAllStringSubmatch(entry, -1) {
		if flavorOfNamespace(strings.TrimSpace(m[1])) != UnknownFlavor {
			return true
		}
	}
	return false
}

// hasInvoiceAttr reports whether t has an attribute in an invoice namespace.
func hasInvoiceAttr(t xml.StartElement) bool {
	for _, a := range t.Attr {
		if flavorOfNamespace(a.Name.Space) != UnknownFlavor ||
			a.Name.Space == "xmlns" && flavorOfNamespace(a.Value) != UnknownFlavor {
			return true
		}
	}
	return false
}

// stripAttrs returns tag, a start tag, without the attributes whose prefix
// is one of prefixes, nor the declarations of those prefixes: once every
// property in an invoice namespace is gone, so is the use of its prefix.
func stripAttrs(tag string, prefixes map[string]bool) string {
	for prefix := range prefixes {
		q := regexp.QuoteMeta(prefix)
		re := regexp.MustCompile(`\s+(?:` + q + `:[\w.-]+|xmlns:` + q + `)\s*=\s*(?:"[^"]*"|'[^']*')`)
		tag = re.ReplaceAllString(tag, "")
	}
	return tag
}

// endTagPrefix returns the namespace prefix of an end tag such as
// </rdf:RDF>, empty when it has none.
func endTagPrefix(tag []byte) string {
	raw := strings.TrimSuffix(strings.TrimPrefix(string(tag), "</"), ">")
	prefix, _, ok := strings.Cut(strings.TrimSpace(raw), ":")
	if !ok {
		return ""
	}
	return prefix
}

// startTagPrefix returns the namespace prefix of a start tag such as
// <rdf:Bag/>, empty when it has none.
func startTagPrefix(tag []byte) string {
	name := strings.TrimPrefix(string(tag), "<")
	if i := strings.IndexAny(name, " \t\r\n/>"); i >= 0 {
		name = name[:i]
	}
	prefix, _, ok := strings.Cut(name, ":")
	if !ok {
		return ""
	}
	return prefix
}

// writePropertiesDescription writes an rdf:Description holding the four
// properties of m and, when withSchemas is set, a pdfaExtension:schemas bag
// declaring them.
func writePropertiesDescription(b *strings.Builder, rdf, about string, m Metadata, withSchemas bool) {
	info := flavors[m.Flavor]
	b.WriteString("<" + rdf + `:Description ` + rdf + `:about="` + escape(about) + `" xmlns:` + info.prefix + `="` + info.namespace + `"`)
	if withSchemas {
		b.WriteString(` xmlns:pdfaExtension="` + extensionNamespace + `" xmlns:pdfaSchema="` + schemaNamespace + `" xmlns:pdfaProperty="` + propertyNamespace + `"`)
	}
	b.WriteString(">\n")
	for _, p := range [invoicePropertyCount][2]string{
		{"DocumentType", m.DocumentType},
		{"DocumentFileName", m.DocumentFileName},
		{"Version", m.Version},
		{conformanceLevelLocal, string(m.ConformanceLevel)},
	} {
		b.WriteString("<" + info.prefix + ":" + p[0] + ">" + escape(p[1]) + "</" + info.prefix + ":" + p[0] + ">\n")
	}
	if withSchemas {
		b.WriteString("<pdfaExtension:schemas>\n<" + rdf + ":Bag>\n")
		writeSchemaEntry(b, rdf, m.Flavor, false)
		b.WriteString("</" + rdf + ":Bag>\n</pdfaExtension:schemas>\n")
	}
	b.WriteString("</" + rdf + ":Description>\n")
}

// schemaProperties are the descriptions of the four properties, as the
// Factur-X specification words them.
var schemaProperties = [invoicePropertyCount][2]string{
	{"DocumentFileName", "The name of the embedded XML document"},
	{"DocumentType", "The type of the hybrid document in capital letters, e.g. INVOICE or ORDER"},
	{"Version", "The actual version of the standard applying to the embedded XML document"},
	{conformanceLevelLocal, "The conformance level of the embedded XML document"},
}

// writeSchemaEntry writes the extension schema entry, an rdf:li of the
// schemas bag, that declares the properties of flavor f. declare adds the
// declarations of the schema and property namespaces to the entry, for a
// bag whose own prefixes for them are unknown.
func writeSchemaEntry(b *strings.Builder, rdf string, f Flavor, declare bool) {
	info := flavors[f]
	b.WriteString("<" + rdf + `:li ` + rdf + `:parseType="Resource"`)
	if declare {
		b.WriteString(` xmlns:pdfaSchema="` + schemaNamespace + `" xmlns:pdfaProperty="` + propertyNamespace + `"`)
	}
	b.WriteString(">\n")
	b.WriteString("<pdfaSchema:schema>" + info.schema + "</pdfaSchema:schema>\n")
	b.WriteString("<pdfaSchema:namespaceURI>" + info.namespace + "</pdfaSchema:namespaceURI>\n")
	b.WriteString("<pdfaSchema:prefix>" + info.prefix + "</pdfaSchema:prefix>\n")
	b.WriteString("<pdfaSchema:property>\n<" + rdf + ":Seq>\n")
	for _, p := range schemaProperties {
		b.WriteString("<" + rdf + `:li ` + rdf + `:parseType="Resource">` + "\n")
		b.WriteString("<pdfaProperty:name>" + p[0] + "</pdfaProperty:name>\n")
		b.WriteString("<pdfaProperty:valueType>Text</pdfaProperty:valueType>\n")
		b.WriteString("<pdfaProperty:category>external</pdfaProperty:category>\n")
		b.WriteString("<pdfaProperty:description>" + p[1] + "</pdfaProperty:description>\n")
		b.WriteString("</" + rdf + ":li>\n")
	}
	b.WriteString("</" + rdf + ":Seq>\n</pdfaSchema:property>\n")
	b.WriteString("</" + rdf + ":li>\n")
}

// escape escapes s for XML text or a double-quoted attribute.
func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
