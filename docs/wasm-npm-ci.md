# WebAssembly, npm and CI

[← README](../README.md)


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
standalone CII or UBL invoice, `gopdfrabExtractInvoice(bytes)` for the embedded
file, `gopdfrabRenderInvoice(bytes, lang?)` for its
HTML view and `gopdfrabExportInvoice(bytes, format)` for its JSON or CSV
export. The doc comments in `wasm/main.go` and `wasm/internal/jsapi`
describe them in detail.

The npm package in [`npm/`](../npm/README.md) wraps both builds in a typed API
for browsers and Node.js and loads each build when it is first used. It covers
PDF/A verification and conversion and the invoice functions, and has a
`gopdfrab` command for use with `npx`.

```bash
npm install gopdfrab
```

```js
import { verify, verifyInvoice } from "gopdfrab";

const result = await verify(pdfBytes, "pdfa2b");
const invoice = await verifyInvoice(invoiceBytes);
```

The [PDF/A check action](../action/README.md) verifies PDF files in GitHub
Actions workflows, adds an annotation for each file that fails and writes a
job summary. With `mode: invoice` it checks ZUGFeRD and Factur-X e-invoices
instead.

```yaml
- uses: voidrab/pdfa-action@v1
  with:
    paths: docs/
    profile: pdfa2b
```

To check files before they are committed, add the
[pre-commit](https://pre-commit.com) hooks to `.pre-commit-config.yaml`:

```yaml
repos:
  - repo: https://github.com/voidrab/gopdfrab
    rev: v1.12.0
    hooks:
      - id: gopdfrab-verify            # PDF/A; the default profile is pdfa1b
        args: [--profile, pdfa2b]
      - id: gopdfrab-invoice           # ZUGFeRD, Factur-X, XRechnung and UBL
        files: ^invoices/
```

`gopdfrab-invoice` judges every PDF and XML file it is given as an invoice, so
limit it with `files`.

Other CI systems can use the container image with
`docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work`.

