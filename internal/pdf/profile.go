package pdf

import (
	"fmt"
	"maps"
)

// LevelType is a conformance level a profile verifies against.
type LevelType string

const (
	// Undefined is the zero level: no conformance level was chosen.
	Undefined LevelType = "undefined"
	// A1B is PDF/A-1b, ISO 19005-1 Level B.
	A1B LevelType = "A-1b"
	// A2B is PDF/A-2b, ISO 19005-2 Level B.
	A2B LevelType = "A-2b"
	// A3B is PDF/A-3b, ISO 19005-3 Level B.
	A3B LevelType = "A-3b"
	// ObjectModel is a reporting-only level for the generic ISO 32000
	// object-model checks (see ObjectModelOnly), independent of any PDF/A level.
	ObjectModel LevelType = "ObjectModel"
)

// Profile is the set of enabled PDF/A checks for a conformance level, used by
// VerifyProfile. A profile is immutable: Clone, Clear, AddCheck and RemoveCheck
// each return a new *Profile and leave the receiver unchanged.
type Profile struct {
	// Level is the conformance level this profile verifies against.
	Level   LevelType
	enabled map[int]bool // set of enabled check IDs
	name    string       // set on the ready-made profiles only

	// SkipUnreachableXObjects, when true, suppresses checks on Form XObjects
	// never drawn from a reachable content stream. ISO 19005-1
	// (6.2.3.3, 6.2.10) applies to every Form XObject, so Legacy1B keeps this
	// false; PDFA1B sets it true to match veraPDF's lenient interpretation.
	SkipUnreachableXObjects bool

	// SkipUnusedSimpleFonts, when true, only reports 6.3.4 (SimpleNotEmbedded)
	// for simple fonts actually shown in content. Fonts in AcroForm /DR that
	// are never drawn are silently ignored, matching veraPDF's interpretation.
	// Legacy1B keeps this false so every referenced non-embedded font is flagged.
	SkipUnusedSimpleFonts bool
}

// PDF is the default profile for generic ISO 32000 object-model checks.
var PDF *Profile

// PDFA1B is the default PDF/A-1b profile, tuned to match veraPDF's
// interpretation of the spec. Used by Verify(A1B).
var PDFA1B *Profile

// PDFA2B is the default PDF/A-2b profile, tuned like PDFA1B to veraPDF's
// interpretation of the spec.
var PDFA2B *Profile

// PDFA3B is the default PDF/A-3b profile, tuned like PDFA2B to veraPDF's
// interpretation of the spec.
var PDFA3B *Profile

// Legacy1B is the strict, fully spec-literal PDF/A-1b profile: every check
// enabled, every Form XObject checked regardless of reachability. Matches the
// Isartor suite's interpretation, which is stricter than veraPDF's in places.
var Legacy1B *Profile

func init() {
	PDF = ObjectModelOnly()
	Legacy1B = NewFullProfile(A1B)

	// PDFA1B adjusts the full profile for veraPDF's divergences from the
	// stricter legacy/Isartor interpretation: unreachable XObjects are
	// out-of-scope (6.2.3.3, 6.2.7, 6.2.10 -- veraPDF's own corpus includes an
	// unreferenced PostScript XObject in a pass file, but its binary flags a
	// referenced one, so the check is reachability-gated rather than disabled);
	// the form /PS passthrough key is reported under 6.2.5 (FormPSEntry), not
	// 6.2.7/1 (FormPostScript); 6.3.4 simple-font embedding is only required
	// for fonts actually shown in content (SkipUnusedSimpleFonts), not for
	// fonts in AcroForm /DR. KeyIntroducedAfterPDF14 is disabled: real-world
	// files carry post-1.4 keys that are purely structural/informational (e.g.
	// FileTrailer's hybrid-reference XRefStm, Catalog's Extensions) and are
	// ignorable by a PDF 1.4 reader, but Arlington has no data distinguishing
	// those from keys that actually change required interpretation -- veraPDF
	// does not flag them, so this stays Legacy1B-only (spec-literal).
	PDFA1B = NewFullProfile(A1B)
	PDFA1B.SkipUnreachableXObjects = true
	PDFA1B.SkipUnusedSimpleFonts = true
	PDFA1B = PDFA1B.RemoveCheck(
		Checks.Image.FormPostScript,
		Checks.ObjectModel.KeyIntroducedAfterPDF14,
	)

	PDFA2B = NewFullProfile(A2B)
	PDFA2B.SkipUnreachableXObjects = true
	PDFA2B.SkipUnusedSimpleFonts = true

	PDFA3B = NewFullProfile(A3B)
	PDFA3B.SkipUnreachableXObjects = true
	PDFA3B.SkipUnusedSimpleFonts = true

	PDFA1B.name = "pdfa1b"
	PDFA2B.name = "pdfa2b"
	PDFA3B.name = "pdfa3b"
	Legacy1B.name = "legacy1b"
	PDF.name = "pdf"
}

