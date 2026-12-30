// Node.js entry point. The modules are read from the package's dist folder.

import { readFile } from "node:fs/promises";
import { webcrypto } from "node:crypto";
import { createApi, importGo } from "./core.js";

// Go's runtime needs crypto.getRandomValues, which Node 18 does not put on
// the global object.
globalThis.crypto ??= webcrypto;

const files = {
  verify: new URL("../dist/gopdfrab-verify.wasm", import.meta.url),
  convert: new URL("../dist/gopdfrab.wasm", import.meta.url),
};

let go;

const api = createApi(
  (name) => readFile(files[name]),
  () => (go ??= importGo(() => import("../dist/wasm_exec.js"))),
);

export const {
  verify,
  convert,
  verifyInvoice,
  verifyInvoiceXML,
  extractInvoice,
  convertInvoice,
  renderInvoice,
  exportInvoice,
  preload,
  profiles,
} = api;
