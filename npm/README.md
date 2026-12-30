# gopdfrab for JavaScript

Verify and convert PDF/A documents in the browser and in Node.js. This is the
WebAssembly build of [gopdfrab](https://github.com/voidrab/gopdfrab), a PDF/A
library written in Go that passes the full Isartor and veraPDF PDF/A-1b
conformance suites. Nothing is uploaded anywhere: the files stay in the page or
the process.

- PDF/A-1b, PDF/A-2b and PDF/A-3b verification, and conversion towards them
- ZUGFeRD, Factur-X and XRechnung e-invoices: verify, create, render as HTML,
  and export as JSON or CSV
- Plain PDF structure verification against the Arlington object model
- Every issue with its clause, page, check group and message
- Works in browsers, Node.js 18+, and workers; TypeScript types included

Try it without installing anything at
[gopdfrab.voidrab.com/convert](https://gopdfrab.voidrab.com/convert).

## Install

```bash
npm install gopdfrab
```

## Verify

```js
import { verify } from "gopdfrab";

const result = await verify(pdfBytes, "pdfa1b"); // Uint8Array or ArrayBuffer
if (!result.valid) {
  for (const issue of result.issues) {
    console.log(issue.clause, issue.page, issue.messages.join("; "));
  }
}
```

Profiles are `pdfa1b` (the default), `legacy1b`, `pdfa2b`, `pdfa3b` and
`pdf`.

## Convert

```js
import { convert } from "gopdfrab";

const result = await convert(pdfBytes, "pdfa2b");
// result.output is the converted PDF; result.residual lists what is left.
```

## E-invoices

```js
import {
  verifyInvoice, verifyInvoiceXML, convertInvoice, extractInvoice, renderInvoice, exportInvoice,
} from "gopdfrab";

// A ZUGFeRD or Factur-X PDF: PDF/A-3b, the embedding and the EN 16931 rules.
const verdict = await verifyInvoice(pdfBytes);
for (const { code, severity, message } of [...verdict.issues, ...verdict.rules]) {
  console.log(severity, code, message);
}

// XML on its own: CII or UBL, including XRechnung.
const { valid, rules } = await verifyInvoiceXML(xml);

// Embed CII XML in a PDF. output is a PDF/A-3b invoice.
const { output } = await convertInvoice(pdfBytes, xml);

// The embedded XML, byte for byte, or null if the PDF carries none.
const invoice = await extractInvoice(output);
console.log(invoice.fileName, invoice.data); // "factur-x.xml", Uint8Array

// A PDF invoice or XML, as a web page ("de" or "en") or as data ("json" or "csv").
const { html } = await renderInvoice(output, "en");
const { text } = await exportInvoice(xml, "csv");
```

XML can be bytes or a string. DATEV export is only in the Go library and the
native CLI.

## Modules

The package has a verify-only module (9 MB) and a full module (18 MB).
`convert`, `convertInvoice` and `verifyInvoice` load the full one, the other
functions the smaller one, unless the full one is already loaded. Each is
loaded once, on first use. Call `preload("verify")` or `preload("convert")` to
load one in advance.

## In the browser

Bundlers that understand `new URL(..., import.meta.url)` (Vite, webpack 5,
Rollup) copy the `.wasm` files into the build. To serve them yourself, for
example from a CDN, set their location before the first call:

```js
import { setWasmUrls } from "gopdfrab";

setWasmUrls({
  verify: "/assets/gopdfrab-verify.wasm",
  convert: "/assets/gopdfrab.wasm",
});
```

The files are exported as `gopdfrab/gopdfrab-verify.wasm` and
`gopdfrab/gopdfrab.wasm`. Verification runs on the thread that calls it, so
run it in a Web Worker to keep a page responsive with large files.

## From the command line

```bash
npx gopdfrab verify report.pdf invoice.pdf
npx gopdfrab verify --profile pdfa2b --json report.pdf
npx gopdfrab convert -o report.pdfa.pdf report.pdf

npx gopdfrab invoice verify invoice.pdf xrechnung.xml
npx gopdfrab invoice embed in.pdf invoice.xml out.pdf   # make a PDF/A-3b invoice
npx gopdfrab invoice extract -o invoice.xml in.pdf
npx gopdfrab invoice show --lang en -o invoice.html in.pdf
npx gopdfrab invoice export --format csv -o invoices.csv a.pdf b.xml
```

Exit codes: `0` conformant, `1` non-conformant, `2` error. The native CLI is
faster, walks directories, opens files with a password, and exports invoices for
DATEV:
`go install github.com/voidrab/gopdfrab/cmd/gopdfrab@latest`, or a binary from
the [releases](https://github.com/voidrab/gopdfrab/releases).

## Licence

gopdfrab is dual-licensed: [AGPL 3.0](LICENSE), or a
[commercial licence](https://gopdfrab.voidrab.com/pricing) for closed-source
use. Bundled third-party files are listed in [NOTICE](NOTICE), with their
licences in `licenses/`; `dist/wasm_exec.js` is Go's, under
`licenses/go-LICENSE.txt`.
