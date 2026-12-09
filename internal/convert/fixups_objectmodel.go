package convert

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/voidrab/gopdfrab/internal/arlington"
	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/pdfa"
	"github.com/voidrab/gopdfrab/internal/verify"
)

// objModel is the Arlington model for the target level, selected by
// Spec.ModelVersion, with the tables derived from it. The object-model fixers
// repair against it, as the verify checks do.
type objModel struct {
	*arlington.Model
	// indirectRequiredKeys holds every key name some row requires to be an
	// indirect reference (unpredicated rows only).
	indirectRequiredKeys map[string]bool
	// arrayElemIndirectKeys holds every dict key whose linked array type
	// requires its elements to be indirect (unpredicated wildcard rows only),
	// such as Kids -> ArrayOfPageTreeNodeKids.
	arrayElemIndirectKeys map[string]bool
	// flagWordRules lists the flag words constraintFixer repairs.
	flagWordRules []flagWordRule
}

// objModels caches one objModel per model version.
var objModels sync.Map

// objModelFor returns the objModel for the PDF version spec names. It panics
// when no model for that version is vendored, as the verifier does.
func objModelFor(spec *pdfa.Spec) *objModel {
	if om, ok := objModels.Load(spec.ModelVersion); ok {
		return om.(*objModel)
	}
	m := arlington.ModelFor(spec.ModelVersion)
	if m == nil {
		panic("convert: no Arlington model for PDF " + spec.ModelVersion)
	}
	om, _ := objModels.LoadOrStore(spec.ModelVersion, newObjModel(m))
	return om.(*objModel)
}

func newObjModel(m *arlington.Model) *objModel {
	om := &objModel{
		Model:                 m,
		indirectRequiredKeys:  map[string]bool{},
		arrayElemIndirectKeys: map[string]bool{},
	}
	for _, ot := range m.Types() {
		for _, kd := range ot.Keys {
			if kd.IndirectReference == arlington.IndirectRequired && !kd.Predicated.Indirect {
				om.indirectRequiredKeys[kd.Name] = true
			}
			for _, g := range kd.LinkGroups {
				for _, cand := range g.Candidates {
					ct, ok := m.Type(cand)
					if ok && ct.Wildcard != nil &&
						ct.Wildcard.IndirectReference == arlington.IndirectRequired &&
						!ct.Wildcard.Predicated.Indirect {
						om.arrayElemIndirectKeys[kd.Name] = true
					}
				}
			}
		}
	}
	om.flagWordRules = []flagWordRule{
		{"Type", "FontDescriptor", "Flags", om.typeMask("FontDescriptorType1", "Flags", arlington.CondBitsClear), 0},
		{"FT", "Tx", "Ff", om.typeMask("FieldTx", "Ff", arlington.CondBitsClear), 0},
		{"FT", "Ch", "Ff", om.typeMask("FieldCh", "Ff", arlington.CondBitsClear), 0},
		{"Subtype", "TrapNet", "F", om.typeMask("AnnotTrapNetwork", "F", arlington.CondBitsClear),
			om.typeMask("AnnotTrapNetwork", "F", arlington.CondBitsSet)},
	}
	return om
}

// indirectRequiredFixer remediates the object model's IndirectRequired check: a direct
// dictionary under an indirect-required key -- or inside an array whose elements the model
// requires indirect -- gets its own object number, so the writer serializes it as an
// indirect object. No enforced row demands directness, so promoting by key name across all
// types is a safe overshoot; wildcard-row requirements (e.g. XObject resource maps), where
// the key name is arbitrary, are handled by the targeted path.
type indirectRequiredFixer struct{ m *objModel }

func (indirectRequiredFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.ObjectModel.IndirectRequired
}

func (f indirectRequiredFixer) Fix(trailer *pdf.PDFDict, _ []pdf.PDFError) (bool, error) {
	next := nextAvailableObjNum(*trailer)
	changed := false
	promote := func(v pdf.PDFValue) {
		child, ok := v.(pdf.PDFDict)
		if !ok || child.Entries == nil {
			return
		}
		if _, indirect := child.Ref(); indirect {
			return
		}
		child.SetRef(pdf.PDFRef{ObjNum: next})
		next++
		changed = true
	}
	walkDicts(*trailer, map[uintptr]bool{}, func(d pdf.PDFDict) {
		for k, v := range d.Entries.All() {
			if f.m.indirectRequiredKeys[k] {
				promote(v)
			}
			if arr, ok := v.(pdf.PDFArray); ok && f.m.arrayElemIndirectKeys[k] {
				for _, item := range arr {
					promote(item)
				}
			}
		}
	})
	return changed, nil
}

