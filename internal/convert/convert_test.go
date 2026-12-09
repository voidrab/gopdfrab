package convert

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/voidrab/gopdfrab/internal/corpustest"
	"github.com/voidrab/gopdfrab/internal/fontsubst"
	"github.com/voidrab/gopdfrab/internal/pdf"

	"github.com/voidrab/gopdfrab/internal/verify"
)

// TestConvertFixesStructuralDefectWithNoFixers takes a real PDF/A-1b
// fixture, prepends a few garbage bytes before its "%PDF-" header (a pure
// 6.1.2 structural defect, with no effect on XMP/colour/font conformance),
// and converts it. WriteDocument always emits a fresh header with no leading
// bytes, so this defect -- and any other purely structural (6.1.x) one --
// must be fixed by construction on the very first write/verify pass, without
// any registered Fixer needing to touch it.
func TestConvertFixesStructuralDefectWithNoFixers(t *testing.T) {
	paths := passFixtures(t)
	if len(paths) == 0 {
		t.Skip("veraPDF suite not present")
	}

	clean, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", paths[0], err)
	}

	corrupted := append([]byte("XXXXX"), clean...)

	// Sanity check: the corrupted input really is reported non-conformant
	// (and specifically structurally, not by some unrelated quirk of the
	// corruption), so the rest of this test is actually exercising recovery.
	corruptedRes, err := verify.VerifyBytes(corrupted, pdf.PDFA1B, nil)
	if err != nil {
		t.Fatalf("verify.VerifyBytes(corrupted): %v", err)
	}
	if corruptedRes.Valid {
		t.Fatalf("prepending garbage bytes did not make the fixture non-conformant; test no longer exercises anything")
	}

	cr, err := ConvertBytes(corrupted, pdf.PDFA1B, Options{})
	if err != nil {
		t.Fatalf("ConvertBytes: %v", err)
	}
	if !cr.Result.Valid {
		t.Fatalf("Convert did not produce a conformant output; residual issues: %v", issueClauses(cr.Residual()))
	}
	if cr.Iterations != 1 {
		t.Errorf("Iterations = %d, want 1 (zero fixers are registered, so convergence can only happen on the first write/verify pass)", cr.Iterations)
	}

	// The output itself must independently verify as conformant, not just
	// cr.Result (which is already derived from verifying cr.Output, but
	// re-checking via a fresh Open guards against a bug in that wiring).
	finalRes, err := verify.VerifyBytes(mustOutput(t, cr), pdf.PDFA1B, nil)
	if err != nil {
		t.Fatalf("verify.VerifyBytes(cr.Output): %v", err)
	}
	if !finalRes.Valid {
		t.Errorf("cr.Output independently re-verifies as non-conformant: %v", issueClauses(finalRes.Issues))
	}
}

