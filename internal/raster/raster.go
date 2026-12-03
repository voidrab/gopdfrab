package raster

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"sort"

	"github.com/voidrab/gopdfrab/internal/content"
	"github.com/voidrab/gopdfrab/internal/fontprog"
	"github.com/voidrab/gopdfrab/internal/fontsubst"
	"github.com/voidrab/gopdfrab/internal/pdf"
)

// RenderPage rasterizes a single page's content streams into an opaque RGBA
// buffer at the given resolution, walking the content-stream graphics-state
// machine: CTM (q/Q/cm), path construction and painting (m/l/c/v/y/h/re,
// f/F/f*/S/s/B/B*/b/b*/n), colour (g/G/rg/RG/k/K/cs/CS/sc/SC/scn/SCN), alpha
// (gs ExtGState ca/CA), Form/Image XObjects (Do, recursing into Forms and
// compositing Images including their own /SMask), and text (BT/ET/Tf/Td/TD/
// Tm/T*/Tj/TJ/'/"). Clipping (W/W*) confines painting to the clip path: a
// rectangle exactly, to whole pixels, and any other shape by its anti-aliased
// coverage.
// Content that oc hides is not drawn; a nil oc hides nothing. The page's
// annotations are not drawn either, since they are not part of its content.
func RenderPage(page pdf.PDFDict, resources pdf.PDFDict, mediaBox [4]float64, dpi int, oc *content.OptionalContent) (*image.RGBA, []string, error) {
	return renderPage(context.Background(), page, resources, mediaBox, dpi, image.Rectangle{}, oc, nil, false)
}

// RenderPageContext renders the page as a viewer displays it: RenderPage
// followed by the normal appearances of the page's annotations, such as
// signatures, stamps and filled-in form fields. It stops painting soon after
// ctx is done, and then returns ctx.Err().
func RenderPageContext(ctx context.Context, page pdf.PDFDict, resources pdf.PDFDict, mediaBox [4]float64, dpi int, oc *content.OptionalContent, cache *Cache) (*image.RGBA, []string, error) {
	return renderPage(ctx, page, resources, mediaBox, dpi, image.Rectangle{}, oc, cache, true)
}

// renderPage renders region of the page's content, or all of it for an empty
// region, followed by its annotations when withAnnots is set.
func renderPage(ctx context.Context, page pdf.PDFDict, resources pdf.PDFDict, mediaBox [4]float64, dpi int, region image.Rectangle, oc *content.OptionalContent, cache *Cache, withAnnots bool) (*image.RGBA, []string, error) {
	src, err := PageContentBytes(page)
	if err != nil {
		return nil, nil, err
	}
	var annots pdf.PDFArray
	if withAnnots {
		annots, _ = page.Entries.Get("Annots").(pdf.PDFArray)
	}
	return renderArea(ctx, src, resources, mediaBox, dpi, region, InheritedPaint{}, paperBackdrop, oc, cache, nil, annots)
}

// RenderFormContent rasterizes a Form XObject's own /BBox + content in
// isolation, ignoring its /Matrix and whatever CTM is active at each /Do
// that invokes it: those keep applying, unchanged, to whatever the Form
// paints once flattened, since only its content is being replaced, not its
// identity or placement. Returns the rendered buffer and the BBox it was
// rendered against (needed to place the replacement image back into it).
func RenderFormContent(form pdf.PDFDict, resources pdf.PDFDict, dpi int, inherited InheritedPaint) (*image.RGBA, [4]float64, []string, error) {
	bbox, err := pdf.FloatArray(form.Entries.Get("BBox"))
	if err != nil || len(bbox) != 4 {
		return nil, [4]float64{}, nil, fmt.Errorf("raster: missing or invalid Form /BBox")
	}
	box := [4]float64{bbox[0], bbox[1], bbox[2], bbox[3]}
	src, err := pdf.DecodeStream(form)
	if err != nil {
		return nil, [4]float64{}, nil, err
	}
	// A form is drawn onto whatever the page already has, so it renders on
	// nothing: what its content does not paint stays unpainted, and the caller
	// keeps that as the mask of what it may cover.
	canvas, drops, err := renderContent(context.Background(), src, resources, box, dpi, inherited, clearBackdrop, nil)
	return canvas, box, drops, err
}

// InheritedPaint is the part of the graphics state a form is drawn under that
// its own content may never set. A page starts at black in DeviceGray, which
// is what the zero value says; a form starts wherever the stream that draws it
// had got to, and a page-sized wrapper form whose background is filled without
// naming a colour comes out inverted if that is guessed wrong.
type InheritedPaint struct {
	Set          bool
	Fill, Stroke [3]float64
}

// backdrop is what a render starts on: a page is paper, a form is nothing.
type backdrop int

const (
	paperBackdrop backdrop = iota // opaque white
	clearBackdrop                 // transparent, so unpainted stays unpainted
)

// renderContent is the shared core behind RenderPage and RenderFormContent:
// it rasterizes content into a fresh canvas sized from bounds (a user-space
// rect) at dpi, then runs the graphics-state machine over it.
func renderContent(ctx context.Context, src []byte, resources pdf.PDFDict, bounds [4]float64, dpi int, inherited InheritedPaint, bd backdrop, oc *content.OptionalContent) (*image.RGBA, []string, error) {
	return renderArea(ctx, src, resources, bounds, dpi, image.Rectangle{}, inherited, bd, oc, nil, nil, nil)
}

// PixelSize returns the size in pixels of a page whose crop box is bounds
// when rendered at dpi, which is the extent that RenderPageRegion's regions
// are within.
func PixelSize(bounds [4]float64, dpi int) (width, height int) {
	return int(math.Ceil((bounds[2] - bounds[0]) * float64(dpi) / 72)), int(math.Ceil((bounds[3] - bounds[1]) * float64(dpi) / 72))
}

// RenderPageRegion renders region of the page, with its annotations as
// RenderPageContext draws them, in pixels of the unrotated page
// at dpi counted from its top-left corner, cut to the page. The result is as
// large as the region and equals that part of the whole page at dpi. Unlike a
// whole-page render, dpi is not lowered to fit the pixel budget. An empty
// region, or one that misses the page, is an error.
func RenderPageRegion(ctx context.Context, page pdf.PDFDict, resources pdf.PDFDict, mediaBox [4]float64, dpi int, region image.Rectangle, oc *content.OptionalContent, cache *Cache) (*image.RGBA, []string, error) {
	w, h := PixelSize(mediaBox, dpi)
	region = region.Intersect(image.Rect(0, 0, w, h))
	if region.Empty() {
		return nil, nil, fmt.Errorf("raster: empty render region")
	}
	return renderPage(ctx, page, resources, mediaBox, dpi, region, oc, cache, true)
}

// TextGlyph is one character shown on a page: its Unicode value, zero if the
// font does not say, and the box it occupies, in points from the top-left
// corner of the unrotated crop box.
type TextGlyph struct {
	R   rune
	Box [4]float64 // x0, y0, x1, y1
}

// ExtractText returns the glyphs a page shows, in the order its content shows
// them, each with the box of its em square from the descender to the ascender.
// It runs the page's content without painting or decoding images.
func ExtractText(ctx context.Context, page pdf.PDFDict, resources pdf.PDFDict, mediaBox [4]float64, oc *content.OptionalContent, cache *Cache) ([]TextGlyph, error) {
	src, err := PageContentBytes(page)
	if err != nil {
		return nil, err
	}
	var glyphs []TextGlyph
	// The canvas is one pixel at 72 dpi, so painting has no visible effect.
	// At 72 dpi one device unit is one point, which the glyph boxes rely on.
	_, _, err = renderArea(ctx, src, resources, mediaBox, 72, image.Rect(0, 0, 1, 1), InheritedPaint{}, paperBackdrop, oc, cache, &glyphs, nil)
	if err != nil {
		return nil, err
	}
	return glyphs, nil
}

// recordGlyph notes a glyph being shown, whose advance is w1000 thousandths of
// an em, if text is being collected.
func (r *renderer) recordGlyph(fi *fontInfo, code int, w1000 float64, gs *renderState) {
	if r.glyphs == nil {
		return
	}
	// The em square from the descender to the ascender, in glyph space.
	const descent, ascent = -200, 800
	glyphToText := content.Matrix{A: gs.fontSize * gs.hScale / 1000, D: gs.fontSize / 1000, F: gs.rise}
	m := glyphToText.Mul(gs.tm).Mul(gs.CTM)
	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, c := range []content.Point{{X: 0, Y: descent}, {X: w1000, Y: descent}, {X: w1000, Y: ascent}, {X: 0, Y: ascent}} {
		p := m.Apply(c)
		box[0], box[1] = math.Min(box[0], p.X), math.Min(box[1], p.Y)
		box[2], box[3] = math.Max(box[2], p.X), math.Max(box[3], p.Y)
	}
	*r.glyphs = append(*r.glyphs, TextGlyph{R: fi.unicode(code), Box: box})
}

// textOnly reports whether the renderer only collects text, as ExtractText
// runs it. Its canvas is then never looked at, so nothing needs painting: the
// glyph boxes come from the advances, not the outlines.
func (r *renderer) textOnly() bool { return r.glyphs != nil }

// renderArea renders the content within bounds at dpi, then the appearances of
// annots over it. A non-empty region, in pixels of the whole page, limits the
// canvas to that part and keeps dpi as given.
func renderArea(ctx context.Context, src []byte, resources pdf.PDFDict, bounds [4]float64, dpi int, region image.Rectangle, inherited InheritedPaint, bd backdrop, oc *content.OptionalContent, cache *Cache, glyphs *[]TextGlyph, annots pdf.PDFArray) (*image.RGBA, []string, error) {
	if region.Empty() {
		dpi = dpiWithin(bounds, dpi)
	}
	width, height := PixelSize(bounds, dpi)
	if region.Empty() {
		region = image.Rect(0, 0, width, height)
	}
	if width <= 0 || height <= 0 || region.Dx() > 20000 || region.Dy() > 20000 {
		return nil, nil, fmt.Errorf("raster: degenerate or oversized bounds")
	}
	width, height = region.Dx(), region.Dy()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	// Opaque white backdrop via doubling copies (memmove) instead of a
	// per-byte loop -- the canvas fill was a measurable share of small
	// flatten renders. A clear backdrop is the zero value already.
	if pix := canvas.Pix; bd == paperBackdrop && len(pix) > 0 {
		pix[0] = 0xFF
		for filled := 1; filled < len(pix); filled *= 2 {
			copy(pix[filled:], pix[:filled])
		}
	}

	scale := float64(dpi) / 72
	// Device CTM: PDF user space origin bottom-left Y-up -> image space origin top-left Y-down.
	base := content.Matrix{A: scale, D: -scale, E: -bounds[0]*scale - float64(region.Min.X), F: bounds[3]*scale - float64(region.Min.Y)}
	// The colour a drawing starts in is black in DeviceGray, so "1 sc"
	// without a preceding cs selects white.
	clip := [4]float64{0, 0, float64(width), float64(height)}
	gs := newRenderState(base, clip)
	if inherited.Set {
		gs.Fill.RGB, gs.Stroke.RGB = inherited.Fill, inherited.Stroke
	}
	r := &renderer{canvas: canvas, fontCache: map[uintptr]*fontInfo{}, patternBase: base, oc: oc, ctx: ctx, cache: cache, glyphs: glyphs}
	if cache != nil {
		r.fontCache = cache.fonts
	}
	r.execContent(src, resources, gs)
	r.paintAnnotations(annots, resources, base, clip)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return canvas, sortedDrops(r.dropped), nil
}

