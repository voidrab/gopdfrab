// Smoke tests for the npm package, run against the repository's conformance
// corpora: npm run build && npm test.

import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { fileURLToPath } from "node:url";
import {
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
} from "../src/node.js";

const corpus = (path) => new URL(`../../tests/${path}`, import.meta.url);
const PASS = corpus("veraPDF/PDF_A-1b/6.6 Actions/6.6.1 General/veraPDF test suite 6-6-1-t02-pass-a.pdf");
const FAIL = corpus("Isartor/PDFA-1b/6.9 Interactive Forms/isartor-6-9-t01-fail-a.pdf");
const XML = new URL("../../testdata/invoice/factur-x-en16931.xml", import.meta.url);
const UBL = new URL("../../internal/einvoice/testdata/ubl-xrechnung.xml", import.meta.url);
const bin = fileURLToPath(new URL("../bin/gopdfrab.js", import.meta.url));
const run = promisify(execFile);

test("lists the profiles", () => {
  assert.deepEqual(profiles, ["pdfa1b", "legacy1b", "pdfa2b", "pdfa3b", "pdf"]);
});

test("verifies a conformant file", async () => {
  const result = await verify(await readFile(PASS));
  assert.equal(result.valid, true);
  assert.equal(result.issueCount, 0);
  assert.equal(result.profile, "A-1b"); // the level verified, not the flag name
});

test("reports the issues of a non-conformant file", async () => {
  const result = await verify(new Uint8Array(await readFile(FAIL)), "pdfa1b");
  assert.equal(result.valid, false);
  assert.ok(result.issues.length > 0);
  const [issue] = result.issues;
  assert.equal(typeof issue.clause, "string");
  assert.equal(typeof issue.group, "string");
  assert.ok(Array.isArray(issue.messages));
});

test("converts to PDF/A-3b and verifies the result", async () => {
  const { output, valid } = await convert(await readFile(FAIL), "pdfa3b");
  assert.equal(valid, true);
  const again = await verify(output, "pdfa3b");
  assert.equal(again.valid, true);
  assert.equal(again.profile, "A-3b");
});

test("verifies invoice XML, as bytes and as a string", async () => {
  const xml = await readFile(XML);
  const result = await verifyInvoiceXML(xml);
  assert.equal(result.valid, true);
  assert.equal(result.rulesChecked, true);
  assert.equal(result.invoice.id, "INV-2026-0001");
  assert.deepEqual(await verifyInvoiceXML(xml.toString()), result);

  const ubl = await verifyInvoiceXML(await readFile(UBL));
  assert.equal(ubl.flavor, "UBL 2.1");
  assert.equal(ubl.valid, true);
});

test("reports the business rules an invoice breaks", async () => {
  const xml = (await readFile(XML, "utf8")).replace(/(<ram:GrandTotalAmount>)[^<]*/, "$1999.99");
  const result = await verifyInvoiceXML(xml);
  assert.equal(result.valid, false);
  assert.ok(result.rules.some((rule) => rule.code === "BR-CO-15" && rule.severity === "error"));
});

test("makes an invoice from a PDF and XML, and reads it back", async () => {
  const xml = await readFile(XML, "utf8");
  const made = await convertInvoice(await readFile(PASS), xml);
  assert.equal(made.valid, true);
  assert.equal(made.invoice.valid, true);

  const result = await verifyInvoice(made.output);
  assert.equal(result.valid, true);
  assert.equal(result.pdfa.profile, "A-3b");
  assert.equal(result.invoice.fileName, "factur-x.xml");
  assert.equal(result.invoice.profile, "EN 16931");
  assert.equal(result.invoice.xml, xml);
  assert.ok(result.visible.fields.length > 0);

  const page = await renderInvoice(made.output, "en");
  assert.equal(page.source, "pdf");
  assert.match(page.html, /INV-2026-0001/);
});

test("extracts the embedded file byte for byte", async () => {
  // A byte order mark does not survive as text.
  const xml = Buffer.concat([Buffer.from("\ufeff"), await readFile(XML)]);
  const { output } = await convertInvoice(await readFile(PASS), xml);
  const invoice = await extractInvoice(output);
  assert.equal(invoice.fileName, "factur-x.xml");
  assert.ok(xml.equals(invoice.data));
  assert.equal(await extractInvoice(await readFile(PASS)), null);
});

test("reports a PDF without an invoice as not valid", async () => {
  const result = await verifyInvoice(await readFile(PASS));
  assert.equal(result.valid, false);
  assert.equal(result.invoice, undefined);
  assert.ok(result.issues.some((issue) => issue.code === "no-invoice"));
});

test("renders and exports invoice XML", async () => {
  const xml = await readFile(XML);
  const page = await renderInvoice(xml);
  assert.equal(page.source, "xml");
  assert.match(page.html, /<html lang="de"/);

  const json = await exportInvoice(xml);
  assert.equal(json.format, "json");
  assert.match(JSON.stringify(JSON.parse(json.text)), /INV-2026-0001/);
  const csv = await exportInvoice(xml, "csv");
  assert.match(csv.text, /;/);
  assert.match(csv.text, /INV-2026-0001/);
});

