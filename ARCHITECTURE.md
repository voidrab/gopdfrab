# Architecture

This document provides a map of the codebase to help you navigate it more easily. If you want to know how to _change_ something, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Overview

```text
open file → parse → resolve object graph → run checks → issues
                                             ↓
                                        pick fixers → apply → re-verify → write
```

Verification involves checking whether a document meets certain PDF/A criteria. Conversion involves extending the verification process to include a repair step, followed by a writer that produces the final output.

The entire project is a single Go module with no dependencies other than `klauspost/compress`. The internal packages contain the implementation, while the root package provides a thin facade over them.

| Package              | What it does                                                                     |
| -------------------- | -------------------------------------------------------------------------------- |
| `internal/pdf`       | Provides the parser, object model, filters, decryption, and check registry.      |
| `internal/content`   | Holds what content-stream readers share: coordinate geometry, graphics state.    |
| `internal/fontprog`  | Parses embedded font programs (TrueType, CFF, Type 1) and their encodings.       |
| `internal/fontedit`  | Rewrites font programs for the converter: subsets, cmaps, width repairs.         |
| `internal/fontsubst` | Bundles the Liberation and Noto fonts substituted for missing ones.              |
| `internal/pdfa`      | Holds each conformance level's rules: limits, allowed sets, switches, identity.  |
| `internal/verify`    | Contains the PDF/A checks.                                                       |
| `internal/raster`    | Renders page content to images, for the raster fallback and the fidelity gate.   |
| `internal/convert`   | Contains the fixers and the fix loop.                                            |
| `internal/zugferd`   | Knows ZUGFeRD and Factur-X: invoice XML, its XMP, the container rules.           |
| `internal/einvoice`  | Reads an invoice's content and judges it against EN 16931 and XRechnung.         |
| `internal/invoicehtml`| Renders an invoice's content as a readable HTML page, in German or English.     |
| `internal/invoiceexport` | Writes an invoice's content as JSON, CSV or a DATEV Buchungsstapel.          |
| `internal/fidelity`  | Compares input and output renders page by page, for the fidelity gate.           |
| `internal/writer`    | Serializes the object graph back into PDF bytes.                                 |
| `internal/arlington` | Contains the Arlington PDF Model tables used by the object-model checks.         |
| `internal/cms`       | Reads and checks the CMS objects, timestamps and OCSP responses of signatures.   |
| `internal/ber`       | Reads BER-encoded ASN.1 values, and rewrites them as DER.                        |
| `internal/pdfgen`    | Generates PDFs for tests and fuzzing.                                            |
| `internal/corpustest`| Lists the conformance corpora for tests: directory, level, profile, flavour.     |

The packages form layers, and imports only point downwards:

```text
convert                                    → zugferd, verify, fidelity, raster, writer, fontedit, content, fontprog, fontsubst, arlington, pdfa, pdf
zugferd                                    → einvoice, verify, pdf
invoicehtml                                → einvoice
invoiceexport                              → einvoice
verify                                     → fontprog, arlington, ber, pdfa, pdf
fidelity                                   → raster, content, pdf
raster                                     → content, fontprog, fontsubst, pdf
fontedit                                   → fontprog
content, fontprog, fontsubst, writer, pdfa → pdf
corpustest                                 → pdf
cms                                        → ber
ber, arlington, pdfgen                     → (nothing internal)
```

`verify` and `raster` never import each other, and nothing below `convert` imports it. A helper that two packages on the same layer both need belongs one layer down, which is how `fontprog` came to exist: the checks and the fixers both parse font programs. Rewriting them is the converter's business alone, so that half sits in `fontedit`, which only `convert` imports. `TestPackageLayering` (`layering_test.go`) fails if an import breaks this.

`gopdfrab.go` at the root defines the public API: `Verify`, `Convert`, and `Open`, together with their `Bytes`, `All`, `Each`, and `Context` variants, as well as `Document` and `Options`. It contains almost no implementation logic; instead, it re-exports types and delegates to the internal packages.