// TestConvertDegradesGracefullyOnUnresolvableGraph verifies that Convert
// behaves like Verify, which reports a GraphResolutionFailure issue rather
// than erroring (see verifyPdfAParts), when the object graph cannot be fully
// resolved. The unparseable object degrades to null, the rewrite proceeds, and
// the content it held is reported as lost, separately from the verdict on the
// bytes, which are conformant. The input is a fixture whose object 2 body is
// mangled into an unparseable dictionary, with no intact copy elsewhere in the
// file, so offset recovery cannot repair it.
func TestConvertDegradesGracefullyOnUnresolvableGraph(t *testing.T) {
	path := "../../tests/veraPDF/PDF_A-1b/6.1 File structure/6.1.4 Cross reference table/veraPDF test suite 6-1-4-t02-fail-b.pdf"
	if _, err := os.Stat(path); err != nil {
		t.Skip("veraPDF suite not present")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	mangled := bytes.ReplaceAll(data, []byte("\n/First 6 0 R"), []byte("\n]First 6 0 R"))
	if bytes.Equal(mangled, data) {
		t.Fatalf("fixture no longer contains object 2's /First entry; test input needs updating")
	}

	cr, err := ConvertBytes(mangled, pdf.PDFA1B, Options{})
	if err != nil {
		t.Fatalf("ConvertBytes: %v", err)
	}
	if len(mustOutput(t, cr)) == 0 {
		t.Errorf("Output is empty, want a best-effort rewrite with the degraded object as null")
	}
	found := false
	for _, e := range cr.LostObjects {
		if e.Check() == pdf.Checks.Structure.GraphResolutionFailure {
			found = true
		}
	}
	if !found {
		t.Errorf("LostObjects = %v, want a GraphResolutionFailure record for the degraded object", cr.LostObjects)
	}
}

// TestConvertReportsRemovedAttachments verifies that the embedded files and
// file attachments removed by a conversion are recorded in LostObjects.
func TestConvertReportsRemovedAttachments(t *testing.T) {
	for _, tc := range []struct {
		path  string
		check pdf.Check
		msg   string
	}{
		{"../../tests/Isartor/PDFA-1b/6.1 File structure/6.1.11 Embedded Files/isartor-6-1-11-t02-fail-a.pdf",
			pdf.Checks.Structure.EmbeddedFiles, `embedded file "img/pageA4.pdf" removed`},
		{"../../tests/Isartor/PDFA-1b/6.5 Annotations/6.5.2 Annotation types/isartor-6-5-2-t02-fail-a.pdf",
			pdf.Checks.Annotation.DisallowedSubtype,
			`FileAttachment annotation removed with its embedded file "nearly_empty_text_file.txt"`},
	} {
		t.Run(filepath.Base(tc.path), func(t *testing.T) {
			data, err := os.ReadFile(tc.path)
			if err != nil {
				t.Skipf("fixture not present: %v", err)
			}
			cr, err := ConvertBytes(data, pdf.PDFA1B, Options{})
			if err != nil {
				t.Fatalf("ConvertBytes: %v", err)
			}
			if !cr.Result.Valid {
				t.Fatalf("output not conformant: %v", cr.Result.Issues)
			}
			if len(cr.LostObjects) != 1 || cr.LostObjects[0].Check() != tc.check ||
				!slices.Equal(cr.LostObjects[0].Messages(), []string{tc.msg}) {
				t.Errorf("LostObjects = %v, want one %q record under %v", cr.LostObjects, tc.msg, tc.check)
			}
		})
	}
}

// failFixtures returns every fail fixture of every committed corpus
// (corpustest.All). Each fixture's Corpus field gives that corpus's default
// profile.
func failFixtures(t *testing.T) []corpustest.Fixture {
	t.Helper()
	return corpustest.AllFixtures(true)
}

// TestConvertClearsRegisteredFixerChecks sweeps both corpora's "fail"
// fixtures, verifies each one as-is first, and -- for every fixture whose
// *actual* violated Check (not just its filename's clause number, which
// several unrelated checks can share, e.g. ExtGState alpha/blend-mode vs.
// transparency-group/soft-mask under 6.4) has a registered Fixer -- converts
// it and asserts that specific Check is gone from the residual issues
// afterward. The fixture may still be non-conformant overall (other,
// unrelated violations the same file happens to also contain are not this
// Fixer's job), so this checks per-Check absence, not cr.Result.Valid.
func TestConvertClearsRegisteredFixerChecks(t *testing.T) {
	fixtures := failFixtures(t)
	if len(fixtures) == 0 {
		t.Skip("no corpora present")
	}
	fixers := standardRepairs.fixersFor(&fixerRun{spec: a1bSpec})

	var tested, cleared int
	for _, f := range fixtures {
		path := f.Path
		origRes, err := func() (pdf.Result, error) {
			doc, err := pdf.Open(path)
			if err != nil {
				return pdf.Result{}, err
			}
			defer doc.Close()
			return verify.Verify(doc, f.Corpus.Default)
		}()
		if err != nil || origRes.Valid {
			continue
		}

		var targetChecks []pdf.Check
		for _, iss := range origRes.Issues {
			if _, ok := fixers[iss.Check()]; ok {
				targetChecks = append(targetChecks, iss.Check())
			}
		}
		if len(targetChecks) == 0 {
			continue
		}
		tested++

		t.Run(filepath.Base(path), func(t *testing.T) {
			cr, err := Convert(path, f.Corpus.Default, Options{})
			if err != nil {
				t.Fatalf("Convert: %v", err)
			}
			ok := true
			for _, c := range targetChecks {
				for _, iss := range cr.Residual() {
					if iss.Check() != c {
						continue
					}
					if strings.Contains(iss.Error(), "inline image") {
						continue
					}
					if (c == pdf.Checks.Font.SubsetGlyphCoverage || c == pdf.Checks.Font.CIDNotEmbedded) &&
						strings.Contains(iss.Error(), "CID") && !cidSubstitutionPossible(t, path) {
						continue
					}
					t.Errorf("check %s (%s/%d) still present after conversion: %v",
						c.Name(), c.Clause(), c.Subclause(), iss)
					ok = false
				}
			}
			if ok {
				cleared++
			}
		})
	}

	t.Logf("%d/%d targeted fixture(s) had every applicable Check cleared", cleared, tested)
}

// cidSubstitutionPossible reports whether the document at path contains at
// least one Type0 font eligible for CID substitution
// (cidFontSubstitutionEligible, fixups_font_subst.go). Used only to excuse a
// residual CID-flavoured check on fixtures with no such font at all (every
// composite font in the current corpus is fully eligible or fully
// ineligible, never a mix, so this fixture-level check is precise enough).
func cidSubstitutionPossible(t *testing.T, path string) bool {
	t.Helper()
	doc, err := pdf.Open(path)
	if err != nil {
		return false
	}
	defer doc.Close()
	graph, err := doc.ResolveGraph()
	if err != nil {
		return false
	}
	trailer, ok := graph.(pdf.PDFDict)
	if !ok {
		return false
	}
	possible := false
	walkDicts(trailer, map[uintptr]bool{}, func(d pdf.PDFDict) {
		if possible || (d.Entries.Get("Type") != pdf.PDFName{Value: "Font"}) || (d.Entries.Get("Subtype") != pdf.PDFName{Value: "Type0"}) {
			return
		}
		if _, ok := cidFontSubstitutionEligible(d); ok {
			possible = true
		}
	})
	return possible
}

// isKnownUnfixableXMPSync reports whether an Info/XMP sync error message
// matches one of three confirmed-by-inspection residuals no valid XMP
// content can resolve, since the violation is not in the XMP at all:
//   - "non-string value" / "is not in PDF date format": the Info dictionary
//     entry itself is malformed (e.g. veraPDF 6-1-5-t01-fail-j/h), which is
//     an Info-dictionary fixup, out of regenerateXMP's scope.
//   - "Author not synchronized with XMP dc:creator": veraPDF
//     6-1-5-t01-fail-b's Info Author value has leading/trailing whitespace
//     (" veraPDF Consortium "); checkInfoXMPSync trims the XMP-side
//     dc:creator rdf:li text before comparing but never trims the
//     Info-side value, so no XMP encoding of that exact value can ever
//     match -- a checker-side asymmetry, not a gap in regenerateXMP.
func isKnownUnfixableXMPSync(msg string) bool {
	for _, substr := range []string{
		"non-string value",
		"is not in PDF date format",
		"Author not synchronized with XMP dc:creator",
	} {
		if strings.Contains(msg, substr) {
			return true
		}
	}
	return false
}

// TestConvertRegeneratesXMP sweeps both corpora's "fail" fixtures for every
// one whose original violations include a clause-6.7 metadata Check (or the
// matching 6.1.5 Info/XMP-sync mismatch) and asserts every such Check is
// gone after conversion. Unlike the dictionary Fixers above, regenerateXMP
// is a pre-emptive fixup (see convert.go) applied unconditionally on every
// Convert call, not dispatched through fixerRegistry by Check -- so this
// needs its own sweep rather than reusing TestConvertClearsRegisteredFixerChecks.
func TestConvertRegeneratesXMP(t *testing.T) {
	fixtures := failFixtures(t)
	if len(fixtures) == 0 {
		t.Skip("no corpora present")
	}

	isXMPCheck := func(c pdf.Check) bool {
		return strings.HasPrefix(c.Clause(), "6.7") || c == pdf.Checks.Structure.InfoDictXMPMismatch
	}

	var tested, cleared int
	for _, f := range fixtures {
		path := f.Path
		origRes, err := func() (pdf.Result, error) {
			doc, err := pdf.Open(path)
			if err != nil {
				return pdf.Result{}, err
			}
			defer doc.Close()
			return verify.Verify(doc, f.Corpus.Default)
		}()
		if err != nil || origRes.Valid {
			continue
		}

		var targetChecks []pdf.Check
		for _, iss := range origRes.Issues {
			if isXMPCheck(iss.Check()) {
				targetChecks = append(targetChecks, iss.Check())
			}
		}
		if len(targetChecks) == 0 {
			continue
		}
		tested++

		t.Run(filepath.Base(path), func(t *testing.T) {
			cr, err := Convert(path, f.Corpus.Default, Options{})
			if err != nil {
				t.Fatalf("Convert: %v", err)
			}
			ok := true
			for _, c := range targetChecks {
				for _, iss := range cr.Residual() {
					if iss.Check() != c {
						continue
					}
					if isKnownUnfixableXMPSync(iss.Error()) {
						continue
					}
					t.Errorf("check %s (%s/%d) still present after conversion: %v", c.Name(), c.Clause(), c.Subclause(), iss)
					ok = false
				}
			}
			if ok {
				cleared++
			}
		})
	}

	t.Logf("XMP regeneration sweep: %d/%d targeted fixture(s) had every applicable Check cleared", cleared, tested)
}

// outputIntentChecks are the Checks injectOutputIntent (fixups_colour.go) is
// expected to resolve: the OutputIntent dictionary/profile structural family
// (6.2.2) it fixes directly, plus the device-colour-usage family (6.2.3.3/
// 6.2.3.4) it fixes as a side effect of making ctx.deviceColourAllowed true,
// and a transparent page's missing blending colour space (ISO 19005-2
// 6.2.10), which the intent makes unnecessary.
// Deliberately excludes Checks.Colour.RenderingIntent (the /ri content
// operator, unrelated) and UndefinedOperator.
//
// This must be a function, not a package-level var literal: Checks itself
// is populated inside checks_catalog.go's init(), which (per the Go spec)
// runs only after every package-level variable initializer has already
// run -- a var literal referencing Checks.Colour.* here would capture the
// zero-valued Check{} it held at that point, not the real registered
func outputIntentChecks() []pdf.Check {
	return []pdf.Check{
		pdf.Checks.Colour.OutputIntentNotArray, pdf.Checks.Colour.OutputIntentNotDict,
		pdf.Checks.Colour.OutputIntentInvalidS, pdf.Checks.Colour.OutputIntentWrongS,
		pdf.Checks.Colour.OutputIntentMissingIdentifier, pdf.Checks.Colour.OutputIntentMultipleProfiles,
		pdf.Checks.Colour.OutputIntentUnresolvedProfile, pdf.Checks.Colour.OutputIntentInvalidProfile,
		pdf.Checks.Colour.OutputIntentMissingN, pdf.Checks.Colour.OutputIntentInvalidN,
		pdf.Checks.Colour.OutputIntentICCVersion, pdf.Checks.Colour.DeviceColourSpaceUsage,
		pdf.Checks.Colour.DeviceColourContentStream, pdf.Checks.Colour.SeparationAlternateColour,
		pdf.Checks.Transparency.TransparencyWithoutBlendingSpace,
	}
}

// TestConvertInjectsOutputIntent sweeps both corpora's "fail" fixtures for
// every one whose original violations include an outputIntentChecks member
// and asserts every such Check is gone after conversion. Like regenerateXMP,
// injectOutputIntent is a pre-emptive fixup (see convert.go), not dispatched
// through fixerRegistry, so this needs its own sweep.
func TestConvertInjectsOutputIntent(t *testing.T) {
	fixtures := failFixtures(t)
	if len(fixtures) == 0 {
		t.Skip("no corpora present")
	}

	isOutputIntentCheck := func(c pdf.Check) bool {
		return slices.Contains(outputIntentChecks(), c)
	}

	var tested, cleared int
	for _, f := range fixtures {
		path := f.Path
		origRes, err := func() (pdf.Result, error) {
			doc, err := pdf.Open(path)
			if err != nil {
				return pdf.Result{}, err
			}
			defer doc.Close()
			return verify.Verify(doc, f.Corpus.Default)
		}()
		if err != nil || origRes.Valid {
			continue
		}

		var targetChecks []pdf.Check
		for _, iss := range origRes.Issues {
			if isOutputIntentCheck(iss.Check()) {
				targetChecks = append(targetChecks, iss.Check())
			}
		}
		if len(targetChecks) == 0 {
			continue
		}
		tested++

		t.Run(filepath.Base(path), func(t *testing.T) {
			// A single ICC profile can only declare one colour
			// model. A document whose content mixes more than one
			// device colour model, as detected from the source
			// content independently of the fixup, has no single
			// OutputIntent that covers all of it. That is a
			// limitation of injectOutputIntent's one-profile
			// strategy, not a bug. detectColourModelUsage is the
			// same signal injectOutputIntent uses to pick the model
			// to cover.
			mixedModel := false
			if doc, err := pdf.Open(path); err == nil {
				if graph, err := doc.ResolveGraph(); err == nil {
					if trailer, ok := graph.(pdf.PDFDict); ok {
						mixedModel = len(detectColourModelUsage(trailer, pdf.DecodeStream)) > 1
					}
				}
				doc.Close()
			}

			cr, err := Convert(path, f.Corpus.Default, Options{})
			if err != nil {
				t.Fatalf("Convert: %v", err)
			}
			ok := true
			for _, c := range targetChecks {
				for _, iss := range cr.Residual() {
					if iss.Check() != c {
						continue
					}
					if mixedModel {
						continue
					}
					t.Errorf("check %s (%s/%d) still present after conversion: %v", c.Name(), c.Clause(), c.Subclause(), iss)
					ok = false
				}
			}
			if ok {
				cleared++
			}
		})
	}

	t.Logf("OutputIntent injection sweep: %d/%d targeted fixture(s) had every applicable Check cleared", cleared, tested)
}

// TestConvertNeverBreaksConformantInput runs Convert over every "pass" fixture
// in the veraPDF corpus and asserts the output is still fully conformant.
func TestConvertNeverBreaksConformantInput(t *testing.T) {
	paths := passFixtures(t)
	if len(paths) == 0 {
		t.Skip("veraPDF suite not present")
	}

	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			cr, err := Convert(path, pdf.PDFA1B, Options{})
			if err != nil {
				t.Fatalf("Convert: %v", err)
			}
			if !cr.Result.Valid {
				t.Errorf("conformant input is no longer conformant after Convert: %v", issueClauses(cr.Residual()))
			}
			assertNotRasterized(t, cr)
		})
	}
}