func (f indirectRequiredFixer) fixTargeted(p *fixPass, issues []pdf.PDFError) (bool, bool, error) {
	changed, _ := f.Fix(p.trailer, nil)
	next := nextAvailableObjNum(*p.trailer)
	promote := func(child pdf.PDFDict) bool {
		if child.Entries == nil {
			return false
		}
		if _, indirect := child.Ref(); indirect {
			return false
		}
		child.SetRef(pdf.PDFRef{ObjNum: next})
		next++
		return true
	}
	for _, iss := range issues {
		detail, ok := iss.ObjModelDetail()
		if !ok {
			continue
		}
		if isArrayIndexKey(detail.Key) {
			// A wildcard array under an arbitrary dict key, invisible to the
			// whole-graph name table.
			arr, kd, idx, ok := f.m.arrayElemTarget(p, iss)
			if !ok || kd.IndirectReference != arlington.IndirectRequired {
				continue
			}
			if child, isDict := arr[idx].(pdf.PDFDict); isDict && promote(child) {
				changed = true
			}
			continue
		}
		ref, ok := iss.ObjectRef()
		if !ok {
			continue
		}
		d, ok := p.dictForRef(ref)
		if !ok {
			continue
		}
		kd := f.m.keyDefFor(detail.TypeName, detail.Key)
		if kd == nil || kd.IndirectReference != arlington.IndirectRequired {
			continue
		}
		if child, isDict := d.Entries.Get(detail.Key).(pdf.PDFDict); isDict && promote(child) {
			changed = true
		}
	}
	return changed, true, nil
}

// post14KeyFixer remediates the object model's KeyIntroducedAfterPDF14 check by deleting
// the reported key: the 1.4 model cannot require a key it does not know, so removal is
// always conformant, and 1.4 readers must ignore unknown keys anyway. Only runs when the
// profile enables the check (Legacy1B / ObjectModelOnly). Like
// missingRequiredKeyFixer, it is targeted only.
type post14KeyFixer struct{}

func (post14KeyFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.ObjectModel.KeyIntroducedAfterPDF14
}

func (post14KeyFixer) fixTargeted(p *fixPass, issues []pdf.PDFError) (bool, bool, error) {
	changed := false
	for _, iss := range issues {
		detail, ok := iss.ObjModelDetail()
		if !ok || isArrayIndexKey(detail.Key) {
			continue
		}
		ref, ok := iss.ObjectRef()
		if !ok {
			continue
		}
		d, ok := p.dictForRef(ref)
		if !ok {
			continue
		}
		if _, present := d.Entries.Lookup(detail.Key); !present {
			continue
		}
		d.Entries.Del(detail.Key)
		changed = true
	}
	return changed, true, nil
}

// maskFromCond returns the bits of key that cond requires clear when op is
// CondBitsClear, or set when op is CondBitsSet. Only conjunctive (And)
// subtrees are searched: an Or or Not subtree could make the repair wrong, so
// it contributes nothing.
func maskFromCond(c *arlington.Cond, key string, op arlington.CondOp) int64 {
	var mask int64
	switch c.Op {
	case op:
		if c.Key == key {
			mask |= (1<<uint(c.BitHi) - 1) &^ (1<<uint(c.BitLo-1) - 1)
		}
	case arlington.CondAnd:
		for i := range c.Kids {
			mask |= maskFromCond(&c.Kids[i], key, op)
		}
	}
	return mask
}

// typeMask returns the bits of key that the SpecialCase rules of typeName
// require clear or set, as op selects. It returns zero when there is no such
// rule.
func (m *objModel) typeMask(typeName, key string, op arlington.CondOp) int64 {
	ot, ok := m.Type(typeName)
	if !ok {
		return 0
	}
	var mask int64
	for _, kd := range ot.Keys {
		if kd.Name == key && kd.SpecialCase != nil {
			mask |= maskFromCond(kd.SpecialCase, key, op)
		}
	}
	return mask
}

// constraintFixer remediates the object model's ConstraintViolated check where
// a conformance-neutral repair exists: reserved flag bits are cleared (readers
// must ignore them), a DecodeParms array is resized to its Filter coupling,
// surplus FontFile* variants are pruned to the descriptor's preferred one,
// own-key numeric bounds (Length1 >= 0) are clamped, and a font descriptor's
// Style gets a 12-byte Panose or is removed (see fixPanose). Bits that must be
// set are set only on an annotation's F, where they are the flags ISO 32000-1
// prescribes for the subtype. Cross-key semantic couplings (image-mask
// consistency, structure-attribute key sets) and other must-be-set bits have
// no neutral repair and stay residuals.
type constraintFixer struct{ m *objModel }

func (constraintFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.ObjectModel.ConstraintViolated
}

// flagWordRule describes a flag word that constraintFixer repairs in every
// dictionary, including direct objects that no finding can target. clear holds
// the bits that must be clear. set holds the bits that must be set; it is used
// only for trap network annotations.
type flagWordRule struct {
	discKey, discVal, flagKey string
	clear, set                int64
}

func (f constraintFixer) Fix(trailer *pdf.PDFDict, _ []pdf.PDFError) (bool, error) {
	changed := pruneEmptyPageTreeNodes(*trailer)
	walkDicts(*trailer, map[uintptr]bool{}, func(d pdf.PDFDict) {
		for _, r := range f.m.flagWordRules {
			if t, ok := d.Entries.Get(r.discKey).(pdf.PDFName); !ok || t.Value != r.discVal {
				continue
			}
			if v, ok := d.Entries.Get(r.flagKey).(pdf.PDFInteger); ok {
				if want := v&^pdf.PDFInteger(r.clear) | pdf.PDFInteger(r.set); want != v {
					d.Entries.Set(r.flagKey, want)
					changed = true
				}
			}
		}
		if fixPanose(d) {
			changed = true
		}
	})
	return changed, nil
}