`verify/` is the second public package: the verification half of that API, under the same names and over the same type aliases, for programs that never convert. It imports only `internal/einvoice`, `internal/invoiceexport`, `internal/invoicehtml`, `internal/pdf`, `internal/verify` and `internal/zugferd`, so it never reaches the converter. `TestVerifyPackageIsLight` (`layering_test.go`) fails if any chain of imports from it reaches `convert`, `fidelity`, `fontedit`, `fontsubst`, `raster` or `writer`, and `TestVerifyAPIParity` (`verify_api_test.go`) fails if its API drifts from the root package's verification half. `Limits` is defined there and aliased at the root, so there is one type.

`cmd/gopdfrab` provides the CLI. `wasm/main.go` is the full browser build and `wasm/verify/main.go` the verify-only one, built on `gopdfrab/verify`; both share the JavaScript bridge in `wasm/internal/jsapi`.

## internal/zugferd — electronic invoices

A ZUGFeRD or Factur-X invoice is a PDF/A-3 file with three extra parts: the invoice as Cross Industry Invoice XML, embedded under a fixed name (`factur-x.xml`, `xrechnung.xml`, `zugferd-invoice.xml` or `ZUGFeRD-invoice.xml`); a file specification that lists it in the catalog's `AF` array with an `AFRelationship` of `Alternative`, `Data` or `Source`; and four XMP properties (`DocumentType`, `DocumentFileName`, `Version`, `ConformanceLevel`) in the namespace of the generation, declared by a PDF/A extension schema. `internal/zugferd` knows these parts. Whether the PDF is PDF/A-3 is `internal/verify`'s question. Whether the invoice adds up, under the EN 16931 business rules, is `internal/einvoice`'s, which reads the XML into its business terms and depends on nothing else in the module. It judges them against the EN 16931 rules and code lists, and, for an XRechnung, against KoSIT's rules for the German CIUS. It reads two syntaxes into the same business terms, CII (and ZUGFeRD 1.0) and OASIS UBL 2.1 (`ubl.go`, Invoice and CreditNote, as XRechnung UBL and Peppol BIS use them); UBL is not a syntax ZUGFeRD or Factur-X may carry, so `internal/zugferd` reports a UBL root as an issue, while the plain-XML callers of `einvoice` accept it. The CII-only rules (CII-SR-*, BR-TMP-7, BR-DEX-15) are skipped for UBL, whose code lists are judged on its own element names. The syntax binding rules (CII-SR and CII-DT, UBL-SR, UBL-CR and UBL-DT) are tables generated from the CEN Schematron by `gen_syntax.go` (`syntax_cii_rules.go`, `syntax_ubl_rules.go`); `syntax.go` runs them as a Schematron pattern does, each element judged by the first rule whose context it matches, and `syntax_custom.go` holds the tests that are not plain paths. The Peppol BIS Billing rules KoSIT merges into its XRechnung Schematron are in `peppol.go`, judged on the elements for both syntaxes. The code values sit in `codes.go`, copied from a named release of CEN's validation artefacts, so that updating them is a matter of replacing the lists. Comparing the XML with the text the pages show needs `internal/raster`, so the root package does it, in `Document.VerifyInvoice`, and the `verify` package leaves it out.

A standalone invoice XML needs no PDF: `invoicexml.go` reads one (`ReadXML`) and judges it (`VerifyXML`) with the same `CheckRules` that `Verify` runs on an embedded invoice (a UBL invoice too, whose guideline `ublProfile` maps to a profile, as UBL has no container; `Prepare` still refuses it for embedding), which the root and `verify` packages expose as `ReadInvoiceXML` and `VerifyInvoiceXML`. The root package alone adds `invoice_build.go`, `BuildInvoiceXML` and `CompleteInvoice` over `einvoice.WriteCII` and `Complete`, which write CII from code; `invoice_export.go` exposes `internal/invoiceexport` in both packages. `internal/invoicehtml` turns an invoice's content into a self-contained HTML page (inline CSS, no script, every value escaped) in German or English, behind `RenderInvoiceHTML`; the CLI's `invoice show` and the WebAssembly `gopdfrabRenderInvoice` use it.

