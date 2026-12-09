package verify

import (
	"fmt"

	"github.com/voidrab/gopdfrab/internal/pdf"
)

// computeColourCoverage inspects the document's OutputIntents and records which
// device colour models are covered (6.2.2 / 6.2.3.3).
func computeColourCoverage(d *pdf.Reader, ctx *ValidationContext) {
	value, err := d.ResolveGraphByPath([]string{"Root", "OutputIntents"})
	if err != nil || value == nil {
		return
	}
	intents, ok := value.(pdf.PDFArray)
	if !ok {
		return
	}
	// ResolveGraphByPath resolved the array in place, so its elements and
	// their entries are final values rather than references.
	for _, it := range intents {
		intent, ok := it.(pdf.PDFDict)
		if !ok {
			continue
		}
		if (intent.Entries.Get("S") != pdf.PDFName{Value: ctx.Spec.OutputIntentSubtype}) {
			continue
		}
		ctx.hasOutputIntent = true

		profile, ok := intent.Entries.Get("DestOutputProfile").(pdf.PDFDict)
		if !ok {
			continue
		}
		n, ok := profile.Entries.Get("N").(pdf.PDFInteger)
		if !ok {
			continue
		}
		switch int(n) {
		case 1:
			ctx.grayCovered = true
		case 3:
			ctx.rgbCovered = true
		case 4:
			ctx.cmykCovered = true
		}
	}
}

// DeviceColourModel returns "rgb", "gray" or "cmyk" if cs is (or reduces to) an
// uncalibrated device colour space, else "". Indexed spaces reduce to their base.
func DeviceColourModel(cs pdf.PDFValue) string {
	switch v := cs.(type) {
	case pdf.PDFName:
		switch v.Value {
		case "DeviceRGB", "RGB":
			return "rgb"
		case "DeviceGray", "G":
			return "gray"
		case "DeviceCMYK", "CMYK":
			return "cmyk"
		}
	case pdf.PDFArray:
		if len(v) == 0 {
			return ""
		}
		head, ok := v[0].(pdf.PDFName)
		if !ok {
			return ""
		}
		switch head.Value {
		case "Indexed", "I":
			if len(v) > 1 {
				return DeviceColourModel(v[1])
			}
		case "DeviceRGB":
			return "rgb"
		case "DeviceGray":
			return "gray"
		case "DeviceCMYK":
			return "cmyk"
		}
	}
	return ""
}

// DefaultColorSpaceDefined reports whether a Default* colour space is present in
// resources/ColorSpace, substituting the device space and avoiding a 6.2.3.3 violation.
func DefaultColorSpaceDefined(model string, resources pdf.PDFDict) bool {
	cs, ok := resources.Entries.Get("ColorSpace").(pdf.PDFDict)
	if !ok {
		return false
	}
	switch model {
	case "rgb":
		return cs.Entries.Get("DefaultRGB") != nil
	case "cmyk":
		return cs.Entries.Get("DefaultCMYK") != nil
	case "gray":
		return cs.Entries.Get("DefaultGray") != nil
	}
	return false
}

// checkDeviceColour reports a 6.2.3.3 violation if the colour space reduces to a
// device colour model not covered by an output intent and not overridden by a
// Default* colour space in the current resources.
func checkDeviceColour(obj pdf.PDFValue, cs pdf.PDFValue, ctx *ValidationContext, context string) {
	model := DeviceColourModel(cs)
	if model == "" || ctx.deviceColourAllowed(model) {
		return
	}
	if DefaultColorSpaceDefined(model, ctx.resourceScope) {
		return
	}
	checkBaseColour(cs, ctx.resourceScope, obj, ctx)
	ctx.reportUncovered(pdf.Checks.Colour.DeviceColourSpaceUsage, obj, fmt.Sprintf("device colour space (%s) used in %s without matching OutputIntent", model, context))
}

// validateColourSpaceUsage checks dictionary-level colour-space usage: image and
// shading colour spaces (6.2.3.3) and Separation/DeviceN alternate spaces (6.2.3.4).
func validateColourSpaceUsage(v pdf.PDFDict, ctx *ValidationContext) {
	ctx.exemptImageColour(v)
	if (v.Entries.Get("Subtype") == pdf.PDFName{Value: "Image"}) {
		if cs := v.Entries.Get("ColorSpace"); cs != nil && !ctx.colourExempt[v.Entries] {
			checkDeviceColour(v, cs, ctx, "image")
		}
	}

	if v.Entries.Get("ShadingType") != nil {
		if cs := v.Entries.Get("ColorSpace"); cs != nil {
			checkDeviceColour(v, cs, ctx, "shading")
		}
	}
}

