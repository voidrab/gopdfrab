<div align="center">

# gopdfrab

**A Go library and CLI for PDF/A and ZUGFeRD / Factur-X e-invoices.**<br>
Check PDFs against PDF/A, fix the ones that fail, and turn a PDF and its invoice XML into an e-invoice.
No JVM, no network calls, one binary.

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

## What it does

- Verifies and converts PDF/A-1b, PDF/A-2b and PDF/A-3b. gopdfrab passes the
  Isartor test suite and the veraPDF suites for all three.
- Handles ZUGFeRD and Factur-X, the PDF/A-3 invoices used for EN 16931
  e-invoicing in Germany and France. You can pull the XML out of an invoice,
  check that the invoice is put together correctly, or build one from any PDF
  and its XML. ZUGFeRD 1.0, 2.0 and 2.1+ / Factur-X all work, XRECHNUNG
  included.
- Fixes what it can instead of just listing problems. Fonts, colour, metadata,
  annotations and embedded files are repaired in place. A page is only
  rasterized when nothing else works, and the result tells you what was lost.
- Works on plain PDFs too: structure checks and repairs against the
  [Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
  decryption (RC4 40/128, AES-128, AES-256), page rendering, text positions and
  links.
- Checks digital signatures offline: integrity, signer trust, timestamps,
  embedded revocation data, and edits made after signing.
- Ships as a Go library, a CLI, a container image, a GitHub Action, two
  WebAssembly builds and an npm package. On batches it's about 20 times faster
  than veraPDF ([numbers below](#performance)).

The API has been stable since 1.0; [CHANGELOG.md](CHANGELOG.md) explains the
versioning rules. PDF/A-2u, PDF/A-3u and PDF/A-4 are next.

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

A ZUGFeRD or Factur-X invoice is an ordinary-looking PDF/A-3 file with the
invoice data attached as XML (UN/CEFACT Cross Industry Invoice, or CII). People
read the PDF; accounting software reads the XML. The attachment has a fixed
name and the XMP metadata points to it. ZUGFeRD 2.1 and later are the same
format as Factur-X, and gopdfrab reads the older ZUGFeRD 1.0 and 2.0 as well.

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

### Making an invoice

`ConvertInvoice` converts the PDF to PDF/A-3b and attaches the XML. If the PDF
already has an invoice attached, the new one replaces it. Most settings come
from the guideline in the XML, so you usually only pass the XML:

- the profile (MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED or XRECHNUNG)
- the file name: `factur-x.xml`, or `xrechnung.xml` for XRECHNUNG
- the `AFRelationship`: `Data`, as FeRD's own samples have it; `Alternative` and
  `Source` are also allowed
- the four XMP properties, with their extension schema

You can override any of these through the `Invoice` fields. If a value
contradicts the XML or the spec, you get an error matching `ErrInvalidInvoice`.
The rest of the document's XMP metadata is left alone.

On the command line, `invoice embed` has `--profile`, `--relationship` and
`--name` for anything the XML doesn't settle, and the same `--dpi`,
`--max-iterations`, `--json` and `--detail` as `convert`. All `invoice`
subcommands accept `--password`.

### Checking an invoice

`VerifyInvoice` checks the file against PDF/A-3b (the result is in `res.PDFA`)
and against the ZUGFeRD / Factur-X rules for the attachment and metadata. Each
problem comes back as an `InvoiceIssue` with a `Code` that won't change between
releases:

| Code                                                                           | Rule                                                                                  |
| ------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------- |
| `no-invoice`, `several-invoices`                                               | one embedded file is named as an invoice                                              |
| `not-associated`, `relationship`                                               | it is in the catalog's `AF` array, with `AFRelationship` Data, Source or Alternative  |
| `mime-type`, `file-name`, `flavor-mismatch`                                    | it is `text/xml` or `application/xml`, named as its generation names it               |
| `xml-malformed`, `xml-root`, `guideline`, `invoice-unreadable`                 | it is CII XML whose guideline names a profile                                         |
| `pdfa-part`, `xmp-missing`, `xmp-undeclared`, `xmp-flavor`, `xmp-malformed`    | the XMP claims PDF/A-3 and declares the invoice properties                            |
| `xmp-document-type`, `xmp-file-name`, `xmp-version`, `xmp-conformance-level`   | the properties agree with the embedded file                                           |

Issues come in two severities. An `InvoiceWarning` is something readers put up
with, like a second invoice or a file name in the wrong case. Only an
`InvoiceError` makes `Valid` false.

Note that gopdfrab checks how the invoice is packaged, not what it says.
Whether the totals add up and the EN 16931 or XRechnung business rules hold is
a job for a Schematron validator such as Mustang or the KoSIT validator.

The tests run against the official FeRD sample invoices.
`scripts/fetch-zugferd-samples.sh` downloads them into `tests/zugferd/` and
checks their hashes; `tests/zugferd/manifest.json` records what gopdfrab should
say about each one, and each is also run through `ConvertInvoice`. FeRD doesn't
publish the samples under a licence, so they're downloaded rather than checked
in.

## Command-line tool

```bash
gopdfrab verify docs/                     # verify every PDF under a directory
gopdfrab verify --json report.pdf         # machine-readable output
gopdfrab convert in.pdf out.pdf           # rewrite towards PDF/A-1b
gopdfrab convert --profile pdfa2b in.pdf  # or towards PDF/A-2b
gopdfrab convert --dpi 300 in.pdf         # tune the raster fallback
```

The subcommands are `verify`, `convert`, `invoice`, `version` and `help`. The
exit code is `0` for conformant, `1` for non-conformant and `2` for an error.
`verify` walks directories recursively, and its output is easy to parse from a
script:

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

Each issue line rolls up every report of the same check and message: the
clause/subclause, how often it was reported, on which pages (`doc` means the
document as a whole), and on how many objects. Use `--detail` to get one line
per page and object, or `--json` to get every single occurrence. `convert`
prints the profile, input, output and number of iterations, then any pages it
rasterized, features it dropped and objects it lost, and finally either
`result: conformant` or the issues it couldn't fix.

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

This covers the common cases. For everything else, see the
[API docs on pkg.go.dev](https://pkg.go.dev/github.com/voidrab/gopdfrab).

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

If you only need to verify, import `github.com/voidrab/gopdfrab/verify`
instead. It has the same verification API (invoices included) but leaves the
converter out, which more than halves the size of a WebAssembly build.

### Inspecting issues

Every `PDFError` knows which `Check` raised it, which page it's on and what
the messages were. `Result` has helpers to group them:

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

`Convert` rewrites a PDF so it conforms. It applies a set of fixes up front,
then loops between verifying and fixing, and only rasterizes a page when
nothing else works.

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

`ConvertAll(paths, profile)` converts a batch concurrently. If the batch is
too big to keep every output in memory, use `ConvertEach`: it hands each result
to your callback as soon as it's ready and closes it afterwards. Return an
error from the callback to stop the batch.

### What a conversion lost

A file can pass PDF/A and still look different from the original, so the
result tells you what was lost separately from `cr.Result.Valid`:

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

Each entry point has a `…Context` version that takes a `context.Context` and an
`Options` value:

- `VerifyContext`, `VerifyBytesContext`, `VerifyAllContext`
- `ConvertContext`, `ConvertBytesContext`, `ConvertAllContext`, `ConvertEachContext`
- `VerifyInvoiceContext`, `VerifyInvoiceBytesContext`
- `ConvertInvoiceContext`, `ConvertInvoiceBytesContext`

A zero `Options` gives you the defaults.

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

To protect against decompression bombs, a single stream won't decode to more
than 256 MB by default. The limits apply to the whole process, so set them once
at startup, for example
`gopdfrab.SetLimits(gopdfrab.Limits{MaxDecodedStreamBytes: 512 << 20})`.
Setting a field to zero restores its default. `CurrentLimits` and
`DefaultLimits` return the values in effect.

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

Smaller problems don't stop the run: they show up as issues and the remaining
checks carry on. If a conversion had to drop an object, it will never report
itself as valid.

### Rendering pages

If you're building a viewer, a `Document` also lets you get at individual
pages:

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

Positions are in points, measured from the top-left of the page as displayed.
Cancelling the context stops a render quickly. Decoded images (up to 64 MB) and
glyph outlines are cached between renders.

### Checking signatures

`Signatures` finds the signed signature fields and checks each one:

```go
sigs, err := doc.Signatures(ctx, gopdfrab.SignatureOptions{}) // nil Roots: the system's
for _, s := range sigs {
    fmt.Println(s.Field, s.Status, s.Name, s.Time) // s.Signer is the certificate
    for _, c := range s.Checks {
        fmt.Println(" ", c.Name, c.Result, c.Detail)
    }
}
```

`Status` is the worst result among the checks:

| Status                 | When                                                                                       |
| ---------------------- | ------------------------------------------------------------------------------------------ |
| `SignatureInvalid`     | the signed bytes or the signature value do not match, or the signer's certificate was revoked |
| `SignatureUnsupported` | the signature could not be checked                                                         |
| `SignatureModified`    | the document was changed after signing, by more than further signatures and their validation data |
| `SignatureUntrusted`   | the signer's certificate does not chain to a trusted root at the signing time             |
| `SignatureValid`       | none of the above                                                                          |

`Widgets` tells you where each field appears on the page, as a box like a
link's. Use `SignatureOptions.ExtraRoots` to add trust anchors that are tried
after `Roots`. That's useful for the qualified authorities on the EU trusted
lists, which aren't in the operating system's store of web certificates. They
don't have to be self-signed.

Nothing goes online. Revocation is only checked against the CRLs and OCSP
responses already in the document, in its signatures or its document security
store. Supported signature formats:

- `adbe.pkcs7.detached`, `adbe.pkcs7.sha1` and `ETSI.CAdES.detached`
- `ETSI.RFC3161` document timestamps

with RSA (PKCS #1 v1.5 or PSS), ECDSA or Ed25519 keys.

### Substitute fonts

When a PDF uses a font without embedding it, gopdfrab falls back to bundled
substitutes for rendering and embeds them when converting. They are Liberation
Sans, Serif and Mono plus two Noto symbol fonts, about 3.1 MB compressed, and
they're built in by default. Build with the `gopdfrab_nofonts` tag to leave them
out and load them yourself only when needed, which is handy for a WebAssembly
build served over the network:

```go
// name is one of gopdfrab.FontFiles(), as in internal/fontsubst/fonts;
// the source returns its gzip-compressed bytes.
gopdfrab.SetFontSource(func(name string) ([]byte, error) { return fetch("fonts/" + name) })
err := gopdfrab.PreloadFonts() // optional: load them all now
```

If a font can't be loaded, rendering just skips the glyphs that needed it.
Conversion loads all fonts up front and fails if any of them can't be loaded.

## Profiles and checks

There are five built-in profiles: `PDFA1B`, `Legacy1B`, `PDFA2B`, `PDFA3B` and
`PDF`. On the command line, `--profile` calls them `pdfa1b`, `legacy1b`,
`pdfa2b`, `pdfa3b` and `pdf` (see `ProfileByName`, `Profiles` and
`Profile.Name`). `Legacy1B` matches the verdicts of the older Isartor suite.
Profiles are immutable, so `AddCheck`, `RemoveCheck` and `Clear` return a
modified copy.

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

Clause numbers differ between PDF/A parts, so looking a check up by clause
needs the level too: `CheckByClauseIn(gopdfrab.A1B, "6.3.4", 1)`,
`ChecksForClauseIn` and `check.ClauseIn(level)`. The table above uses PDF/A-1
numbering. An issue reports the clause for the level it was found under
(`PDFError.Level`). `CheckByClause` and `ChecksForClause` still work but are
deprecated.

### PDF object-model conformance

`Checks.ObjectModel` holds six checks derived from the
[Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
a machine-readable version of the ISO 32000 object model. They answer a
simpler question than PDF/A: is this a valid PDF at all? The `PDF` profile
runs only these checks, and `ObjectModelOnly()` gives you your own copy of it.

```go
res, err := gopdfrab.VerifyObjectModel(path) // or VerifyObjectModelBytes, doc.VerifyObjectModel
cr, err := gopdfrab.ConvertObjectModel(path) // or ConvertObjectModelBytes, doc.ConvertObjectModel
```

`ConvertObjectModel` makes every repair that's safe and doesn't change what
the document means. Anything else is left as a residual issue.

## WebAssembly, npm and CI

`wasm/` holds two `syscall/js` builds that run in the browser:

```bash
# verify only: about 6.2 MB
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o gopdfrab-verify.wasm ./wasm/verify
# verify and convert: about 15.1 MB
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o gopdfrab.wasm ./wasm
```

Each build exposes global functions that take a `Uint8Array` and an optional
profile name and return a Promise: `gopdfrabVerify(bytes, profile?)`, plus
`gopdfrabConvert(bytes, profile?)` in the full build. The details are in the
doc comments in `wasm/main.go` and `wasm/internal/jsapi`.

From JavaScript it's easier to use the npm package in [`npm/`](npm/README.md).
It wraps both builds in a typed API for browsers and Node.js and loads each one
only when it's first needed. It isn't published to npm yet, so build it with
`npm run build` in that directory:

```js
import { verify, convert } from "gopdfrab";

const result = await verify(pdfBytes, "pdfa2b");
```

For GitHub Actions there's a [PDF/A check action](action/README.md). It
verifies your PDFs, annotates the ones that fail and writes a job summary:

```yaml
- uses: voidrab/pdfa-action@v1
  with:
    paths: docs/
    profile: pdfa2b
```

On other CI systems, use the container image:
`docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work`.

## Performance

We compared PDF/A-1b verification against the Java tools
[veraPDF](https://verapdf.org/) and
[PDFBox Preflight](https://pdfbox.apache.org/) on the Isartor and veraPDF test
files (773 in total). For startup and single files the JVM's startup time
dominates their numbers. See `benchmarks/README.md` for how we measured.

| Benchmark                       | vs veraPDF  | vs PDFBox Preflight |
| ------------------------------- | ----------- | ------------------- |
| Startup time                    | 149x faster | 22x faster          |
| Single file (cold, median file) | 160x faster | 50x faster          |
| Batch throughput                | 20x faster  | 15x faster          |
| Batch peak memory               | 11x smaller | 15x smaller         |
| Deployment footprint            | 9x smaller  | 3x smaller          |

Since gopdfrab reads untrusted files, it's fuzzed. `internal/pdfgen` generates
broken PDFs from a seed and feeds them to Go's native fuzzer, covering the whole
pipeline. The fuzz targets also check that repeated runs give byte-identical
output, and that anything a conversion calls valid really verifies as valid.
Every saved seed is replayed on each `go test` run.

```sh
go test -run '^$' -fuzz=FuzzOpenBytes        -fuzztime=60s ./internal/pdf/
go test -run '^$' -fuzz=FuzzConvertRoundTrip -fuzztime=60s .
```

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) explains the test suites and corpora and
walks through common changes. [ARCHITECTURE.md](ARCHITECTURE.md) gives a map of
the code.

The most helpful thing you can send is a PDF that gopdfrab gets wrong, one that
fails when it shouldn't or passes when it shouldn't. Please attach it to an
[issue](https://github.com/voidrab/gopdfrab/issues/new/choose).

For code, keep each pull request to one change and include a test. New checks
are mostly a data change in the check registry; CONTRIBUTING.md shows how.

Before your first pull request is merged, you'll be asked to sign the
[Contributor Licence Agreement](CLA.md) once, so the code can be released under
both licences. You keep your copyright. A bot will ask you about it when you
open the pull request.

## Security

If you think you've found a vulnerability, please follow
[SECURITY.md](SECURITY.md) rather than opening a public issue.

## License

gopdfrab is dual-licensed under the GNU AGPL 3.0 and a commercial licence.
[Get in touch](mailto:contact@voidrab.com) about commercial licensing.

gopdfrab includes third-party fonts and ICC profiles, which end up embedded in
converted files. [NOTICE](NOTICE) lists where each comes from and its licence.
