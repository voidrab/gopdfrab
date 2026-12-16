<div align="center">

<img height="40" alt="gopher-hero" src="https://github.com/user-attachments/assets/0dbf8186-0e72-4975-82cf-9872bd23b539" />

# gopdfrab

**A Go library and command-line tool for PDF/A and ZUGFeRD / Factur-X electronic invoices**

[![Go Reference](https://pkg.go.dev/badge/github.com/voidrab/gopdfrab.svg)](https://pkg.go.dev/github.com/voidrab/gopdfrab)
[![codecov](https://codecov.io/gh/voidrab/gopdfrab/branch/main/graph/badge.svg)](https://codecov.io/gh/voidrab/gopdfrab)
[![Mentioned in Awesome Go](https://awesome.re/mentioned-badge.svg)](https://github.com/avelino/awesome-go)

[Website and documentation](https://gopdfrab.voidrab.com) ·
[Convert in the browser](https://gopdfrab.voidrab.com/convert) ·
[Validate in the browser](https://gopdfrab.voidrab.com/validate) ·
[PDF/A error reference](https://gopdfrab.voidrab.com/pdfa-errors) ·
[Benchmarks](https://gopdfrab.voidrab.com/benchmarks)

</div>

---

gopdfrab verifies PDF documents against the PDF/A archiving standard and
converts documents that do not conform. It also reads, verifies and creates
ZUGFeRD and Factur-X electronic invoices, which are PDF/A-3 documents with the
invoice data embedded as XML. It is written in pure Go and is available as a library, a command-line tool, a container image, a
GitHub Action, and as WebAssembly.

## Features

- Verification and conversion for PDF/A-1b, PDF/A-2b and PDF/A-3b. gopdfrab
  passes the Isartor test suite and the veraPDF test suites for all three
  levels.
- Support for ZUGFeRD 1.0, ZUGFeRD 2.0 and Factur-X / ZUGFeRD 2.1 and later,
  including the XRECHNUNG profile. These formats are used for EN 16931
  electronic invoicing in Germany and France. gopdfrab extracts the embedded
  invoice XML, checks the invoice container and its metadata, and creates a
  conformant invoice from any PDF and its XML.
- Standalone invoice XML. gopdfrab reads and judges Cross Industry Invoice and
  UBL 2.1 invoices and credit notes, such as XRechnung and Peppol BIS Billing
  files, without a PDF, shows an invoice as a readable HTML page, exports its
  content as JSON, CSV or a DATEV Buchungsstapel, and builds CII invoice XML
  from Go code.
- Conversion repairs fonts, colour spaces, metadata, annotations and embedded
  files in place and rasterizes a page only when no other repair is possible.
  Each conversion reports which content could not be carried over.
- Structural verification and repair of plain PDF files against the
  [Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
  decryption (RC4 40/128, AES-128 and AES-256), page rendering, and extraction
  of text positions and links.
- Offline verification of digital signatures, covering integrity, signer
  trust, timestamps, embedded revocation data and changes made after signing.

## Contents

- [Installation](#installation)
- [Quick start](#quick-start)
- [Electronic invoices with ZUGFeRD and Factur-X](#electronic-invoices-with-zugferd-and-factur-x)
- [Command-line tool](#command-line-tool)
- [Library guide](#library-guide)
- [Profiles and checks](#profiles-and-checks)
- [WebAssembly, npm and CI](#webassembly-npm-and-ci)
- [Performance](#performance)
- [Contributing](#contributing)
- [Security](#security)
- [License](#license)

## Installation

| Platform              | Command or source                                                                                  |
| --------------------- | -------------------------------------------------------------------------------------------------- |
| Go library            | `go get github.com/voidrab/gopdfrab`                                                               |
| Go command-line tool  | `go install github.com/voidrab/gopdfrab/cmd/gopdfrab@latest`                                       |
| Linux, macOS, Windows | an archive from the [releases](https://github.com/voidrab/gopdfrab/releases), with `checksums.txt` |
| Homebrew (macOS)      | `brew install --cask voidrab/tap/gopdfrab`                                                         |
| Scoop (Windows)       | `scoop bucket add voidrab https://github.com/voidrab/scoop-bucket` then `scoop install gopdfrab`    |
| Docker                | `docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work`                            |

## Quick start

The following commands verify a directory of PDF files, convert a file to
PDF/A-2b, and create and then verify an electronic invoice.

```bash
gopdfrab verify docs/                              # verify every PDF in a directory against PDF/A-1b
gopdfrab convert --profile pdfa2b in.pdf out.pdf   # convert a PDF to PDF/A-2b
gopdfrab invoice embed in.pdf invoice.xml out.pdf  # create a ZUGFeRD / Factur-X invoice
gopdfrab invoice verify out.pdf                    # verify the invoice
```

The same verification and conversion in Go looks like this.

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

## Electronic invoices with ZUGFeRD and Factur-X

A ZUGFeRD or Factur-X invoice is a PDF/A-3 document with the invoice data
attached as UN/CEFACT Cross Industry Invoice (CII) XML. The PDF is the
human-readable invoice, and the XML is processed by accounting software. The
attachment has a fixed file name and is declared in the document's XMP
metadata. ZUGFeRD 2.1 and later are identical to Factur-X, and gopdfrab also
reads the earlier ZUGFeRD 1.0 and 2.0 formats.

```go
// Create an invoice from any PDF and its XML.
cr, err := gopdfrab.ConvertInvoice("invoice.pdf", gopdfrab.Invoice{XML: xml}) // or ConvertInvoiceBytes, doc.ConvertInvoice

// Verify an invoice against PDF/A-3b, the container rules and EN 16931.
res, err := gopdfrab.VerifyInvoice(path) // or VerifyInvoiceBytes, doc.VerifyInvoice
fmt.Println(res.Valid, res.PDFA.Valid)   // a conformant invoice; PDF/A-3b conformance alone
for _, iss := range res.Issues {
    fmt.Println(iss.Severity, iss.Code, iss.Message) // e.g. error xmp-file-name ...
}
for _, r := range res.Rules {
    fmt.Println(r.Severity, r.Code, r.Message) // e.g. error BR-CO-15 ...
}
for _, f := range res.Visible.Missing() {
    fmt.Println(f.Term, f.Name, f.Value) // e.g. BT-115 amount due for payment 119.00
}

// Read the embedded invoice.
inv, err := doc.Invoice() // ErrNoInvoice when there is none
fmt.Println(inv.FileName, inv.Flavor, inv.Profile, inv.ID) // factur-x.xml, Factur-X / ZUGFeRD 2.1+, EN 16931, INV-1
os.WriteFile("invoice.xml", inv.XML, 0o644)
```

```bash
gopdfrab invoice verify invoices/                  # PASS or FAIL per file, with invoice, EN 16931 and PDF/A-3b issues
gopdfrab invoice extract -o invoice.xml in.pdf     # write the embedded XML to a file (-o - for stdout)
gopdfrab invoice embed in.pdf invoice.xml out.pdf  # create a PDF/A-3b invoice
gopdfrab invoice verify xrechnung.xml              # judge a standalone CII or UBL XML file
gopdfrab invoice show --lang en in.pdf             # write the invoice as a readable HTML page
gopdfrab invoice export --format csv invoices/     # write the invoices' content as JSON, CSV or DATEV
```

### Creating an invoice

`ConvertInvoice` converts the PDF to PDF/A-3b and attaches the XML. An invoice
that the document already contains is replaced. The values that the
specifications prescribe are taken from the guideline identifier in the XML,
so in most cases only the XML has to be passed. These values are the profile
(MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED or XRECHNUNG), the file name
(`factur-x.xml`, or `xrechnung.xml` for XRECHNUNG), the `AFRelationship` and
the four XMP properties with their extension schema. The relationship defaults
to `Data`, which is the value used in the official FeRD samples, and
`Alternative` and `Source` are also permitted.

Each of these values can be overridden through the fields of `Invoice`. A
value that contradicts the XML or the specification is rejected with an error
that matches `ErrInvalidInvoice`. The remaining XMP metadata of the document
is preserved.

On the command line, `invoice embed` accepts `--profile`, `--relationship` and
`--name` for values that the XML does not determine, as well as the `--dpi`,
`--max-iterations`, `--json` and `--detail` flags of `convert`. All `invoice`
subcommands accept `--password`.

### Verifying an invoice

`VerifyInvoice` checks the document against PDF/A-3b, with the result in
`res.PDFA`, and against the ZUGFeRD and Factur-X rules for the attachment and
its metadata. Each problem is reported as an `InvoiceIssue` with a `Code` that
remains stable across releases.

| Code                                                                           | Rule                                                                                  |
| ------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------- |
| `no-invoice`, `several-invoices`                                               | exactly one embedded file is named as an invoice                                      |
| `not-associated`, `relationship`                                               | it is in the catalog's `AF` array, with `AFRelationship` Data, Source or Alternative  |
| `mime-type`, `file-name`, `flavor-mismatch`                                    | it is `text/xml` or `application/xml` and has the name its format version requires    |
| `xml-malformed`, `xml-root`, `guideline`, `invoice-unreadable`                 | it is CII XML whose guideline identifies a profile                                    |
| `pdfa-part`, `xmp-missing`, `xmp-undeclared`, `xmp-flavor`, `xmp-malformed`    | the XMP declares PDF/A-3 and the invoice properties                                   |
| `xmp-document-type`, `xmp-file-name`, `xmp-version`, `xmp-conformance-level`   | the properties match the embedded file                                                |

An `InvoiceWarning` describes a deviation that readers tolerate, such as a
second invoice or a file name in the wrong case. Only an `InvoiceError` causes
`Valid` to be false.

### Checking the invoice content

`VerifyInvoice` also judges the content of the XML against the business rules
of EN 16931, with the result in `res.Rules`. The rules cover the required
terms (BR-01 to BR-65 where the CII binding has them), the calculation of the
totals (BR-CO), the number of decimals (BR-DEC), the VAT categories S, Z, E,
AE, K, G, O, L and M, and the code lists (BR-CL), whose values are those of
CEN's validation artefacts 1.3.17. The syntax binding rules of the same
release are checked too: the CII-SR and CII-DT rules for CII, and the UBL-SR,
UBL-CR and UBL-DT rules for UBL. They say which elements and attributes of the
syntax an invoice may use and how often; most of them are warnings, such as
an element EN 16931 has no use for. Each finding is an `InvoiceIssue` whose `Code` is the rule
identifier, such as `BR-CO-15`, and a rule whose flag is fatal is an
`InvoiceError` that makes `Valid` false. The checks follow the semantics of
the CEN Schematron, including its tolerance of one unit when the VAT amount of
a category is compared with its taxable amount times the rate, and the rule
of a Schematron pattern that an element is judged only by the first rule
whose context it matches. They are written in Go without Java or Schematron,
and the message of a syntax rule names the element it is about.

When the guideline identifies an XRechnung, the rules of the German CIUS from
KoSIT's XRechnung Schematron 2.6.0 apply as well: the BR-DE rules, such as
the Leitweg-ID, the seller contact and the Skonto syntax, and the BR-TMP
rules. The extension guideline adds the BR-DEX rules, and the CVD guideline
for clean vehicles adds the BR-DE-CVD rules. KoSIT also merges 21 rules of
Peppol BIS Billing 3.0 into its Schematron, and they apply to every
XRechnung, CII and UBL alike: the business process (BT-23) and the electronic
addresses of seller and buyer (BT-34, BT-49) are required, no element may be
empty, allowances and charges state their percentage and base amount
together, line periods lie within the invoice period, and the line net
amount follows from quantity and price (PEPPOL-EN16931-R001, R005, R008, R010,
R020, R040 to R044, R046, R053 to R055, R061, R101, R110, R111, R120, R121 and
R130, with KoSIT's changes to them). The severities are those of KoSIT's
validator configuration, so for an XRechnung an unknown unit code is a
warning while CII-SR-452, 453, 454, 465 and 466 are errors, and R120 is a
warning.

EN 16931 applies to the BASIC, EN 16931, EXTENDED and XRECHNUNG profiles of
ZUGFeRD 2 and Factur-X, and `res.RulesChecked` reports whether the rules were
applied. MINIMUM and BASIC WL invoices and ZUGFeRD 1.0 are not checked. An
EXTENDED invoice may use elements that the CII binding of EN 16931 forbids,
so of the CII syntax rules only CII-SR-452, 453, 454, 465 and 466 are
checked for it, as warnings. The XML Schema of the syntax is not checked.
BR-CO-05 to BR-CO-08 cannot fail in CII and BR-CO-25 is not part of
the CEN Schematron for CII, so neither is checked. Where an invoice repeats a
term that EN 16931 allows once, such as the contact of a party, only the first
one is judged.

### Comparing the XML with the visible invoice

In Germany the XML is the binding invoice when it differs from the PDF, while
the invoice is usually checked and approved by reading the PDF. `VerifyInvoice`
therefore looks for the key values of the XML in the text of the pages, with
the result in `res.Visible`. These values are the invoice number, the issue
and due dates, the totals without and with VAT, the VAT total, the amount due,
the payee's IBAN and the seller's VAT identifier. The search ignores white
space and letter case and accepts the usual ways of writing amounts and
dates, such as `1.234,56`, `1,234.56`, `05.03.2026` and `March 5, 2026`.

A value that the PDF does not show is listed by `res.Visible.Missing()`. It
does not affect `Valid`, because text drawn without a character map cannot be
read, and a scanned PDF has no text at all (`res.Visible.HasText` is false).
The comparison needs the page text, so it runs in the `gopdfrab` package and
the full WebAssembly build. The `verify` package checks the rules but leaves
`Visible` unchecked.

The official FeRD sample invoices serve as a test corpus.
`scripts/fetch-zugferd-samples.sh` downloads them into `tests/zugferd/` and
verifies their hashes, and `tests/zugferd/manifest.json` records the expected
result for each sample. The tests also convert each sample with
`ConvertInvoice`. Because FeRD publishes the samples without a licence, they
are downloaded at test time and not stored in the repository.

### Standalone invoice XML

XRechnung invoices are usually exchanged as the XML alone, without a PDF.
`ReadInvoiceXML` reads the business content of such a file into an
`InvoiceData`, which holds the terms of EN 16931 by their BT and BG numbers,
and `VerifyInvoiceXML` (or `VerifyInvoiceXMLContext`) judges it by the rules
that `VerifyInvoice` applies to an embedded invoice, with the same result
fields: `Valid`, `Rules`, `RulesChecked`, `Profile` and `Guideline`. Both are
also in the `verify` package.

```go
res, err := gopdfrab.VerifyInvoiceXML(xml) // or ReadInvoiceXML to read without judging
fmt.Println(res.Valid, res.Profile, res.RulesChecked) // true XRECHNUNG true
for _, r := range res.Rules {
    fmt.Println(r.Severity, r.Code, r.Message) // e.g. warning BR-DE-TMP-32 ...
}
```

The XML can be a Cross Industry Invoice (ZUGFeRD 2, Factur-X, XRechnung CII)
or a UBL 2.1 `Invoice` or `CreditNote` (XRechnung UBL, Peppol BIS Billing
3.0). `InvoiceData.Syntax` says which: `InvoiceSyntaxCII`, `InvoiceSyntaxUBL`
or, for a ZUGFeRD 1.0 file that is read but not judged, `InvoiceSyntaxZUGFeRD1`.
A UBL invoice is judged by the same EN 16931 rules, and by the XRechnung rules
for an XRechnung, when its specification identifier is the plain EN 16931 one,
that of Peppol BIS Billing 3.0 or that of XRechnung, which is the same URN for
CII and UBL. Other identifiers are read but not judged, and `RulesChecked` is
false. A UBL invoice is judged by the UBL syntax rules (UBL-SR, UBL-CR and
UBL-DT) instead of the CII ones; the Peppol BIS rules apply to it when it is
an XRechnung, as KoSIT's validator applies them, and not to other Peppol BIS
invoices. A UBL
invoice has no container flavor, so `Flavor` of the result is empty. ZUGFeRD
and Factur-X require CII, so `ConvertInvoice` refuses a UBL invoice, which
cannot be embedded in a PDF.

`gopdfrab invoice verify` takes XML files as well as PDFs, told apart by their
content, and prints the same lines for both. When it walks a directory, it
takes the `.xml` files whose root element is an invoice's (CII, ZUGFeRD 1.0 or
UBL) and leaves other XML alone, so that a `pom.xml` in the tree is not an
error. A file named on the command line is judged whatever it is. The
WebAssembly builds register `gopdfrabVerifyInvoiceXML(bytes)` for the same
purpose.

### Reading an invoice

`RenderInvoiceHTML(data, lang)` renders the content as a self-contained HTML
page for people: the parties, dates, lines, allowances and charges, VAT
breakdown, totals, payment means and notes. `lang` is `"de"` or `"en"`, which
also sets the number format. The page carries its own CSS and no script,
font, image or link, and every value is escaped, so it is safe to show for an
invoice from an unknown sender. It shows what the XML states and does not
judge it. `ErrInvoiceLanguage` is returned for another language.

```bash
gopdfrab invoice show --lang en invoice.xml -o invoice.html   # or a PDF with an embedded invoice
```

`gopdfrab invoice show` takes a PDF or an XML file and writes the page to
standard output or to the file named by `-o`. `--lang` chooses the language
(default `de`). In the browser, `gopdfrabRenderInvoice(bytes, lang?)` does the
same.

### Exporting invoices

The content of an invoice can be handed on to bookkeeping software.

```go
data, _ := gopdfrab.ReadInvoiceXML(xml)
j, err := gopdfrab.InvoiceJSON(data) // one JSON document
err = gopdfrab.WriteInvoiceCSV(os.Stdout, []*gopdfrab.InvoiceData{data}, gopdfrab.InvoiceCSVOptions{Lines: true})
err = gopdfrab.WriteInvoiceDATEV(f, []*gopdfrab.InvoiceData{data}, gopdfrab.InvoiceDATEVOptions{
    ConsultantNumber: 1001, ClientNumber: 20001,
})
if errors.Is(err, gopdfrab.ErrInvoiceBUKeyRequired) { /* give a BU key */ }
```

`InvoiceJSON` writes camelCase keys, with amounts as strings exactly as the
XML has them, never as floats. `WriteInvoiceCSV` writes one row per invoice,
or with `InvoiceCSVOptions.Lines` one row per invoice line, with semicolons
and decimal commas so that German Excel opens it, and `Separator` and
`DecimalPoint` change that. A text that starts with `=`, `+`, `-` or `@`, a tab
or a carriage return is written with a leading apostrophe, because a
spreadsheet would run it as a formula; amounts and dates are never changed.
The export writes what the invoice states and does not judge it, so call
`VerifyInvoiceXML` first. These functions are also in the `verify` package.

`WriteInvoiceDATEV` writes invoices received as a DATEV Buchungsstapel (EXTF,
format version 700, Windows-1252): a booking per VAT category and rate, from an
expense account to the creditor's account. The accounts and the BU keys are
defaults for SKR03 and a starting point only. **Confirm the accounts and the
BU keys with the tax advisor, and test-import the first file into the DATEV
software before relying on the layout**: it was written from the format
description and has not been checked against the current DATEV specification.
A rate without a BU key, and a reverse charge (AE) or intra-community (K)
invoice without a key for its category, fail with `ErrInvoiceBUKeyRequired`
instead of being guessed.

```bash
gopdfrab invoice export --format json invoice.pdf
gopdfrab invoice export --format csv --lines -o lines.csv invoices/
gopdfrab invoice export --format datev --consultant 1001 --client 20001 -o EXTF_invoices.csv invoices/
```

`invoice export` reads each argument as a PDF with an embedded invoice or as
an XML file, and walks a directory for PDFs and invoice XML. A PDF found in a
directory that carries no invoice is skipped with a note, but a file named on
the command line that cannot be read stops the export, so that no invoice is
left out of the books unnoticed. JSON of several invoices is an array.

| Flag                   | Meaning                                                                   |
| ---------------------- | ------------------------------------------------------------------------- |
| `--format`             | `json`, `csv` or `datev` (required)                                       |
| `-o`                   | output path (default: standard output)                                    |
| `--lines`              | `csv`: one row per invoice line                                           |
| `--decimal-point`      | `csv`: amounts with a point instead of a comma                            |
| `--separator`          | `csv`: field separator (default `;`)                                      |
| `--consultant`         | `datev`: the consultant number, Beraternummer (required)                  |
| `--client`             | `datev`: the client number, Mandantennummer (required)                    |
| `--fiscal-year-start`  | `datev`: first day of the fiscal year, `YYYY-MM-DD`                       |
| `--creditor-account`   | `datev`: the creditor's account, Gegenkonto (default 70000)               |
| `--expense-account`    | `datev`: the default expense account (default 4900)                       |
| `--bu-key`             | `datev`: a BU key as `RATE=KEY` or `CATEGORY=KEY`, such as `19=9`; repeatable |

In the browser, `gopdfrabExportInvoice(bytes, format)` returns the JSON or CSV
text of a PDF's or an XML's invoice. DATEV is left to the Go API and the
command line, because it needs the client's numbers and the tax advisor's
accounts.

### Building an invoice in Go

An `InvoiceData` made in code can be written as CII XML. `NewInvoiceAmount` and
`NewInvoiceDate` make amounts and dates, `CompleteInvoice` fills the amounts
that follow from the others (line net amounts, totals and the VAT breakdown,
with EN 16931's rounding), and `BuildInvoiceXML` writes the XML for one of the
guidelines `InvoiceGuidelineEN16931`, `InvoiceGuidelineXRechnung`,
`InvoiceGuidelineFacturXBasic` and `InvoiceGuidelineFacturXExtended`.

```go
amount := func(s string) gopdfrab.InvoiceAmount { a, _ := gopdfrab.NewInvoiceAmount(s); return a }
inv := &gopdfrab.InvoiceData{
    ID: "RE-2026-0001", TypeCode: "380", Currency: "EUR",
    IssueDate: gopdfrab.NewInvoiceDate(time.Now()),
    // seller, buyer, payment means ...
    Lines: []gopdfrab.InvoiceLine{{ID: "1", Name: "Rabbit hutch", Quantity: amount("2"), Unit: "H87",
        NetPrice: amount("50.00"), VATCategory: "S", VATRate: amount("19")}},
}
err := gopdfrab.CompleteInvoice(inv)
xml, err := gopdfrab.BuildInvoiceXML(inv, gopdfrab.InvoiceGuidelineXRechnung)
res, err := gopdfrab.VerifyInvoiceXML(xml)               // judge it before it goes out
cr, err := gopdfrab.ConvertInvoiceBytes(pdf, gopdfrab.Invoice{XML: xml}) // or send the XML alone
```

The builder does not judge what it writes. A value that is present is never
changed by `CompleteInvoice`, so an amount that is wrong stays wrong and
`VerifyInvoiceXML` reports it. The VAT breakdown it makes has no exemption
reason, which a category E, AE, K, G or O invoice needs to add. Only CII is
written, and the builder is in the `gopdfrab` package only, not in `verify`.
`ExampleBuildInvoiceXML` builds a small XRechnung, embeds it in a PDF and
verifies it.

## Command-line tool

```bash
gopdfrab verify docs/                     # verify every PDF in a directory
gopdfrab verify --json report.pdf         # machine-readable output
gopdfrab convert in.pdf out.pdf           # convert to PDF/A-1b
gopdfrab convert --profile pdfa2b in.pdf  # convert to PDF/A-2b
gopdfrab convert --dpi 300 in.pdf         # set the resolution of the raster fallback
```

The subcommands are `verify`, `convert`, `invoice`, `version` and `help`. `invoice` has the subcommands `verify`, `extract`, `embed`, `show` and `export`, which the sections on electronic invoices describe. The
exit code is `0` for a conformant file, `1` for a non-conformant file and `2`
for an error. `verify` searches directories recursively and prints its results
in a format that scripts can parse.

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

Each issue line combines all reports of the same check and message. It shows
the clause and subclause, the number of reports, the affected pages (`doc` for
the document level) and the number of distinct objects. With `--detail` the
output contains one line per page and object, and `--json` lists every
occurrence. `convert` prints the profile, the input and output paths and the
number of iterations, followed by any rasterized pages, removed features and
lost objects, and finally `result: conformant` or the issues that remain.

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

This guide describes the most common uses of the library. The complete API
reference is available on
[pkg.go.dev](https://pkg.go.dev/github.com/voidrab/gopdfrab).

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

### Inspecting issues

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

### Converting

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

### Content lost in conversion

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

### Options, cancellation and limits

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

### Errors and damaged files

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

### Rendering pages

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

### Checking signatures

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

### Substitute fonts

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

## Profiles and checks

gopdfrab provides five predefined profiles, `PDFA1B`, `Legacy1B`, `PDFA2B`,
`PDFA3B` and `PDF`. The `--profile` flag of the command-line tool refers to
them as `pdfa1b`, `legacy1b`, `pdfa2b`, `pdfa3b` and `pdf`, and the functions
`ProfileByName`, `Profiles` and `Profile.Name` map between the two. `Legacy1B`
reproduces the results of the older Isartor test suite. Profiles are
immutable, so `AddCheck`, `RemoveCheck` and `Clear` return a modified copy.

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

An eleventh group, `Checks.LogicalStructure` (6.8.x), applies only to
PDF/A-1a. `AllChecks()` therefore returns 207 checks over all eleven groups, 202 over the ten above.

Because clause numbers differ between the parts of PDF/A, a lookup by clause
requires the conformance level, as in `CheckByClauseIn(gopdfrab.A1B, "6.3.4", 1)`,
`ChecksForClauseIn` and `check.ClauseIn(level)`. The table above uses the
PDF/A-1 numbering. An issue reports the clause of the level under which it was
found (`PDFError.Level`). The older functions `CheckByClause` and
`ChecksForClause` are deprecated.

### PDF object-model conformance

`Checks.ObjectModel` contains six checks derived from the
[Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
a machine-readable form of the ISO 32000 object model. These checks determine
whether a file is a valid PDF, independently of PDF/A. The `PDF` profile
enables only these checks, and `ObjectModelOnly()` returns a separate copy of
that profile.

```go
res, err := gopdfrab.VerifyObjectModel(path) // or VerifyObjectModelBytes, doc.VerifyObjectModel
cr, err := gopdfrab.ConvertObjectModel(path) // or ConvertObjectModelBytes, doc.ConvertObjectModel
```

`ConvertObjectModel` applies every repair that is safe and preserves the
meaning of the document, and reports all other problems as residual issues.

## WebAssembly, npm and CI

The `wasm/` directory contains two `syscall/js` builds that run in a browser.

```bash
# verify only: about 6.2 MB
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o gopdfrab-verify.wasm ./wasm/verify
# verify and convert: about 15.1 MB
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o gopdfrab.wasm ./wasm
```

Each build registers global functions that accept a `Uint8Array` and an
optional profile name and return a Promise. These are
`gopdfrabVerify(bytes, profile?)` and, in the full build only,
`gopdfrabConvert(bytes, profile?)`. Both builds also register
`gopdfrabVerifyInvoice(bytes)`, which judges a ZUGFeRD or Factur-X invoice
and returns its embedded XML, and the full build registers
`gopdfrabConvertInvoice(pdf, xml)`, which makes one from a PDF and a CII
invoice. Both builds also register `gopdfrabVerifyInvoiceXML(bytes)` for a
standalone CII or UBL invoice, `gopdfrabRenderInvoice(bytes, lang?)` for its
HTML view and `gopdfrabExportInvoice(bytes, format)` for its JSON or CSV
export. The doc comments in `wasm/main.go` and `wasm/internal/jsapi`
describe them in detail.

The npm package in [`npm/`](npm/README.md) wraps both builds in a typed API
for browsers and Node.js and loads each build when it is first used. The
package is not yet published to the npm registry and is built with
`npm run build` in that directory.

```js
import { verify, convert } from "gopdfrab";

const result = await verify(pdfBytes, "pdfa2b");
```

The [PDF/A check action](action/README.md) verifies PDF files in GitHub
Actions workflows, adds an annotation for each file that fails and writes a
job summary. With `mode: invoice` it checks ZUGFeRD and Factur-X e-invoices
instead.

```yaml
- uses: voidrab/pdfa-action@v1
  with:
    paths: docs/
    profile: pdfa2b
```

Other CI systems can use the container image with
`docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work`.

## Performance

The following measurements compare PDF/A-1b verification by gopdfrab with the
Java-based tools [veraPDF](https://verapdf.org/) and
[PDFBox Preflight](https://pdfbox.apache.org/) on the combined Isartor and
veraPDF test corpora of 773 files. The startup and single-file figures of both
Java tools include the startup time of the Java virtual machine.
`benchmarks/README.md` describes the methodology.

| Benchmark                       | vs veraPDF  | vs PDFBox Preflight |
| ------------------------------- | ----------- | ------------------- |
| Startup time                    | 149x faster | 22x faster          |
| Single file (cold, median file) | 160x faster | 50x faster          |
| Batch throughput                | 20x faster  | 15x faster          |
| Batch peak memory               | 11x smaller | 15x smaller         |
| Deployment footprint            | 9x smaller  | 3x smaller          |

Because gopdfrab processes untrusted input, it is tested with fuzzing.
`internal/pdfgen` generates malformed PDF files from a seed for Go's native
fuzz targets, which cover the complete processing pipeline. The fuzz targets
also verify that repeated runs produce identical output and that a conversion
reported as valid passes verification again. All stored seeds are replayed on
every `go test` run.

```sh
go test -run '^$' -fuzz=FuzzOpenBytes        -fuzztime=60s ./internal/pdf/
go test -run '^$' -fuzz=FuzzConvertRoundTrip -fuzztime=60s .
```

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) describes the test suites and test corpora
and contains walkthroughs of common changes. [ARCHITECTURE.md](ARCHITECTURE.md)
gives an overview of the codebase.

The most useful contribution is a PDF file for which gopdfrab gives a wrong
result, either a file that fails although it conforms or a file that passes
although it does not. Such files can be attached to an
[issue](https://github.com/voidrab/gopdfrab/issues/new/choose).

Each pull request should contain one change and a test. New checks are mostly
a change to the data in the check registry, as described in CONTRIBUTING.md.

Contributors sign the [Contributor Licence Agreement](CLA.md) once, which
allows the codebase to be released under both licences. Contributors keep
their copyright. A bot requests the confirmation on the first pull request.

## Security

Suspected vulnerabilities should be reported as described in
[SECURITY.md](SECURITY.md) and not in a public issue.

## License

gopdfrab is dual-licensed under the GNU AGPL 3.0 and a commercial licence.
For commercial licensing, contact [contact@voidrab.com](mailto:contact@voidrab.com).

gopdfrab includes third-party fonts and ICC profiles, which are embedded in
converted files. [NOTICE](NOTICE) lists the source and licence of each.