`profile.go` holds the standard's tables: flavours, profiles and guideline URNs. `xml.go` reads the root element, the guideline and the invoice number from the XML. `xmp.go` reads the four properties and patches them into a packet by splicing its bytes, as `identifyXMP` does for the PDF/A identification: stale invoice properties and their schema entries come out, and the new schema entry joins the packet's existing `pdfaExtension:schemas` bag. A second bag would be a duplicate property. `rules.go` judges what a document holds as `Issue`s, with stable codes and an error or warning severity. `pdf.go` finds and attaches invoices in the object graph, and `document.go` puts the parts together for the public `Document.Invoice`, `VerifyInvoice` and `ConvertInvoice`.

The converter embeds an invoice once, right after the pre-emptive phase, when `regenerateXMP` has installed the packet the level accepts (`attachInvoice`, `fixups_invoice.go`). It keeps the packet patched in place if `verify.DocumentXMPConforms` still accepts it, and otherwise patches a freshly built one. The fix loop then verifies the result like the rest of the document. The file specification is given an object reference of its own, so that the name tree and the `AF` array share one indirect object rather than each holding a copy, which would leave the copy in the name tree unassociated.

## internal/invoiceexport — invoice data for bookkeeping

`internal/invoiceexport` turns an `einvoice.Content` into what bookkeeping takes, and imports nothing but `internal/einvoice`. `JSON` (`json.go`) writes one invoice in a fixed camelCase schema, its Go form being the `Invoice` type, with every amount as the string the XML had. `CSV` (`csv.go`) writes a row per invoice or per line, German Excel style by default. `DATEV` (`datev.go`) writes an EXTF Buchungsstapel of incoming invoices, one booking per VAT category and rate, in Windows-1252 (`cp1252.go`). Account numbers and BU keys are options with SKR03 defaults, and reverse charge or intra-community invoices are refused unless a BU key is given for them. The testdata holds the expected output; `go test ./internal/invoiceexport -update` rewrites it.

## internal/pdf — the parser and object model

This is the bottom layer of the stack. Nothing above it interacts directly with raw bytes.

- `lexer.go`, `tokens.go`, and `cursor.go` handle tokenization.
- `parser.go`, `document.go`, and `resolver.go` parse objects and build the cross-reference. `xrefstream.go` and `objstm.go` handle the compressed forms.
- `types.go`, `values.go`, and `dict.go` define the object model, including `PDFDict`, `PDFName`, `PDFRef`, and related types. A PDF null is represented as Go `nil` throughout.
- `stream.go`, `filters.go`, and the individual codec files—`lzw.go`, `ccitt.go`, `runlength.go`, and `predictor.go`—handle stream processing and decoding.
- `crypt.go` implements the standard security handler, including RC4 and AES. Decryption takes place in one location, so code further up the stack does not need to know whether a file was encrypted.
- `mmap_unix.go` and `mmap_other.go` provide memory mapping. Files are never read entirely into the heap, allowing the system to handle arbitrarily large PDFs.
- `limits.go` and `footprint.go` manage resource limits and track how much memory a document is using.
- `colorspace.go`, `content.go`, `pdffunc.go`, `pdffunc_ps.go`, and `xmp.go` read the structures required by the checks.
- `errors.go`, `results.go`, and `json.go` define `PDFError`, `Result`, and their JSON representations.

## internal/pdf/checks_catalog.go — the check registry

Every rule enforced by gopdfrab is registered in this registry as a `Check` containing:

