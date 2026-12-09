package convert

import (
	"errors"

	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/pdfa"
	"github.com/voidrab/gopdfrab/internal/verify"
	"github.com/voidrab/gopdfrab/internal/writer"
	"github.com/voidrab/gopdfrab/internal/zugferd"
)

// Invoice is an electronic invoice a conversion embeds, making the output a
// ZUGFeRD / Factur-X document. The caller has read the XML and settled every
// field; convert only places them.
type Invoice struct {
	// Attach is the embedded file; its Ref and Encode are set here.
	Attach zugferd.AttachOptions
	// Metadata is what the XMP says of it.
	Metadata zugferd.Metadata
}

// errInvoiceLevel is returned when an invoice is to be embedded under a
// level other than PDF/A-3, the only part that allows an XML attachment.
var errInvoiceLevel = errors.New("an invoice can only be embedded in a PDF/A-3 conversion")

// attachInvoice embeds inv in the graph and declares it in the catalog's
// XMP. It runs once, after the pre-emptive phase has installed the packet
// the level accepts, so that the fix loop verifies the result like any other
// part of the document.
//
// The packet is patched in place when the result still passes the level's
// XMP rules. A packet the patch would break is replaced by the one
// regenerateXMP builds from the Info dictionary, patched: losing custom
// metadata is better than an invoice whose metadata fails PDF/A.
func attachInvoice(trailer *pdf.PDFDict, spec pdfa.Spec, inv Invoice) error {
	if spec.Part != 3 {
		return errInvoiceLevel
	}
	root, ok := trailer.Entries.Get("Root").(pdf.PDFDict)
	if !ok {
		return errors.New("attach invoice: Root is not a dictionary")
	}

	a := inv.Attach
	a.Ref = pdf.PDFRef{ObjNum: maxObjNum(*trailer) + 1}
	a.Encode = func(d *pdf.PDFDict, data []byte) { writer.SetStreamFlate(d, data) }
	zugferd.Attach(root, a)

	meta, ok := root.Entries.Get("Metadata").(pdf.PDFDict)
	if !ok || !meta.IsStream() {
		return errors.New("attach invoice: the catalog has no metadata stream")
	}
	info, _ := trailer.Entries.Get("Info").(pdf.PDFDict)
	candidates := [][]byte{[]byte(buildXMPPacket(info, spec))}
	if data, err := pdf.DecodeStream(meta); err == nil {
		candidates = append([][]byte{pdf.DecodeXMPEncoding(data)}, candidates...)
	}
	for _, packet := range candidates {
		if p, err := zugferd.PatchXMP(packet, inv.Metadata); err == nil && verify.DocumentXMPConforms(p, spec) {
			setXMPPacket(meta, p)
			return nil
		}
	}
	return errors.New("attach invoice: no XMP packet the level accepts takes the invoice metadata")
}

// maxObjNum returns the largest object number in the graph, so a new
// indirect object can be given one no other object has.
func maxObjNum(trailer pdf.PDFDict) int {
	n := 0
	walkDicts(trailer, map[uintptr]bool{}, func(d pdf.PDFDict) {
		if ref, ok := d.Ref(); ok && ref.ObjNum > n {
			n = ref.ObjNum
		}
	})
	return n
}