// sortedDrops returns the recorded drop feature names in a stable order.
func sortedDrops(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// PageContentBytes concatenates a page's /Contents stream(s) (a single
// stream or an array of streams, per the spec, joined by whitespace).
func PageContentBytes(page pdf.PDFDict) ([]byte, error) {
	var out []byte
	switch c := page.Entries.Get("Contents").(type) {
	case pdf.PDFDict:
		data, err := pdf.DecodeStream(c)
		if err != nil {
			return nil, err
		}
		out = data
	case pdf.PDFArray:
		for _, item := range c {
			d, ok := item.(pdf.PDFDict)
			if !ok {
				continue
			}
			data, err := pdf.DecodeStream(d)
			if err != nil {
				return nil, err
			}
			out = append(out, data...)
			out = append(out, '\n')
		}
	}
	return out, nil
}

// renderState is the graphics state saved/restored by q/Q (the current path
// under construction is tracked separately, since q/Q does not affect it).
type renderState struct {
	content.GState
	fillAlpha, strokeAlpha float64
	// blendMode is the current blend mode, "" for Normal, and softMask the
	// current soft mask, nil for none.
	blendMode string
	softMask  *softMask
	// fillPattern and strokePattern are the pattern dictionaries the
	// colours' pattern names select, zero when none is selected or usable.
	// A colour that paints with a pattern paints it or nothing, never the
	// black a bare Pattern cs leaves in its RGB. See selectPattern.
	fillPattern, strokePattern pdf.PDFDict
	lineWidth                  float64
	// lineCap, lineJoin, miterLimit and dash are the stroke style in user
	// space (J, j, M, d); strokeStyle converts them to device space.
	lineCap    LineCap
	lineJoin   LineJoin
	miterLimit float64
	dash       []float64
	dashPhase  float64
	clip       [4]float64 // device-space bbox: xmin,ymin,xmax,ymax
	// mask holds the coverage of the non-rectangular clipping paths in force.
	// It is nil when no such path has been applied.
	mask *clipMask

	font       pdf.PDFDict
	fontSize   float64
	charSpace  float64
	wordSpace  float64
	hScale     float64
	leading    float64
	rise       float64 // Ts: baseline offset in unscaled text space
	renderMode int     // Tr: 3 and 7 are invisible (no marks)
	tm, tlm    content.Matrix
}

// newRenderState is the graphics state a drawing starts in.
func newRenderState(ctm content.Matrix, clip [4]float64) renderState {
	gs := renderState{
		GState: content.NewGState(), fillAlpha: 1, strokeAlpha: 1, lineWidth: 1, miterLimit: 10, hScale: 1, clip: clip,
	}
	gs.CTM = ctm
	return gs
}

// renderer carries the mutable bits shared across a RenderPage call: the
// output canvas, a font-info cache keyed by font dict identity, and a
// recursion-depth guard against pathological/cyclic Form XObject graphs.
type renderer struct {
	canvas *image.RGBA
	// ctx, when set, ends the render: once it is done, operators paint nothing.
	ctx context.Context
	// cache, when set, keeps decoded images and fonts for the next render.
	cache *Cache
	// glyphs, when set, receives every glyph shown. The render then skips
	// images.
	glyphs    *[]TextGlyph
	fontCache map[uintptr]*fontInfo
	// shadingCache holds parsed shadings keyed by pattern dict identity; a nil
	// value records a pattern already found unusable.
	shadingCache map[uintptr]*shading
	// patternBase maps the page's default user space to device space, which
	// is what a pattern /Matrix is relative to (not the CTM in force).
	patternBase content.Matrix
	depth       int
	// dropped records content features the rasterizer cannot draw (and so
	// silently omits from the flattened image), keyed by a human name.
	dropped map[string]bool
	// oc hides the optional content the document turns off.
	oc *content.OptionalContent
	// softMasks holds rendered soft masks; nil records one with nothing to draw.
	softMasks map[softMaskKey]*softMask
	// softMaskBytes is the size of the masks softMasks holds, for
	// softMaskCacheBytes.
	softMaskBytes int
	// effectPixels counts what blend modes and soft masks have composited, for
	// effectPixelBudget.
	effectPixels int64
	// textClip collects the glyph outlines, in device space, that text render
	// modes 4 to 7 add to the clipping path. The ET operator applies them.
	textClip [][]content.Point
	// tiles caches rendered tiling-pattern cells. tileBytes is the total size
	// of their pixel data, which is bounded by maxTileCacheBytes.
	tiles     map[tileKey]*image.RGBA
	tileBytes int
}

// maxFormDepth bounds the nesting of forms and soft-mask groups, against
// pathological and cyclic graphs.
const maxFormDepth = 12

// raster-drop feature names, reported so a rasterized conversion does not
// silently lose them.
const (
	DropShading       = "shading"
	dropInlineImage   = "inline image"
	dropType3         = "Type 3 font"
	dropTilingPattern = "tiling pattern"
)

func (r *renderer) drop(feature string) {
	if r.dropped == nil {
		r.dropped = map[string]bool{}
	}
	r.dropped[feature] = true
}

// pathBuilder accumulates the current path's subpaths in user space, kept
// outside renderState since q/Q does not save/restore it.
type pathBuilder struct {
	subpaths [][]content.Point
	cur      []content.Point
	start    content.Point
	curPt    content.Point
}

func (p *pathBuilder) moveTo(pt content.Point) {
	if len(p.cur) > 0 {
		p.subpaths = append(p.subpaths, p.cur)
	}
	p.cur = []content.Point{pt}
	p.start = pt
	p.curPt = pt
}

func (p *pathBuilder) lineTo(pt content.Point) {
	if len(p.cur) == 0 {
		p.cur = []content.Point{p.curPt}
	}
	p.cur = append(p.cur, pt)
	p.curPt = pt
}

func (p *pathBuilder) curveTo(c1, c2, end content.Point) {
	if len(p.cur) == 0 {
		p.cur = []content.Point{p.curPt}
	}
	p.cur = append(p.cur, flattenCubic(p.curPt, c1, c2, end, 0.1)...)
	p.curPt = end
}

func (p *pathBuilder) closePath() {
	if len(p.cur) > 0 {
		p.cur = append(p.cur, p.start)
		p.curPt = p.start
	}
}

func (p *pathBuilder) rect(x, y, w, h float64) {
	p.moveTo(content.Point{X: x, Y: y})
	p.lineTo(content.Point{X: x + w, Y: y})
	p.lineTo(content.Point{X: x + w, Y: y + h})
	p.lineTo(content.Point{X: x, Y: y + h})
	p.closePath()
}

// contours returns all subpaths transformed to device space by ctm.
func (p *pathBuilder) deviceContours(ctm content.Matrix) [][]content.Point {
	all := p.subpaths
	if len(p.cur) > 0 {
		all = append(all, p.cur)
	}
	out := make([][]content.Point, 0, len(all))
	for _, sp := range all {
		dp := make([]content.Point, len(sp))
		for i, pt := range sp {
			dp[i] = ctm.Apply(pt)
		}
		out = append(out, dp)
	}
	return out
}

func (p *pathBuilder) reset() {
	*p = pathBuilder{}
}

// execContent interprets one content stream's operators against gs (passed
// by value, so callee-local q/Q changes never leak to the caller).
func (r *renderer) execContent(data []byte, resources pdf.PDFDict, gs renderState) {
	// A text object's clip belongs to its own stream: a Type 3 glyph procedure
	// or a form must not apply, or lose, the clip of the text that invoked it.
	outerTextClip := r.textClip
	r.textClip = nil
	defer func() { r.textClip = outerTextClip }()

	var gsStack []renderState
	var path pathBuilder
	pendingClip := false
	pendingClipEvenOdd := false
	marked := content.NewMarkedContent(r.oc)

	applyPendingClip := func() {
		if !pendingClip {
			return
		}
		pendingClip = false
		r.intersectClip(&gs, path.deviceContours(gs.CTM), pendingClipEvenOdd)
	}

	pdf.NewContentScanner(data).Scan(func(op string, operands []pdf.PDFValue) {
		nums := func(n int) []float64 {
			out := make([]float64, n)
			if len(operands) < n {
				return out
			}
			tail := operands[len(operands)-n:]
			for i, v := range tail {
				out[i], _ = pdf.PDFNumberToFloat(v)
			}
			return out
		}

		// Hidden content still changes the graphics state, sets the clip and
		// moves the text position; it only marks nothing.
		if r.ctx != nil && r.ctx.Err() != nil {
			return
		}
		marked.Step(op, operands, resources)
		if marked.Hidden() {
			switch op {
			case "f", "F", "f*", "S", "s", "B", "B*", "b", "b*":
				op = "n"
			case "sh", "INLINEIMAGE", "Do":
				return
			case "Tj", "'", "\"", "TJ":
				mode := gs.renderMode
				gs.renderMode = 3
				defer func() { gs.renderMode = mode }()
			}
		}

		switch op {
		case "q":
			gsStack = append(gsStack, gs)
		case "Q":
			if n := len(gsStack); n > 0 {
				gs = gsStack[n-1]
				gsStack = gsStack[:n-1]
			}
		case "cm":
			gs.Apply(op, operands, resources)
		case "w":
			a := nums(1)
			gs.lineWidth = a[0]
		case "J":
			gs.lineCap = lineCapOf(nums(1)[0])
		case "j":
			gs.lineJoin = lineJoinOf(nums(1)[0])
		case "M":
			gs.miterLimit = nums(1)[0]
		case "d":
			if len(operands) >= 2 {
				phase, _ := pdf.PDFNumberToFloat(operands[len(operands)-1])
				gs.dash, gs.dashPhase = dashArray(operands[len(operands)-2]), phase
			}
		case "m":
			a := nums(2)
			path.moveTo(content.Point{X: a[0], Y: a[1]})
		case "l":
			a := nums(2)
			path.lineTo(content.Point{X: a[0], Y: a[1]})
		case "c":
			a := nums(6)
			path.curveTo(content.Point{X: a[0], Y: a[1]}, content.Point{X: a[2], Y: a[3]}, content.Point{X: a[4], Y: a[5]})
		case "v":
			a := nums(4)
			path.curveTo(path.curPt, content.Point{X: a[0], Y: a[1]}, content.Point{X: a[2], Y: a[3]})
		case "y":
			a := nums(4)
			end := content.Point{X: a[2], Y: a[3]}
			path.curveTo(content.Point{X: a[0], Y: a[1]}, end, end)
		case "h":
			path.closePath()
		case "re":
			a := nums(4)
			path.rect(a[0], a[1], a[2], a[3])
		case "W":
			pendingClip, pendingClipEvenOdd = true, false
		case "W*":
			pendingClip, pendingClipEvenOdd = true, true
		case "f", "F", "f*", "S", "s", "B", "B*", "b", "b*", "n":
			// The end-path operator (n) only sets a clip and
			// paints nothing.
			if op != "n" {
				r.withEffects(&gs, func() image.Rectangle { return pathReach(&path, &gs) }, func() { r.paintPath(&path, &gs, op) })
			}
			applyPendingClip()
			path.reset()
		case "g", "G", "rg", "RG", "k", "K", "cs", "CS", "sc", "scn", "SC", "SCN":
			fill, stroke := gs.Fill.Pattern, gs.Stroke.Pattern
			gs.Apply(op, operands, resources)
			gs.fillPattern = r.trackPattern(gs.fillPattern, fill, gs.Fill.Pattern, resources)
			gs.strokePattern = r.trackPattern(gs.strokePattern, stroke, gs.Stroke.Pattern, resources)
		case "gs":
			r.applyExtGState(operands, resources, &gs)
		case "Do":
			r.paintDo(operands, resources, &gs)
		case "BT":
			gs.tm, gs.tlm = content.IdentityMatrix, content.IdentityMatrix
		case "ET":
			// Text render modes 4 to 7 clip to the outlines of the glyphs shown
			// in the text object.
			r.intersectClip(&gs, r.textClip, false)
			r.textClip = nil
		case "Tf":
			r.applyTf(operands, resources, &gs)
		case "Tc":
			a := nums(1)
			gs.charSpace = a[0]
		case "Tw":
			a := nums(1)
			gs.wordSpace = a[0]
		case "Tz":
			a := nums(1)
			gs.hScale = a[0] / 100
		case "TL":
			a := nums(1)
			gs.leading = a[0]
		case "Td":
			a := nums(2)
			gs.tlm = content.Matrix{A: 1, D: 1, E: a[0], F: a[1]}.Mul(gs.tlm)
			gs.tm = gs.tlm
		case "TD":
			a := nums(2)
			gs.leading = -a[1]
			gs.tlm = content.Matrix{A: 1, D: 1, E: a[0], F: a[1]}.Mul(gs.tlm)
			gs.tm = gs.tlm
		case "Tm":
			a := nums(6)
			gs.tlm = content.Matrix{A: a[0], B: a[1], C: a[2], D: a[3], E: a[4], F: a[5]}
			gs.tm = gs.tlm
		case "T*":
			gs.tlm = content.Matrix{A: 1, D: 1, F: -gs.leading}.Mul(gs.tlm)
			gs.tm = gs.tlm
		case "Tj":
			r.showTextWithEffects(pdf.ShownStringBytes(op, operands), resources, &gs)
		case "'":
			gs.tlm = content.Matrix{A: 1, D: 1, F: -gs.leading}.Mul(gs.tlm)
			gs.tm = gs.tlm
			r.showTextWithEffects(pdf.ShownStringBytes(op, operands), resources, &gs)
		case "\"":
			a3 := nums(2) // aw ac on top, string is the operand itself, handled by shownStringBytes
			gs.wordSpace, gs.charSpace = a3[0], a3[1]
			gs.tlm = content.Matrix{A: 1, D: 1, F: -gs.leading}.Mul(gs.tlm)
			gs.tm = gs.tlm
			r.showTextWithEffects(pdf.ShownStringBytes(op, operands), resources, &gs)
		case "TJ":
			r.withEffects(&gs, func() image.Rectangle { return tjReach(operands, &gs) }, func() { r.showTextArray(operands, resources, &gs) })
		case "Ts":
			gs.rise = nums(1)[0]
		case "Tr":
			// Only modes 0 to 7 exist; anything else is read as plain fill.
			gs.renderMode = 0
			if m := int(nums(1)[0]); m >= 0 && m <= 7 {
				gs.renderMode = m
			}
		case "sh":
			r.withEffects(&gs, nil, func() { r.paintShadingOp(operands, resources, &gs) })
		case "INLINEIMAGE":
			r.withEffects(&gs, func() image.Rectangle { return imageReach(&gs) }, func() { r.paintInlineImage(operands, resources, &gs) })
		}
	})
}

func boundsOfContours(contours [][]content.Point) (minX, minY, maxX, maxY float64) {
	first := true
	for _, c := range contours {
		for _, p := range c {
			if first {
				minX, maxX, minY, maxY = p.X, p.X, p.Y, p.Y
				first = false
				continue
			}
			minX, maxX = math.Min(minX, p.X), math.Max(maxX, p.X)
			minY, maxY = math.Min(minY, p.Y), math.Max(maxY, p.Y)
		}
	}
	return
}

func intersectRect(a, b [4]float64) [4]float64 {
	return [4]float64{
		math.Max(a[0], b[0]), math.Max(a[1], b[1]),
		math.Min(a[2], b[2]), math.Min(a[3], b[3]),
	}
}

// intersectClip narrows gs's clip to the area contours enclose, by the
// even-odd rule or else the nonzero rule. An axis-aligned rectangle narrows
// the clip rectangle exactly; any other shape also narrows the clip mask.
// Without contours the clip is left as it is.
func (r *renderer) intersectClip(gs *renderState, contours [][]content.Point, evenOdd bool) {
	if len(contours) == 0 {
		return
	}
	if rect, ok := axisAlignedRect(contours); ok {
		gs.clip = intersectRect(gs.clip, rect)
		return
	}
	minX, minY, maxX, maxY := boundsOfContours(contours)
	gs.clip = intersectRect(gs.clip, [4]float64{minX, minY, maxX, maxY})
	gs.mask = newClipMask(r.canvas.Bounds(), contours, evenOdd, gs.mask)
}

// paintPath fills and/or strokes path, as selected by the paint operator op,
// within the clip in gs. The clip rectangle limits drawing to a sub-image of
// the canvas, and a non-rectangular clip scales the alpha of each pixel.
func (r *renderer) paintPath(path *pathBuilder, gs *renderState, op string) {
	if r.textOnly() {
		return
	}
	contours := path.deviceContours(gs.CTM)
	if len(contours) == 0 {
		return
	}
	switch op {
	case "f", "F", "f*":
		r.fillContours(contours, gs, op == "f*")
	case "S", "s":
		r.strokeContours(contours, gs)
	case "B", "B*", "b", "b*":
		r.fillContours(contours, gs, op == "B*" || op == "b*")
		r.strokeContours(contours, gs)
	}
}

// paintGlyph paints one glyph outline, in device space, as gs's text render
// mode says: fill (modes 0, 2, 4, 6), stroke (1, 2, 5, 6), and, for modes 4 to
// 7, add it to the text clip that the ET operator applies. Mode 3 paints
// nothing.
func (r *renderer) paintGlyph(contours [][]content.Point, gs *renderState) {
	mode := gs.renderMode
	if mode == 0 || mode == 2 || mode == 4 || mode == 6 {
		r.fillContours(contours, gs, false)
	}
	if mode == 1 || mode == 2 || mode == 5 || mode == 6 {
		r.strokeContours(closedContours(contours), gs)
	}
	if mode >= 4 && mode <= 7 {
		r.textClip = append(r.textClip, contours...)
	}
}

// closedContours returns contours with each one's first point repeated at the
// end, which is how the stroker tells a closed subpath from an open one.
func closedContours(contours [][]content.Point) [][]content.Point {
	out := make([][]content.Point, 0, len(contours))
	for _, c := range contours {
		if len(c) > 0 {
			out = append(out, append(append(make([]content.Point, 0, len(c)+1), c...), c[0]))
		}
	}
	return out
}

// fillContours fills contours, in device space, with gs's fill colour or
// pattern, within its clip. Under a Pattern colour space there is no numeric
// fill colour, so an unusable pattern paints nothing rather than the black
// that Fill.RGB holds.
func (r *renderer) fillContours(contours [][]content.Point, gs *renderState, evenOdd bool) {
	target := r.clipTarget(gs)
	switch {
	case gs.Fill.IsPattern():
		r.paintPatternPath(target, contours, gs.fillPattern, gs, evenOdd, false)
	default:
		fillSolid(target, contours, evenOdd, gs.Fill.RGB, gs.fillAlpha, gs.mask)
	}
}

// strokeContours strokes contours, in device space, with gs's stroke colour or
// pattern and line style, within its clip.
func (r *renderer) strokeContours(contours [][]content.Point, gs *renderState) {
	target := r.clipTarget(gs)
	if gs.Stroke.IsPattern() {
		r.paintPatternPath(target, contours, gs.strokePattern, gs, false, true)
		return
	}
	StrokePathStyledShaded(target, contours, gs.strokeStyle(), gs.mask.wrap(constant(gs.Stroke.RGB, gs.strokeAlpha)))
}

// clipTarget is the canvas restricted to gs's clip: a sub-image sharing its
// pixels, or the canvas itself when the clip doesn't restrict it.
func (r *renderer) clipTarget(gs *renderState) *image.RGBA {
	clipped := clipToBounds(r.canvas.Bounds(), gs.clip)
	if clipped == r.canvas.Bounds() {
		return r.canvas
	}
	// SubImage of an *image.RGBA is always an *image.RGBA.
	return r.canvas.SubImage(clipped).(*image.RGBA)
}

// clipToBounds intersects bounds with a device-space rect, returning bounds
// unchanged if rect doesn't actually restrict it. An inverted rect -- what
// intersecting two disjoint clips leaves -- is empty, not swapped round the
// way image.Rect would canonicalize it.
func clipToBounds(bounds image.Rectangle, rect [4]float64) image.Rectangle {
	if rect[0] >= rect[2] || rect[1] >= rect[3] {
		return image.Rectangle{}
	}
	r := image.Rect(int(math.Floor(rect[0])), int(math.Floor(rect[1])), int(math.Ceil(rect[2])), int(math.Ceil(rect[3])))
	return bounds.Intersect(r)
}

// lineCapOf converts a line cap value from the line cap operator (J) or the
// LC entry of an ExtGState. Unknown values mean a butt cap.
func lineCapOf(v float64) LineCap {
	switch int(v) {
	case 1:
		return CapRound
	case 2:
		return CapSquare
	}
	return CapButt
}

// lineJoinOf converts a line join value from the line join operator (j) or
// the LJ entry of an ExtGState. Unknown values mean a miter join.
func lineJoinOf(v float64) LineJoin {
	switch int(v) {
	case 1:
		return JoinRound
	case 2:
		return JoinBevel
	}
	return JoinMiter
}

// dashArray reads the dash array of the dash operator (d) or of the D entry
// of an ExtGState. Non-numeric entries read as zero; the result is nil when
// the value is not an array.
func dashArray(v pdf.PDFValue) []float64 {
	arr, ok := v.(pdf.PDFArray)
	if !ok {
		return nil
	}
	out := make([]float64, 0, len(arr))
	for _, e := range arr {
		f, _ := pdf.PDFNumberToFloat(e)
		out = append(out, f)
	}
	return out
}

// strokeStyle is the graphics state's stroke style in device pixels.
func (gs *renderState) strokeStyle() StrokeStyle {
	k := ctmScale(gs.CTM)
	st := StrokeStyle{
		Width: gs.lineWidth * k, Cap: gs.lineCap, Join: gs.lineJoin,
		MiterLimit: gs.miterLimit, DashPhase: gs.dashPhase * k,
	}
	for _, d := range gs.dash {
		st.Dash = append(st.Dash, d*k)
	}
	return st
}

// strokeReach returns how far a stroke can reach beyond its path, in pixels:
// half the line width, taking the width as at least one pixel, times the miter
// limit (at least sqrt 2) for a mitered join, or times sqrt 2 otherwise. The
// latter is the distance of a square cap's corners.
func (gs *renderState) strokeReach() float64 {
	half := math.Max(gs.lineWidth*ctmScale(gs.CTM), 1) / 2
	if gs.lineJoin == JoinMiter {
		return half * math.Max(gs.miterLimit, math.Sqrt2)
	}
	return half * math.Sqrt2
}

// ctmScale approximates a uniform scale factor from ctm, used to convert a
// PDF line width (in user-space units) to device-space pixels.
func ctmScale(ctm content.Matrix) float64 {
	sx := math.Hypot(ctm.A, ctm.B)
	sy := math.Hypot(ctm.C, ctm.D)
	return (sx + sy) / 2
}

// applyExtGState applies a gs operator's alpha, blend mode and soft mask from
// the named ExtGState resource.
func (r *renderer) applyExtGState(operands []pdf.PDFValue, resources pdf.PDFDict, gs *renderState) {
	if len(operands) == 0 {
		return
	}
	name, ok := operands[len(operands)-1].(pdf.PDFName)
	if !ok {
		return
	}
	extGStates, _ := resources.Entries.Get("ExtGState").(pdf.PDFDict)
	egs, ok := extGStates.Entries.Get(name.Value).(pdf.PDFDict)
	if !ok {
		return
	}
	if ca, ok := pdf.PDFNumberToFloat(egs.Entries.Get("ca")); ok {
		gs.fillAlpha = ca
	}
	if CA, ok := pdf.PDFNumberToFloat(egs.Entries.Get("CA")); ok {
		gs.strokeAlpha = CA
	}
	if lw, ok := pdf.PDFNumberToFloat(egs.Entries.Get("LW")); ok {
		gs.lineWidth = lw
	}
	if lc, ok := pdf.PDFNumberToFloat(egs.Entries.Get("LC")); ok {
		gs.lineCap = lineCapOf(lc)
	}
	if lj, ok := pdf.PDFNumberToFloat(egs.Entries.Get("LJ")); ok {
		gs.lineJoin = lineJoinOf(lj)
	}
	if ml, ok := pdf.PDFNumberToFloat(egs.Entries.Get("ML")); ok {
		gs.miterLimit = ml
	}
	if d, ok := egs.Entries.Get("D").(pdf.PDFArray); ok && len(d) == 2 {
		phase, _ := pdf.PDFNumberToFloat(d[1])
		gs.dash, gs.dashPhase = dashArray(d[0]), phase
	}
	if bm, ok := egs.Entries.Lookup("BM"); ok {
		gs.blendMode = blendModeOf(bm)
	}
	if sm, ok := egs.Entries.Lookup("SMask"); ok {
		r.applySoftMask(sm, resources, gs)
	}
}

// noHint is the reach of a painting operation that may mark anywhere.
var noHint = image.Rect(math.MinInt32, math.MinInt32, math.MaxInt32, math.MaxInt32)

// pathReach is the device area a path's fill and stroke can mark.
func pathReach(path *pathBuilder, gs *renderState) image.Rectangle {
	contours := path.deviceContours(gs.CTM)
	if len(contours) == 0 {
		return image.Rectangle{}
	}
	minX, minY, maxX, maxY := boundsOfContours(contours)
	grow := gs.strokeReach() + 2
	return clipToBounds(noHint, [4]float64{minX - grow, minY - grow, maxX + grow, maxY + grow})
}

// paintDo paints the XObject named by the XObject operator (Do), through the
// graphics state's effects. A form that is not a transparency group is not an
// object of its own, so each operation in its content takes effects separately;
// any other XObject is painted as one object.
func (r *renderer) paintDo(operands []pdf.PDFValue, resources pdf.PDFDict, gs *renderState) {
	xobj, ok := namedXObject(operands, resources)
	if !ok || r.oc.Hides(xobj.Entries.Get("OC")) {
		return
	}
	group, _ := xobj.Entries.Get("Group").(pdf.PDFDict)
	if xobj.Entries.Get("Subtype") == pdf.PDFValue(pdf.PDFName{Value: "Form"}) && !isTransparencyGroup(group) {
		r.doXObject(xobj, resources, gs)
		return
	}
	r.withEffects(gs, func() image.Rectangle { return xobjectReach(xobj, gs) }, func() { r.doXObject(xobj, resources, gs) })
}

// showTextWithEffects is showText through the graphics state's effects.
func (r *renderer) showTextWithEffects(raw []byte, resources pdf.PDFDict, gs *renderState) {
	r.withEffects(gs, func() image.Rectangle { return textReach(len(raw), 0, gs) }, func() { r.showText(raw, resources, gs) })
}

// namedXObject returns the XObject stream that the last operand names. It
// reports false when that operand is not a name, or names no XObject stream.
func namedXObject(operands []pdf.PDFValue, resources pdf.PDFDict) (pdf.PDFDict, bool) {
	if len(operands) == 0 {
		return pdf.PDFDict{}, false
	}
	name, ok := operands[len(operands)-1].(pdf.PDFName)
	if !ok {
		return pdf.PDFDict{}, false
	}
	xobj, ok := pdf.LookupResource(resources, "XObject", name.Value).(pdf.PDFDict)
	return xobj, ok && xobj.IsStream()
}

// doXObject paints a Form (recursing with composed CTM/Resources) or Image
// (decoded via DecodeImageRGBA, compositing its /SMask if present) XObject.
func (r *renderer) doXObject(xobj, resources pdf.PDFDict, gs *renderState) {
	subtype, _ := xobj.Entries.Get("Subtype").(pdf.PDFName)
	switch subtype.Value {
	case "Form":
		r.doForm(xobj, resources, gs)
	case "Image":
		r.paintImage(xobj, resources, gs)
	}
}

// doForm paints a Form XObject, running its content under its matrix (/Matrix)
// composed with the CTM, clipped to its bounding box (/BBox), and with its own
// resources if it has any.
func (r *renderer) doForm(xobj, resources pdf.PDFDict, gs *renderState) {
	if r.depth > maxFormDepth {
		return
	}
	r.depth++
	defer func() { r.depth-- }()
	formRes := resourcesOr(xobj, resources)
	childGS := *gs
	childGS.CTM = formCTM(xobj, gs.CTM)
	childGS.clip = formClip(xobj, childGS.CTM, childGS.clip)
	data, err := pdf.DecodeStream(xobj)
	if err != nil {
		return
	}
	if group, _ := xobj.Entries.Get("Group").(pdf.PDFDict); isTransparencyGroup(group) {
		if !paintsThrough(group, gs) {
			r.paintGroup(data, formRes, childGS, gs.fillAlpha)
			return
		}
		// A group's content starts at full opacity whichever way it paints.
		childGS.strokeAlpha = 1
	}
	r.execContent(data, formRes, childGS)
}

// resourcesOr returns the resources a form's content reads names from: its own,
// or those of what draws it.
func resourcesOr(form, inherited pdf.PDFDict) pdf.PDFDict {
	if res, _ := form.Entries.Get("Resources").(pdf.PDFDict); res.Entries != nil {
		return res
	}
	return inherited
}

// formCTM is the CTM a form's content runs under, given the one it is drawn
// under.
func formCTM(form pdf.PDFDict, ctm content.Matrix) content.Matrix {
	if m, err := pdf.FloatArray(form.Entries.Get("Matrix")); err == nil && len(m) == 6 {
		return content.Matrix{A: m[0], B: m[1], C: m[2], D: m[3], E: m[4], F: m[5]}.Mul(ctm)
	}
	return ctm
}

// formClip intersects clip with a form's bounding box (/BBox), since a form
// paints only inside it (ISO 32000-1 8.10.1). ctm is the form's own CTM. The
// box is applied like a clipping path, by its device-space bounds.
func formClip(form pdf.PDFDict, ctm content.Matrix, clip [4]float64) [4]float64 {
	bbox, err := pdf.FloatArray(form.Entries.Get("BBox"))
	if err != nil || len(bbox) != 4 {
		return clip
	}
	return intersectRect(clip, deviceBounds(bbox[0], bbox[1], bbox[2]-bbox[0], bbox[3]-bbox[1], ctm, 0))
}

// paintsThrough reports whether a group drawn in the graphics state gs is the
// same as painting its content straight onto the backdrop: non-isolated, not
// knockout, at full opacity. Painting it that way lets its content blend with
// what the group is drawn over, which a separate canvas cannot do.
func paintsThrough(group pdf.PDFDict, gs *renderState) bool {
	return group.Entries.Get("I") != pdf.PDFValue(pdf.PDFBoolean(true)) &&
		group.Entries.Get("K") != pdf.PDFValue(pdf.PDFBoolean(true)) && gs.fillAlpha >= 1
}

// isTransparencyGroup reports whether a form's /Group is a transparency group.
func isTransparencyGroup(group pdf.PDFDict) bool {
	s, _ := group.Entries.Get("S").(pdf.PDFName)
	return s.Value == "Transparency"
}

// paintGroup paints a transparency group as specified in ISO 32000-1 11.6.6.
// The content is rendered onto a separate transparent canvas starting at
// alpha 1, and the result is composited onto the current canvas at alpha, the
// fill alpha in effect where the group is drawn. Every group passed here is
// treated as isolated and non-knockout; doXObject paints the others straight
// onto the backdrop (see paintsThrough).
func (r *renderer) paintGroup(data []byte, resources pdf.PDFDict, gs renderState, alpha float64) {
	area := clipToBounds(r.canvas.Bounds(), gs.clip)
	if area.Empty() {
		return
	}
	gs.fillAlpha, gs.strokeAlpha = 1, 1
	group := image.NewRGBA(area)
	r.onLayer(group, func() { r.execContent(data, resources, gs) })
	compositeLayer(r.canvas, group, nil, "", alpha)
}

// paintImage decodes an Image XObject (and its /SMask, if present) and
// composites it through the CTM.
func (r *renderer) paintImage(xobj pdf.PDFDict, resources pdf.PDFDict, gs *renderState) {
	if r.textOnly() {
		return
	}
	img, err := r.decodeImage(xobj, resources)
	if err != nil && !r.dropPlaceholder(err) {
		return
	}
	// A mask that only decodes to the placeholder is left off: a flat gray
	// opacity would fade the whole picture, where no mask at least shows it.
	var smask *image.RGBA
	if sm, ok := xobj.Entries.Get("SMask").(pdf.PDFDict); ok {
		if decoded, err := r.decodeImage(sm, resources); err == nil {
			smask = decoded
		} else {
			r.dropPlaceholder(err)
		}
	}
	// A stencil /Mask says the same thing with two values instead of 256:
	// where it masks out, the page shows through. Only when there is no soft
	// mask, which takes precedence (ISO 32000-1 8.9.6.4).
	if smask == nil {
		if m, ok := xobj.Entries.Get("Mask").(pdf.PDFDict); ok {
			if decoded, err := r.decodeImage(m, resources); err == nil {
				smask = stencilAlpha(decoded)
			} else {
				r.dropPlaceholder(err)
			}
		}
	}
	r.compositeImage(img, smask, isImageMask(xobj), interpolates(xobj), gs)
}

// imageSource prepares img for drawing, reusing the pyramid the cache keeps for
// it when there is one.
func (r *renderer) imageSource(img *image.RGBA, area float64, interpolate bool) imageSource {
	if r.cache == nil {
		return newImageSource(img, area, interpolate)
	}
	return imageSourceOn(r.cache.sampler(img), img, area, interpolate)
}

// decodeImage decodes an image dictionary, through the cache when there is one.
func (r *renderer) decodeImage(dict, resources pdf.PDFDict) (*image.RGBA, error) {
	if r.cache == nil {
		return DecodeImageRGBA(dict, resources)
	}
	return r.cache.decode(dict, resources)
}

// dropPlaceholder reports, as a drop, an image DecodeImageRGBA could only
// stand in for with its placeholder, so the page that paints the gray says
// what it lost. It returns whether err was such a placeholder.
func (r *renderer) dropPlaceholder(err error) bool {
	var ph *PlaceholderError
	if !errors.As(err, &ph) {
		return false
	}
	r.drop(ph.dropFeature())
	return true
}

// stencilAlpha reads a decoded stencil mask as the opacity it stands for, in
// the shape compositeImage samples a soft mask in: the first channel is the
// opacity.
func stencilAlpha(decoded *image.RGBA) *image.RGBA {
	// A stencil decodes to black where it paints and transparent where it does
	// not, so its own alpha channel is the opacity, and the first channel is
	// where compositeImage looks for one.
	for i := 0; i+3 < len(decoded.Pix); i += 4 {
		decoded.Pix[i] = decoded.Pix[i+3]
	}
	return decoded
}

// maxRasterPixels bounds what one rasterized page or form comes to. A poster
// is written in points like anything else, and one 8424 points across at 150
// dpi is 217 megapixels -- most of a gigabyte to hold, and past what any
// reader will decode once it has been written back into the file, so the
// picture is there and nothing can draw it. Coarser is better than gone.
const maxRasterPixels = 16 << 20

// dpiWithin lowers dpi until the page or form fits the pixel budget. It only
// ever lowers it: everything ordinary renders at the resolution it asked for.
func dpiWithin(bounds [4]float64, dpi int) int {
	w, h := (bounds[2]-bounds[0])*float64(dpi)/72, (bounds[3]-bounds[1])*float64(dpi)/72
	if w <= 0 || h <= 0 || w*h <= maxRasterPixels {
		return dpi
	}
	lowered := int(float64(dpi) * math.Sqrt(maxRasterPixels/(w*h)))
	return max(lowered, 1)
}

// isImageMask reports whether an image dict is a stencil mask, whose samples
// select where to paint the current fill colour rather than carrying colour.
func isImageMask(dict pdf.PDFDict) bool {
	return dict.Entries.Get("ImageMask") == pdf.PDFBoolean(true)
}

// compositeImage maps an image's unit square through the CTM, sampling the
// decoded RGBA (and, if present, a soft mask's luminosity as a per-pixel alpha
// multiplier) into the canvas. An image shown smaller than its pixels, and one
// that sets interpolate, is filtered; an enlarged one keeps hard pixel edges.
// A stencil mask paints gs.Fill.RGB through its alpha, since its samples
// carry only coverage (DecodeImageRGBA renders those as opaque black).
func (r *renderer) compositeImage(img, smask *image.RGBA, stencil, interpolate bool, gs *renderState) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w == 0 || h == 0 {
		return
	}
	ctm := gs.CTM
	inv, ok := ctm.Invert()
	if !ok {
		return
	}
	// The footprint is the side, in source pixels, of the square one device
	// pixel covers. A footprint above 1 means the image is shrunk and is
	// averaged through the pyramid; otherwise hard pixel edges are kept
	// unless the image sets /Interpolate.
	area := math.Abs(inv.A*inv.D - inv.B*inv.C)
	src := r.imageSource(img, area, interpolate)
	var msk *imageSource
	if smask != nil {
		m := r.imageSource(smask, area, interpolate)
		msk = &m
	}

	corners := []content.Point{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range corners {
		p := ctm.Apply(c)
		minX, maxX = math.Min(minX, p.X), math.Max(maxX, p.X)
		minY, maxY = math.Min(minY, p.Y), math.Max(maxY, p.Y)
	}
	clip := intersectRect(gs.clip, [4]float64{minX, minY, maxX, maxY})
	bounds := r.canvas.Bounds()
	x0, y0 := int(math.Max(math.Floor(clip[0]), float64(bounds.Min.X))), int(math.Max(math.Floor(clip[1]), float64(bounds.Min.Y)))
	x1, y1 := int(math.Min(math.Ceil(clip[2]), float64(bounds.Max.X))), int(math.Min(math.Ceil(clip[3]), float64(bounds.Max.Y)))

	if inv.B == 0 && inv.C == 0 && msk == nil && !stencil && gs.fillAlpha >= 1 && gs.mask == nil {
		if !src.smooth {
			r.compositeAligned(src, inv, x0, y0, x1, y1)
			return
		}
		if src.s.isOpaque(src.level) {
			r.compositeSmoothAligned(src, inv, x0, y0, x1, y1)
			return
		}
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			p := inv.Apply(content.Point{X: float64(x) + 0.5, Y: float64(y) + 0.5})
			if p.X < 0 || p.X >= 1 || p.Y < 0 || p.Y >= 1 {
				continue
			}
			rgb, a := src.at(p.X, 1-p.Y)
			alpha := a * gs.fillAlpha
			if msk != nil {
				// Sampled from p directly, not from the base image's pixel: a
				// low-res base under a higher-res mask would otherwise collapse
				// the mask's shape down to the base's resolution.
				m, _ := msk.at(p.X, 1-p.Y)
				alpha *= m[0]
			}
			alpha *= gs.mask.at(x, y)
			if alpha <= 0 {
				continue
			}
			if stencil {
				rgb = gs.Fill.RGB
			}
			blendPixel(r.canvas, x, y, rgb, alpha)
		}
	}
}