- a `name`, such as `"OptionalContent"`;
- a `description`, which is shown to the user when the corresponding check fails;
- a `clause` and `subclause`, identifying the relevant PDF/A-1 clause and the sub-rule within it;
- its `parts`, the conformance levels it is a rule of, so `ClauseIn(level)` can say which clause it enforces under a level, or that it is none of that level's; and
- an `id`, written out at registration and pinned by a test, so adding a check never renumbers the others.

There are 207 checks, organized into 11 groups: `Structure`, `Colour`, `Image`, `Transparency`, `Font`, `LogicalStructure`, `Annotation`, `Action`, `Metadata`, `Form`, and `ObjectModel`. `pdf.Checks` is the registry value, so a check can be referenced as `pdf.Checks.Structure.OptionalContent`.

A `Profile` as found in `profile.go` contains a conformance level and a set of enabled check IDs, allowing a caller to verify a document against all checks, some checks, or only the object model.

## internal/pdfa — what each level permits

`pdfa.For(level)` returns a level's `Spec`: its architectural limits, the rendering intents, actions, annotation subtypes, blend modes and font file subtypes it allows or forbids, whether it permits transparency, optional content, cross-reference streams and embedded files, the newest ICC version it takes, the OutputIntent subtype and XMP identity a conforming file declares, and the PDF version whose object model applies. A level with no spec is one nothing can be verified against.

verify and convert both read the spec, so a check and the fixer that repairs it cannot disagree on a level's rules. verify reaches it through `ValidationContext.Spec`; a convert run binds it into every fixer that reads one (the `levelBound` capability) and passes it to the pre-emptive fixups, which skip PDF/A-only repairs for a plain-PDF level. `For` returns a copy, and the `Names` sets inside are read-only, so no caller can change a level's rules for another.

The reader states what it saw in a file's structure as neutral `pdf.Diagnostic` values (a malformed object frame, a cross-reference stream, an object degraded to null) and reports no checks itself. `Spec.Issue` decides which check a diagnostic raises under the level, if any, so a level that permits cross-reference streams raises nothing for one.

## internal/cms and signatures.go — digital signatures