test("rejects invoice input it cannot use", async () => {
  await assert.rejects(verifyInvoiceXML("<html/>"), Error);
  await assert.rejects(renderInvoice(await readFile(PASS)), /no ZUGFeRD or Factur-X invoice/);
  await assert.rejects(renderInvoice(await readFile(XML), "fr"), TypeError);
  await assert.rejects(exportInvoice(await readFile(XML), "datev"), TypeError);
  await assert.rejects(verifyInvoice("a string is not a PDF"), TypeError);
});

test("rejects garbage with an Error", async () => {
  await assert.rejects(verify(new TextEncoder().encode("not a pdf")), Error);
});

test("rejects an unknown profile", async () => {
  await assert.rejects(verify(new Uint8Array(), "pdfa9z"), TypeError);
});

test("converts a non-conformant file", async () => {
  await preload("convert");
  const result = await convert(await readFile(FAIL));
  assert.ok(result.output instanceof Uint8Array);
  assert.ok(result.output.length > 0);
  assert.equal(result.before.valid, false);
  const again = await verify(result.output);
  assert.equal(again.valid, result.valid);
});

test("the command line verifies and sets the exit code", async () => {
  const ok = await run("node", [bin, "verify", fileURLToPath(PASS)]);
  assert.match(ok.stdout, /^PASS /m);
  assert.match(ok.stdout, /summary: pass=1 fail=0 error=0 files=1/);

  await assert.rejects(run("node", [bin, "verify", fileURLToPath(FAIL)]), (err) => {
    assert.equal(err.code, 1);
    assert.match(err.stdout, /^FAIL /m);
    return true;
  });
});

// Runs the command line and resolves to its exit code and output.
async function cli(...args) {
  try {
    return { code: 0, ...(await run("node", [bin, ...args])) };
  } catch (err) {
    return { code: err.code, stdout: err.stdout, stderr: err.stderr };
  }
}

test("the invoice commands", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "gopdfrab-"));
  t.after(() => rm(dir, { recursive: true }));
  const plain = fileURLToPath(PASS);
  const xml = fileURLToPath(XML);
  const pdf = join(dir, "invoice.pdf");
  const broken = join(dir, "broken.xml");
  await writeFile(broken, (await readFile(XML, "utf8")).replace(/(<ram:GrandTotalAmount>)[^<]*/, "$1999.99"));

  const embed = await cli("invoice", "embed", plain, xml, pdf);
  assert.equal(embed.code, 0, embed.stderr);
  assert.match(embed.stdout, /result: conformant/);

  await t.test("verify", async () => {
    const ok = await cli("invoice", "verify", pdf, xml);
    assert.equal(ok.code, 0, ok.stdout);
    assert.equal(ok.stdout.match(/^PASS /gm).length, 2);
    assert.match(ok.stdout, /id="INV-2026-0001"/);

    const bad = await cli("invoice", "verify", broken, plain);
    assert.equal(bad.code, 1);
    assert.match(bad.stdout, /error +BR-CO-15 /);
    assert.match(bad.stdout, /error +no-invoice /);

    const missing = await cli("invoice", "verify", "--json", xml, join(dir, "missing.pdf"));
    assert.equal(missing.code, 2);
    const rows = JSON.parse(missing.stdout);
    assert.equal(rows[0].valid, true);
    assert.match(rows[1].error, /ENOENT/);
  });

  await t.test("extract", async () => {
    const extract = await cli("invoice", "extract", pdf);
    assert.equal(extract.code, 0, extract.stderr);
    assert.deepEqual(await readFile(join(dir, "factur-x.xml")), await readFile(XML));
    assert.equal((await cli("invoice", "extract", "-o", "-", pdf)).stdout, await readFile(XML, "utf8"));
    assert.equal((await cli("invoice", "extract", plain)).code, 1);
  });

  await t.test("show", async () => {
    const out = join(dir, "invoice.html");
    assert.equal((await cli("invoice", "show", "--lang", "en", "-o", out, pdf)).code, 0);
    assert.match(await readFile(out, "utf8"), /<html lang="en"/);
    assert.match((await cli("invoice", "show", xml)).stdout, /<html lang="de"/);
    assert.equal((await cli("invoice", "show", plain)).code, 1);
    assert.equal((await cli("invoice", "show", "--lang", "fr", xml)).code, 2);
  });

  await t.test("export", async () => {
    const csv = await cli("invoice", "export", "--format", "csv", pdf, xml);
    assert.equal(csv.code, 0, csv.stderr);
    assert.equal(csv.stdout.trim().split("\n").length, 3); // one header, two invoices
    const one = await cli("invoice", "export", "--format", "json", xml);
    assert.equal(Array.isArray(JSON.parse(one.stdout)), false);
    const two = await cli("invoice", "export", "--format", "json", pdf, xml);
    assert.equal(JSON.parse(two.stdout).length, 2);
    assert.equal((await cli("invoice", "export", "--format", "csv", xml, plain)).code, 2);
    assert.equal((await cli("invoice", "export", xml)).code, 2);
  });

  await t.test("wrong usage", async () => {
    assert.equal((await cli("invoice")).code, 2);
    assert.equal((await cli("invoice", "toString")).code, 2);
    assert.equal((await cli("invoice", "verify", "--lang", "en", xml)).code, 2);
    assert.equal((await cli("invoice", "--help")).code, 0);
  });
});