// compositeAligned draws an unrotated, unsheared image whose pixels keep hard
// edges, with no soft mask, stencil, transparency or non-rectangular clip, over
// the device rectangle [x0, x1) x [y0, y1). The source pixel of each column and
// row is found once, not per pixel, and opaque pixels are copied as bytes. The
// result is that of the general loop in compositeImage.
func (r *renderer) compositeAligned(src imageSource, inv content.Matrix, x0, y0, x1, y1 int) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	img := src.s.levels[src.level]
	w, h := img.Rect.Dx(), img.Rect.Dy()
	// cols holds, for each device column, the source column it reads, or -1
	// where the image does not reach. With inv.B and inv.C zero, the unit-square
	// position depends on one device coordinate alone.
	cols := make([]int, x1-x0)
	for x := x0; x < x1; x++ {
		u := inv.Apply(content.Point{X: float64(x) + 0.5}).X
		cols[x-x0] = -1
		if u >= 0 && u < 1 {
			cols[x-x0] = clampPix(int(math.Floor(u*float64(w))), w)
		}
	}
	canvas := r.canvas
	for y := y0; y < y1; y++ {
		v := inv.Apply(content.Point{Y: float64(y) + 0.5}).Y
		if v < 0 || v >= 1 {
			continue
		}
		sy := clampPix(int(math.Floor((1-v)*float64(h))), h)
		srow := img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+sy):]
		for x := x0; x < x1; x++ {
			sx := cols[x-x0]
			if sx < 0 {
				continue
			}
			px := srow[4*sx : 4*sx+4 : 4*sx+4]
			switch px[3] {
			case 0:
			case 255:
				d := canvas.Pix[canvas.PixOffset(x, y):]
				d[0], d[1], d[2], d[3] = px[0], px[1], px[2], 255
			default:
				blendPixel(canvas, x, y, [3]float64{float64(px[0]) / 255, float64(px[1]) / 255, float64(px[2]) / 255}, float64(px[3])/255)
			}
		}
	}
}