// exemptImageColour marks the images v refers to whose colour space 6.2.4.3
// does not judge, as veraPDF does not: the soft mask of an image, whose
// DeviceGray space is mandatory and is not a colour the page shows, and the
// thumbnail of a file specification, which is not page content. The walk runs
// a dictionary's rules before it descends into the dictionary, so the mark is
// there when the image itself is reached.
func (ctx *ValidationContext) exemptImageColour(v pdf.PDFDict) {
	mark := func(img pdf.PDFValue) {
		if d, ok := img.(pdf.PDFDict); ok {
			if ctx.colourExempt == nil {
				ctx.colourExempt = map[pdf.Dict]bool{}
			}
			ctx.colourExempt[d.Entries] = true
		}
	}
	if (v.Entries.Get("Subtype") == pdf.PDFName{Value: "Image"}) {
		mark(v.Entries.Get("SMask"))
	}
	if IsFileSpec(v) || v.Entries.Get("EF") != nil {
		mark(v.Entries.Get("Thumb"))
	}
}

// validateColourSpaceArray checks a colour-space array for Separation/DeviceN
// alternate spaces that reduce to an uncovered device space (6.2.3.4).
func validateColourSpaceArray(arr pdf.PDFArray, ctx *ValidationContext) {
	if len(arr) < 2 {
		return
	}
	head, ok := arr[0].(pdf.PDFName)
	if !ok {
		return
	}
	if head.Value == "ICCBased" {
		validateICCBasedColourSpace(arr, ctx)
		return
	}
	if len(arr) < 3 || (head.Value != "Separation" && head.Value != "DeviceN") {
		return
	}
	// [/Separation name alternateSpace tintTransform]
	// [/DeviceN names alternateSpace tintTransform]
	validateColorantNames(arr, ctx)
	if ctx.part2() {
		if head.Value == "DeviceN" {
			checkDeviceNColorants(arr, ctx)
		} else {
			checkSeparationConsistency(arr, ctx)
		}
	}
	if head.Value == "DeviceN" {
		// 6.1.12: a DeviceN colour space has no more colorants than the
		// level's limit.
		limit := ctx.Spec.Limits.MaxDeviceNColorants
		if names, ok := arr[1].(pdf.PDFArray); ok && overLimit(len(names), limit) {
			ctx.Report(pdf.Checks.Structure.DeviceNColorants, arr, fmt.Sprintf("DeviceN colour space has %d colorants, maximum is %d", len(names), limit))
		}
	}
	alt := arr[2]
	model := DeviceColourModel(alt)
	if model == "" || ctx.deviceColourAllowed(model) {
		return
	}
	ctx.reportUncovered(pdf.Checks.Colour.SeparationAlternateColour, arr, fmt.Sprintf("%s alternate colour space (%s) used without matching OutputIntent", head.Value, model))
}

// validateICCBasedColourSpace checks an [/ICCBased stream] colour space against
// both halves of 6.2.3.2: the embedded profile must be one PDF/A-1 allows, and
// the space must declare the number of components that profile actually has.
// The two are separate defects, so a space can be reported for either or both.
// A profile too damaged to read a header from is a stream defect, reported at
// the decode chokepoint as 6.1.7, not as anything about its contents.
func validateICCBasedColourSpace(arr pdf.PDFArray, ctx *ValidationContext) {
	stream, ok := arr[1].(pdf.PDFDict)
	if !ok || !stream.IsStream() {
		return
	}
	data, err := ctx.decodeStreamCached(stream)
	if err != nil || len(data) < 128 {
		return
	}
	if msg := ICCInputProfileDefect(data, *ctx.Spec); msg != "" {
		ctx.Report(pdf.Checks.Colour.ICCBasedProfileInvalid, arr, msg)
	}
	if msg := ICCComponentsMismatch(stream, data); msg != "" {
		ctx.Report(pdf.Checks.Colour.ICCBasedComponentsMismatch, arr, msg)
	}
}
