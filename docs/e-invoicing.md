# E-invoicing: ZUGFeRD, Factur-X, XRechnung and UBL

[← README](../README.md)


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

## Creating an invoice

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

## Verifying an invoice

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

## Checking the invoice content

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

## Comparing the XML with the visible invoice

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

## Standalone invoice XML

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

## Reading an invoice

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

## Exporting invoices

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

## Building an invoice in Go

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