// fixPanose repairs the Style dictionary of font descriptor d whose Panose is
// not the 12 bytes ISO 32000-1 9.8.3.2 requires: a 2-byte family class
// followed by the 10-byte PANOSE classification. A bare 10-byte classification
// gets the family class 0, which means no classification. Any other value
// cannot be read, so the Style dictionary, which only guides font substitution,
// is removed. The Style dictionary is direct, so no finding names an object to
// repair, and the whole-graph walk applies this fix.
func fixPanose(d pdf.PDFDict) bool {
	if (d.Entries.Get("Type") != pdf.PDFName{Value: "FontDescriptor"}) {
		return false
	}
	style, ok := d.Entries.Get("Style").(pdf.PDFDict)
	if !ok {
		return false
	}
	panose, _ := pdf.StringBytes(style.Entries.Get("Panose"))
	switch len(panose) {
	case 12:
		return false
	case 10:
		style.Entries.Set("Panose", pdf.PDFString{Value: "\x00\x00" + string(panose)})
	default:
		d.Entries.Del("Style")
	}
	return true
}

// pruneEmptyPageTreeNodes drops page tree nodes with no kids from the tree. The
// model requires an intermediate node to hold at least one kid and a positive
// /Count, and a node holding neither describes no pages at all -- so removing
// it costs the document nothing and leaves every /Count above it correct, since
// it was contributing zero.
func pruneEmptyPageTreeNodes(trailer pdf.PDFDict) bool {
	root, ok := trailer.Entries.Get("Root").(pdf.PDFDict)
	if !ok {
		return false
	}
	pages, ok := root.Entries.Get("Pages").(pdf.PDFDict)
	if !ok {
		return false
	}

	changed := false
	visited := map[uintptr]bool{}
	// prune returns whether node itself is now empty, so a parent left holding
	// nothing but pruned children is pruned in turn.
	var prune func(node pdf.PDFDict) bool
	prune = func(node pdf.PDFDict) bool {
		if (node.Entries.Get("Type") != pdf.PDFName{Value: "Pages"}) {
			return false
		}
		ptr := pdf.ValuePointer(node.Entries)
		if visited[ptr] {
			return false
		}
		visited[ptr] = true

		kids, ok := node.Entries.Get("Kids").(pdf.PDFArray)
		if !ok {
			return false
		}
		kept := make(pdf.PDFArray, 0, len(kids))
		for _, kid := range kids {
			kd, isDict := kid.(pdf.PDFDict)
			if isDict && prune(kd) {
				continue
			}
			kept = append(kept, kid)
		}
		if len(kept) != len(kids) {
			node.Entries.Set("Kids", kept)
			changed = true
		}
		return len(kept) == 0
	}
	// The root of the tree stays even when it ends up empty: the catalogue has
	// to point at something, and a document with no pages is a different
	// problem from a stray empty node inside the tree.
	prune(pages)
	return changed
}

func (f constraintFixer) fixTargeted(p *fixPass, issues []pdf.PDFError) (bool, bool, error) {
	// Ref-less flag words keep their whole-graph repair regardless of targeting.
	changed, _ := f.Fix(p.trailer, nil)
	for _, iss := range issues {
		detail, ok := iss.ObjModelDetail()
		if !ok || isArrayIndexKey(detail.Key) {
			continue
		}
		ref, ok := iss.ObjectRef()
		if !ok {
			continue
		}
		d, ok := p.dictForRef(ref)
		if !ok {
			continue
		}
		kd := f.m.keyDefFor(detail.TypeName, detail.Key)
		if kd == nil || kd.SpecialCase == nil || d.Entries.Get(detail.Key) == nil {
			continue
		}
		if holds, ok := verify.EvalCond(kd.SpecialCase, d); !ok || holds {
			continue // stale or undecidable finding
		}
		if repairConstraint(d, detail.TypeName, detail.Key, kd) {
			changed = true
		}
	}
	return changed, true, nil
}

// repairConstraint applies the neutral repair for key's violated SpecialCase on d.
func repairConstraint(d pdf.PDFDict, typeName, key string, kd *arlington.KeyDef) bool {
	if mask := maskFromCond(kd.SpecialCase, key, arlington.CondBitsClear); mask != 0 {
		if v, ok := d.Entries.Get(key).(pdf.PDFInteger); ok && int64(v)&mask != 0 {
			d.Entries.Set(key, v&^pdf.PDFInteger(mask))
			return true
		}
	}
	if sib, ok := lengthCoupledSibling(kd.SpecialCase, key); ok && resizeToSiblingLength(d, key, sib) {
		return true
	}
	if strings.HasPrefix(key, "FontFile") && pruneFontFiles(d, typeName) {
		return true
	}
	if nv, ok := clampToBounds(d.Entries.Get(key), kd.SpecialCase, key); ok {
		d.Entries.Set(key, nv)
		return true
	}
	return false
}