// tapScale is the fixed-point one of a tap weight.
const tapScale = 4096

// taps is where one device column or row reads a smoothed image: the two
// neighbouring source pixels, as byte offsets, and the weight of the second in
// units of 1/tapScale. A column the image does not reach has first < 0.
type taps struct {
	first, second int
	weight        int
}

// tapsFor returns the taps of n device pixels from d0, where unit(d) is the
// unit-square position under device pixel d and size is the source size across.
func tapsFor(d0, n, size, stride int, unit func(d int) float64) []taps {
	out := make([]taps, n)
	for i := range out {
		u := unit(d0 + i)
		if u < 0 || u >= 1 {
			out[i].first = -1
			continue
		}
		pos := u*float64(size) - 0.5
		base := math.Floor(pos)
		out[i] = taps{
			first:  clampPix(int(base), size) * stride,
			second: clampPix(int(base)+1, size) * stride,
			weight: int((pos-base)*tapScale + 0.5),
		}
	}
	return out
}

// compositeSmoothAligned is compositeAligned for an image read with bilinear
// smoothing, whose pixels are all opaque. The taps of each column and row are
// found once, and the blend is done in integers, so a pixel can differ from the
// general loop's by one level of one channel.
func (r *renderer) compositeSmoothAligned(src imageSource, inv content.Matrix, x0, y0, x1, y1 int) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	img := src.s.levels[src.level]
	w, h := img.Rect.Dx(), img.Rect.Dy()
	cols := tapsFor(x0, x1-x0, w, 4, func(x int) float64 { return inv.Apply(content.Point{X: float64(x) + 0.5}).X })
	rows := tapsFor(y0, y1-y0, h, img.Stride, func(y int) float64 { return 1 - inv.Apply(content.Point{Y: float64(y) + 0.5}).Y })
	base := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y)
	canvas := r.canvas
	for y := y0; y < y1; y++ {
		row := rows[y-y0]
		if row.first < 0 {
			continue
		}
		top, bottom := img.Pix[base+row.first:], img.Pix[base+row.second:]
		d := canvas.Pix[canvas.PixOffset(x0, y):]
		for x := x0; x < x1; x, d = x+1, d[4:] {
			col := cols[x-x0]
			if col.first < 0 {
				continue
			}
			for c := 0; c < 3; c++ {
				a := int64(top[col.first+c])*(tapScale-int64(col.weight)) + int64(top[col.second+c])*int64(col.weight)
				b := int64(bottom[col.first+c])*(tapScale-int64(col.weight)) + int64(bottom[col.second+c])*int64(col.weight)
				d[c] = uint8((a*(tapScale-int64(row.weight)) + b*int64(row.weight) + tapScale*tapScale/2) / (tapScale * tapScale))
			}
			d[3] = 255
		}
	}
}

