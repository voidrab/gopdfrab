package zugferd

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/verify"
)

// Found is an embedded file of a document named as an invoice, with the
// file specification that holds it.
type Found struct {
	Attachment
	Spec pdf.PDFDict
}

// FindAttachments returns the embedded files of the catalog root that are
// named as invoices: those of the EmbeddedFiles name tree, in tree order,
// then those only the catalog's AF array holds. decode reads an embedded
// file stream.
func FindAttachments(root pdf.PDFDict, decode func(pdf.PDFDict) ([]byte, error)) []Found {
	associated := map[pdf.Dict]bool{}
	af, _ := root.Entries.Get("AF").(pdf.PDFArray)
	var afSpecs []pdf.PDFDict
	for _, v := range af {
		if fs, ok := v.(pdf.PDFDict); ok {
			associated[fs.Entries] = true
			afSpecs = append(afSpecs, fs)
		}
	}

	var found []Found
	seen := map[pdf.Dict]bool{}
	add := func(name string, fs pdf.PDFDict) {
		if seen[fs.Entries] || !IsInvoiceFileName(name) {
			return
		}
		streams := verify.EmbeddedFileStreams(fs)
		if len(streams) == 0 {
			return
		}
		seen[fs.Entries] = true
		ef := streams[0]
		a := Attachment{
			Name:         name,
			F:            pdf.DecodeInfoTextString(fs.Entries.Get("F")),
			UF:           pdf.DecodeInfoTextString(fs.Entries.Get("UF")),
			Associated:   associated[fs.Entries],
			Relationship: nameOf(fs.Entries.Get("AFRelationship")),
		}
		if n, ok := ef.Entries.Get("Subtype").(pdf.PDFName); ok {
			a.MIMEType = string(pdf.DecodePDFName(n.Value))
		}
		a.Data, a.ReadErr = decode(ef)
		found = append(found, Found{Attachment: a, Spec: fs})
	}
	for _, named := range verify.EmbeddedFilesTree(root) {
		add(named.Name, named.Spec)
	}
	for _, fs := range afSpecs {
		add(specName(fs), fs)
	}
	return found
}

// nameOf returns the decoded value of a name, empty for anything else.
func nameOf(v pdf.PDFValue) string {
	if n, ok := v.(pdf.PDFName); ok {
		return string(pdf.DecodePDFName(n.Value))
	}
	return ""
}

// specName returns a file specification's Unicode file name, or else its
// file name.
func specName(fs pdf.PDFDict) string {
	if uf := pdf.DecodeInfoTextString(fs.Entries.Get("UF")); uf != "" {
		return uf
	}
	return pdf.DecodeInfoTextString(fs.Entries.Get("F"))
}

// AttachOptions is what Attach embeds.
type AttachOptions struct {
	// Data is the invoice XML and Name its file name.
	Data []byte
	Name string
	// Relationship is the AFRelationship of the file specification.
	Relationship string
	// ModTime, when not zero, is the file's modification date.
	ModTime time.Time
	// Description, when not empty, is the file specification's Desc.
	Description string
	// Ref gives the file specification an object reference no other object
	// of the graph has, so that the name tree and the AF array share one
	// indirect object rather than each holding a copy.
	Ref pdf.PDFRef
	// Encode stores decoded data in an embedded file stream, compressed.
	Encode func(stream *pdf.PDFDict, data []byte)
}