// lengthCoupledSibling returns the entry whose array length key's value must match,
// from a conjunctive ArrayLength(key) == ArrayLength(sibling) leaf of cond.
func lengthCoupledSibling(c *arlington.Cond, key string) (string, bool) {
	switch c.Op {
	case arlington.CondEq:
		if c.Key == key && c.Fn == arlington.FnArrayLength &&
			c.RHSKey != "" && c.RHSFn == arlington.FnArrayLength && c.Mod == 0 &&
			c.RHSAdd == 0 && c.RHSMul <= 1 && c.RHSKey2 == "" {
			// The affine couplings (ArrayLength(Functions)==ArrayLength(Bounds)+1) must not
			// match: resizing to the sibling's plain length would be off by the offset.
			return c.RHSKey, true
		}
	case arlington.CondAnd:
		for i := range c.Kids {
			if sib, ok := lengthCoupledSibling(&c.Kids[i], key); ok {
				return sib, true
			}
		}
	}
	return "", false
}

// resizeToSiblingLength pads d's key array with nulls or trims it to the sibling array's
// length. The model only couples parameter arrays to their filter arrays this way, so the
// resize never touches decode semantics.
func resizeToSiblingLength(d pdf.PDFDict, key, sib string) bool {
	a, ok := d.Entries.Get(key).(pdf.PDFArray)
	if !ok {
		return false
	}
	b, ok := d.Entries.Get(sib).(pdf.PDFArray)
	if !ok || len(a) == len(b) {
		return false
	}
	if len(a) > len(b) {
		d.Entries.Set(key, a[:len(b)])
		return true
	}
	resized := make(pdf.PDFArray, len(b))
	copy(resized, a)
	d.Entries.Set(key, resized)
	return true
}

// fontFilePreference orders the FontFile variants each descriptor type should keep when
// several are present, matching the font technology the descriptor describes.
var fontFilePreference = map[string][]string{
	"FontDescriptorType1":    {"FontFile", "FontFile3", "FontFile2"},
	"FontDescriptorTrueType": {"FontFile2", "FontFile3", "FontFile"},
	"FontDescriptorCIDType0": {"FontFile3", "FontFile", "FontFile2"},
	"FontDescriptorCIDType2": {"FontFile2", "FontFile3", "FontFile"},
}

// pruneFontFiles keeps the descriptor's preferred present FontFile variant and deletes the
// others; ISO 32000 permits at most one embedded font program per descriptor.
func pruneFontFiles(d pdf.PDFDict, typeName string) bool {
	pref, ok := fontFilePreference[typeName]
	if !ok {
		return false
	}
	present := 0
	for _, k := range pref {
		if v, exists := d.Entries.Lookup(k); exists && v != nil {
			present++
		}
	}
	if present < 2 {
		return false
	}
	kept := false
	changed := false
	for _, k := range pref {
		v, exists := d.Entries.Lookup(k)
		if !exists || v == nil {
			continue
		}
		if !kept {
			kept = true
			continue
		}
		d.Entries.Del(k)
		changed = true
	}
	return changed
}

// missingRequiredKeyFixer remediates the object model's MissingRequiredKey
// check for keys with exactly one legal value: a single-entry enum (e.g. /Type
// on most types), a pinned value whose condition definitely holds on the dict,
// or the value given by requiredDefaults. Anything else has no synthesizable
// value and stays a residual. It is targeted only: without the walk's type
// propagation a whole-graph pass cannot know which schema each dict was
// validated under.
type missingRequiredKeyFixer struct{ m *objModel }

func (missingRequiredKeyFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.ObjectModel.MissingRequiredKey
}

func (f missingRequiredKeyFixer) fixTargeted(p *fixPass, issues []pdf.PDFError) (bool, bool, error) {
	changed := false
	if namesType(issues, "OutlineItem") && repairOutlineTree(*p.trailer) {
		changed = true
	}
	for _, iss := range issues {
		detail, ok := iss.ObjModelDetail()
		if !ok || isArrayIndexKey(detail.Key) {
			continue // untargetable, or a missing array element (never synthesized)
		}
		d, ok := p.dictForIssue(iss)
		if !ok {
			continue
		}
		kd := f.m.namedKeyDef(detail.TypeName, detail.Key)
		if kd == nil {
			continue
		}
		if v, present := d.Entries.Lookup(detail.Key); present && v != nil {
			continue // repaired by an earlier pass; stale finding
		}
		val, ok := synthesizedValue(kd, d)
		if !ok {
			val, ok = requiredDefaults[[2]string{detail.TypeName, detail.Key}]
		}
		if !ok {
			continue
		}
		d.Entries.Set(detail.Key, val)
		changed = true
	}
	return changed, true, nil
}

// repairTrailerInfo replaces a trailer /Info that is not a document
// information dictionary with an empty one. Files point it at their XMP
// metadata stream, which is not document information and holds nothing to
// carry over, so an empty dictionary loses none of it -- and an empty one
// rather than no /Info at all because the model leaves the key's requirement
// to a predicate it cannot evaluate, making removal the more presumptuous
// repair. Its entries are then trivially consistent with the XMP (6.6.4).
func repairTrailerInfo(trailer *pdf.PDFDict) bool {
	v, present := trailer.Entries.Lookup("Info")
	if !present || v == nil {
		return false
	}
	if d, ok := v.(pdf.PDFDict); ok && !d.IsStream() {
		return false
	}
	trailer.Entries.Set("Info", pdf.NewPDFDict())
	return true
}

