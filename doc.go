// Package gopdfrab verifies and converts PDF files for PDF/A-1b and PDF/A-2b
// conformance.
//
// PDF/A-1b (ISO 19005-1 Level B) and PDF/A-2b (ISO 19005-2 Level B) are the
// archival PDF profiles that keep a document reproducible over time: fonts
// are embedded, colour is unambiguous, encryption and external dependencies
// are forbidden, and XMP metadata describes the file. gopdfrab both checks a
// file against either standard and rewrites a non-conformant file to meet it.
//
// # Verifying
//
// Verify reports whether a file conforms and, if not, why. Each violation is a
// [PDFError] naming the [Check] that failed and the ISO clause behind it; a
// [Result] collects them alongside an overall Valid verdict.
//
//	res, err := gopdfrab.Verify("in.pdf", gopdfrab.PDFA1B)
//	if err != nil {
//		// the file could not be opened or parsed
//	}
//	fmt.Println(res.Valid, len(res.Issues))
//
// VerifyBytes verifies in-memory data and VerifyAll a batch of files; each has a
// ...Context variant taking a context.Context and an [Options] value.
//
// A program that only verifies can import gopdfrab/verify instead: the same
// verification API over the same types, without compiling or linking any of
// the conversion code below.
//
// # Converting
//
// Convert produces a best-effort PDF/A rewrite: it applies pre-emptive
// fixups, then loops verify-and-fix, and rasterizes a page only as a last
// resort. It always returns its best attempt, even if some violations remain, as
// a [ConvertResult] carrying the output, the final verify [Result], and any
// residual issues. ConvertEach streams a large batch through a callback so every
// output need not stay resident at once.
//
// A large output spills to a temp file rather than staying resident in the heap,
// so read it with [ConvertResult.Output], stream it with WriteTo or Save, and
// call [ConvertResult.Close] when done to release the backing. Close is your
// responsibility for results from Convert and ConvertAll; ConvertEach closes each
// result after its callback returns.
//
// # Profiles
//
// A [Profile] is the set of checks a Verify or Convert applies. [PDFA1B] is the
// full PDF/A-1b profile, [Legacy1B] the stricter one matching the original
// Isartor suite, [PDFA2B] the full PDF/A-2b profile, [PDFA3B] the full PDF/A-3b profile, and [PDF] runs only the
// generic ISO 32000 object-model checks.
// Profiles are immutable — AddCheck, RemoveCheck and Clear each return a clone
// — so a caller can narrow the rule set without disturbing the shared defaults.
// [NewProfile] starts from an empty one. The [Checks] registry names every
// selectable check.
//
// # Signatures
//
// [Document.Signatures] reads a document's signed signature fields and checks
// each one offline, against trusted roots that default to the system's. A
// [Signature] gives its [SignatureStatus], the [SignatureCheck] values behind
// it, the signer's certificate chain and where its fields show on the pages.
//
// # Options, limits, and cancellation
//
// The two-argument entry points cover the common case; the ...Context forms add
// cancellation and an [Options] value (password, raster DPI, iteration bound,
// batch worker count, and an optional fidelity check). [SetLimits] configures
// process-wide resource caps: [Limits.MaxDecodedStreamBytes] bounds a single
// stream's decoded output, and [Limits.MaxResidentBytes] bounds what one open
// document keeps in the caches it could rebuild. The first is a safety limit
// and exceeding it is reported as a violation; the second is a speed/memory
// dial that never changes a verdict, worth lowering when converting large
// documents in parallel.
//
// # Concurrency
//
// A [Document] holds parser caches and is not safe for concurrent use; open one
// per goroutine. Everything else is:
//
//   - The package-level [Verify], [Convert] and their variants each open their
//     own document, so any number of goroutines may call them at once.
//   - A [Profile] is immutable (AddCheck, RemoveCheck and Clear clone), so one
//     profile may be shared by concurrent calls. An [Options] value is likewise
//     only read.
//   - A [Result] is immutable once returned. A [ConvertResult] may be read
//     (Output, WriteTo, Save) from several goroutines, but its Close must not
//     run concurrently with those reads.
//   - [SetLimits] and [CurrentLimits] are safe from any goroutine; a change
//     applies to the next stream decoded, not to work already in flight.
//
// The batch helpers VerifyAll, ConvertAll and ConvertEach are internally
// concurrent and meant to be called once from a single goroutine; ConvertEach
// invokes its callback serially.
//
// # Platform support
//
// On unix (Linux, macOS, the BSDs) Open memory-maps the file, so verification
// and conversion stay bounded in resident memory and handle files larger than
// RAM. Windows has no memory mapping here and falls back to an incremental
// seek/ReadAt read path: it produces byte-for-byte identical results (verified
// against the mmap path over both conformance corpora), but does not offer the
// larger-than-RAM guarantee. On js/wasm only the *Bytes entry points apply.
//
// # More
//
// Guides, the CLI reference and a PDF/A error reference are at
// https://gopdfrab.voidrab.com. The same engine, compiled to WebAssembly,
// converts and validates files in the browser without uploading them:
// https://gopdfrab.voidrab.com/convert.
package gopdfrab