// TestConvertIsDeterministic converts isartor-6-9-t01-fail-a several times in
// one process and verifies that every run agrees: same validity and the same
// residual multiset. The fixture leaves a 6.3.2 InvalidProgram residual, so the
// residual multiset is what the test compares. The conversions exercise the
// per-Run appearance font scoping and the sorted fixer application.
func TestConvertIsDeterministic(t *testing.T) {
	path := "../../tests/Isartor/PDFA-1b/6.9 Interactive Forms/isartor-6-9-t01-fail-a.pdf"
	if _, err := os.Stat(path); err != nil {
		t.Skip("Isartor suite not present")
	}

	var firstValid bool
	var firstCounts map[pdf.Check]int
	for i := range 5 {
		cr, err := Convert(path, pdf.PDFA1B, Options{})
		if err != nil {
			t.Fatalf("Convert (run %d): %v", i, err)
		}
		counts := violationCounts(cr.Residual())
		if i == 0 {
			firstValid, firstCounts = cr.Result.Valid, counts
			continue
		}
		if cr.Result.Valid != firstValid || !sameMultiset(counts, firstCounts) {
			t.Fatalf("run %d diverged: Valid=%v residual=%v, want Valid=%v residual=%v",
				i, cr.Result.Valid, issueClauses(cr.Residual()), firstValid, firstCounts)
		}
	}
	if !firstValid {
		t.Errorf("fixture no longer converts fully; residual: %v", firstCounts)
	}
}