// namesType reports whether any issue was raised against the named Arlington
// type, so a repair specific to that type only runs for documents that have it.
func namesType(issues []pdf.PDFError, typeName string) bool {
	for _, iss := range issues {
		if detail, ok := iss.ObjModelDetail(); ok && detail.TypeName == typeName {
			return true
		}
	}
	return false
}

// repairOutlineTree gives every outline item the two keys the model requires
// and the tree itself can supply: /Parent, which is the node the item hangs
// under, and /Title, which nothing can supply -- so it becomes empty rather
// than invented. Both come up in bookmark trees that some exporters leave
// behind, where stub items carry a /Parent and nothing else.
//
// Empty titles rather than unlinking the stubs: they sit in the /Prev and
// /Next chains beside real bookmarks, and some of them carry a /First of their
// own, so cutting them out would take entries the reader can still use with
// them.
func repairOutlineTree(trailer pdf.PDFDict) bool {
	root, ok := trailer.Entries.Get("Root").(pdf.PDFDict)
	if !ok {
		return false
	}
	outlines, ok := root.Entries.Get("Outlines").(pdf.PDFDict)
	if !ok {
		return false
	}

	changed := false
	visited := map[uintptr]bool{}
	// item is one node to repair together with the node it belongs to; the
	// queue keeps the traversal iterative, since these chains run to hundreds
	// of entries and can loop back on themselves.
	type item struct{ node, parent pdf.PDFDict }
	var queue []item
	push := func(v pdf.PDFValue, parent pdf.PDFDict) {
		d, ok := v.(pdf.PDFDict)
		if !ok || visited[pdf.ValuePointer(d.Entries)] {
			return
		}
		visited[pdf.ValuePointer(d.Entries)] = true
		queue = append(queue, item{node: d, parent: parent})
	}
	push(outlines.Entries.Get("First"), outlines)
	push(outlines.Entries.Get("Last"), outlines)

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		if _, has := cur.node.Entries.Lookup("Title"); !has {
			cur.node.Entries.Set("Title", pdf.PDFString{})
			changed = true
		}
		if _, has := cur.node.Entries.Lookup("Parent"); !has && cur.parent.Entries != nil {
			cur.node.Entries.Set("Parent", cur.parent)
			changed = true
		}

		// Siblings share this node's parent; children are parented here. /Prev
		// as well as /Next: a producer can leave an item reachable only
		// backwards, and it is as much part of the tree as its neighbour.
		push(cur.node.Entries.Get("Next"), cur.parent)
		push(cur.node.Entries.Get("Prev"), cur.parent)
		push(cur.node.Entries.Get("First"), cur.node)
		push(cur.node.Entries.Get("Last"), cur.node)
	}
	return changed
}

// isArrayIndexKey reports whether an ObjModelDetail key addresses an array element rather
// than a dict entry: array findings carry the decimal element index, and no Arlington dict
// type names a key with digits.
func isArrayIndexKey(key string) bool {
	n, err := strconv.Atoi(key)
	return err == nil && n >= 0
}

// arrayElemTarget resolves an array-element finding to its repairable location: the owner
// entry named by the detail must hold an array, the decimal key an in-range index, and the
// array's type a governing row (fixed-index else wildcard). ok is false -- the finding
// stays a residual -- for nested arrays (empty Entry) and anything unresolvable.
func (m *objModel) arrayElemTarget(p *fixPass, iss pdf.PDFError) (arr pdf.PDFArray, kd *arlington.KeyDef, idx int, ok bool) {
	detail, hasDetail := iss.ObjModelDetail()
	if !hasDetail || detail.Entry == "" || !isArrayIndexKey(detail.Key) {
		return nil, nil, 0, false
	}
	ref, hasRef := iss.ObjectRef()
	if !hasRef {
		return nil, nil, 0, false
	}
	d, found := p.dictForRef(ref)
	if !found {
		return nil, nil, 0, false
	}
	arr, isArr := d.Entries.Get(detail.Entry).(pdf.PDFArray)
	idx, _ = strconv.Atoi(detail.Key)
	if !isArr || idx >= len(arr) {
		return nil, nil, 0, false
	}
	if kd = m.keyDefFor(detail.TypeName, detail.Key); kd == nil {
		return nil, nil, 0, false
	}
	return arr, kd, idx, true
}

// namedKeyDef returns typeName's schema row for key, or nil when either is unknown.
func (m *objModel) namedKeyDef(typeName, key string) *arlington.KeyDef {
	ot, ok := m.Type(typeName)
	if !ok {
		return nil
	}
	for i := range ot.Keys {
		if ot.Keys[i].Name == key {
			return &ot.Keys[i]
		}
	}
	return nil
}

// requiredDefaults gives values for required keys that the schema leaves open
// and that no ordinary reader consults. A trap network annotation's AS names an
// appearance state, although its normal appearance is a single stream. The PCM
// of a trap network form names the process colour model it was trapped for,
// which only a trapping application reads.
var requiredDefaults = map[[2]string]pdf.PDFValue{
	{"AnnotTrapNetwork", "AS"}:    pdf.PDFName{Value: "Off"},
	{"XObjectFormTrapNet", "PCM"}: pdf.PDFName{Value: "DeviceCMYK"},
	// The role of a file the document does not describe: PDF/A-3 requires the
	// key whatever the file is.
	{"AFFileSpecification", "AFRelationship"}: pdf.PDFName{Value: "Unspecified"},
}

