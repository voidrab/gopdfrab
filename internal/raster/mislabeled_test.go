package raster

import (
	"testing"

	"github.com/voidrab/gopdfrab/internal/fontedit"
	"github.com/voidrab/gopdfrab/internal/pdf"
)

// openTypeCFF wraps cff in an OpenType ('OTTO') font, the form an Open Sans
// Light that some writers embed as a CIDFontType2 has.
func openTypeCFF(cff []byte) []byte {
	otf := fontedit.PackSfnt(map[string][]byte{"CFF ": cff})
	copy(otf, "OTTO")
	return otf
}

// TestFontFile2HoldingOpenTypeCFF verifies that an OpenType CFF program stored
// under FontFile2, where a TrueType one belongs, is drawn through its CFF
// outlines. Read as TrueType it has no glyf table, and every glyph of the font
// came out blank.
func TestFontFile2HoldingOpenTypeCFF(t *testing.T) {
	program := map[string]pdf.PDFValue{"FontFile2": streamOf(openTypeCFF(buildMinimalCIDCFF()))}

	t.Run("composite", func(t *testing.T) {
		desc := cidFont(nil, program).Entries.Get("DescendantFonts").(pdf.PDFArray)[0].(pdf.PDFDict)
		fi := buildCompositeFontInfo(desc)
		if _, ok := fi.glyphFor(1); !ok {
			t.Error("CID 1 has no outline from the OpenType CFF in FontFile2")
		}
	})

	t.Run("simple", func(t *testing.T) {
		desc := pdf.PDFDict{Entries: pdf.DictOf(program)}
		font := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{"FontDescriptor": desc})}
		fi := buildSimpleFontInfo(font)
		if _, ok := fi.glyphFor(1); !ok {
			t.Error("code 1 has no outline from the OpenType CFF in FontFile2")
		}
	})
}