// Profiles returns the ready-made profiles: PDFA1B, Legacy1B, PDFA2B, PDFA3B and
// PDF.
func Profiles() []*Profile {
	return []*Profile{PDFA1B, Legacy1B, PDFA2B, PDFA3B, PDF}
}

// ProfileByName returns the ready-made profile with the given name, as
// Profile.Name reports it. ok is false for any other name.
func ProfileByName(name string) (p *Profile, ok bool) {
	for _, p := range Profiles() {
		if p.name == name {
			return p, true
		}
	}
	return nil, false
}

// NewProfile returns an empty profile for the given conformance level.
func NewProfile(level LevelType) *Profile {
	return &Profile{Level: level, enabled: make(map[int]bool)}
}

// ObjectModelOnly returns a profile enabling only the generic ISO 32000
// object-model checks (MissingRequiredKey, WrongValueType, DisallowedValue,
// IndirectRequired, KeyIntroducedAfterPDF14, ConstraintViolated), with every
// PDF/A-specific check disabled. It is useful for checking ISO 32000 conformance
// independently of any PDF/A conformance level.
func ObjectModelOnly() *Profile {
	return NewProfile(ObjectModel).AddCheck(
		Checks.ObjectModel.MissingRequiredKey,
		Checks.ObjectModel.WrongValueType,
		Checks.ObjectModel.DisallowedValue,
		Checks.ObjectModel.IndirectRequired,
		Checks.ObjectModel.KeyIntroducedAfterPDF14,
		Checks.ObjectModel.ConstraintViolated,
	)
}

// NewFullProfile returns a profile enabling every check of the part that level
// belongs to. A level with no part, such as Undefined, enables no checks.
func NewFullProfile(level LevelType) *Profile {
	family := familyOf(level)
	p := &Profile{Level: level, enabled: make(map[int]bool)}
	for _, c := range AllChecks() {
		if c.parts&family != 0 {
			p.enabled[c.ID()] = true
		}
	}
	return p
}

// Clone returns a copy of p that can be modified without disturbing it.
func (p *Profile) Clone() *Profile {
	out := &Profile{
		Level:                   p.Level,
		enabled:                 make(map[int]bool, len(p.enabled)),
		SkipUnreachableXObjects: p.SkipUnreachableXObjects,
		SkipUnusedSimpleFonts:   p.SkipUnusedSimpleFonts,
	}
	maps.Copy(out.enabled, p.enabled)
	return out
}

// Clear returns a new profile with the same conformance level but no checks
// enabled. Behavioral flags (SkipUnreachableXObjects, SkipUnusedSimpleFonts)
// are preserved.
func (p *Profile) Clear() *Profile {
	return &Profile{
		Level:                   p.Level,
		enabled:                 make(map[int]bool),
		SkipUnreachableXObjects: p.SkipUnreachableXObjects,
		SkipUnusedSimpleFonts:   p.SkipUnusedSimpleFonts,
	}
}

// AddCheck returns a new profile with the given checks added to the enabled
// set.
func (p *Profile) AddCheck(checks ...Check) *Profile {
	out := p.Clone()
	for _, c := range checks {
		out.enabled[c.ID()] = true
	}
	return out
}

// RemoveCheck returns a new profile with the given checks removed from the
// enabled set.
func (p *Profile) RemoveCheck(checks ...Check) *Profile {
	out := p.Clone()
	for _, c := range checks {
		delete(out.enabled, c.ID())
	}
	return out
}

// Checks returns the list of currently enabled checks in catalog order.
func (p *Profile) Checks() []Check {
	var out []Check
	for _, c := range AllChecks() {
		if p.enabled[c.ID()] {
			out = append(out, c)
		}
	}
	return out
}

// Has reports whether check c is currently enabled in this profile.
func (p *Profile) Has(c Check) bool {
	return p.enabled[c.ID()]
}

// OnlyObjectModelChecks reports whether p enables no check outside the generic
// object-model group, so a verifier may skip every PDF/A-specific check family
// whose findings would be filtered out anyway.
func (p *Profile) OnlyObjectModelChecks() bool {
	for _, c := range p.Checks() {
		if c.Clause() != ObjectModelClause {
			return false
		}
	}
	return true
}

// Allows reports whether the check registered for the given PDF/A-1 clause
// and subclause is enabled. A clause not in the catalog is allowed.
//
// Deprecated: a clause identifies a check only within a conformance level;
// use Has with the check itself.
func (p *Profile) Allows(clause string, subclause int) bool {
	c, inCatalog := CheckByClause(clause, subclause)
	if !inCatalog {
		return true
	}
	return p.enabled[c.ID()]
}

// Name returns the name of a ready-made profile: "pdfa1b", "legacy1b",
// "pdfa2b", "pdfa3b" or "pdf". It is empty for any other profile, including one
// derived from a ready-made profile by Clone, Clear, AddCheck or RemoveCheck.
func (p *Profile) Name() string { return p.name }

// String returns a human-readable summary of the profile.
func (p *Profile) String() string {
	return fmt.Sprintf("Profile{Level:%s enabled:%d/%d}", p.Level, len(p.enabled), len(AllChecks()))
}
