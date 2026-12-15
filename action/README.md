# PDF/A check

A GitHub Action that verifies PDF files against PDF/A-1b or PDF/A-2b, or
ZUGFeRD and Factur-X e-invoices against EN 16931, with
[gopdfrab](https://gopdfrab.voidrab.com). It annotates each file that does not
conform, writes a report to the job summary, and fails the step when you want
it to. The checker is a single static binary that passes the full Isartor and
veraPDF PDF/A-1b conformance suites.

Use it to keep generated documents archivable: invoices, reports, statements,
anything a build produces as PDF and someone must keep for years.

## Usage

```yaml
on: [push, pull_request]

jobs:
  pdfa:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      # ... the steps that produce your PDFs ...
      - uses: voidrab/pdfa-action@v1
        with:
          paths: |
            out/invoices/
            out/report.pdf
          profile: pdfa2b
```

It runs on Linux, macOS and Windows runners, on x64 and ARM64.

### E-invoices

With `mode: invoice`, each file is checked as a ZUGFeRD or Factur-X e-invoice:
against PDF/A-3b, the rules for the embedded XML and its metadata, the EN 16931
business rules and code lists, and, for an XRechnung, the KoSIT XRechnung
rules. This needs gopdfrab 1.10.0 or later. Point `paths` at the invoices only,
because a PDF without an embedded invoice fails.

```yaml
      - uses: voidrab/pdfa-action@v1
        with:
          mode: invoice
          paths: out/invoices/
```

Each failing invoice is annotated with its first error, such as `BR-CO-15` or
`xmp-missing`. The job log also lists the values of the XML that the visible
PDF does not show; they do not fail the step.

## Inputs

| Input      | Default   | Meaning                                                                                 |
| ---------- | --------- | --------------------------------------------------------------------------------------- |
| `mode`     | `pdfa`    | `pdfa`: check against `profile`; `invoice`: check ZUGFeRD and Factur-X e-invoices        |
| `paths`    | `.`       | Files or directories, one per line; directories are searched recursively for PDFs      |
| `profile`  | `pdfa1b`  | `pdfa1b`, `legacy1b`, `pdfa2b`, or `pdf` (structure only); ignored in invoice mode      |
| `version`  | `latest`  | The gopdfrab version, such as `1.8.0`. Pin it for reproducible builds                   |
| `fail-on`  | `invalid` | `invalid`: fail when a file does not conform or cannot be read; `error`: only when one cannot be read; `never` |
| `annotate` | `true`    | Annotate each failing file (the runner shows the first 10)                              |
| `summary`  | `true`    | Write a report to the job summary                                                       |
| `token`    | `github.token` | Used only to look up the latest release                                            |

## Outputs

| Output    | Meaning                                         |
| --------- | ----------------------------------------------- |
| `result`  | `pass`, `fail` or `error`, the worst over all files |
| `passed`  | Number of conformant files (valid invoices)     |
| `failed`  | Number of non-conformant files (invalid invoices) |
| `errored` | Number of files that could not be read          |
| `report`  | Path of the full text report                    |

```yaml
      - id: pdfa
        uses: voidrab/pdfa-action@v1
        with:
          fail-on: never
      - run: echo "${{ steps.pdfa.outputs.failed }} files are not PDF/A"
```

## How it works

The action downloads the gopdfrab release archive for the runner, checks it
against the release's `checksums.txt`, caches it in the tool cache, and runs
`gopdfrab verify`, or `gopdfrab invoice verify` in invoice mode. For a version released before archives existed, it builds
the CLI with `go install` when Go is on the runner.

To convert files rather than only check them, use the CLI or the library; see
the [gopdfrab README](https://github.com/voidrab/gopdfrab#readme).

## Licence

The action is AGPL 3.0, like gopdfrab. It runs gopdfrab as a separate
program on your CI runner; nothing is linked into your code. For using
gopdfrab inside closed-source software, see the
[commercial licence](https://gopdfrab.voidrab.com/licensing).
