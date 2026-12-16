# Library guide

[← README](../README.md)


```bash
go get github.com/voidrab/gopdfrab
```

This guide describes the most common uses of the library. The complete API
reference is available on
[pkg.go.dev](https://pkg.go.dev/github.com/voidrab/gopdfrab).

## Verifying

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

`VerifyAll(paths, profile)` verifies several files concurrently and returns
one `FileResult` per path, each with the fields `Path`, `Result` and `Err`.

A file that is used repeatedly can be opened as a `Document`.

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

Programs that only verify documents can import
`github.com/voidrab/gopdfrab/verify` instead. This package provides the same
verification API, including invoice verification, but does not include the
converter, which reduces the size of a WebAssembly build by more than half.

## Inspecting issues

Each `PDFError` provides the `Check` that reported it, the page it was found
on and its messages, and `Result` offers methods to group the issues.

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

`Result`, `PDFError` and `Check` are serialized to a stable JSON format.

## Converting

`Convert` produces a PDF/A-conformant copy of a document. It first applies a
set of standard repairs and then alternates between verification and targeted
repairs. A page is rasterized only when it cannot be repaired in any other way.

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

`ConvertAll(paths, profile)` converts several files concurrently. For batches
that are too large to keep all results in memory, `ConvertEach` passes each
result to a callback as soon as it is complete and closes it afterwards. The
batch stops when the callback returns an error.

## Content lost in conversion

A document can conform to PDF/A and still differ visually from the original.
For this reason the result reports lost content separately from
`cr.Result.Valid`.

- `cr.RasterizedPages` lists the pages that were replaced by an image, and
  `cr.RasterDrops` lists the elements that the rasterizer could not draw on
  those pages.
- `cr.LostObjects` lists content that could not be carried over, such as
  unresolvable objects, streams that cannot be decoded, embedded files or
  annotations that the PDF/A level does not permit, hidden layers, and digital
  signatures, which become invalid when the file is rewritten.
- With `Options.CheckFidelity`, the input and the output are rendered with the
  same rasterizer and compared page by page in `cr.Fidelity`. `Blanked()`
  reports a page that has lost its content.

```go
cr, _ := gopdfrab.ConvertContext(ctx, path, gopdfrab.PDFA1B,
    gopdfrab.Options{CheckFidelity: true})
for _, pf := range cr.Fidelity {
    if pf.Blanked() {
        log.Printf("page %d lost its content during conversion", pf.Page)
    }
}
```

## Options, cancellation and limits

Each entry point has a variant with the suffix `Context` that accepts a
`context.Context` and an `Options` value. These variants are `VerifyContext`,
`VerifyBytesContext`, `VerifyAllContext`, `ConvertContext`,
`ConvertBytesContext`, `ConvertAllContext`, `ConvertEachContext`,
`VerifyInvoiceContext`, `VerifyInvoiceBytesContext`, `ConvertInvoiceContext`
and `ConvertInvoiceBytesContext`. The zero value of `Options` selects the
defaults.

```go
cr, err := gopdfrab.ConvertContext(ctx, path, gopdfrab.PDFA1B, gopdfrab.Options{
    Password:      []byte("secret"), // decrypt an encrypted input
    RasterDPI:     300,              // raster fallback resolution (default 150)
    MaxIterations: 8,                // verify/fix loop bound (default 4)
    Workers:       4,                // batch concurrency (default runtime.NumCPU)
})
```

`Password` is used when the file is opened. For a `Document`, use
`OpenWithPassword` or `OpenBytesWithPassword` instead. Cancellation is checked
between repair iterations and raster passes, and the batch functions stop
starting new files once the context is cancelled.

As a protection against decompression bombs, a single stream is decoded to at
most 256 MB by default. The limits apply to the whole process and are set once
at startup, for example with
`gopdfrab.SetLimits(gopdfrab.Limits{MaxDecodedStreamBytes: 512 << 20})`. A
field set to zero restores its default, and `CurrentLimits` and
`DefaultLimits` return the values in effect.

## Errors and damaged files

The following errors can be matched with `errors.Is`.

| Error                           | Meaning                                                                      |
| ------------------------------- | ---------------------------------------------------------------------------- |
| `gopdfrab.ErrNotPDF`            | the input is not a PDF (no `%PDF-` header)                                   |
| `gopdfrab.ErrDamaged`           | the cross-reference or trailer structure could not be parsed                 |
| `gopdfrab.ErrEncrypted`         | an encryption scheme gopdfrab does not implement                             |
| `gopdfrab.ErrPasswordRequired`  | a correct password is required to open the file                              |
| `gopdfrab.ErrUnresolvableGraph` | `Convert` could not resolve the object graph, so no output was produced      |
| `gopdfrab.ErrInternal`          | a defect in gopdfrab, recovered from a panic; please report it with the file |

Less severe damage does not cause the document to fail. It is reported as an
issue, and all other checks are still performed. A conversion that had to
remove an object never reports its result as valid.

## Rendering pages

For use in a viewer, a `Document` provides access to individual pages.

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

Positions are given in points from the top-left corner of the displayed page.
A render stops shortly after its context is cancelled. Decoded images, up to
64 MB, and glyph outlines are cached between renders.

## Checking signatures

`Signatures` reads the signed signature fields of a document and checks each
of them.

```go
sigs, err := doc.Signatures(ctx, gopdfrab.SignatureOptions{}) // nil Roots: the system's
for _, s := range sigs {
    fmt.Println(s.Field, s.Status, s.Name, s.Time) // s.Signer is the certificate
    for _, c := range s.Checks {
        fmt.Println(" ", c.Name, c.Result, c.Detail)
    }
}
```

`Status` is the most severe result among the individual checks.

| Status                 | Condition                                                                                          |
| ---------------------- | -------------------------------------------------------------------------------------------------- |
| `SignatureInvalid`     | the signed bytes or the signature value do not match, or the signer's certificate was revoked      |
| `SignatureUnsupported` | the signature could not be checked                                                                 |
| `SignatureModified`    | the document was changed after signing, beyond further signatures and their validation data        |
| `SignatureUntrusted`   | the signer's certificate does not chain to a trusted root at the time of signing                   |
| `SignatureValid`       | none of the above                                                                                  |

`Widgets` returns the position of each field on its page as a box, in the same
form as for links. `SignatureOptions.ExtraRoots` adds trust anchors that are
tried after `Roots`. This is intended for certificates such as the qualified
authorities of the EU trusted lists, which are not part of the operating
system's certificate store. These certificates do not need to be self-signed.

The checks are performed without network access. Revocation is checked only
against the CRLs and OCSP responses contained in the document, either in its
signatures or in its document security store. The supported signature formats
are `adbe.pkcs7.detached`, `adbe.pkcs7.sha1`, `ETSI.CAdES.detached` and
`ETSI.RFC3161` document timestamps, signed with RSA (PKCS #1 v1.5 or PSS),
ECDSA or Ed25519.

## Substitute fonts

When a document uses fonts that are not embedded, gopdfrab uses bundled
substitute fonts for rendering and embeds them during conversion. The bundled
fonts are Liberation Sans, Serif and Mono and two Noto symbol fonts, with a
compressed size of about 3.1 MB. They are included by default. A build with
the `gopdfrab_nofonts` tag excludes them, so that a program can load them only
when a document requires one, for example a WebAssembly build that is served
over the network.

```go
// name is one of gopdfrab.FontFiles(), as in internal/fontsubst/fonts;
// the source returns its gzip-compressed bytes.
gopdfrab.SetFontSource(func(name string) ([]byte, error) { return fetch("fonts/" + name) })
err := gopdfrab.PreloadFonts() // optional: load them all now
```

If a font cannot be loaded, rendering omits the glyphs that require it. A
conversion loads all fonts in advance and fails if one of them cannot be
loaded.