// imageSource is an image read through a sampler at the pyramid level and
// smoothing that its size on the page calls for.
type imageSource struct {
	s      *sampler
	level  int
	smooth bool
}

// newImageSource prepares img for drawing. area is the fraction of the image's
// unit square that one device pixel covers. The footprint, the side in source
// pixels of that square, decides the filtering: above 1 the image is shrunk and
// averaged through the pyramid; otherwise hard pixel edges are kept unless
// interpolate is set.
func newImageSource(img *image.RGBA, area float64, interpolate bool) imageSource {
	return imageSourceOn(newSampler(img), img, area, interpolate)
}

// imageSourceOn is newImageSource reading img through s, a sampler over it.
func imageSourceOn(s *sampler, img *image.RGBA, area float64, interpolate bool) imageSource {
	foot := math.Sqrt(area * float64(img.Rect.Dx()) * float64(img.Rect.Dy()))
	return imageSource{s: s, level: s.levelFor(foot), smooth: interpolate || foot > 1}
}

// at returns the colour and alpha at the unit-square position (u, v).
func (i imageSource) at(u, v float64) (rgb [3]float64, alpha float64) {
	return i.s.at(i.level, u, v, i.smooth)
}

// interpolates reports whether an image dictionary asks for its pixels to be
// smoothed when it is enlarged.
func interpolates(dict pdf.PDFDict) bool {
	b, _ := dict.Entries.Get("Interpolate").(pdf.PDFBoolean)
	return bool(b)
}