// synthesizedValue returns the single value the schema permits for kd on d, if one exists:
// a one-entry unpredicated enum, or the first pinned value whose condition definitely holds.
func synthesizedValue(kd *arlington.KeyDef, d pdf.PDFDict) (pdf.PDFValue, bool) {
	if !kd.Predicated.Values && len(kd.PossibleValues) == 1 {
		if v, ok := scalarFromEnum(kd.PossibleValues[0], kd.Types); ok {
			return v, true
		}
	}
	for i := range kd.PinnedValues {
		pin := &kd.PinnedValues[i]
		if holds, ok := verify.EvalCond(pin.When, d); ok && holds {
			return scalarFromEnum(pin.Value, kd.Types)
		}
	}
	return nil, false
}

// scalarFromEnum converts an Arlington enum literal to the PDF scalar the key's types
// allow, mirroring the verifier's enum formats (name, integer, boolean).
func scalarFromEnum(s string, types []arlington.ValueType) (pdf.PDFValue, bool) {
	for _, vt := range types {
		switch vt {
		case arlington.Integer, arlington.Bitmask:
			if n, err := strconv.Atoi(s); err == nil {
				return pdf.PDFInteger(n), true
			}
		case arlington.Boolean:
			if s == "true" || s == "false" {
				return pdf.PDFBoolean(s == "true"), true
			}
		case arlington.Name:
			return pdf.PDFName{Value: s}, true
		}
	}
	return nil, false
}

// wrongValueTypeFixer remediates the object model's WrongValueType check: a mis-typed
// value is coerced when a lossless scalar conversion to a schema-allowed type exists;
// otherwise an unconditionally-optional key is deleted (absence is always conformant),
// and a required key stays a residual. Array elements are coerced in place but never
// deleted or nulled (index shift / null-element semantics are never neutral).
// Like missingRequiredKeyFixer, it is targeted only.
type wrongValueTypeFixer struct{ m *objModel }

func (wrongValueTypeFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.ObjectModel.WrongValueType
}

func (f wrongValueTypeFixer) fixTargeted(p *fixPass, issues []pdf.PDFError) (bool, bool, error) {
	changed := false
	if namesType(issues, "FileTrailer") && repairTrailerInfo(p.trailer) {
		changed = true
	}
	for _, iss := range issues {
		detail, ok := iss.ObjModelDetail()
		if !ok {
			continue
		}
		if isArrayIndexKey(detail.Key) {
			arr, kd, idx, ok := f.m.arrayElemTarget(p, iss)
			if !ok || len(kd.Types) == 0 || arr[idx] == nil ||
				verify.MatchesValueType(arr[idx], kd.Types) {
				continue // unresolvable, null, or repaired earlier: stale finding
			}
			if nv, ok := coerceScalar(arr[idx], kd.Types); ok {
				arr[idx] = nv
				changed = true
			}
			continue
		}
		d, ok := p.dictForIssue(iss)
		if !ok {
			continue
		}
		kd := f.m.keyDefFor(detail.TypeName, detail.Key)
		if kd == nil || len(kd.Types) == 0 {
			continue
		}
		val, present := d.Entries.Lookup(detail.Key)
		if !present || val == nil || verify.MatchesValueType(val, kd.Types) {
			continue // absent, null, or repaired earlier: stale finding
		}
		if nv, ok := coerceScalar(val, kd.Types); ok {
			d.Entries.Set(detail.Key, nv)
			changed = true
			continue
		}
		if deletableKey(kd) && !streamDataKey(d, detail.Key) {
			d.Entries.Del(detail.Key)
			changed = true
		}
	}
	return changed, true, nil
}

// keyDefFor returns the schema row governing key on typeName: the named row if one exists,
// else the type's wildcard row, else nil.
func (m *objModel) keyDefFor(typeName, key string) *arlington.KeyDef {
	if kd := m.namedKeyDef(typeName, key); kd != nil {
		return kd
	}
	ot, ok := m.Type(typeName)
	if !ok {
		return nil
	}
	return ot.Wildcard
}

// deletableKey reports whether removing the key is unconditionally conformant: never
// required, under no runtime or predicated requirement condition.
func deletableKey(kd *arlington.KeyDef) bool {
	return !kd.Required && kd.RequiredWhen == nil && !kd.Predicated.Required
}

// coerceScalar converts val to the first schema-allowed type it can represent losslessly:
// integral real or numeric string to integer, numeric string to number, string to name,
// name to string, and true/false names or strings to boolean. Date strings are never
// synthesized from other types.
func coerceScalar(val pdf.PDFValue, types []arlington.ValueType) (pdf.PDFValue, bool) {
	for _, vt := range types {
		switch vt {
		case arlington.Integer, arlington.Bitmask:
			switch v := val.(type) {
			case pdf.PDFReal:
				if float64(v) == math.Trunc(float64(v)) {
					return pdf.PDFInteger(int(v)), true
				}
			case pdf.PDFString:
				if n, err := strconv.Atoi(strings.TrimSpace(v.Value)); err == nil {
					return pdf.PDFInteger(n), true
				}
			}
		case arlington.Number:
			if v, ok := val.(pdf.PDFString); ok {
				if f, err := strconv.ParseFloat(strings.TrimSpace(v.Value), 32); err == nil {
					return pdf.PDFReal(f), true
				}
			}
		case arlington.Name:
			switch v := val.(type) {
			case pdf.PDFString:
				return pdf.PDFName{Value: v.Value}, true
			case pdf.PDFHexString:
				return pdf.PDFName{Value: v.Value}, true
			}
		case arlington.String, arlington.StringText, arlington.StringByte, arlington.StringASCII:
			if v, ok := val.(pdf.PDFName); ok {
				return pdf.PDFString{Value: v.Value}, true
			}
		case arlington.Boolean:
			s := ""
			switch v := val.(type) {
			case pdf.PDFName:
				s = v.Value
			case pdf.PDFString:
				s = v.Value
			}
			if s == "true" || s == "false" {
				return pdf.PDFBoolean(s == "true"), true
			}
		}
	}
	return nil, false
}

