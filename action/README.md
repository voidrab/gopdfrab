# PDF/A check

A GitHub Action that verifies PDF files against PDF/A-1b or PDF/A-2b with
[gopdfrab](https://gopdfrab.voidrab.com). It annotates each file that does not
conform, writes a report to the job summary, and fails the step when you want
it to. It needs no Java: the checker is a single static binary that passes the
full Isartor and veraPDF PDF/A-1b conformance suites.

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
      - uses: voidrab/gopdfrab/action@v1.8.0
        with:
          paths: |
            out/invoices/
            out/report.pdf
          profile: pdfa2b
```

It runs on Linux, macOS and Windows runners, on x64 and ARM64.

## Inputs

| Input      | Default   | Meaning                                                                                 |
| ---------- | --------- | --------------------------------------------------------------------------------------- |
| `paths`    | `.`       | Files or directories, one per line; directories are searched recursively for PDFs      |
| `profile`  | `pdfa1b`  | `pdfa1b`, `legacy1b`, `pdfa2b`, or `pdf` (structure only)                               |
| `version`  | `latest`  | The gopdfrab version, such as `1.8.0`. Pin it for reproducible builds                   |
| `fail-on`  | `invalid` | `invalid`: fail when a file does not conform or cannot be read; `error`: only when one cannot be read; `never` |
| `annotate` | `true`    | Annotate each failing file (the runner shows the first 10)                              |
| `summary`  | `true`    | Write a report to the job summary                                                       |
| `token`    | `github.token` | Used only to look up the latest release                                            |

## Outputs

| Output    | Meaning                                         |
| --------- | ----------------------------------------------- |
| `result`  | `pass`, `fail` or `error`, the worst over all files |
| `passed`  | Number of conformant files                      |
| `failed`  | Number of non-conformant files                  |
| `errored` | Number of files that could not be read          |
| `report`  | Path of the full text report                    |

```yaml
      - id: pdfa
        uses: voidrab/gopdfrab/action@v1.8.0
        with:
          fail-on: never
      - run: echo "${{ steps.pdfa.outputs.failed }} files are not PDF/A"
```

## How it works

The action downloads the gopdfrab release archive for the runner, checks it
against the release's `checksums.txt`, caches it in the tool cache, and runs
`gopdfrab verify`. For a version released before archives existed, it builds
the CLI with `go install` when Go is on the runner.

To convert files rather than only check them, use the CLI or the library; see
the [gopdfrab README](https://github.com/voidrab/gopdfrab#readme).

## Licence

The action is AGPL 3.0, like gopdfrab. It runs gopdfrab as a separate
program on your CI runner; nothing is linked into your code. For using
gopdfrab inside closed-source software, see the
[commercial licence](https://gopdfrab.voidrab.com/licensing).