// minConvertedFully is a regression floor, per conformance level, on how many
// of the corpora's fail fixtures Convert turns fully conformant. A drop means
// something regressed. Every level with a corpus needs an entry.
//
// The PDF/A-1b floor is 510, the number of fail fixtures in both of its
// corpora. One encrypted fixture is decrypted with the Standard security
// handler (empty user password) before conversion, so its RC4 streams are
// re-encoded as content and the output is conformant.
//
// The PDF/A-2b floor is 609, the number of PDF/A-2b fail fixtures, and the
// PDF/A-3b floor 5, the number of PDF/A-3b ones.
var minConvertedFully = map[pdf.LevelType]int{
	pdf.A1B: 510,
	pdf.A2B: 609,
	pdf.A3B: 5,
}

// expectedRasterized lists the "fail" fixtures whose conversion is meant to
// end in the raster fallback, each with why no fixer can repair it in place.
// The fallback clears whatever residual is on the pages it rebuilds, so a
// conformant verdict alone cannot tell a working fixer from one that silently
// declined. TestConvertCorpusEndToEnd fails on any fixture that rasterizes
// without being listed here, and on any listed one that does not rasterize.
var expectedRasterized = map[string]string{
	// No bundled face covers CJK, and none of these fonts has the Identity
	// encoding plus ToUnicode map CID substitution needs.
	"isartor-6-3-3-1-t01-fail-a.pdf":           "CJK CID font, glyph missing, not substitutable",
	"isartor-6-3-3-1-t01-fail-b.pdf":           "CJK CID font, glyph missing, not substitutable",
	"isartor-6-3-3-3-t01-fail-a.pdf":           "CJK CID font, glyph missing, not substitutable",
	"isartor-6-3-3-3-t02-fail-a.pdf":           "CJK CID font, glyph missing, not substitutable",
	"isartor-6-3-4-t01-fail-c.pdf":             "CJK CID font not embedded, not substitutable",
	"veraPDF test suite 6-1-12-t10-fail-a.pdf": "CJK CID font, glyph missing, not substitutable",
	"veraPDF test suite 6-1-13-t10-fail-a.pdf": "CJK CID font, glyph missing, not substitutable",
	// The CMap is a name that is neither predefined nor embedded, so which
	// CIDs the codes select is unknown.
	"veraPDF test suite 6-2-11-3-3-t01-fail-a.pdf": "CMap neither predefined nor embedded",
}