// disallowedValueFixer remediates the object model's DisallowedValue check. Font
// descriptors storing /Descent as a magnitude are negated first (whole-graph, needing no
// finding, since ISO 32000 requires a non-positive value). Targeted repairs then follow
// the schema: a single-entry enum or a definitely-true pinned value replaces the offending
// value, a compiled inclusive range clamps it, and an unconditionally-optional key with no
// repair is deleted.
type disallowedValueFixer struct{ m *objModel }

func (disallowedValueFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.ObjectModel.DisallowedValue
}

func (disallowedValueFixer) Fix(trailer *pdf.PDFDict, _ []pdf.PDFError) (bool, error) {
	changed := false
	walkDicts(*trailer, map[uintptr]bool{}, func(d pdf.PDFDict) {
		if t, ok := d.Entries.Get("Type").(pdf.PDFName); !ok || t.Value != "FontDescriptor" {
			return
		}
		if negateDescent(d) {
			changed = true
		}
	})
	return changed, nil
}

func (f disallowedValueFixer) fixTargeted(p *fixPass, issues []pdf.PDFError) (bool, bool, error) {
	// Ref-less descriptors keep their magnitude repair regardless of targeting.
	changed, _ := f.Fix(p.trailer, nil)
	for _, iss := range issues {
		detail, ok := iss.ObjModelDetail()
		if !ok {
			continue
		}
		if isArrayIndexKey(detail.Key) {
			if repairDisallowedElement(f.m, p, iss) {
				changed = true
			}
			continue
		}
		ref, ok := iss.ObjectRef()
		if !ok {
			continue
		}
		d, ok := p.dictForRef(ref)
		if !ok {
			continue
		}
		kd := f.m.keyDefFor(detail.TypeName, detail.Key)
		if kd == nil {
			continue
		}
		if val := d.Entries.Get(detail.Key); val == nil {
			continue
		}
		if repairDisallowedValue(d, detail.Key, kd) {
			changed = true
		}
	}
	return changed, true, nil
}

// negateDescent flips a positive /Descent in place, preserving its magnitude where a clamp
// to the range bound would zero it.
func negateDescent(d pdf.PDFDict) bool {
	switch v := d.Entries.Get("Descent").(type) {
	case pdf.PDFInteger:
		if v > 0 {
			d.Entries.Set("Descent", -v)
			return true
		}
	case pdf.PDFReal:
		if v > 0 {
			d.Entries.Set("Descent", -v)
			return true
		}
	}
	return false
}

// repairDisallowedValue applies the schema-derived repair for key's current value on d.
// Every step re-checks the live value, so stale findings never mis-repair.
func repairDisallowedValue(d pdf.PDFDict, key string, kd *arlington.KeyDef) bool {
	if key == "Descent" && negateDescent(d) {
		return true // a descriptor without /Type, missed by the whole-graph pass
	}
	if key == "Filter" && d.IsStream() {
		if nv, ok := expandFilterAbbrevs(d.Entries.Get(key)); ok {
			d.Entries.Set(key, nv)
			return true
		}
	}
	val := d.Entries.Get(key)
	violated := false

	if verify.DisallowedEnum(val, kd) {
		if len(kd.PossibleValues) == 1 {
			if nv, ok := scalarFromEnum(kd.PossibleValues[0], kd.Types); ok {
				d.Entries.Set(key, nv)
				return true
			}
		}
		if key == "AFRelationship" {
			// A required key, so it cannot be dropped; a role the model does
			// not know is read as none given.
			d.Entries.Set(key, pdf.PDFName{Value: "Unspecified"})
			return true
		}
		violated = true
	}

	for i := range kd.PinnedValues {
		pin := &kd.PinnedValues[i]
		if holds, ok := verify.EvalCond(pin.When, d); !ok || !holds {
			continue
		}
		if s, ok := verify.EnumString(val); ok && s != pin.Value {
			if nv, ok := scalarFromEnum(pin.Value, kd.Types); ok {
				d.Entries.Set(key, nv)
				return true
			}
			violated = true
		}
	}

	if kd.ValueCond != nil {
		if legal, ok := verify.EvalCond(kd.ValueCond, d); ok && !legal {
			if nv, ok := clampToBounds(val, kd.ValueCond, key); ok {
				d.Entries.Set(key, nv)
				return true
			}
			violated = true
		}
	}

	if violated && deletableKey(kd) && !streamDataKey(d, key) {
		d.Entries.Del(key)
		return true
	}
	return false
}

