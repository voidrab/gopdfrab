# Changelog

All notable changes to gopdfrab are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html) from 1.0.

## Versioning and stability

The stability guarantee covers the public packages only:
`github.com/voidrab/gopdfrab` and, from 1.3.0, `github.com/voidrab/gopdfrab/verify`.
Everything under `internal/` may change in any release.

- A **breaking change** needs a consumer to edit their code to keep compiling,
  or alters documented behavior of a public symbol. It happens only in a major
  version.
- **Additions** are minor releases; **fixes** that leave the public surface
  alone are patch releases. A more correct verdict is a fix.
- A symbol slated for removal is marked `// Deprecated:`, kept for at least one
  minor release, and removed no earlier than the next major version.

## [Unreleased]

### Added

- [pre-commit](https://pre-commit.com) hooks: `gopdfrab-verify` checks staged
  PDFs against a PDF/A profile, and `gopdfrab-invoice` checks staged
  e-invoices.
- The npm package verifies, creates, renders and exports e-invoices:
  `verifyInvoice`, `verifyInvoiceXML`, `convertInvoice`, `extractInvoice`,
  `renderInvoice` and `exportInvoice`. `npx gopdfrab invoice` has `verify`,
  `extract`, `embed`, `show` and `export`.
- The WebAssembly builds register `gopdfrabExtractInvoice(bytes)`, which returns
  the embedded invoice file as it is.
- The npm package accepts the `pdfa3b` profile, in the API and in the
  `gopdfrab` command.

### Changed

- Updated `klauspost/compress` to 1.20.2; the minimum Go version is now 1.25.
- The npm package is published through npm's trusted publishing instead of an
  access token. 1.11.0 is the first version on the npm registry.

## [1.11.0] - 2026-12-16

### Added

- The GitHub Action gains a `mode` input. With `mode: invoice` it runs
  `gopdfrab invoice verify` and checks each file as a ZUGFeRD or Factur-X
  e-invoice against PDF/A-3b, the invoice container rules, EN 16931 and the
  XRechnung rules, with an annotation per failing invoice that names its
  first error and a job summary. It needs gopdfrab 1.10.0 or later. The
  default, `pdfa`, keeps the existing behavior.
- Standalone invoice XML. `ReadInvoiceXML` reads the business content of a
  Cross Industry Invoice or a UBL 2.1 Invoice or CreditNote without a PDF, and
  `VerifyInvoiceXML` and `VerifyInvoiceXMLContext` judge it by the EN 16931
  rules, and for an XRechnung the KoSIT rules, that `VerifyInvoice` applies to
  an embedded invoice. The content is an `InvoiceData`, with `InvoiceParty`,
  `InvoiceLine`, `InvoiceVATBreakdown`, `InvoiceTotals` and the other
  `Invoice` types, and the verdict an `InvoiceXMLResult`. All of it is in the
  `verify` package too.
- UBL 2.1 invoices and credit notes, XRechnung UBL and Peppol BIS Billing 3.0,
  are read and judged by the same rules as CII when the specification
  identifier is EN 16931's, Peppol's or XRechnung's. `InvoiceSyntaxUBL` names
  the syntax. A UBL invoice cannot be embedded in a PDF, because ZUGFeRD and
  Factur-X require CII.
- The syntax binding rules of EN 16931 from CEN's validation artefacts
  1.3.17: the CII-SR and CII-DT rules for a Cross Industry Invoice and the
  UBL-SR, UBL-CR and UBL-DT rules for UBL, with the severities of KoSIT's
  validator configuration for an XRechnung. A Factur-X EXTENDED invoice keeps
  the five CII-SR rules it was judged by before. The message of a syntax rule
  names the element it is about.
- The Peppol BIS Billing 3.0 rules that KoSIT merges into its XRechnung
  Schematron: PEPPOL-EN16931-R001, R005, R008, R010, R020, R040 to R044,
  R046, R053 to R055, R061, R101, R110, R111, R120, R121 and R130, with
  KoSIT's changes, for every XRechnung in CII or UBL. An XRechnung now needs
  the business process (BT-23) and the electronic addresses of seller and
  buyer, and has no empty elements.
- `InvoiceData.Process` holds the business process (BT-23).
  `BuildInvoiceXML` writes it, and for an XRechnung without one it writes
  Peppol's `urn:fdc:peppol.eu:2017:poacc:billing:01:1.0`, as KoSIT's
  validator requires one.
- `RenderInvoiceHTML` renders an invoice as a self-contained HTML page in
  German or English, with no script and every value escaped.
- Invoice export. `InvoiceJSON`, `WriteInvoiceCSV` and `WriteInvoiceDATEV`
  write the content of invoices as JSON, as CSV that German Excel opens, and as
  a DATEV Buchungsstapel, with `InvoiceCSVOptions`, `InvoiceDATEVOptions` and
  `ErrInvoiceBUKeyRequired`. CSV text that a spreadsheet would run as a
  formula gets a leading apostrophe. The DATEV accounts and BU keys are
  defaults to be confirmed with the tax advisor, and the layout should be
  test-imported into the DATEV software.
- An invoice builder. `BuildInvoiceXML` writes an `InvoiceData` as CII XML for
  the guidelines `InvoiceGuidelineEN16931`, `InvoiceGuidelineXRechnung`,
  `InvoiceGuidelineFacturXBasic` and `InvoiceGuidelineFacturXExtended`,
  `CompleteInvoice` fills the amounts that follow from the others, and
  `NewInvoiceAmount` and `NewInvoiceDate` make amounts and dates.
- `gopdfrab invoice verify` takes XML files, CII and UBL, as well as PDFs; a
  directory walk includes the `.xml` files whose root element is an invoice's.
  `gopdfrab invoice show` writes the readable HTML page of a PDF's or an XML's
  invoice, with `--lang`. `gopdfrab invoice export` writes JSON, CSV or DATEV,
  with `--format`, `--lines`, `--decimal-point`, `--separator`, `--consultant`,
  `--client`, `--fiscal-year-start`, `--creditor-account`,
  `--expense-account` and `--bu-key`.
- WebAssembly: `gopdfrabVerifyInvoiceXML`, `gopdfrabRenderInvoice` and
  `gopdfrabExportInvoice` in both builds. The export gives JSON or CSV; DATEV
  is left to the Go API and the command line.

## [1.10.0] - 2026-12-12

### Added

- EN 16931 business rules. `VerifyInvoice` judges the content of a
  ZUGFeRD 2 or Factur-X invoice of the BASIC, EN 16931, EXTENDED or
  XRECHNUNG profile against the core rules, the calculation rules (BR-CO),
  the decimal rules (BR-DEC) and the rules of the VAT categories S, Z, E, AE,
  K, G, O, L and M, following the CEN Schematron. The findings are in
  `InvoiceResult.Rules`, coded by rule identifier, and
  `InvoiceResult.RulesChecked` says whether the rules applied. A fatal rule
  makes `Valid` false. The checks are written in Go and add no dependency.
- EN 16931 code lists. The rules include the code-list checks (BR-CL-01 to
  BR-CL-26) with the values of CEN's validation artefacts 1.3.17, the rules
  that need the invoicing period, payment terms, payee, deliver-to address,
  additional documents and item attributes (such as BR-17, BR-29, BR-30,
  BR-51 to BR-57, BR-62 to BR-65, BR-B, BR-IC-11 and BR-IC-12), and
  CII-SR-452, 453, 454, 465 and 466.
- XRechnung rules. For an invoice whose guideline is XRechnung 3.0, the rules
  of the German CIUS from KoSIT's XRechnung Schematron 2.6.0 apply too: the
  BR-DE and BR-TMP rules, the BR-DEX rules for the extension and the
  BR-DE-CVD rules for clean vehicles, with the severities of KoSIT's
  validator configuration.
- Comparison of the XML with the visible invoice. `VerifyInvoice` in the
  `gopdfrab` package looks for the invoice number, the dates, the totals,
  the amount due, the payee's IBAN and the seller's VAT identifier in the
  text of the pages, and reports in `InvoiceResult.Visible` which ones the
  PDF does not show. This does not affect `Valid`.
- `gopdfrab invoice verify` prints the rules broken and the values the PDF
  does not show, and its JSON gains `rules`, `rulesChecked` and `visible`.
  The WebAssembly invoice verdict gains the same fields; `visible` comes
  from the full build only.
- The WebAssembly builds handle electronic invoices. Both register
  `gopdfrabVerifyInvoice(bytes)`, which returns the invoice verdict, the
  PDF/A-3b issues and the invoice found with its XML; the full build also
  registers `gopdfrabConvertInvoice(pdf, xml)`, which returns the converted
  invoice with the same fields as `gopdfrabConvert` and the output's invoice
  verdict. The npm package does not wrap them yet.

## [1.9.0] - 2026-12-10

### Added

- ZUGFeRD and Factur-X electronic invoices. `Document.Invoice` reads the
  embedded invoice out of a PDF; `VerifyInvoice` (with `Context`, `Bytes`
  and `BytesContext` forms, also in `gopdfrab/verify`) judges a document
  against PDF/A-3b and the invoice container rules: embedded file name,
  MIME type, `AFRelationship`, association, XML root and guideline, and the
  XMP properties with their extension schema. Each finding is an
  `InvoiceIssue` with a stable code. `ConvertInvoice` turns any PDF and a CII
  invoice into a PDF/A-3b invoice, filling the file name, relationship and
  metadata from the XML's guideline. ZUGFeRD 1.0, 2.0 and Factur-X /
  ZUGFeRD 2.1 and later (with the XRECHNUNG profile) are read; new invoices
  are written in the generation of their XML. The CLI's `invoice` command
  verifies, extracts and embeds. The invoice's content is not checked
  against the EN 16931 business rules.

- A test corpus of official FeRD ZUGFeRD 2.5.2 samples (MINIMUM, BASIC,
  EN 16931), fetched by `scripts/fetch-zugferd-samples.sh` and pinned by hash
  in `tests/zugferd/manifest.json`. Each is held to its recorded verdict and
  must come out of `ConvertInvoice` valid; the repaired files also pass
  Mustang. CI fetches them on the Linux build, so the test runs there.

- PDF/A-3b verification and conversion: the `A3B` level and `PDFA3B` profile
  (also in `gopdfrab/verify`, and `--profile pdfa3b`), passing the veraPDF
  PDF/A-3b suite. Three checks enforce the PDF/A-3 embedded-file rules,
  `EmbeddedFileMIMEType`, `EmbeddedFileAFRelationship` and
  `EmbeddedFileNotAssociated`; `EmbeddedFileNotPDFA` is now a PDF/A-2b rule
  only, so under PDF/A-3b an embedded file may be of any format and is not
  decoded or verified. Converting to PDF/A-3b keeps embedded files as they are
  and adds a missing MIME type (from the file name, else
  `application/octet-stream`), an `AFRelationship` of `Unspecified`, and an
  entry in the catalog's `AF` array.

### Fixed

- The image of a soft mask and the thumbnail of a file specification are no
  longer reported as using a device colour space without an output intent
  (6.2.4.3), matching veraPDF.

### Changed

- A release now tells the website, which rebuilds its browser validator and
  drafts the release post in a pull request, instead of waiting for the site's
  daily check. npm publishes only after the GitHub release exists, and a
  re-run skips a version that is already on npm. The READMEs point at
  `voidrab/pdfa-action@v1`, so they no longer go stale with each release.

## [1.8.1] - 2026-12-08

### Fixed

- The 1.8.0 release did not publish the Homebrew cask, the Scoop manifest or
  the Marketplace copy of the GitHub Action: the release configuration used a
  template function that GoReleaser does not offer for repository tokens.
  1.8.1 publishes all three. The library and the CLI are unchanged.
- The GitHub Action failed on Windows runners once a release had archives:
  `sha256sum` escapes a path with backslashes, so every checksum looked
  wrong. It now hashes the archive from standard input.

## [1.8.0] - 2026-12-08

### Added

- Release automation: a version tag now publishes CLI archives for Linux,
  macOS and Windows (amd64 and arm64) with checksums, a Homebrew cask, a Scoop
  manifest and a container image at `ghcr.io/voidrab/gopdfrab`
  (`.goreleaser.yaml`, `.github/workflows/release.yml`; see `RELEASING.md`).
- An npm package that wraps the WebAssembly builds with a typed
  `verify`/`convert` API for browsers and Node.js, and a `gopdfrab` command
  (`npm/`). It is not published to the npm registry yet.
- A GitHub Action that verifies PDFs in CI with annotations and a job summary
  (`action/`).

## [1.7.0] - 2026-12-03

### Added

- `Document.Signatures` reads a document's signed signature fields and checks
  each one offline: that the signed bytes are unchanged, that the signature
  verifies, that the signer's certificate chains to a trusted root
  (`SignatureOptions.Roots`, the system's by default, then
  `SignatureOptions.ExtraRoots`, such as a trusted list's authorities) and was
  valid and fit to sign when it signed, its RFC 3161 timestamp, revocation
  against the CRLs and OCSP responses the document carries, and what was
  changed after signing. A `Signature` gives its `SignatureStatus`, the
  `SignatureCheck`s behind it, the signer's certificate chain, its time and
  where its fields show on the pages.

### Fixed

- An object that an incremental update moved into an object stream is read as
  the update wrote it. The reader took the older revision's copy when that
  revision used a classic cross-reference table.
- `Page.Render` draws an OpenType CFF font program that a writer stored under
  /FontFile2, where a TrueType one belongs. Read as TrueType it has no glyph
  outlines, and every glyph of the font came out blank.
- A CFF font program's Top DICT is read only after it is parsed. With
  compilers that read it first, such as TinyGo, every CFF font failed to load
  and a substitute was drawn instead.
- Integers are held in 64 bits on every platform. Where `int` is 32 bits wide,
  as in TinyGo's WebAssembly builds, an integer past ±2^31 did not fit and
  escaped the implementation-limit checks.

## [1.6.0] - 2026-11-17

### Added

- The `gopdfrab_nofonts` build tag leaves the bundled substitute fonts (about
  3.1 MB) out of the binary. `SetFontSource` supplies them instead,
  `FontFiles` lists the files a source serves, and `PreloadFonts` fetches them
  all. A render leaves out glyphs whose font cannot be loaded; a conversion
  fails.
- `Page.Render` draws annotations through their normal appearance streams,
  skipping hidden, NoView, popup and switched-off optional content ones.

### Fixed

- Verify no longer rejects a value of a multi-type key, such as an integer
  /LineHeight, against the enumerated values of its other types.
- Convert removes a /Lang that is not a language tag and, from PDF/A-2, wraps
  kept object XMP in xpacket processing instructions.

## [1.5.2] - 2026-11-15

### Changed

- Opening a large document for viewing is much faster: `Document.Pages`,
  `Document.Page`, `Document.Metadata` and the other document helpers read
  only what they return, and objects in object streams are parsed on first
  use. On a 560-page tagged book, `Document.Pages` went from 0.71 s to 0.06 s.

### Fixed

- A damaged object outside the parts a call reads no longer makes it fail.

## [1.5.1] - 2026-11-15

### Changed

- The bundled substitute fonts are stored gzip-compressed and inflated on
  first use, making every binary about 2.8 MB smaller.

## [1.5.0] - 2026-11-15

### Added

- A page API for viewers: `Document.Pages` and `Document.Page`, and a `Page`
  with `Size`, `Rotation` and `Render` (`RenderOptions.Scale` and `Region`).
  `ErrPageRange` reports an index outside the document.
- `Page.Glyphs` and `Page.Links` give characters and links with their `Rect`s
  on the displayed page.

### Changed

- The renderer anti-aliases, strokes with caps, joins, miters and dashes,
  filters scaled images, and draws all text render modes and tiling and
  uncoloured patterns. Conversion's raster fallback and fidelity checks use it.
- Rendering is faster and leaner: images, pyramids and glyph outlines are
  cached between renders, and a render stops soon after its context is done.

### Fixed

- CFF and Type 1 outlines honour the FontMatrix, and CID-keyed CFF glyphs are
  found through the charset.
- On Windows, a file open in a `Reader` can be renamed or deleted, and
  `ConvertResult.Save` can write over it.

## [1.4.0] - 2026-11-09

### Added

- PDF/A-2b: the `A2B` level and `PDFA2B` profile (also in `gopdfrab/verify`,
  and `--profile pdfa2b`). A converted file declares PDF 1.7.
- `PDFError.Level`, `PDFError.Clause` and `Check.DescriptionIn`; issues and
  summaries are numbered by the clause of their level.
- Forty-five checks for rules only PDF/A-2 sets, across every check group,
  with metadata checked on an RDF model of the XMP and embedded files required
  to conform themselves.

### Changed

- The raster fallback draws blend modes and soft masks, and reports work-limit
  stops in `RasterDrops`.
- PDF/A-2b conversion converts embedded PDFs and removes non-conforming
  embedded files. Signatures are removed at every level. Both are reported in
  `LostObjects`.

### Fixed

- A font no fixer could embed rasterized every page, not only those showing it.
- Font, overprint, annotation and action checks and repairs, the newest
  revision of an incremental update, and several smaller parsing and XMP
  defects.

## [1.3.0] - 2026-10-31

### Added

- `github.com/voidrab/gopdfrab/verify`: the verification API alone, without
  the converter, and a matching verify-only WebAssembly module (6.2 MB
  against 15.1 MB).
- `CheckByClauseIn`, `ChecksForClauseIn`, `Check.ClauseIn`, `Check.AppliesTo`,
  `Profile.Name`, `ProfileByName` and `Profiles`.

### Changed

- Binaries are about 1 MB smaller: the Arlington model ships as embedded data.
- Conversion makes a third fewer allocations and runs about 15% faster on
  object-heavy files.
- Document-level issues name their object, and an `ObjectModel` profile that
  enables a PDF/A check is rejected.

### Deprecated

- `CheckByClause`, `ChecksForClause` and `Profile.Allows`; use the
  level-qualified lookups and `Profile.Has`.

### Fixed

- Convert removed embedded files, forbidden annotations and hidden layers
  without listing them in `LostObjects`.
- Convert could write a corrupt shared stream or font program into output it
  reported conformant, and `ConvertObjectModel` stamped output as PDF/A-1b.
- Fewer needless rasterizations, correct transparency flattening, inherited
  page resources honoured, and many raster fallback drawing fixes.
- A violation repeated throughout a content stream is reported once with a
  count, instead of once per operator.

## [1.2.0] - 2026-10-11

### Added

- CLI: `--detail` lists every location of an issue, and `convert` reports
  rasterized pages and what could not be drawn on them.

### Changed

- CLI: issues are grouped per check with counts and page ranges, under a
  `profile:` header, in a fixed, parseable text layout.
- Convert repairs more pages in place instead of rasterizing them.

### Fixed

- A profile with an unsupported level ran no checks and verified as `Valid`;
  it is now an error.
- `PDFError.String` printed the object as `ref &{4 0}`.
- Font checks (6.3.5, 6.3.6) read the wrong font after `Q` and in forms, and
  mapped TrueType codes incorrectly.
- Converted fonts that veraPDF or BFO rejected, raster fallback encoding and
  clipping errors, and inconsistent encryption dictionaries failing with
  `ErrInternal`.

## [1.1.0] - 2026-10-10

### Added

- `ErrInternal`: a panic inside gopdfrab is returned as an error instead of
  crashing the caller.
- `VerifyAllContext` honours `Options.Workers`, and `--password` falls back to
  `$GOPDFRAB_PASSWORD`.

### Changed

- `ConvertResult.Save` is atomic and keeps the target's permissions.
- `VerifyContext` and Convert's raster passes stop promptly on cancellation.
- Damaged-file recovery is 4–7× faster, and a failed stream decode is
  remembered per document.
- CLI: `convert` rejects conflicting or extra arguments.

### Fixed

- Object-framing issues reported object numbers as pages, 6.1.12 fired on the
  wrong condition, and some diagnostics came out in a random order.
- Streams with a wrong `/Length` and malformed objects in object streams lost
  content.
- Revision 5 encryption rejected every password.
- Convert could report non-conformant output as valid when a filter name was
  abbreviated, and left temp files behind on failure.
- The writer emitted `NaN` reals and unescaped names, and dropped a
  document's own `/_ref` and `/_dirty` keys.

### Security

- Hostile input could crash the process or exhaust memory through an oversized
  stream `/Length`, a huge xref offset, long comment runs or a cyclic page
  tree.
- The `--password` help text warns that the flag is visible in `ps`.

## [1.0.0] - 2026-08-26

First changelog entry; earlier history lives in the git log.

### Added

- Arlington-driven ISO 32000 object-model checks and repairs: the
  `ObjectModel` level, the `PDF` profile, `NewProfile`, `ObjectModelOnly`,
  `VerifyObjectModel` and `ConvertObjectModel`.
- `OpenBytes` and `OpenBytesWithPassword`, standard security handler
  decryption, and cross-reference and per-object recovery of damaged files.
- `…Context` forms of every entry point with `Options`, plus `ConvertEach`,
  `Options.Workers` and `Options.CheckFidelity`.
- `ConvertResult.LostObjects`, `RasterizedPages`, `RasterDrops`,
  `OverpaintedPages`, `BlankedPages`, `Fidelity` and `WriteTo`.
- `Limits`, `SetLimits`, `CurrentLimits` and `DefaultLimits`, with
  `--max-decoded-mb` and `--max-resident-mb`.
- `ErrNotPDF`, `ErrDamaged`, `ErrEncrypted`, `ErrPasswordRequired` and
  `ErrUnresolvableGraph`, and JSON marshalling for `Check`, `PDFError` and
  `Result`.
- A WebAssembly build, the `cmd/gopdfrab` CLI, package documentation and
  examples.

### Changed

- **Breaking:** `ConvertResult.Output` is now `Output() ([]byte, error)`,
  spilling large output to a temp file released by `Close()`.
- **Breaking:** renamed for Go convention: `A_1B` → `A1B`, `PDFA_1B` →
  `PDFA1B`, `Legacy_1B` → `Legacy1B`, and `GetPageCount`, `GetVersion` and
  `GetMetadata` → `PageCount`, `Version` and `Metadata`.
- The minimum Go version is 1.24, and the bundled gray ICC profile is the CC0
  sGrey profile.
- The raster fallback draws inline images, shadings and Type 3 glyphs, and
  Convert refuses password-protected files with `ErrPasswordRequired`.

### Fixed

- Many font, colour, annotation, action and metadata verdicts, several of
  them caught against veraPDF, and repairs that emptied or covered pages.
- Coordinates out of range are rescaled into the CTM instead of clamped.
- Output is byte-reproducible, and verifier messages are deterministic.
- `Convert` could return empty output with a nil error, and `InflateZlib`
  truncated silently past its cap.