// applyTf resolves a Tf operator's named font resource into gs, building (and
// caching) its fontInfo.
func (r *renderer) applyTf(operands []pdf.PDFValue, resources pdf.PDFDict, gs *renderState) {
	if len(operands) < 2 {
		return
	}
	name, ok := operands[len(operands)-2].(pdf.PDFName)
	if !ok {
		return
	}
	size, _ := pdf.PDFNumberToFloat(operands[len(operands)-1])
	fonts, _ := resources.Entries.Get("Font").(pdf.PDFDict)
	fd, ok := fonts.Entries.Get(name.Value).(pdf.PDFDict)
	if !ok {
		return
	}
	gs.font = fd
	gs.fontSize = size
}

// showTextArray implements TJ: strings are shown via showText, numeric
// adjustments shift the text position by -adj/1000*fontSize*hScale (no
// adjustment for vertical writing mode, out of scope).
func (r *renderer) showTextArray(operands []pdf.PDFValue, resources pdf.PDFDict, gs *renderState) {
	if len(operands) == 0 {
		return
	}
	arr, ok := operands[len(operands)-1].(pdf.PDFArray)
	if !ok {
		return
	}
	for _, item := range arr {
		switch v := item.(type) {
		case pdf.PDFString:
			r.showText([]byte(v.Value), resources, gs)
		case pdf.PDFHexString:
			r.showText(pdf.DecodePDFHexStringBytes(v.Value), resources, gs)
		default:
			if adj, ok := pdf.PDFNumberToFloat(v); ok {
				shift := -adj / 1000 * gs.fontSize * gs.hScale
				gs.tm = content.Matrix{A: 1, D: 1, E: shift}.Mul(gs.tm)
			}
		}
	}
}

// showText paints each glyph in raw (decoded from the content stream) bytes
// and advances gs.tm, mirroring the PDF text-showing algorithm (9.4.3): the
// glyph displacement is (w0*fontSize + charSpace + wordSpace)*hScale.
func (r *renderer) showText(raw []byte, resources pdf.PDFDict, gs *renderState) {
	if gs.font.Entries == nil || len(raw) == 0 {
		return
	}
	// Render modes 3 (invisible) and 7 (clip only) paint no marks. Mode 3 is
	// typically the invisible OCR text layer laid over a scanned image.
	mode := gs.renderMode
	invisible := mode == 3 || mode == 7
	fi := r.fontInfoFor(gs.font)
	i := 0
	for i < len(raw) {
		var code int
		if fi.bytesPerCode == 2 {
			if i+1 >= len(raw) {
				break
			}
			code = int(raw[i])<<8 | int(raw[i+1])
			i += 2
		} else {
			code = int(raw[i])
			i++
		}

		width := fi.defaultWidth
		if w, ok := fi.widths[code]; ok {
			width = w
		}

		// A Type 3 glyph is a content stream in glyph space, not an outline,
		// and its /FontMatrix stands in for the 1000-unit em below.
		if fi.charProcs != nil {
			r.recordGlyph(fi, code, width*fi.fontMatrix.A*1000, gs)
			if !invisible && !r.textOnly() {
				r.drawType3Glyph(fi, code, resources, gs)
			}
			advance := (width*fi.fontMatrix.A*gs.fontSize + gs.charSpace + type3WordSpace(code, gs)) * gs.hScale
			gs.tm = content.Matrix{A: 1, D: 1, E: advance}.Mul(gs.tm)
			continue
		}

		r.recordGlyph(fi, code, width, gs)
		if mode != 3 && !r.textOnly() {
			r.showOutline(fi, code, gs)
		}

		ws := 0.0
		if fi.bytesPerCode == 1 && code == 32 {
			ws = gs.wordSpace
		}
		advance := (width/1000*gs.fontSize + gs.charSpace + ws) * gs.hScale
		gs.tm = content.Matrix{A: 1, D: 1, E: advance}.Mul(gs.tm)
	}
}

// showOutline paints the outline of the glyph for code at the text position.
func (r *renderer) showOutline(fi *fontInfo, code int, gs *renderState) {
	gp, ok := fi.outline(code)
	if !ok || len(gp.Contours) == 0 {
		return
	}
	// Glyph space (1000-unit em) -> text space (font-size units, with Ts
	// rise) -> user space (tm) -> device (CTM).
	glyphToText := content.Matrix{A: gs.fontSize * gs.hScale / 1000, D: gs.fontSize / 1000, F: gs.rise}
	textToDevice := glyphToText.Mul(gs.tm).Mul(gs.CTM)
	contours := make([][]content.Point, len(gp.Contours))
	for ci, c := range gp.Contours {
		dc := make([]content.Point, len(c))
		for pi, p := range c {
			dc[pi] = textToDevice.Apply(p)
		}
		contours[ci] = dc
	}
	r.paintGlyph(contours, gs)
}

// fontInfo is a font resource's resolved rendering data: per-code advance
// widths and a glyph-outline lookup, built once per font dict and cached.
// A Type 3 font has no outlines -- charProcs is non-nil instead, and widths
// are in glyph space, scaled by fontMatrix rather than the 1000-unit em.
type fontInfo struct {
	bytesPerCode int
	defaultWidth float64
	widths       map[int]float64
	glyphFor     func(code int) (GlyphPath, bool)
	// outlines remembers what glyphFor returned for each code, since reading
	// an outline from a font program is the dearer part of drawing a glyph.
	outlines map[int]outline
	// unicode returns the character a code stands for, or zero when it is not
	// known.
	unicode func(code int) rune

	charProcs   map[int]pdf.PDFDict
	fontMatrix  content.Matrix
	t3Resources pdf.PDFDict
}

// outline is a glyph outline as glyphFor returned it.
type outline struct {
	path GlyphPath
	ok   bool
}

// outline returns the outline of the glyph for code. The path is shared, so
// callers must not change it.
func (fi *fontInfo) outline(code int) (GlyphPath, bool) {
	if o, ok := fi.outlines[code]; ok {
		return o.path, o.ok
	}
	if fi.outlines == nil {
		fi.outlines = map[int]outline{}
	}
	path, ok := fi.glyphFor(code)
	fi.outlines[code] = outline{path, ok}
	return path, ok
}

func (r *renderer) fontInfoFor(font pdf.PDFDict) *fontInfo {
	key := pdf.ValuePointer(font.Entries)
	if fi, ok := r.fontCache[key]; ok {
		return fi
	}
	fi := buildFontInfo(font)
	r.fontCache[key] = fi
	return fi
}

func buildFontInfo(font pdf.PDFDict) *fontInfo {
	fi := buildFontInfoBase(font)
	fi.unicode = unicodeMapFor(font)
	return fi
}

func buildFontInfoBase(font pdf.PDFDict) *fontInfo {
	if st, _ := font.Entries.Get("Subtype").(pdf.PDFName); st.Value == "Type3" {
		return buildType3FontInfo(font)
	}
	if df, ok := font.Entries.Get("DescendantFonts").(pdf.PDFArray); ok && len(df) > 0 {
		if desc, ok := df[0].(pdf.PDFDict); ok {
			return buildCompositeFontInfo(desc)
		}
	}
	return buildSimpleFontInfo(font)
}

