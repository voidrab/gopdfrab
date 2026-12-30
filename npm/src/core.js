// The part of the npm package that browsers and Node.js share: loading a
// gopdfrab WebAssembly module once, waiting until it is ready, and calling the
// functions it registers. The two entry points (browser.js, node.js) only
// supply the bytes of the modules.
//
// Each module is a Go program. When it starts, it registers gopdfrabVerify and
// the invoice functions (the full module also gopdfrabConvert and
// gopdfrabConvertInvoice) on the global object, then calls
// postMessage({ type: "ready", module }) to say so. That message is meant for
// a worker host; here postMessage is replaced for the moment of start-up to
// catch it, and put back after.

const PROFILES = ["pdfa1b", "legacy1b", "pdfa2b", "pdfa3b", "pdf"];
const LANGS = ["de", "en"];
const EXPORT_FORMATS = ["json", "csv"];

/**
 * Makes the public API around a function that returns the bytes of a module.
 *
 * @param {(name: "verify" | "convert") => Promise<BufferSource>} loadBytes
 * @param {() => Promise<new () => any>} loadGo returns Go's wasm_exec runtime class
 */
export function createApi(loadBytes, loadGo) {
  const started = new Map(); // module name -> Promise<void>
  let queue = Promise.resolve(); // start one module at a time

  function start(name) {
    if (!started.has(name)) {
      const run = queue.then(() => boot(name, loadBytes, loadGo));
      queue = run.catch(() => {});
      started.set(name, run);
      // A failed start may be retried, for example once the network is back.
      run.catch(() => started.delete(name));
    }
    return started.get(name);
  }

  // Starts the module that verifies. The full module does so too; it is used
  // once it is asked for, so that the smaller one never replaces its functions.
  function startVerify() {
    return start(started.has("convert") ? "convert" : "verify");
  }

  async function call(fn, ...args) {
    try {
      return await globalThis[fn](...args);
    } catch (err) {
      // The Go side rejects with a plain string.
      throw err instanceof Error ? err : new Error(String(err));
    }
  }

  return {
    profiles: PROFILES,

    /**
     * Starts a module ahead of the first call, so that call does not wait for
     * the download and start-up.
     */
    preload(which = "verify") {
      return which === "convert" ? start("convert") : startVerify();
    },

    async verify(pdf, profile = "pdfa1b") {
      checkOneOf("profile", profile, PROFILES);
      const bytes = toBytes(pdf);
      await startVerify();
      return call("gopdfrabVerify", bytes, profile);
    },

    async convert(pdf, profile = "pdfa1b") {
      checkOneOf("profile", profile, PROFILES);
      const bytes = toBytes(pdf);
      await start("convert");
      return call("gopdfrabConvert", bytes, profile);
    },

    async verifyInvoice(pdf) {
      const bytes = toBytes(pdf);
      // Only the full module compares the XML with the text of the PDF.
      await start("convert");
      return call("gopdfrabVerifyInvoice", bytes);
    },

    async verifyInvoiceXML(xml) {
      const bytes = toBytes(xml, true);
      await startVerify();
      return call("gopdfrabVerifyInvoiceXML", bytes);
    },

    async extractInvoice(pdf) {
      const bytes = toBytes(pdf);
      await startVerify();
      return call("gopdfrabExtractInvoice", bytes);
    },

    async convertInvoice(pdf, xml) {
      const pdfBytes = toBytes(pdf);
      const xmlBytes = toBytes(xml, true);
      await start("convert");
      return call("gopdfrabConvertInvoice", pdfBytes, xmlBytes);
    },

    async renderInvoice(invoice, lang = "de") {
      checkOneOf("language", lang, LANGS);
      const bytes = toBytes(invoice, true);
      await startVerify();
      return call("gopdfrabRenderInvoice", bytes, lang);
    },

    async exportInvoice(invoice, format = "json") {
      checkOneOf("format", format, EXPORT_FORMATS);
      const bytes = toBytes(invoice, true);
      await startVerify();
      return call("gopdfrabExportInvoice", bytes, format);
    },
  };
}

async function boot(name, loadBytes, loadGo) {
  const [bytes, Go] = await Promise.all([loadBytes(name), loadGo()]);
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);

  const had = Object.prototype.hasOwnProperty.call(globalThis, "postMessage");
  const previous = globalThis.postMessage;
  let signal;
  const ready = new Promise((resolve) => (signal = resolve));
  globalThis.postMessage = function (message, ...rest) {
    if (message && message.type === "ready" && message.module === name) {
      signal();
      return undefined;
    }
    return typeof previous === "function" ? previous.call(this, message, ...rest) : undefined;
  };
  try {
    const exited = go.run(instance).then(() => {
      throw new Error(`gopdfrab: the ${name} module stopped while starting`);
    });
    await Promise.race([ready, exited]);
  } finally {
    if (had) globalThis.postMessage = previous;
    else delete globalThis.postMessage;
  }
}

function checkOneOf(what, value, allowed) {
  if (!allowed.includes(value)) {
    throw new TypeError(`gopdfrab: unknown ${what} ${JSON.stringify(value)} (want ${allowed.join(", ")})`);
  }
}

// Returns data as a Uint8Array. Only XML may be a string.
function toBytes(data, allowString = false) {
  if (data instanceof Uint8Array) return data;
  if (data instanceof ArrayBuffer) return new Uint8Array(data);
  if (ArrayBuffer.isView(data)) return new Uint8Array(data.buffer, data.byteOffset, data.byteLength);
  if (allowString && typeof data === "string") return new TextEncoder().encode(data);
  const want = "a Uint8Array, an ArrayBuffer or a typed array view";
  throw new TypeError(`gopdfrab: the input must be ${want}${allowString ? ", or a string of XML" : ""}`);
}

/**
 * Loads Go's wasm_exec.js, which defines the global Go class, and returns that
 * class. A Go class some other script already put on the global object is put
 * back, so two Go programs on one page do not swap runtimes.
 */
export async function importGo(importRuntime) {
  const had = Object.prototype.hasOwnProperty.call(globalThis, "Go");
  const previous = globalThis.Go;
  delete globalThis.Go;
  try {
    await importRuntime();
    const Go = globalThis.Go;
    if (typeof Go !== "function") throw new Error("gopdfrab: wasm_exec.js did not define Go");
    return Go;
  } finally {
    if (had) globalThis.Go = previous;
    else delete globalThis.Go;
  }
}
