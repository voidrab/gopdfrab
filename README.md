<div align="center">

<img height="40" alt="gopher-hero" src="https://github.com/user-attachments/assets/0dbf8186-0e72-4975-82cf-9872bd23b539" />

# gopdfrab

**Check, fix and create standard-conformant PDFs and e-invoices, in pure Go.**

PDF/A · ZUGFeRD · Factur-X · XRechnung · EN 16931

[![Go Reference](https://pkg.go.dev/badge/github.com/voidrab/gopdfrab.svg)](https://pkg.go.dev/github.com/voidrab/gopdfrab)
[![codecov](https://codecov.io/gh/voidrab/gopdfrab/branch/main/graph/badge.svg)](https://codecov.io/gh/voidrab/gopdfrab)
[![Mentioned in Awesome Go](https://awesome.re/mentioned-badge.svg)](https://github.com/avelino/awesome-go)

[Website](https://gopdfrab.voidrab.com) ·
[Convert in the browser](https://gopdfrab.voidrab.com/convert) ·
[Validate in the browser](https://gopdfrab.voidrab.com/validate) ·
[PDF/A error reference](https://gopdfrab.voidrab.com/pdfa-errors) ·
[Benchmarks](https://gopdfrab.voidrab.com/benchmarks)

</div>

---

gopdfrab answers one question about a document: does it meet the standard it
has to meet, and if not, what is wrong and can it be fixed? It does this for
two kinds of document that belong together:

- **PDF/A archive files.** Verify PDFs against PDF/A-1b, 2b and 3b and convert
  the ones that do not conform.
- **Electronic invoices.** Verify, read and create ZUGFeRD and Factur-X
  invoices and standalone XRechnung and UBL invoice XML against EN 16931.

A ZUGFeRD or Factur-X invoice _is_ a PDF/A-3 file with the invoice XML
attached, so the PDF/A engine is also the foundation of the invoice checks. It
is written in pure Go with no Java, Ghostscript or cloud service, and runs as a
library, a command-line tool, a container, a GitHub Action and in the browser
as WebAssembly.

## What it does

| | PDF/A | E-invoices |
| --- | --- | --- |
| **Verify** | PDF/A-1b, 2b, 3b; passes the Isartor and veraPDF test suites | ZUGFeRD 1.0/2.x, Factur-X, XRechnung (CII and UBL), UBL 2.1; EN 16931 and XRechnung business rules |
| **Fix or create** | converts to PDF/A, repairing fonts, colour, metadata and more; reports what could not be kept | embeds invoice XML in any PDF as a PDF/A-3 invoice; builds CII XML from Go |
| **Read** | which clause failed, on which page and object | the invoice as JSON, CSV, a DATEV Buchungsstapel or a readable HTML page |

Also included: structural checks and repair of plain PDFs against the
[Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
decryption, page rendering, text and link extraction, and offline verification
of digital signatures.

## Quick start

```bash
go install github.com/voidrab/gopdfrab/cmd/gopdfrab@latest
```

```bash
gopdfrab verify docs/                              # is every PDF in docs/ valid PDF/A?
gopdfrab convert --profile pdfa2b in.pdf out.pdf   # make it PDF/A-2b
gopdfrab invoice embed in.pdf invoice.xml out.pdf  # turn a PDF and its XML into a ZUGFeRD / Factur-X invoice
gopdfrab invoice verify out.pdf xrechnung.xml      # check e-invoices, PDF or XML
```

The same in Go:

```go
res, err := gopdfrab.Verify("report.pdf", gopdfrab.PDFA2B)
fmt.Println(res.Valid, res.Summary())

cr, err := gopdfrab.Convert("report.pdf", gopdfrab.PDFA2B)
defer cr.Close()
err = cr.Save("report.pdfa.pdf")

inv, err := gopdfrab.VerifyInvoice("invoice.pdf") // PDF/A-3b, container and EN 16931 rules
for _, r := range inv.Rules {
    fmt.Println(r.Severity, r.Code, r.Message) // e.g. error BR-CO-15 ...
}
```

## Install

| Platform              | Command or source                                                                                  |
| --------------------- | -------------------------------------------------------------------------------------------------- |
| Go library            | `go get github.com/voidrab/gopdfrab`                                                               |
| Go command-line tool  | `go install github.com/voidrab/gopdfrab/cmd/gopdfrab@latest`                                       |
| Linux, macOS, Windows | an archive from the [releases](https://github.com/voidrab/gopdfrab/releases), with `checksums.txt` |
| Homebrew (macOS)      | `brew install --cask voidrab/tap/gopdfrab`                                                         |
| Scoop (Windows)       | `scoop bucket add voidrab https://github.com/voidrab/scoop-bucket` then `scoop install gopdfrab`    |
| Docker                | `docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work`                            |
| GitHub Actions        | [`voidrab/pdfa-action`](action/README.md), for PDF/A or, with `mode: invoice`, e-invoices          |
| Browser and Node.js   | WebAssembly builds and a typed [npm package](npm/README.md)                                        |

## Why gopdfrab

- **Fast and small.** Compared with veraPDF on 773 test files: 149x faster
  startup, 20x the batch throughput, 11x less memory. See
  [performance](docs/performance.md).
- **No dependencies to run.** One static binary or Go module: no JVM, no
  Ghostscript, no Schematron engine, no upload to a service.
- **Safe on untrusted input.** The whole processing pipeline is fuzzed, and the invoice HTML view
  carries no script or external resource.
- **Explains its results.** Each issue names its clause or rule (`6.3.4`,
  `BR-CO-15`, `BR-DE-21`) and where in the file it was found, with codes that
  stay stable across releases.

## Documentation

| Guide | What it covers |
| --- | --- |
| [E-invoicing](docs/e-invoicing.md) | creating, verifying, reading and exporting ZUGFeRD, Factur-X, XRechnung and UBL invoices; the rules checked |
| [Command-line tool](docs/cli.md) | subcommands, output format, exit codes and flags |
| [Library guide](docs/library.md) | verifying, converting, options and limits, errors, rendering, signatures, fonts |
| [Profiles and checks](docs/profiles.md) | PDF/A profiles, custom profiles, the check registry, plain-PDF object-model checks |
| [WebAssembly, npm and CI](docs/wasm-npm-ci.md) | browser builds, the npm package, the GitHub Action and other CI systems |
| [Performance](docs/performance.md) | benchmarks against veraPDF and PDFBox, and fuzzing |
| [API reference](https://pkg.go.dev/github.com/voidrab/gopdfrab) | every exported type and function |

## Contributing

The most useful contribution is a file for which gopdfrab gives a wrong
result: a PDF or invoice that fails although it conforms, or passes although it
does not. Attach it to an
[issue](https://github.com/voidrab/gopdfrab/issues/new/choose).
[CONTRIBUTING.md](CONTRIBUTING.md) describes the test suites and common changes,
and [ARCHITECTURE.md](ARCHITECTURE.md) gives an overview of the codebase. Each
pull request should contain one change and a test.

Contributors sign the [Contributor Licence Agreement](CLA.md) once, which
allows the codebase to be released under both licences. Contributors keep
their copyright. A bot requests the confirmation on the first pull request.

Suspected vulnerabilities should be reported as described in
[SECURITY.md](SECURITY.md) and not in a public issue.

## License

gopdfrab is dual-licensed under the GNU AGPL 3.0 and a commercial licence.
For commercial licensing, contact [contact@voidrab.com](mailto:contact@voidrab.com).

gopdfrab includes third-party fonts and ICC profiles, which are embedded in
converted files. [NOTICE](NOTICE) lists the source and licence of each.