// unicodeMapFor returns how the codes of font stand for characters: by its
// /ToUnicode CMap if it has one, else, for a simple font, by its encoding. A
// composite font without /ToUnicode maps every code to zero.
func unicodeMapFor(font pdf.PDFDict) func(int) rune {
	if tu, ok := font.Entries.Get("ToUnicode").(pdf.PDFDict); ok {
		if data, err := pdf.DecodeStream(tu); err == nil {
			if m := fontprog.ParseToUnicodeCMap(data); len(m) > 0 {
				return func(code int) rune { return rune(m[code]) }
			}
		}
	}
	if st, _ := font.Entries.Get("Subtype").(pdf.PDFName); st.Value == "Type0" {
		return func(int) rune { return 0 }
	}
	// Codes of a simple font are single bytes.
	table := fontprog.SimpleFontCodeToUnicode(font.Entries.Get("Encoding"))
	return func(code int) rune { return rune(table[code&0xFF]) }
}

// embeddedProgram returns the decoded data of desc's FontFile2 or FontFile3
// stream, whichever comes first, or nil without either.
func embeddedProgram(desc pdf.PDFDict) []byte {
	for _, key := range []string{"FontFile2", "FontFile3"} {
		if ff, ok := desc.Entries.Get(key).(pdf.PDFDict); ok {
			if data, err := pdf.DecodeStream(ff); err == nil {
				return data
			}
		}
	}
	return nil
}

// trueTypeProgram returns the tables of desc's embedded program when it is
// TrueType, that is an sfnt with glyf outlines. The key it is stored under is
// not trusted: some writers put an OpenType CFF font ('OTTO') in FontFile2,
// and its glyphs have no glyf outlines to draw.
func trueTypeProgram(desc pdf.PDFDict) (map[string][]byte, bool) {
	tables, ok := fontprog.ParseSfnt(embeddedProgram(desc))
	if !ok {
		return nil, false
	}
	if _, ok := tables["glyf"]; !ok {
		return nil, false
	}
	return tables, true
}

// cffProgram returns the CFF data of desc's embedded program, bare or inside
// an OpenType wrapper, whether stored under FontFile3 or (mislabeled) under
// FontFile2.
func cffProgram(desc pdf.PDFDict) ([]byte, bool) {
	cff := fontprog.ExtractCFFBytes(embeddedProgram(desc))
	return cff, cff != nil
}

// buildCompositeFontInfo handles Type0/Identity-H fonts: 2-byte codes are
// CIDs, mapped to GIDs via /CIDToGIDMap (Identity or a stream), and glyph
// outlines come directly from the descendant's embedded program by GID --
// no name/cmap resolution needed, since both TrueType loca/glyf and CFF
// CharStrings INDEX are already GID-ordered.
func buildCompositeFontInfo(desc pdf.PDFDict) *fontInfo {
	fi := &fontInfo{bytesPerCode: 2, defaultWidth: 1000, widths: map[int]float64{}}
	if dw, ok := pdf.PDFNumberToFloat(desc.Entries.Get("DW")); ok {
		fi.defaultWidth = dw
	}
	if w, ok := desc.Entries.Get("W").(pdf.PDFArray); ok {
		for _, pair := range fontprog.ParseCIDWidths(w) {
			fi.widths[pair[0]] = float64(pair[1])
		}
	}

	cidToGID := func(cid int) int { return cid }
	if c2g, ok := desc.Entries.Get("CIDToGIDMap").(pdf.PDFDict); ok && c2g.IsStream() {
		if data, err := pdf.DecodeStream(c2g); err == nil {
			cidToGID = func(cid int) int {
				if cid*2+2 > len(data) {
					return 0
				}
				return int(binary.BigEndian.Uint16(data[cid*2:]))
			}
		}
	}

	desc2, _ := desc.Entries.Get("FontDescriptor").(pdf.PDFDict)
	if tables, ok := trueTypeProgram(desc2); ok {
		fi.glyphFor = func(code int) (GlyphPath, bool) {
			return glyphOutlineFromTrueType(tables, cidToGID(code))
		}
		return fi
	}
	if cff, ok := cffProgram(desc2); ok {
		if prog, ok := fontprog.ParseCFFCharstrings(cff); ok {
			// A CID-keyed program finds a CID's glyph through the charset.
			// Otherwise cidToGID maps the CID.
			gidFor := cidToGID
			if gids, ok := fontprog.CFFCIDToGID(cff); ok {
				gidFor = func(cid int) int {
					if gid, found := gids[cid]; found {
						return gid
					}
					return -1
				}
			}
			fi.glyphFor = func(code int) (GlyphPath, bool) {
				return cffOutline(prog, gidFor(code))
			}
			return fi
		}
	}
	fi.glyphFor = func(int) (GlyphPath, bool) { return GlyphPath{}, false }
	return fi
}

// buildSimpleFontInfo handles Type1/TrueType/MMType1 simple fonts: single
// byte codes map to glyph names via Encoding (BaseEncoding + Differences),
// then to outlines via the embedded font program.
func buildSimpleFontInfo(font pdf.PDFDict) *fontInfo {
	fi := &fontInfo{bytesPerCode: 1, widths: map[int]float64{}}
	firstChar, fcOK := font.Entries.Get("FirstChar").(pdf.PDFInteger)
	if !fcOK {
		firstChar = 0
	}
	if widths, ok := font.Entries.Get("Widths").(pdf.PDFArray); ok {
		for i, w := range widths {
			if v, ok := pdf.PDFNumberToFloat(w); ok {
				fi.widths[int(firstChar)+i] = v
			}
		}
	}

	desc, _ := font.Entries.Get("FontDescriptor").(pdf.PDFDict)
	if mw, ok := pdf.PDFNumberToFloat(desc.Entries.Get("MissingWidth")); ok {
		fi.defaultWidth = mw
	}

	enc := font.Entries.Get("Encoding")

	if ff, ok := desc.Entries.Get("FontFile").(pdf.PDFDict); ok {
		data, err := pdf.DecodeStream(ff)
		if err == nil {
			names, namesOK := fontprog.Type1GlyphNameTable(data, enc)
			if !namesOK {
				names = fontprog.EncodingGlyphNames(enc, fontprog.StandardEncoding)
			}
			// Decrypted once here, not once per glyph drawn.
			prog, ok := fontprog.ParseType1Charstrings(data)
			fi.glyphFor = func(code int) (GlyphPath, bool) {
				if !ok || code < 0 || code > 255 || names[code] == "" {
					return GlyphPath{}, false
				}
				return type1Outline(prog, names[code])
			}
			return fi
		}
	}
	if tables, ok := trueTypeProgram(desc); ok {
		cmaps := fontprog.NewSimpleTrueTypeCmaps(enc, tables)
		fi.glyphFor = func(code int) (GlyphPath, bool) {
			if code < 0 || code > 255 {
				return GlyphPath{}, false
			}
			// A code that no cmap maps is used as the glyph ID.
			gid, found := cmaps.Lenient(code)
			if !found {
				gid = code
			}
			return glyphOutlineFromTrueType(tables, gid)
		}
		return fi
	}
	if cff, ok := cffProgram(desc); ok {
		if prog, ok := fontprog.ParseCFFCharstrings(cff); ok {
			// The program's own encoding is not read; StandardEncoding,
			// which most Type 1C programs have built in, stands in for it.
			names := fontprog.EncodingGlyphNames(enc, fontprog.StandardEncoding)
			gidByName := map[string]int{}
			for gid, name := range fontprog.CFFGlyphNames(cff) {
				if _, dup := gidByName[name]; !dup {
					gidByName[name] = gid
				}
			}
			fi.glyphFor = func(code int) (GlyphPath, bool) {
				if code < 0 || code > 255 {
					return GlyphPath{}, false
				}
				// A code whose glyph name the charset lacks is used as
				// the glyph ID.
				gid, found := gidByName[names[code]]
				if !found {
					gid = code
				}
				return cffOutline(prog, gid)
			}
			return fi
		}
	}
	// No usable embedded program: render through the bundled faces when the
	// codes' original meaning is known (e.g. standard symbol fonts), so a
	// rasterized page does not silently drop those glyphs.
	if origTable, baseKnown := fontprog.OriginalSimpleFontCodeToUnicode(font); baseKnown {
		type parsedFace struct {
			tables map[string][]byte
			cmap   map[uint16]uint16
		}
		var faces []parsedFace
		baseFont, _ := font.Entries.Get("BaseFont").(pdf.PDFName)
		lib := fontsubst.Pick(desc, baseFont.Value)
		for _, data := range [][]byte{lib.Data, fontsubst.NotoSymbols2(), fontsubst.NotoSymbols()} {
			if tables, ok := fontprog.ParseSfnt(data); ok {
				if cmap := fontprog.ParseCmapFormat4(fontprog.TTWindowsBMPCmap(tables)); cmap != nil {
					faces = append(faces, parsedFace{tables, cmap})
				}
			}
		}
		// The face's glyph for a code, if it has one.
		lookup := func(code int) (parsedFace, int, bool) {
			if code < 0 || code > 255 || origTable[code] == 0 {
				return parsedFace{}, 0, false
			}
			for _, f := range faces {
				if gid, ok := f.cmap[origTable[code]]; ok && gid != 0 {
					return f, int(gid), true
				}
			}
			return parsedFace{}, 0, false
		}
		fi.glyphFor = func(code int) (GlyphPath, bool) {
			f, gid, ok := lookup(code)
			if !ok {
				return GlyphPath{}, false
			}
			return glyphOutlineFromTrueType(f.tables, gid)
		}
		// A font without /Widths takes its advances from the substitute face.
		// The standard 14 fonts may omit /Widths because their metrics are
		// known, and the bundled faces are metric-compatible with them.
		if len(fi.widths) == 0 {
			for code := range 256 {
				if f, gid, ok := lookup(code); ok {
					if w := fontprog.TTAdvanceWidth(f.tables, gid); w >= 0 {
						fi.widths[code] = w
					}
				}
			}
		}
		return fi
	}
	fi.glyphFor = func(int) (GlyphPath, bool) { return GlyphPath{}, false }
	return fi
}