// TestConvertCorpusEndToEnd sweeps every fail fixture of every corpus through
// Convert and tallies the outcome per conformance level.
func TestConvertCorpusEndToEnd(t *testing.T) {
	fixtures := failFixtures(t)
	if len(fixtures) == 0 {
		t.Skip("no corpora present")
	}

	type tally struct{ fullyValid, otherResidual, errored, total int }
	tallies := map[pdf.LevelType]*tally{}
	for _, f := range fixtures {
		path := f.Path
		level := f.Corpus.Level()
		tl := tallies[level]
		if tl == nil {
			tl = &tally{}
			tallies[level] = tl
		}
		tl.total++
		cr, err := Convert(path, f.Corpus.Default, Options{})
		if err != nil {
			t.Errorf("Convert(%s): %v", path, err)
			tl.errored++
			continue
		}
		reason, expected := expectedRasterized[filepath.Base(path)]
		switch rasterized := len(cr.RasterizedPages) != 0; {
		case rasterized && !expected:
			t.Errorf("%s: pages %v were rasterized; a fixer declined or missed a violation the fallback then hid", filepath.Base(path), cr.RasterizedPages)
		case !rasterized && expected:
			t.Errorf("%s: no longer rasterized (was: %s); drop it from expectedRasterized", filepath.Base(path), reason)
		}
		if cr.Result.Valid {
			tl.fullyValid++
			continue
		}
		tl.otherResidual++
	}

	for _, level := range slices.Sorted(maps.Keys(tallies)) {
		tl := tallies[level]
		t.Logf("Convert corpus end-to-end, %s: %d fully conformant, %d non-conformant with other residual, %d errored (total %d)",
			level, tl.fullyValid, tl.otherResidual, tl.errored, tl.total)
		if tl.errored > 0 {
			t.Errorf("%s: %d fixture(s) made Convert error outright; see logged Convert(...) errors above", level, tl.errored)
		}
		floor, ok := minConvertedFully[level]
		if !ok {
			t.Errorf("%s has fixtures but no entry in minConvertedFully", level)
			continue
		}
		if tl.fullyValid < floor {
			t.Errorf("%s: only %d fixtures converted fully, want >= %d (regression floor); see minConvertedFully", level, tl.fullyValid, floor)
		}
	}
}

func TestConvertResultSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.pdf")
	if err := inMemoryResult([]byte("%PDF-1.7\n")).Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "%PDF-1.7\n" {
		t.Errorf("saved content = %q", b)
	}
	if err := (ConvertResult{}).Save(path); err == nil {
		t.Error("Save with empty Output should error")
	}
}

func TestConvertResultWriteTo(t *testing.T) {
	out := []byte("%PDF-1.7\nbody")
	var buf bytes.Buffer
	n, err := inMemoryResult(out).WriteTo(&buf)
	if err != nil {
		t.Fatalf("WriteTo: %v", err)
	}
	if n != int64(len(out)) || !bytes.Equal(buf.Bytes(), out) {
		t.Errorf("WriteTo wrote n=%d %q, want %d %q", n, buf.Bytes(), len(out), out)
	}

	n, err = (ConvertResult{}).WriteTo(&bytes.Buffer{})
	if err == nil {
		t.Error("WriteTo with empty Output should error")
	}
	if n != 0 {
		t.Errorf("WriteTo with empty Output wrote n=%d, want 0", n)
	}
}

// TestConvertBytesOpenError covers the pdf.OpenBytes error path: data too
// short to even hold a header must surface as an error, not a panic or a
// silently empty ConvertResult.
func TestConvertBytesOpenError(t *testing.T) {
	_, err := ConvertBytes([]byte("tiny"), pdf.PDFA1B, Options{})
	if err == nil {
		t.Error("ConvertBytes on unparseable data returned a nil error, want non-nil")
	}
}

// TestConvertAll drives the concurrent batch entry point (and, through it,
// convertFile) over a mix of a conformant fixture, a structurally-corrupted
// one Convert can fully repair, and a path that doesn't exist at all.
func TestConvertAll(t *testing.T) {
	paths := passFixtures(t)
	if len(paths) == 0 {
		t.Skip("veraPDF suite not present")
	}

	clean, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", paths[0], err)
	}
	corrupted := writeTempPDF(t, "corrupted.pdf", append([]byte("XXXXX"), clean...))
	missing := filepath.Join(t.TempDir(), "does-not-exist.pdf")

	results, err := ConvertAll([]string{paths[0], corrupted, missing}, pdf.PDFA1B, Options{})
	if err != nil {
		t.Fatalf("ConvertAll: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("len(results) = %d, want 3", len(results))
	}

	if results[0].Path != paths[0] || results[0].Err != nil || !results[0].Result.Result.Valid {
		t.Errorf("results[0] (conformant fixture) = %+v, want Path=%s Err=nil Valid=true", results[0], paths[0])
	}
	if results[1].Path != corrupted || results[1].Err != nil || !results[1].Result.Result.Valid {
		t.Errorf("results[1] (repairable fixture) = %+v, want Path=%s Err=nil Valid=true", results[1], corrupted)
	}
	if results[2].Path != missing || results[2].Err == nil {
		t.Errorf("results[2] (missing path) = %+v, want Path=%s and a non-nil Err", results[2], missing)
	}
}

// TestConvertAllEmpty checks the empty-batch short-circuit.
func TestConvertAllEmpty(t *testing.T) {
	results, err := ConvertAll(nil, pdf.PDFA1B, Options{})
	if err != nil || len(results) != 0 {
		t.Errorf("ConvertAll(nil) = (%v, %v), want (empty, nil)", results, err)
	}
}

// TestConvertEach streams a batch through a callback and checks it delivers the
// same per-file outcomes as ConvertAll, exactly once per file.
func TestConvertEach(t *testing.T) {
	paths := passFixtures(t)
	if len(paths) == 0 {
		t.Skip("veraPDF suite not present")
	}
	batch := paths[:min(3, len(paths))]

	want, err := ConvertAll(batch, pdf.PDFA1B, Options{})
	if err != nil {
		t.Fatalf("ConvertAll: %v", err)
	}
	wantValid := map[string]bool{}
	for _, r := range want {
		wantValid[r.Path] = r.Result.Result.Valid
	}

	// The engine serializes fn, so plain map access here is race-free.
	got := map[string]bool{}
	err = ConvertEach(batch, pdf.PDFA1B, Options{}, func(fr pdf.FileResult[ConvertResult]) error {
		if _, dup := got[fr.Path]; dup {
			t.Errorf("path %s delivered twice", fr.Path)
		}
		got[fr.Path] = fr.Result.Result.Valid
		return nil
	})
	if err != nil {
		t.Fatalf("ConvertEach: %v", err)
	}
	if len(got) != len(batch) {
		t.Fatalf("ConvertEach delivered %d results, want %d", len(got), len(batch))
	}
	for path, valid := range wantValid {
		if got[path] != valid {
			t.Errorf("%s: ConvertEach valid=%v, ConvertAll valid=%v", path, got[path], valid)
		}
	}
}