// streamDataKey reports whether key on d says how d's stream bytes are to be
// read. Deleting one is never a repair: without its /Filter the compressed
// bytes are read as they stand -- as content-stream operators, say -- so the
// schema fixers leave such a violation as a residual instead.
func streamDataKey(d pdf.PDFDict, key string) bool {
	if !d.IsStream() {
		return false
	}
	switch key {
	case "Filter", "DecodeParms", "F", "FFilter", "FDecodeParms":
		return true
	}
	return false
}

// expandFilterAbbrevs rewrites inline-image filter abbreviations in a stream's
// /Filter (a name or an array of names) to the full names a stream dictionary
// must use: /Fl to /FlateDecode, /AHx to /ASCIIHexDecode, and so on. ok is
// false when nothing was abbreviated.
func expandFilterAbbrevs(v pdf.PDFValue) (pdf.PDFValue, bool) {
	expand := func(n pdf.PDFName) (pdf.PDFName, bool) {
		if info, ok := pdf.LookupFilter(n.Value); ok && info.Name != n.Value {
			return pdf.PDFName{Value: info.Name}, true
		}
		return n, false
	}
	switch f := v.(type) {
	case pdf.PDFName:
		return expand(f)
	case pdf.PDFArray:
		out := make(pdf.PDFArray, len(f))
		changed := false
		for i, e := range f {
			out[i] = e
			if n, ok := e.(pdf.PDFName); ok {
				if full, ok := expand(n); ok {
					out[i], changed = full, true
				}
			}
		}
		return out, changed
	}
	return v, false
}

// repairDisallowedElement applies the schema-derived repair to a DisallowedValue array
// element: a single-entry enum replaces the value (e.g. a misspelled colour-space
// discriminator), a compiled inclusive range clamps it. Elements are never deleted --
// index shift is never conformance-neutral -- so anything else stays a residual.
func repairDisallowedElement(m *objModel, p *fixPass, iss pdf.PDFError) bool {
	arr, kd, idx, ok := m.arrayElemTarget(p, iss)
	if !ok || arr[idx] == nil {
		return false // unresolvable, or a null element (null matches everything)
	}
	if detail, _ := iss.ObjModelDetail(); detail.Entry == "Filter" {
		if n, isName := arr[idx].(pdf.PDFName); isName {
			if full, ok := expandFilterAbbrevs(n); ok {
				arr[idx] = full
				return true
			}
		}
	}
	if len(kd.PossibleValues) == 1 && verify.DisallowedEnum(arr[idx], kd) {
		if nv, ok := scalarFromEnum(kd.PossibleValues[0], kd.Types); ok {
			arr[idx] = nv
			return true
		}
	}
	if kd.ValueCond != nil {
		if legal, ok := verify.EvalCondArray(kd.ValueCond, arr); ok && !legal {
			if nv, ok := clampToBounds(arr[idx], kd.ValueCond, kd.Name); ok {
				arr[idx] = nv
				return true
			}
		}
	}
	return false
}

// clampToBounds moves a numeric value inside the inclusive bounds the conjunctive leaves
// of cond impose on key's own value, keeping the value's integer/real kind. Strict bounds
// and derived operands never clamp (fail closed).
func clampToBounds(val pdf.PDFValue, cond *arlington.Cond, key string) (pdf.PDFValue, bool) {
	lo, hi, hasLo, hasHi := condBounds(cond, key)
	if !hasLo && !hasHi {
		return nil, false
	}
	var n float64
	switch v := val.(type) {
	case pdf.PDFInteger:
		n = float64(v)
	case pdf.PDFReal:
		n = float64(v)
	default:
		return nil, false
	}
	c := n
	if hasLo && c < lo {
		c = lo
	}
	if hasHi && c > hi {
		c = hi
	}
	if c == n {
		return nil, false // the violation is not a simple bounds excursion
	}
	if _, isInt := val.(pdf.PDFInteger); isInt {
		return pdf.PDFInteger(int(c)), true
	}
	return pdf.PDFReal(c), true
}

// condBounds extracts the inclusive bounds cond's conjunctive comparison leaves impose on
// key's plain value; Or/Not subtrees, derived operands, and strict comparisons contribute
// nothing.
func condBounds(c *arlington.Cond, key string) (lo, hi float64, hasLo, hasHi bool) {
	leafBound := func(c *arlington.Cond) (float64, bool) {
		if c.Key != key || c.Fn != arlington.FnValue || c.RHSKey != "" || c.Mod != 0 {
			return 0, false
		}
		v, err := strconv.ParseFloat(c.Value, 64)
		return v, err == nil
	}
	switch c.Op {
	case arlington.CondGe:
		if v, ok := leafBound(c); ok {
			lo, hasLo = v, true
		}
	case arlington.CondLe:
		if v, ok := leafBound(c); ok {
			hi, hasHi = v, true
		}
	case arlington.CondAnd:
		for i := range c.Kids {
			l, h, hl, hh := condBounds(&c.Kids[i], key)
			if hl && (!hasLo || l > lo) {
				lo, hasLo = l, true
			}
			if hh && (!hasHi || h < hi) {
				hi, hasHi = h, true
			}
		}
	}
	return lo, hi, hasLo, hasHi
}