// Attach embeds an invoice in the document whose catalog is root, as the
// specifications ask: an embedded file stream of type text/xml with its
// size and date, a file specification with F, UF, Desc and AFRelationship,
// listed in the EmbeddedFiles name tree and the catalog's AF array. Every
// file already named as an invoice is taken out of both first, so the
// document holds one invoice. The name tree is rebuilt as one sorted leaf.
func Attach(root pdf.PDFDict, o AttachOptions) {
	ef := pdf.NewPDFDict()
	ef.Entries.Set("Type", pdf.PDFName{Value: "EmbeddedFile"})
	ef.Entries.Set("Subtype", pdf.PDFName{Value: pdf.EncodePDFName([]byte("text/xml"))})
	params := pdf.NewPDFDict()
	params.Entries.Set("Size", pdf.PDFInteger(len(o.Data)))
	if !o.ModTime.IsZero() {
		params.Entries.Set("ModDate", pdf.PDFString{Value: pdfDate(o.ModTime)})
	}
	ef.Entries.Set("Params", params)
	o.Encode(&ef, o.Data)

	fs := pdf.NewPDFDict()
	fs.Entries.Set("Type", pdf.PDFName{Value: "Filespec"})
	fs.Entries.Set("F", pdf.PDFString{Value: string(pdf.EncodePDFTextString(o.Name))})
	fs.Entries.Set("UF", pdf.PDFString{Value: string(pdf.EncodePDFTextString(o.Name))})
	if o.Description != "" {
		fs.Entries.Set("Desc", pdf.PDFString{Value: string(pdf.EncodePDFTextString(o.Description))})
	}
	fs.Entries.Set("AFRelationship", pdf.PDFName{Value: o.Relationship})
	efDict := pdf.NewPDFDict()
	efDict.Entries.Set("F", ef)
	efDict.Entries.Set("UF", ef)
	fs.Entries.Set("EF", efDict)
	fs.SetRef(o.Ref)

	// Take out the invoices already there.
	removed := map[pdf.Dict]bool{}
	for _, f := range FindAttachments(root, func(pdf.PDFDict) ([]byte, error) { return nil, nil }) {
		removed[f.Spec.Entries] = true
	}

	// The name tree, flattened, without them, with the new file.
	type entry struct {
		name string
		key  pdf.PDFValue
		spec pdf.PDFDict
	}
	var entries []entry
	for _, named := range verify.EmbeddedFilesTree(root) {
		if removed[named.Spec.Entries] || strings.EqualFold(named.Name, o.Name) {
			removed[named.Spec.Entries] = true
			continue
		}
		entries = append(entries, entry{named.Name, pdf.PDFString{Value: string(pdf.EncodePDFTextString(named.Name))}, named.Spec})
	}
	entries = append(entries, entry{o.Name, pdf.PDFString{Value: string(pdf.EncodePDFTextString(o.Name))}, fs})
	// A name tree is sorted by its keys' bytes (ISO 32000-1 7.9.6).
	slices.SortStableFunc(entries, func(a, b entry) int {
		return strings.Compare(a.key.(pdf.PDFString).Value, b.key.(pdf.PDFString).Value)
	})
	pairs := make(pdf.PDFArray, 0, 2*len(entries))
	for _, e := range entries {
		pairs = append(pairs, e.key, e.spec)
	}
	tree := pdf.NewPDFDict()
	tree.Entries.Set("Names", pairs)
	names, ok := root.Entries.Get("Names").(pdf.PDFDict)
	if !ok {
		names = pdf.NewPDFDict()
		root.Entries.Set("Names", names)
	}
	names.Entries.Set("EmbeddedFiles", tree)

	// The catalog's AF array, without them, with the new file. It is
	// replaced, so an array shared with another entry stays as it was there.
	old, _ := root.Entries.Get("AF").(pdf.PDFArray)
	af := make(pdf.PDFArray, 0, len(old)+1)
	for _, v := range old {
		if d, ok := v.(pdf.PDFDict); ok && removed[d.Entries] {
			continue
		}
		af = append(af, v)
	}
	root.Entries.Set("AF", append(af, fs))
}

// pdfDate formats t as a PDF date string (ISO 32000-1 7.9.4).
func pdfDate(t time.Time) string {
	_, offset := t.Zone()
	s := t.Format("D:20060102150405")
	if offset == 0 {
		return s + "Z"
	}
	sign := byte('+')
	if offset < 0 {
		sign, offset = '-', -offset
	}
	return fmt.Sprintf("%s%c%02d'%02d'", s, sign, offset/3600, offset%3600/60)
}