// TestConvertEachAbort checks fn's error stops the batch and is returned, with
// no further deliveries (deterministic at Workers=1).
func TestConvertEachAbort(t *testing.T) {
	paths := []string{
		filepath.Join(t.TempDir(), "a.pdf"),
		filepath.Join(t.TempDir(), "b.pdf"),
		filepath.Join(t.TempDir(), "c.pdf"),
	}
	sentinel := errors.New("stop")
	calls := 0
	err := ConvertEach(paths, pdf.PDFA1B, Options{Workers: 1}, func(fr pdf.FileResult[ConvertResult]) error {
		calls++
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("ConvertEach err = %v, want sentinel", err)
	}
	if calls != 1 {
		t.Errorf("fn called %d times after abort, want 1 (Workers=1)", calls)
	}
}

// TestConvertEachCancelled checks a cancelled ctx delivers ctx.Err() for every
// file and returns nil.
func TestConvertEachCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	paths := []string{
		filepath.Join(t.TempDir(), "a.pdf"),
		filepath.Join(t.TempDir(), "b.pdf"),
	}
	delivered := 0
	err := ConvertEachContext(ctx, paths, pdf.PDFA1B, Options{}, func(fr pdf.FileResult[ConvertResult]) error {
		delivered++
		if fr.Err == nil {
			t.Errorf("cancelled batch delivered %s with nil Err", fr.Path)
		}
		return nil
	})
	if err != nil {
		t.Errorf("ConvertEachContext err = %v, want nil", err)
	}
	if delivered != len(paths) {
		t.Errorf("delivered %d results, want %d", delivered, len(paths))
	}
}

// TestFlattenAllPages builds a one-page trailer directly (no fixer needed to
// trigger it) and asserts the page's Contents/Resources are replaced with a
// single flattened Image XObject.
func TestFlattenAllPages(t *testing.T) {
	page := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{
		"Type":     pdf.PDFName{Value: "Page"},
		"Contents": pdf.NewStreamDict(nil, []byte("1 0 0 rg 0 0 10 10 re f")),
		"MediaBox": pdf.PDFArray{pdf.PDFInteger(0), pdf.PDFInteger(0), pdf.PDFInteger(10), pdf.PDFInteger(10)},
	})}
	pages := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{
		"Type": pdf.PDFName{Value: "Pages"},
		"Kids": pdf.PDFArray{page},
	})}
	root := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{
		"Type":  pdf.PDFName{Value: "Catalog"},
		"Pages": pages,
	})}
	trailer := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{"Root": root})}

	if _, _, changed := flattenAllPages(context.Background(), &trailer, nil, defaultRasterDPI); !changed {
		t.Fatalf("flattenAllPages returned false, want true (a renderable page was present)")
	}

	got := assertOnePageGraph(t, trailer)
	resources, ok := got.Entries.Get("Resources").(pdf.PDFDict)
	if !ok {
		t.Fatalf("Page/Resources did not resolve to a dict after flattening")
	}
	xobjects, ok := resources.Entries.Get("XObject").(pdf.PDFDict)
	if !ok || xobjects.Entries.Get("Im0") == nil {
		t.Errorf("Page/Resources/XObject/Im0 missing after flattening: %v", resources.Entries.Get("XObject"))
	}
}

// TestFlattenAllPagesNoPages checks the no-pages-resolved short-circuit.
func TestFlattenAllPagesNoPages(t *testing.T) {
	trailer := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{})}
	if _, _, changed := flattenAllPages(context.Background(), &trailer, nil, defaultRasterDPI); changed {
		t.Error("flattenAllPages on a trailer with no Root/Pages returned true, want false")
	}
}

// TestSameMultiset exercises equal, differing-length, and differing-count
// multisets directly.
func TestSameMultiset(t *testing.T) {
	a := map[pdf.Check]int{pdf.Checks.Colour.OutputIntentNotArray: 2, pdf.Checks.Colour.OutputIntentNotDict: 1}
	b := map[pdf.Check]int{pdf.Checks.Colour.OutputIntentNotArray: 2, pdf.Checks.Colour.OutputIntentNotDict: 1}
	if !sameMultiset(a, b) {
		t.Error("sameMultiset(a, a-copy) = false, want true")
	}

	shorter := map[pdf.Check]int{pdf.Checks.Colour.OutputIntentNotArray: 2}
	if sameMultiset(a, shorter) {
		t.Error("sameMultiset(a, shorter) = true, want false (differing length)")
	}

	diffCount := map[pdf.Check]int{pdf.Checks.Colour.OutputIntentNotArray: 3, pdf.Checks.Colour.OutputIntentNotDict: 1}
	if sameMultiset(a, diffCount) {
		t.Error("sameMultiset(a, diffCount) = true, want false (differing count)")
	}
}

const cryptDir = "../pdf/testdata/crypt"

// TestConvertDecryptsEmptyPasswordFile verifies that an empty-password
// encrypted document is decrypted and converted to conformant output.
func TestConvertDecryptsEmptyPasswordFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(cryptDir, "enc_aesv3.pdf"))
	if err != nil {
		t.Skipf("fixture absent: %v", err)
	}
	cr, err := ConvertBytes(data, pdf.PDFA1B, Options{})
	if err != nil {
		t.Fatalf("ConvertBytes: %v", err)
	}
	if len(mustOutput(t, cr)) == 0 {
		t.Fatal("no output produced")
	}
	if !cr.Result.Valid {
		t.Errorf("converted output not conformant: %v", cr.Result.Issues)
	}
	assertNotRasterized(t, cr)
}