`signatures.go` at the root finds the signed signature fields (in the form's field tree, on the pages' widgets, and a certification signature in the catalog's `/Perms`) and checks each: the byte range must leave out exactly the hex string of the signature value, the bytes it covers are hashed straight from the file, and `internal/cms` checks the CMS signature over them. The chain is verified with `crypto/x509`, at the time of a timestamp by a trusted authority, else at the signer's claimed time. Revocation is checked only against the CRLs and OCSP responses the file carries. Changes after signing are judged by comparing the document with the revision the signature signs, which `pdf.Reader.Prefix` opens as a reader of its own: each object a later revision adds or replaces (`pdf.Reader.ObjectsFrom`, objects in object streams included) must hold what it held before. The catalog, the form and the pages may differ only in the fields and widgets of later signatures that verify, and only in objects those signatures sign; the document security store, the metadata, the document information and cross-reference and object streams may differ freely. Anything else, such as a rewritten page, content stream or page tree node, marks the signature modified. A timestamp's time is relied on only when its authority chains to a trusted root.

`internal/cms` reads BER by rewriting it as DER for `encoding/asn1`, with `internal/ber`, its only internal import. `internal/verify` uses `internal/ber` alone, for the PDF/A signature checks, so the verify-only binaries and wasm module carry no `crypto/x509`. The `cmstest` package under `internal/cms` builds certificates, signatures, timestamps and revocation data for tests.

## internal/verify — the checks

`verifier.go` contains the entry point and defines the order in which verification proceeds. `verifyPdfA1bParts` resolves the object graph once, builds a page index, and then runs each family of checks against that shared graph. Its results are divided into three categories:

- **PreStructural** — byte-level checks on the file header, trailer, and cross-reference table.
- **Graph** — checks that depend on the resolved objects.
- **PostStructural** — checks concerning object framing and the parser's own diagnostics.

This separation supports conversion: after a fix pass, the graph portion can be replayed without rereading the file.

`ValidationContext` (`context.go`) is the context to which checks report their findings. `ctx.Report(check, object, message)` records an issue, and `ctx.Spec` holds the rules of the level being verified. The context also contains the results of a content-usage scan, including which XObjects are reachable and which glyphs are actually drawn. This allows checks to ignore content that the document never displays.

The check files generally follow these groups. To find where a particular check is reported, search for its name—for example, `pdf.Checks.Colour.DeviceColourSpaceUsage`. The overall structure is as follows:

| Group                                  | Reported from                                        |
| -------------------------------------- | ---------------------------------------------------- |
| Structure                              | `verifier.go`, with a few checks in most other files |
| Colour                                 | `checks_colour.go`                                   |
| Image                                  | `checks_content.go`                                  |
| Font                                   | `checks_font.go`, `checks_font_program.go`           |
| Metadata                               | `checks_xmp.go`                                      |
| Annotation, Action, Form, Transparency | `checks_dict.go`                                     |
| ObjectModel                            | `checks_objectmodel.go`                              |

`LogicalStructure` is the exception. All five of its checks apply only to PDF/A-1**a**, so none of them are reported under the 1b profile. They are nevertheless registered and selectable, which is why `AllChecks()` returns 207 checks, while the README's table of ten groups contains 202.

The font checks in `checks_font_program.go` do not parse font programs themselves; they call `internal/fontprog`, described below.

## internal/fontprog and internal/fontsubst — fonts

`internal/fontprog` reads the font programs embedded in a PDF. `sfnt.go` reads TrueType tables and cmaps, `cff.go` reads CFF programs (including advance widths for the 6.3.6 width check), `type1.go` decrypts and reads Type 1 programs, `cmap.go` tokenizes CMaps, `encoding.go` holds the glyph-name and encoding tables, and `subset.go` reads glyph records. The verifier uses it to check subsets and widths. The converter's rewrites live in `internal/fontedit`: `subset.go` subsets TrueType programs and promotes empty glyphs, `truetype_cmaps.go` adds a Windows Unicode cmap, `type1_inline.go` inlines Type 1 width subroutines, and `cff_width_defaults.go` rounds fractional CFF width defaults. `sfnt.go` there writes the sfnt container (`PackSfnt`) and format-4 cmaps; `fontprog` writes nothing. Every parser is defensive: malformed input yields `ok=false` or a zero value, never a panic.

`internal/fontsubst` embeds the fonts gopdfrab substitutes for fonts a document needs but does not embed: the Liberation Sans, Serif, and Mono families, plus two Noto symbol faces. The fonts are stored gzip-compressed, which saves about 2.8 MB in every binary, and each is inflated on first use and kept for the life of the process, so a program that never substitutes a font never inflates one. `Pick` chooses a face from a font descriptor's flags and name. The converter embeds the chosen face, and the rasterizer draws with it. Licences for the bundled files are listed in `NOTICE`.

## internal/convert — fixers and the fix loop

`convert.go`'s `RunContext` implements the conversion loop:

1. Apply pre-emptive fixups—repairs that must be made before the first verification.
2. Verify the in-memory object graph.
3. If the document is valid, stop.
4. If the set of violations is identical to that of the previous iteration, stop because no further progress is being made.
5. For each violation, find the registered fixer and apply it.
6. Return to step 2, subject to the iteration limit.
7. Serialize the result and verify the output bytes.

`convert_fixers.go` defines the fixer contract. A `Fixer` provides `Applies(check) bool` and `Fix(trailer, issues) (changed, error)`, and registers itself through `registerFixer`. Each check can have at most one fixer.

Two optional capabilities improve performance. A `batchDictFixer` performs edits on a per-dictionary basis, with all such fixers sharing a single graph traversal per pass. A `targetedFixer` can jump directly to the objects named by its issues instead of traversing the graph. `convert_fixpass.go` coordinates both approaches.

The fixers themselves are defined in `fixups_*.go` files, named according to what they repair—for example, `fixups_colour.go`, `fixups_font.go`, `fixups_xmp.go`, and `fixups_annot.go`. Each fixer must be idempotent because the loop may invoke it more than once.

When content cannot be made conformant by any other means, the converter renders it with `internal/raster` and embeds the resulting image in its place (`raster_fallback.go`). Rasterization is lossy, so a conversion reports how much of the output was produced that way.

A conversion changes only what its level's `Spec` makes it change, because fixers respond to the checks that level reports. Under PDF/A-2 this keeps transparency, optional content and valid existing metadata. An existing XMP packet is patched to the level's identification and kept if it passes (`fixups_xmp_keep.go`), and an embedded PDF that fails is converted in turn, under limits on nesting and decoded size, rather than removed (`convertEmbedded`).

`internal/fidelity` guards against the opposite failure mode: producing a perfectly conformant but blank page. It renders both the input and output and compares them to ensure that the conversion has not lost the page's visual content.

`convert.go` holds the entry points and the `run` struct that carries one conversion through the loop, the raster backstop and the final serialize-and-verify. `result.go` holds `ConvertResult` and its output methods, and `batch.go` the batch engine behind `ConvertAll` and `ConvertEach`.

`spill.go` keeps large output in a temporary file rather than the heap.

## internal/raster — the renderer

The rasterizer is the converter's last resort and the fidelity gate's eyes. It is a full renderer because it must reproduce the visual appearance of the original page. `raster.go` runs the content-stream operator loop and graphics state; `path.go` fills and strokes; `image.go` and `inline.go` decode and composite images; `shading.go`, `shading_mesh.go`, and `pattern.go` paint shadings and shading patterns; `glyph.go` turns TrueType, CFF, and Type 1 outlines into paths; `type3.go` runs Type 3 glyph procedures; and `geom.go` holds the `Matrix` and `Point` types.

`effects.go` applies blend modes and ExtGState soft masks by painting each operation onto a layer and compositing the layer, with a per-render budget on the pixels this may cost.

What it cannot draw it does not guess at. Every render returns a list of the operators and resources it dropped, so the converter can report the loss.

## internal/writer

`writer.go` serializes the object graph back into PDF bytes. It assigns object numbers, writes the cross-reference table, and keeps the output deterministic. `content_writer.go` handles the serialization of content streams.

## internal/arlington

`model-1.4.bin` and `model-1.7.bin` contain the generated Arlington PDF Model, one per PDF version. For every object type that version of ISO 32000 defines, a model specifies which keys are required, which types those keys may contain, and which keys later versions added. `ModelFor` selects a model by version; a level's spec names the version its checks use (`pdfa.Spec.ModelVersion`, 1.4 for PDF/A-1b).

This model drives the `ObjectModel` check group, which asks whether the document is structurally valid PDF at all. `gen.go -version <v>` builds a model from the vendored TSVs under `testdata/tsv/<v>` and writes it with `EncodeModel` (`model.go`); `go generate ./internal/arlington/...` regenerates both, and `TestGeneratorIdempotent` fails when a checked-in file is stale. The package embeds the files and decodes each on its first lookup (`Model.Types`, `Model.Type`, `Model.SelfIdentified`; the package-level functions of the same names read the 1.4 model). It used to be a Go map literal, which compiled into a single initialisation function of about 680 KB that every binary carried and ran at startup; as data the 1.4 model is 17.5 KB and the 1.7 model 34 KB.

## Tests

Tests are located alongside the code. There are three corpora under `tests/`, ranging from the Isartor and veraPDF suites to a collection of 1,585 real-world documents. [CONTRIBUTING.md](CONTRIBUTING.md) describes these corpora and explains how to work with them. Every test that walks the conformance corpora reads them from `corpustest.All`, one row per corpus with the level, profiles and veraPDF flavour it is checked against.
