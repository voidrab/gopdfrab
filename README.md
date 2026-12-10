<div align="center">

# gopdfrab

**PDF/A and ZUGFeRD / Factur-X e-invoices for Go.**<br>
Verify, repair and convert archival PDFs, and read, check and create hybrid electronic invoices,
offline and in a single binary.

[![Go Reference](https://pkg.go.dev/badge/github.com/voidrab/gopdfrab.svg)](https://pkg.go.dev/github.com/voidrab/gopdfrab)
[![codecov](https://codecov.io/gh/voidrab/gopdfrab/branch/main/graph/badge.svg)](https://codecov.io/gh/voidrab/gopdfrab)
[![Mentioned in Awesome Go](https://awesome.re/mentioned-badge.svg)](https://github.com/avelino/awesome-go)

[Website & docs](https://gopdfrab.voidrab.com) ·
[Convert in your browser](https://gopdfrab.voidrab.com/convert) ·
[Validate in your browser](https://gopdfrab.voidrab.com/validate) ·
[PDF/A error reference](https://gopdfrab.voidrab.com/pdfa-errors) ·
[Benchmarks](https://gopdfrab.voidrab.com/benchmarks)

</div>

---

## Highlights

- **PDF/A-1b, PDF/A-2b and PDF/A-3b**: verification and conversion. It passes the
  Isartor suite and the veraPDF PDF/A-1b, 2b and 3b conformance suites.
- **ZUGFeRD and Factur-X e-invoices**: the hybrid PDF/A-3 invoice format behind
  EN 16931 e-invoicing in Germany and France. Read the embedded CII XML, check
  the invoice container, or turn any PDF plus its XML into a conformant invoice.
  ZUGFeRD 1.0, 2.0 and 2.1+ / Factur-X are supported, including XRECHNUNG.
- **Repairs, not just reports**: conversion fixes fonts, colour, metadata,
  annotations and embedded files in place, and falls back to rasterizing a page
  only when nothing else works. It also reports exactly what was lost.
- **Plain PDF too**: structural verification and repair against the
  [Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
  decryption (RC4 40/128, AES-128, AES-256), page rendering, text with its
  position, and links.
- **Offline signature checks**: integrity, signer trust, timestamps, embedded
  revocation data, and changes made after signing.
- **Runs anywhere**: a pure-Go library, a CLI, a container image, a GitHub
  Action, two WebAssembly builds and an npm package. It is 20× faster than
  veraPDF on batches; see [Performance](#performance).

The API is **stable as of 1.0**, and [CHANGELOG.md](CHANGELOG.md) states the
versioning policy. Next up are PDF/A-2u, PDF/A-3u and PDF/A-4.

## Contents

- [Install](#install)
- [Quick start](#quick-start)
- [Electronic invoices: ZUGFeRD and Factur-X](#electronic-invoices-zugferd-and-factur-x)
- [Command-line tool](#command-line-tool)
- [Library guide](#library-guide)
- [Profiles and checks](#profiles-and-checks)
- [WebAssembly, npm and CI](#webassembly-npm-and-ci)
- [Performance](#performance)
- [Contributing](#contributing) · [Security](#security) · [License](#license)

## Install

| Where                 | How                                                                                                |
| --------------------- | -------------------------------------------------------------------------------------------------- |
| Go library            | `go get github.com/voidrab/gopdfrab`                                                               |
| Go CLI                | `go install github.com/voidrab/gopdfrab/cmd/gopdfrab@latest`                                       |
| Linux, macOS, Windows | an archive from the [releases](https://github.com/voidrab/gopdfrab/releases), with `checksums.txt` |
| Homebrew (macOS)      | `brew install --cask voidrab/tap/gopdfrab`                                                         |
| Scoop (Windows)       | `scoop bucket add voidrab https://github.com/voidrab/scoop-bucket` then `scoop install gopdfrab`    |
| Docker                | `docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work`                            |

## Quick start

From the command line:

```bash
gopdfrab verify docs/                              # check every PDF under a directory against PDF/A-1b
gopdfrab convert --profile pdfa2b in.pdf out.pdf   # rewrite a PDF as PDF/A-2b
gopdfrab invoice embed in.pdf invoice.xml out.pdf  # make a ZUGFeRD / Factur-X invoice
gopdfrab invoice verify out.pdf                    # check it
```

From Go:

```go
res, err := gopdfrab.Verify("report.pdf", gopdfrab.PDFA2B)
if err != nil {
    log.Fatal(err)
}
fmt.Println(res.Valid, res.Summary())

cr, err := gopdfrab.Convert("report.pdf", gopdfrab.PDFA2B)
if err != nil {
    log.Fatal(err)
}
defer cr.Close()
err = cr.Save("report.pdfa.pdf") // atomic write
```

## Electronic invoices: ZUGFeRD and Factur-X

A ZUGFeRD or Factur-X invoice is a PDF/A-3 document that carries a
machine-readable copy of itself. The copy is UN/CEFACT Cross Industry Invoice
(CII) XML, embedded under a fixed name and declared in the XMP metadata. People
read the PDF and accounting software reads the XML. ZUGFeRD 2.1 and later are
the same format as Factur-X, and gopdfrab also reads ZUGFeRD 1.0 and 2.0.

```go
// Make one: any PDF plus its XML becomes a PDF/A-3b invoice.
cr, err := gopdfrab.ConvertInvoice("invoice.pdf", gopdfrab.Invoice{XML: xml}) // or ConvertInvoiceBytes, doc.ConvertInvoice

// Check one: PDF/A-3b plus the invoice container rules.
res, err := gopdfrab.VerifyInvoice(path) // or VerifyInvoiceBytes, doc.VerifyInvoice
fmt.Println(res.Valid, res.PDFA.Valid)   // a conformant invoice; PDF/A-3b on its own
for _, iss := range res.Issues {
    fmt.Println(iss.Severity, iss.Code, iss.Message) // e.g. error xmp-file-name ...
}

// Read one.
inv, err := doc.Invoice() // ErrNoInvoice when there is none
fmt.Println(inv.FileName, inv.Flavor, inv.Profile, inv.ID) // factur-x.xml, Factur-X / ZUGFeRD 2.1+, EN 16931, INV-1
os.WriteFile("invoice.xml", inv.XML, 0o644)
```

```bash
gopdfrab invoice verify invoices/                  # PASS/FAIL per file, with invoice and PDF/A-3b issues
gopdfrab invoice extract -o invoice.xml in.pdf     # write out the embedded XML (-o - for stdout)
gopdfrab invoice embed in.pdf invoice.xml out.pdf  # make a PDF/A-3b invoice
```

**Embedding.** `ConvertInvoice` converts the PDF to PDF/A-3b and embeds the
XML, replacing any invoice the document already carries. It takes what the
specifications fix from the XML's guideline:

- the profile (MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED or XRECHNUNG)
- the file name: `factur-x.xml`, or `xrechnung.xml` for XRECHNUNG
- the `AFRelationship`: `Data`, as FeRD's own samples have it; `Alternative` and
  `Source` are also allowed
- the four XMP properties, with their extension schema

Any field set in `Invoice` overrides that default. A field that contradicts the
XML or the format is refused with an error matching `ErrInvalidInvoice`. The
rest of the document's XMP is kept. On the command line, `invoice embed` takes
`--profile`, `--relationship` and `--name` for what the XML does not decide,
plus `convert`'s `--dpi`, `--max-iterations`, `--json` and `--detail`. Every
`invoice` subcommand takes `--password`.

**Verifying.** `VerifyInvoice` judges the document against PDF/A-3b
(`res.PDFA`) and against the container rules. Each finding is an
`InvoiceIssue` with a stable `Code`:

| Code                                                                           | Rule                                                                                  |
| ------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------- |
| `no-invoice`, `several-invoices`                                               | one embedded file is named as an invoice                                              |
| `not-associated`, `relationship`                                               | it is in the catalog's `AF` array, with `AFRelationship` Data, Source or Alternative  |
| `mime-type`, `file-name`, `flavor-mismatch`                                    | it is `text/xml` or `application/xml`, named as its generation names it               |
| `xml-malformed`, `xml-root`, `guideline`, `invoice-unreadable`                 | it is CII XML whose guideline names a profile                                         |
| `pdfa-part`, `xmp-missing`, `xmp-undeclared`, `xmp-flavor`, `xmp-malformed`    | the XMP claims PDF/A-3 and declares the invoice properties                            |
| `xmp-document-type`, `xmp-file-name`, `xmp-version`, `xmp-conformance-level`   | the properties agree with the embedded file                                           |

An `InvoiceWarning` is something a reader copes with, such as a second invoice
or a file name in the wrong case. Only an `InvoiceError` makes `Valid` false.

**Scope.** gopdfrab checks the container, not the invoice's content. Its sums
and the EN 16931 and XRechnung business rules need a Schematron validator such
as Mustang or the KoSIT validator.

**Testing.** The official FeRD samples are the test corpus.
`scripts/fetch-zugferd-samples.sh` downloads them into `tests/zugferd/` and
checks their hashes. The tests then hold gopdfrab to the verdict recorded for
each in `tests/zugferd/manifest.json`, and repair each one with
`ConvertInvoice`. FeRD publishes the samples without a licence, so they are
fetched, not committed.

## Command-line tool

```bash
gopdfrab verify docs/                     # verify every PDF under a directory
gopdfrab verify --json report.pdf         # machine-readable output
gopdfrab convert in.pdf out.pdf           # rewrite towards PDF/A-1b
gopdfrab convert --profile pdfa2b in.pdf  # or towards PDF/A-2b
gopdfrab convert --dpi 300 in.pdf         # tune the raster fallback
```

The subcommands are `verify`, `convert`, `invoice`, `version` and `help`. Exit
codes are `0` conformant, `1` non-conformant and `2` error. `verify` walks
directories recursively and prints a layout scripts can parse:

```text
profile: pdfa1b

FAIL  issues=974 distinct=36  docs/L34a.pdf
  6.1.2/5     count=1    pages=doc        objs=1    "ViewerPreferences entry /PrintScaling requires PDF 1.5 or later"
  6.3.4/1     count=3    pages=doc,1      objs=3    "font Courier-Bold is not embedded"
PASS  docs/ok.pdf
ERROR docs/broken.pdf
  error "failed to parse structure: pdf: not a PDF document: no %PDF- header"

summary: pass=1 fail=1 error=1 files=3
```

Each issue line groups every report of one check and message. It gives the
clause/subclause, the report count, the pages (`doc` for document-level) and
the distinct objects. `--detail` lists one line per page and object instead,
and `--json` reports every occurrence. `convert` prints the profile, input,
output and iteration count, then any rasterized pages, dropped features and
lost objects, and last `result: conformant` or the residual issues.

| Flag                | Meaning                                                                                 |
| ------------------- | --------------------------------------------------------------------------------------- |
| `--profile`         | `pdfa1b` (default), `legacy1b`, `pdfa2b`, `pdfa3b`, or `pdf`                            |
| `--password`        | password for an encrypted input; visible in `ps`, so prefer `$GOPDFRAB_PASSWORD`        |
| `--max-decoded-mb`  | cap a single stream's decoded output in MB (0 = default 256)                            |
| `--max-resident-mb` | cap a document's rebuildable caches in MB (0 = default 64)                              |
| `--json`            | emit machine-readable JSON                                                              |
| `--detail`          | list every page and object an issue was found on                                        |
| `--dpi`             | `convert` only: raster fallback resolution (0 = default 150)                            |
| `--max-iterations`  | `convert` only: verify/fix loop bound (0 = default 4)                                   |
| `-o`                | `convert` only: output path (default: the input with a `.pdfa.pdf`/`.fixed.pdf` suffix) |

## Library guide

```bash
go get github.com/voidrab/gopdfrab
```

[pkg.go.dev](https://pkg.go.dev/github.com/voidrab/gopdfrab) is the full
reference; this guide covers the main paths.

### Verifying

```go
res, err := gopdfrab.Verify(path, gopdfrab.PDFA1B)      // open, verify, close
res, err := gopdfrab.VerifyBytes(data, gopdfrab.PDFA1B) // in-memory PDF
if err != nil {
    log.Fatal(err)
}
if !res.Valid {
    for i, issue := range res.Issues {
        fmt.Printf("#%d: %v\n", i+1, issue)
    }
}
```

`VerifyAll(paths, profile)` verifies a batch concurrently. It returns one
`FileResult` per path, each with `Path`, `Result` and `Err`.

To work with one file repeatedly, open it as a `Document`:

```go
doc, err := gopdfrab.Open(path) // or OpenBytes(data)
if err != nil {
    log.Fatal(err)
}
defer doc.Close()

res, err := doc.Verify(gopdfrab.PDFA1B)
ok, err := doc.IsPDFA()                      // Verify(PDFA1B).Valid
ok, err := doc.IsPDF()                       // VerifyObjectModel().Valid
part, level, err := doc.ClaimedConformance() // what the file claims, e.g. "1", "B"
n, err := doc.PageCount()
version, err := doc.Version()                // header version, e.g. "1.7"
info, err := doc.Metadata()                  // Info dictionary entries
xmp, err := doc.XMPMetadata()                // raw XMP packet, as UTF-8
```

A program that never converts can import `github.com/voidrab/gopdfrab/verify`
instead. It has the same verification API, invoices included, without linking
the converter, which makes the WebAssembly module less than half the size.

### Inspecting issues

Each `PDFError` exposes the `Check` that flagged it, its page and its
messages. `Result` groups them:

```go
for _, issue := range res.Issues {
    c := issue.Check()
    fmt.Println(c.Clause(), c.Subclause(), c.Name(), c.Description())
    fmt.Println(issue.Page(), issue.Messages())
}

fmt.Println(res.Summary()) // one line per Check
res.Checks()               // distinct Checks violated, sorted by clause
res.IssuesByCheck()        // map[Check][]PDFError
res.IssuesOnPage(1)        // 0 = document-level
```

`Result`, `PDFError` and `Check` marshal to a stable JSON shape.

### Converting

`Convert` produces a PDF/A conformant rewrite. It runs pre-emptive fixups, then
a verify/fix loop, and rasterizes a page only when no in-place repair works.

```go
cr, err := gopdfrab.Convert(path, gopdfrab.PDFA1B) // or ConvertBytes, doc.Convert
if err != nil {
    log.Fatal(err)
}
defer cr.Close() // a large output spills to a temp file

if err := cr.Save("out.pdf"); err != nil { // atomic; WriteTo(w) streams, Output() returns bytes
    log.Fatal(err)
}
fmt.Println(cr.Iterations, cr.Result.Valid)
for _, iss := range cr.Residual() { // issues nothing could repair
    clause, sub := iss.Clause() // numbered as the target level numbers it
    fmt.Println(clause, sub, iss.Page(), iss.Messages())
}
```

`ConvertAll(paths, profile)` converts a batch concurrently. A batch may be too
large to hold every output at once. For that, `ConvertEach` calls a callback on
each result as it completes and closes the result afterwards. Returning an
error from the callback stops the batch.

### What a conversion lost

Conforming to PDF/A is not the same as looking like the input, so a result
reports loss separately from `cr.Result.Valid`:

- `cr.RasterizedPages` lists the pages rebuilt as an image, and `cr.RasterDrops`
  lists what the rasterizer could not draw on them.
- `cr.LostObjects` lists content that could not be carried over at all:
  - an unresolvable object or an undecodable stream
  - an embedded file or annotation the level forbids
  - a layer the document hides
  - a digital signature, which rewriting the file invalidates at every level
- `Options.CheckFidelity` renders the input and the output with the same
  rasterizer and fills `cr.Fidelity` with a per-page comparison. `Blanked()`
  flags a page that lost its content.

```go
cr, _ := gopdfrab.ConvertContext(ctx, path, gopdfrab.PDFA1B,
    gopdfrab.Options{CheckFidelity: true})
for _, pf := range cr.Fidelity {
    if pf.Blanked() {
        log.Printf("page %d lost its content during conversion", pf.Page)
    }
}
```

### Options, cancellation and limits

Every entry point has a `…Context` counterpart that takes a `context.Context`
and an `Options` value:

- `VerifyContext`, `VerifyBytesContext`, `VerifyAllContext`
- `ConvertContext`, `ConvertBytesContext`, `ConvertAllContext`, `ConvertEachContext`
- `VerifyInvoiceContext`, `VerifyInvoiceBytesContext`
- `ConvertInvoiceContext`, `ConvertInvoiceBytesContext`

The zero `Options` is the default.

```go
cr, err := gopdfrab.ConvertContext(ctx, path, gopdfrab.PDFA1B, gopdfrab.Options{
    Password:      []byte("secret"), // decrypt an encrypted input
    RasterDPI:     300,              // raster fallback resolution (default 150)
    MaxIterations: 8,                // verify/fix loop bound (default 4)
    Workers:       4,                // batch concurrency (default runtime.NumCPU)
})
```

`Password` applies when the file is opened; for a `Document`, use
`OpenWithPassword` or `OpenBytesWithPassword`. Cancellation is checked between
fix iterations and raster passes, and the batch forms stop dispatching new
files.

By default a single stream decodes to at most 256 MB, as a guard against
decompression bombs. The caps are process-wide, so set them once at startup:
`gopdfrab.SetLimits(gopdfrab.Limits{MaxDecodedStreamBytes: 512 << 20})`. A zero
field resets that cap. `CurrentLimits` and `DefaultLimits` report the values.

### Errors and damaged files

Failures can be matched with `errors.Is`:

| Error                           | Meaning                                                                      |
| ------------------------------- | ---------------------------------------------------------------------------- |
| `gopdfrab.ErrNotPDF`            | the input is not a PDF (no `%PDF-` header)                                   |
| `gopdfrab.ErrDamaged`           | the cross-reference or trailer structure could not be parsed                 |
| `gopdfrab.ErrEncrypted`         | an encryption scheme gopdfrab does not implement                             |
| `gopdfrab.ErrPasswordRequired`  | a correct password is required to open the file                              |
| `gopdfrab.ErrUnresolvableGraph` | `Convert` could not resolve the object graph, so no output was produced      |
| `gopdfrab.ErrInternal`          | a defect in gopdfrab, recovered from a panic; please report it with the file |

Damage short of that does not fail the document. It is reported as an issue and
every other check still runs. A conversion that had to null an object never
reports itself valid.

### Rendering pages

A `Document` also gives random access to its pages, for a viewer:

```go
n, err := doc.Pages()       // walks the page tree; PageCount trusts /Count
page, err := doc.Page(0)    // zero-based, or ErrPageRange
w, h := page.Size()         // displayed size in points, rotation applied
img, err := page.Render(ctx, gopdfrab.RenderOptions{
    Scale:  2,                            // pixels per point: 144 dpi
    Region: image.Rect(0, 0, 800, 600),   // optional: render only this part
})
glyphs, err := page.Glyphs(ctx) // each character with its box, for selection and search
links, err := page.Links(ctx)   // URI links and links to pages, with their boxes
```

Positions are in points from the top-left corner of the displayed page. A
render stops soon after its context is done. A document keeps decoded images,
up to 64 MB, and glyph outlines between renders.

### Checking signatures

`Signatures` reads the document's signed signature fields and checks each one:

```go
sigs, err := doc.Signatures(ctx, gopdfrab.SignatureOptions{}) // nil Roots: the system's
for _, s := range sigs {
    fmt.Println(s.Field, s.Status, s.Name, s.Time) // s.Signer is the certificate
    for _, c := range s.Checks {
        fmt.Println(" ", c.Name, c.Result, c.Detail)
    }
}
```

`Status` is the worst of what the checks found:

| Status                 | When                                                                                       |
| ---------------------- | ------------------------------------------------------------------------------------------ |
| `SignatureInvalid`     | the signed bytes or the signature value do not match, or the signer's certificate was revoked |
| `SignatureUnsupported` | the signature could not be checked                                                         |
| `SignatureModified`    | the document was changed after signing, by more than further signatures and their validation data |
| `SignatureUntrusted`   | the signer's certificate does not chain to a trusted root at the signing time             |
| `SignatureValid`       | none of the above                                                                          |

`Widgets` gives where each field shows on its page, with a box like a link's.
`SignatureOptions.ExtraRoots` adds trust anchors tried after `Roots`, such as
the qualified authorities of the EU trusted lists, which the system's store of
web-site authorities leaves out. They need not be self-signed.

The checks never go online. Revocation is checked only against the CRLs and
OCSP responses the document carries, in its signatures and its document
security store. The signature formats read are:

- `adbe.pkcs7.detached`, `adbe.pkcs7.sha1` and `ETSI.CAdES.detached`
- `ETSI.RFC3161` document timestamps

They may be signed with RSA (PKCS #1 v1.5 or PSS), ECDSA or Ed25519.

### Substitute fonts

Some documents use fonts without embedding them. For those, rendering draws and
conversion embeds bundled substitutes: Liberation Sans, Serif and Mono and two
Noto symbol faces, about 3.1 MB compressed. They are built in. A build with the
`gopdfrab_nofonts` tag leaves them out, for a program that would rather fetch
them only when a document needs one, as a WebAssembly build served over the
network may:

```go
// name is one of gopdfrab.FontFiles(), as in internal/fontsubst/fonts;
// the source returns its gzip-compressed bytes.
gopdfrab.SetFontSource(func(name string) ([]byte, error) { return fetch("fonts/" + name) })
err := gopdfrab.PreloadFonts() // optional: load them all now
```

If a font cannot be loaded, a page render leaves out the glyphs it would have
drawn. A conversion loads every font first and fails if one cannot be loaded.

## Profiles and checks

`PDFA1B`, `Legacy1B`, `PDFA2B`, `PDFA3B` and `PDF` are the ready-made
profiles. The CLI's `--profile` names them `pdfa1b`, `legacy1b`, `pdfa2b`,
`pdfa3b` and `pdf` (see `ProfileByName`, `Profiles` and `Profile.Name`). Use
`Legacy1B` for the verdicts of the older Isartor suite. A profile is immutable:
`AddCheck`, `RemoveCheck` and `Clear` return a clone.

```go
p := gopdfrab.PDFA1B.RemoveCheck(gopdfrab.Checks.Font.SimpleNotEmbedded)

p := gopdfrab.PDFA1B.Clear().AddCheck(
    gopdfrab.Checks.Transparency.ImageWithSoftMask,
    gopdfrab.Checks.Metadata.PDFAIdentifierMissing,
)

p := gopdfrab.NewProfile(gopdfrab.A1B).AddCheck(gopdfrab.Checks.Font.SimpleNotEmbedded)

res, err := doc.Verify(p)
```

| Registry field        | Spec area                                                    |
| --------------------- | ------------------------------------------------------------ |
| `Checks.Structure`    | 6.1.x file header, trailer, xref, object framing, limits     |
| `Checks.Colour`       | 6.2.2 OutputIntent, 6.2.3.x device colours, 6.2.9–10         |
| `Checks.Image`        | 6.2.4–6.2.7 image, form and PostScript XObjects              |
| `Checks.Transparency` | 6.2.8 transfer functions, 6.4 soft masks, blend modes, alpha |
| `Checks.Font`         | 6.3.x embedding, subsets, metrics, encoding                  |
| `Checks.Annotation`   | 6.5.x annotation types and dictionaries                      |
| `Checks.Action`       | 6.6.x action types and additional actions                    |
| `Checks.Metadata`     | 6.7.x XMP metadata, extension schemas, PDF/A identifier      |
| `Checks.Form`         | 6.9 interactive forms                                        |
| `Checks.ObjectModel`  | ISO 32000 object-model conformance, independent of PDF/A     |

An eleventh group, `Checks.LogicalStructure` (6.8.x), applies to PDF/A-1a only.
So `AllChecks()` returns 207 checks over all eleven groups, 202 over the ten above.

A clause names a check only within a conformance level, so lookups take one:
`CheckByClauseIn(gopdfrab.A1B, "6.3.4", 1)`, `ChecksForClauseIn` and
`check.ClauseIn(level)`. The table lists PDF/A-1 clauses. PDF/A-2 numbers many
rules differently, and an issue gives the clause of the level it was reported
under (`PDFError.Level`). The older `CheckByClause` and `ChecksForClause` are
deprecated.

### PDF object-model conformance

`Checks.ObjectModel` holds six checks derived from the
[Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
the machine-readable ISO 32000 object model. They answer whether a file is
valid PDF at all, independent of PDF/A. The `PDF` profile enables only them,
and `ObjectModelOnly()` builds an unshared copy of it.

```go
res, err := gopdfrab.VerifyObjectModel(path) // or VerifyObjectModelBytes, doc.VerifyObjectModel
cr, err := gopdfrab.ConvertObjectModel(path) // or ConvertObjectModelBytes, doc.ConvertObjectModel
```

`ConvertObjectModel` applies every repair that is safe and preserves meaning,
and reports anything else as a residual.

## WebAssembly, npm and CI

`wasm/` holds two `syscall/js` builds that run in the browser:

```bash
# verify only: about 6.2 MB
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o gopdfrab-verify.wasm ./wasm/verify
# verify and convert: about 15.1 MB
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o gopdfrab.wasm ./wasm
```

Each build registers globals that take a `Uint8Array` and an optional profile
name and return a Promise: `gopdfrabVerify(bytes, profile?)` and, in the full
module only, `gopdfrabConvert(bytes, profile?)`. The doc comments in
`wasm/main.go` and `wasm/internal/jsapi` are the reference.

For JavaScript, the npm package in [`npm/`](npm/README.md) wraps both modules
with a typed API for browsers and Node.js, and loads each one on first use. It
is not on the npm registry yet; build it with `npm run build` in that
directory:

```js
import { verify, convert } from "gopdfrab";

const result = await verify(pdfBytes, "pdfa2b");
```

In GitHub Actions, the [PDF/A check action](action/README.md) verifies PDFs,
annotates each file that fails and writes a job summary:

```yaml
- uses: voidrab/pdfa-action@v1
  with:
    paths: docs/
    profile: pdfa2b
```

In any other CI, the container image does the same:
`docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work`.

## Performance

These figures are for PDF/A-1b verification on the combined Isartor and
veraPDF corpora (773 files). They compare gopdfrab with the Java-based
[veraPDF](https://verapdf.org/) and
[PDFBox Preflight](https://pdfbox.apache.org/), whose startup and cold
single-file numbers are dominated by JVM startup. `benchmarks/README.md` has
the methodology.

| Benchmark                       | vs veraPDF  | vs PDFBox Preflight |
| ------------------------------- | ----------- | ------------------- |
| Startup time                    | 149x faster | 22x faster          |
| Single file (cold, median file) | 160x faster | 50x faster          |
| Batch throughput                | 20x faster  | 15x faster          |
| Batch peak memory               | 11x smaller | 15x smaller         |
| Deployment footprint            | 9x smaller  | 3x smaller          |

gopdfrab reads untrusted input, so it is fuzzed: `internal/pdfgen` generates
broken PDFs from a seed for native Go fuzz targets. The targets cover the whole
pipeline and semantic oracles: repeated runs must match byte for byte, and a
conversion reported valid must re-verify as valid. Every seed replays on each
`go test` run.

```sh
go test -run '^$' -fuzz=FuzzOpenBytes        -fuzztime=60s ./internal/pdf/
go test -run '^$' -fuzz=FuzzConvertRoundTrip -fuzztime=60s .
```

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) covers the test suites, the test corpora and
walkthroughs, and [ARCHITECTURE.md](ARCHITECTURE.md) maps the codebase.

- **A PDF that fails and should not, or passes and should not**, is the most
  useful thing to send. Please attach it to an
  [issue](https://github.com/voidrab/gopdfrab/issues/new/choose).
- **Code changes**: one concern per pull request, with a test.
- **New checks**: mostly a data change in the check registry; see
  CONTRIBUTING.md.

Pull requests need a one-time signature on the [Contributor Licence
Agreement](CLA.md), so that the whole codebase can be released under both
licences. You keep your copyright. A bot asks you to confirm it the first time
you open a pull request.

## Security

To report a suspected vulnerability, follow [SECURITY.md](SECURITY.md); please
do not open a public issue for one.

## License

gopdfrab is dual-licensed under the GNU AGPL 3.0 and a commercial licence.
[Get in touch](mailto:contact@voidrab.com) about commercial licensing.

gopdfrab bundles third-party fonts and ICC profiles and embeds them into
converted files. [NOTICE](NOTICE) gives each one's source and licence.
