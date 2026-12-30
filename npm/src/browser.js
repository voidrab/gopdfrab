// Browser entry point. The modules are fetched from next to this file, which
// bundlers that understand new URL(..., import.meta.url) (Vite, webpack 5,
// Rollup, esbuild with a plugin) copy into the build. Call setWasmUrls to
// serve them from somewhere else, such as a CDN.

import { createApi, importGo } from "./core.js";

const urls = {
  verify: new URL("../dist/gopdfrab-verify.wasm", import.meta.url),
  convert: new URL("../dist/gopdfrab.wasm", import.meta.url),
};

let go;

const api = createApi(
  async (name) => {
    const response = await fetch(urls[name]);
    if (!response.ok) {
      throw new Error(`gopdfrab: could not fetch ${urls[name]}: HTTP ${response.status}`);
    }
    return response.arrayBuffer();
  },
  () => (go ??= importGo(() => import("../dist/wasm_exec.js"))),
);

/**
 * Sets where the modules are fetched from. Call it before the first call to
 * any other function.
 * @param {{ verify?: string | URL, convert?: string | URL }} next
 */
export function setWasmUrls(next) {
  if (next.verify) urls.verify = new URL(next.verify, globalThis.location?.href);
  if (next.convert) urls.convert = new URL(next.convert, globalThis.location?.href);
}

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