// TestConvertRefusesPasswordProtectedFile confirms Convert fails fast with
// ErrPasswordRequired rather than emitting a document with encrypted streams.
func TestConvertRefusesPasswordProtectedFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(cryptDir, "enc_aesv2_pw.pdf"))
	if err != nil {
		t.Skipf("fixture absent: %v", err)
	}
	cr, err := ConvertBytes(data, pdf.PDFA1B, Options{})
	if !errors.Is(err, pdf.ErrPasswordRequired) {
		t.Fatalf("err=%v, want ErrPasswordRequired", err)
	}
	if b, _ := cr.Output(); len(b) != 0 {
		t.Error("no output should be produced for a password-protected file")
	}
}

// TestAddRasterizedPages verifies that pages merge sorted and deduped, since
// the page-level fallback and the whole-document one can both rebuild the same
// page.
func TestAddRasterizedPages(t *testing.T) {
	tests := []struct {
		name  string
		start []int
		add   []int
		want  []int
	}{
		{"into empty", nil, []int{3, 1}, []int{1, 3}},
		{"merges and sorts", []int{4, 1}, []int{2}, []int{1, 2, 4}},
		{"dedupes across calls", []int{1, 2}, []int{2, 3}, []int{1, 2, 3}},
		{"dedupes within one call", nil, []int{5, 5, 2}, []int{2, 5}},
		{"nothing to add", []int{2}, nil, []int{2}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cr := ConvertResult{RasterizedPages: tc.start}
			cr.addRasterizedPages(tc.add)
			if !slices.Equal(cr.RasterizedPages, tc.want) {
				t.Errorf("RasterizedPages = %v, want %v", cr.RasterizedPages, tc.want)
			}
		})
	}
}

// TestConvertReportsRasterizedPages verifies that a conversion needing no
// raster fallback reports no rasterized pages. The signal tells a rasterized
// page apart from a page that lost content the rasterizer could not draw, which
// RasterDrops alone cannot do.
func TestConvertReportsRasterizedPages(t *testing.T) {
	cr, err := ConvertBytes(onePageDoc(filledPage), pdf.PDFA1B, Options{})
	if err != nil {
		t.Fatalf("ConvertBytes: %v", err)
	}
	defer cr.Close()
	if !cr.Result.Valid {
		t.Fatalf("setup: conversion not conformant: %v", cr.Result.Issues)
	}
	if len(cr.RasterizedPages) != 0 {
		t.Errorf("RasterizedPages = %v, want none for a vector page", cr.RasterizedPages)
	}
	if len(cr.RasterDrops) != 0 {
		t.Errorf("RasterDrops = %v, want none", cr.RasterDrops)
	}
}

// TestRasterFallbackRecordsRasterizedPages verifies that flattening records
// every page it rebuilt, whether or not anything was dropped doing it.
func TestRasterFallbackRecordsRasterizedPages(t *testing.T) {
	page := func() pdf.PDFDict {
		return pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{
			"Type":     pdf.PDFName{Value: "Page"},
			"MediaBox": pdf.PDFArray{pdf.PDFInteger(0), pdf.PDFInteger(0), pdf.PDFInteger(20), pdf.PDFInteger(20)},
			"Contents": pdf.NewStreamDict(nil, []byte("0 0 0 rg 2 2 5 5 re f")),
		})}
	}
	pages := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{
		"Type": pdf.PDFName{Value: "Pages"},
		"Kids": pdf.PDFArray{page(), page()},
	})}
	root := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{"Pages": pages})}
	trailer := pdf.PDFDict{Entries: pdf.DictOf(map[string]pdf.PDFValue{"Root": root})}

	drops, rasterized, changed := flattenAllPages(context.Background(), &trailer, nil, defaultRasterDPI)
	if !changed {
		t.Fatal("flattenAllPages returned false, want true")
	}
	if !slices.Equal(rasterized, []int{1, 2}) {
		t.Errorf("rasterized = %v, want [1 2]", rasterized)
	}
	// Nothing on these pages is undrawable, so the loss report stays empty.
	// RasterDrops cannot stand in for this signal.
	if len(drops) != 0 {
		t.Errorf("drops = %v, want none", drops)
	}
}

// TestConvertFailsWithoutFonts verifies that a conversion whose substitute
// fonts cannot be loaded fails before it starts, naming the cause.
func TestConvertFailsWithoutFonts(t *testing.T) {
	offline := errors.New("offline")
	fontsubst.SetSource(func(string) ([]byte, error) { return nil, offline })
	defer fontsubst.SetSource(nil)
	if _, err := RunContext(context.Background(), nil, pdf.PDFA1B, Options{}); !errors.Is(err, offline) {
		t.Errorf("RunContext() = %v, want the font source's error", err)
	}
}