// paintInlineImage decodes an inline image and composites it exactly as an
// Image XObject, reporting a drop only when it cannot be built or decoded.
func (r *renderer) paintInlineImage(operands []pdf.PDFValue, resources pdf.PDFDict, gs *renderState) {
	if r.textOnly() {
		return
	}
	params, raw, ok := pdf.InlineImageRawOperand(operands)
	if !ok {
		r.drop(dropInlineImage)
		return
	}
	dict, ok := inlineImageDict(params, raw)
	if !ok {
		r.drop(dropInlineImage)
		return
	}
	img, err := DecodeImageRGBA(dict, resources)
	if err != nil && !r.dropPlaceholder(err) {
		r.drop(dropInlineImage)
		return
	}
	r.compositeImage(img, nil, isImageMask(dict), interpolates(dict), gs)
}

// patternShading resolves a shading pattern's /Shading, caching the parsed
// form per pattern dict so a repeated fill re-parses nothing.
func (r *renderer) patternShading(pattern pdf.PDFDict) (*shading, bool) {
	key := pdf.ValuePointer(pattern.Entries)
	if sh, ok := r.shadingCache[key]; ok {
		return sh, sh != nil
	}
	resources, _ := pattern.Entries.Get("Resources").(pdf.PDFDict)
	sh, ok := parseShading(pattern.Entries.Get("Shading"), resources)
	if !ok {
		sh = nil
	}
	if r.shadingCache == nil {
		r.shadingCache = map[uintptr]*shading{}
	}
	r.shadingCache[key] = sh
	return sh, sh != nil
}

// patternToDevice maps a pattern's own space to device space. A pattern
// matrix is relative to the default coordinate system of the page (or form)
// it is used in, not to the CTM in force when it is selected.
func (r *renderer) patternToDevice(pattern pdf.PDFDict) content.Matrix {
	m := content.IdentityMatrix
	if a, err := pdf.FloatArray(pattern.Entries.Get("Matrix")); err == nil && len(a) == 6 {
		m = content.Matrix{A: a[0], B: a[1], C: a[2], D: a[3], E: a[4], F: a[5]}
	}
	return m.Mul(r.patternBase)
}

// selectPattern resolves the pattern name operand of the scn and SCN
// operators. A pattern the rasterizer cannot use is reported as a drop and
// yields no pattern, so the caller paints nothing rather than a misleading
// flat colour.
func (r *renderer) selectPattern(name string, resources pdf.PDFDict) (pdf.PDFDict, bool) {
	patterns, _ := resources.Entries.Get("Pattern").(pdf.PDFDict)
	pattern, ok := patterns.Entries.Get(name).(pdf.PDFDict)
	if !ok {
		r.drop(DropShading)
		return pdf.PDFDict{}, false
	}
	switch pdf.DictInt(pattern, "PatternType", 0) {
	case 2:
		if _, ok := r.patternShading(pattern); !ok {
			r.drop(DropShading)
			return pdf.PDFDict{}, false
		}
		return pattern, true
	case 1:
		if _, ok := parseTiling(pattern); !ok {
			r.drop(dropTilingPattern)
			return pdf.PDFDict{}, false
		}
		return pattern, true
	default:
		r.drop(DropShading)
	}
	return pdf.PDFDict{}, false
}

// trackPattern returns the pattern dictionary for a colour whose pattern name
// went from was to name: cur when the name is unchanged, the pattern that
// selectPattern resolves when it changed, and none when name is empty.
func (r *renderer) trackPattern(cur pdf.PDFDict, was, name string, resources pdf.PDFDict) pdf.PDFDict {
	switch {
	case name == "":
		return pdf.PDFDict{}
	case name == was:
		return cur
	}
	pattern, _ := r.selectPattern(name, resources)
	return pattern
}

// patternSampler returns a per-pixel colour source for a pattern: a tiling
// pattern, which uses the under colour when it is uncoloured, or a shading
// pattern. It reports false when the shading is a mesh (which is geometry, not
// a field, and so is painted separately) or the pattern cannot be drawn.
func (r *renderer) patternSampler(pattern pdf.PDFDict, under [3]float64, alpha float64) (func(x, y int) ([3]float64, float64), bool) {
	if pdf.DictInt(pattern, "PatternType", 0) == 1 {
		return r.tilingSampler(pattern, under, alpha)
	}
	sh, ok := r.patternShading(pattern)
	if !ok || sh.isMesh() {
		return nil, false
	}
	inv, ok := r.patternToDevice(pattern).Invert()
	if !ok {
		return nil, false
	}
	return func(x, y int) ([3]float64, float64) {
		p := inv.Apply(content.Point{X: float64(x) + 0.5, Y: float64(y) + 0.5})
		rgb, painted := sh.colorAt(p.X, p.Y)
		if !painted {
			return [3]float64{}, 0
		}
		return rgb, alpha
	}, true
}

// paintPatternPath paints contours with gs's shading pattern, reporting
// whether it handled the paint. A mesh pattern is painted as geometry over the
// path's bounding box, masked by the path's own shape.
func (r *renderer) paintPatternPath(target *image.RGBA, contours [][]content.Point, pattern pdf.PDFDict, gs *renderState, evenOdd bool, stroke bool) bool {
	if pattern.Entries == nil {
		return false
	}
	alpha := gs.fillAlpha
	if stroke {
		alpha = gs.strokeAlpha
	}
	under := gs.Fill.RGB
	if stroke {
		under = gs.Stroke.RGB
	}
	if sample, ok := r.patternSampler(pattern, under, alpha); ok {
		sample = gs.mask.wrap(sample)
		if stroke {
			StrokePathStyledShaded(target, contours, gs.strokeStyle(), sample)
		} else {
			FillPathShaded(target, contours, evenOdd, sample)
		}
		return true
	}

	sh, ok := r.patternShading(pattern)
	if !ok || !sh.isMesh() {
		return false
	}
	minX, minY, maxX, maxY := boundsOfContours(contours)
	area := clipToBounds(target.Bounds(), intersectRect(gs.clip, [4]float64{
		math.Floor(minX), math.Floor(minY), math.Ceil(maxX), math.Ceil(maxY),
	}))
	// The mask is the path's own shape, within the clip in force.
	shape := newClipMask(target.Bounds(), contours, evenOdd, gs.mask)
	r.paintShading(sh, r.patternToDevice(pattern), alpha, area, shape)
	return true
}

// paintShading fills area by mapping each device pixel back through
// shadingToDevice and sampling the shading there. Mesh shadings define no
// such field and are drawn as geometry instead.
func (r *renderer) paintShading(sh *shading, shadingToDevice content.Matrix, alpha float64, area image.Rectangle, mask *clipMask) {
	if sh.isMesh() {
		r.paintMeshShading(sh, shadingToDevice, alpha, area, mask)
		return
	}
	inv, ok := shadingToDevice.Invert()
	if !ok || area.Empty() || alpha <= 0 {
		return
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			p := inv.Apply(content.Point{X: float64(x) + 0.5, Y: float64(y) + 0.5})
			rgb, ok := sh.colorAt(p.X, p.Y)
			if !ok {
				continue
			}
			if a := alpha * mask.at(x, y); a > 0 {
				blendPixel(r.canvas, x, y, rgb, a)
			}
		}
	}
}

// paintShadingOp implements the sh operator: paint the named shading over the
// current clip, in the current user space.
func (r *renderer) paintShadingOp(operands []pdf.PDFValue, resources pdf.PDFDict, gs *renderState) {
	if r.textOnly() {
		return
	}
	sh, ok := r.namedShading(operands, resources)
	if !ok {
		return
	}
	r.paintShading(sh, gs.CTM, gs.fillAlpha, clipToBounds(r.canvas.Bounds(), gs.clip), gs.mask)
}

// namedShading resolves an operator's shading-name operand against the
// /Shading resource dictionary, reporting a drop when it cannot be used.
func (r *renderer) namedShading(operands []pdf.PDFValue, resources pdf.PDFDict) (*shading, bool) {
	if len(operands) == 0 {
		r.drop(DropShading)
		return nil, false
	}
	name, ok := operands[len(operands)-1].(pdf.PDFName)
	if !ok {
		r.drop(DropShading)
		return nil, false
	}
	shadings, _ := resources.Entries.Get("Shading").(pdf.PDFDict)
	sh, ok := parseShading(shadings.Entries.Get(name.Value), resources)
	if !ok {
		r.drop(DropShading)
		return nil, false
	}
	return sh, true
}

// paintMeshShading decodes the mesh stream and paints it, clipped to area.
func (r *renderer) paintMeshShading(sh *shading, shadingToDevice content.Matrix, alpha float64, area image.Rectangle, mask *clipMask) {
	if area.Empty() || alpha <= 0 {
		return
	}
	data, err := pdf.DecodeStream(sh.dict)
	if err != nil {
		r.drop(DropShading)
		return
	}
	target := r.canvas
	if area != r.canvas.Bounds() {
		target = r.canvas.SubImage(area).(*image.RGBA)
	}

	mp := &meshPainter{canvas: target, toDevice: shadingToDevice, alpha: alpha, mask: mask}
	m := &meshReader{data: data}
	switch sh.kind {
	case 4:
		sh.paintFreeFormMesh(m, mp)
	case 5:
		sh.paintLatticeMesh(m, mp)
	case 6, 7:
		sh.paintPatchMesh(m, mp)
	}
	if mp.overflow || m.short {
		r.drop(DropShading)
	}
}

// drawType3Glyph executes one glyph's CharProc with the CTM set to map glyph
// space through the font matrix, the text state and the CTM in force. A code
// with no CharProc is reported, since the glyph is then simply missing.
// pageResources stands in when the font declares no /Resources of its own,
// per ISO 32000-1 9.6.5.
func (r *renderer) drawType3Glyph(fi *fontInfo, code int, pageResources pdf.PDFDict, gs *renderState) {
	proc, ok := fi.charProcs[code]
	if !ok {
		r.drop(dropType3)
		return
	}
	// A CharProc may Do a Form or show text again; share the Form recursion
	// guard rather than adding a second one.
	if r.depth > maxFormDepth {
		return
	}
	data, err := pdf.DecodeStream(proc)
	if err != nil {
		r.drop(dropType3)
		return
	}

	resources := fi.t3Resources
	if resources.Entries == nil {
		resources = pageResources
	}
	child := *gs
	// Glyph space -> text space (the font matrix) -> user space (font size,
	// horizontal scale and rise, then the text matrix) -> device.
	child.CTM = fi.fontMatrix.
		Mul(content.Matrix{A: gs.fontSize * gs.hScale, D: gs.fontSize, F: gs.rise}).
		Mul(gs.tm).
		Mul(gs.CTM)
	// The glyph procedure starts its own text object if it shows text at all.
	child.tm, child.tlm = content.IdentityMatrix, content.IdentityMatrix
	child.font = pdf.PDFDict{}

	r.depth++
	defer func() { r.depth-- }()
	r.execContent(data, resources, child)
}
