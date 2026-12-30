// Smoke tests for the npm package, run against the repository's conformance
// corpora: npm run build && npm test.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { fileURLToPath } from "node:url";
import {
  verify,
  convert,
  verifyInvoice,
  verifyInvoiceXML,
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
