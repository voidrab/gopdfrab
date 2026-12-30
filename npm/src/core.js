// The part of the npm package that browsers and Node.js share: loading a
// gopdfrab WebAssembly module once, waiting until it is ready, and calling the
// functions it registers. The two entry points (browser.js, node.js) only
// supply the bytes of the modules.
//
// Each module is a Go program. When it starts, it registers gopdfrabVerify
// (and the full module also gopdfrabConvert) on the global object, then calls
// postMessage({ type: "ready", module }) to say so. That message is meant for
// a worker host; here postMessage is replaced for the moment of start-up to
// catch it, and put back after.

const PROFILES = ["pdfa1b", "legacy1b", "pdfa2b", "pdfa3b", "pdf"];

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

  async function call(fn, pdf, profile) {
    try {
      return await globalThis[fn](toBytes(pdf), profile);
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
      return start(which === "convert" ? "convert" : "verify");
    },

    async verify(pdf, profile = "pdfa1b") {
      checkProfile(profile);
      // The full module verifies too; use it when it is already running.
      await (started.has("convert") ? start("convert") : start("verify"));
      return call("gopdfrabVerify", pdf, profile);
    },

    async convert(pdf, profile = "pdfa1b") {
      checkProfile(profile);
      await start("convert");
      return call("gopdfrabConvert", pdf, profile);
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

function checkProfile(profile) {
  if (!PROFILES.includes(profile)) {
    throw new TypeError(`gopdfrab: unknown profile ${JSON.stringify(profile)} (want ${PROFILES.join(", ")})`);
  }
}

function toBytes(pdf) {
  if (pdf instanceof Uint8Array) return pdf;
  if (pdf instanceof ArrayBuffer) return new Uint8Array(pdf);
  if (ArrayBuffer.isView(pdf)) return new Uint8Array(pdf.buffer, pdf.byteOffset, pdf.byteLength);
  throw new TypeError("gopdfrab: the PDF must be a Uint8Array, an ArrayBuffer or a typed array view");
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
