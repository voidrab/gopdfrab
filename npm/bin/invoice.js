// The invoice commands of `npx gopdfrab`. They follow the Go CLI's commands of
// the same names: the output, the defaults and the exit codes.

import { readFile, writeFile } from "node:fs/promises";
import { basename, dirname, join } from "node:path";
import { parseArgs } from "node:util";
import {
  verifyInvoice,
  verifyInvoiceXML,
  extractInvoice,
  convertInvoice,
  renderInvoice,
  exportInvoice,
} from "../src/node.js";
import { EXIT_VALID, EXIT_INVALID, EXIT_ERROR, reportConversion } from "./common.js";

const usage = `usage:
  gopdfrab invoice verify  [--json] <pdf-or-xml>...
  gopdfrab invoice extract [-o out.xml] <pdf>
  gopdfrab invoice embed   [--json] [-o out.pdf] <pdf> <xml> [out.pdf]
  gopdfrab invoice show    [--lang de|en] [-o out.html] <pdf-or-xml>
  gopdfrab invoice export  --format json|csv [-o out] <pdf-or-xml>...

show and export write to standard output by default; -o - does so for extract.
exit codes: 0 valid, 1 invalid, 2 error`;

const output = { type: "string", short: "o" };
const json = { type: "boolean", default: false };

const commands = {
  verify: { run: runVerify, min: 1, max: Infinity, options: { json } },
  extract: { run: runExtract, min: 1, max: 1, options: { output } },
  embed: { run: runEmbed, min: 2, max: 3, options: { output, json } },
  show: { run: runShow, min: 1, max: 1, options: { output, lang: { type: "string", default: "de" } } },
  export: { run: runExport, min: 1, max: Infinity, options: { output, format: { type: "string" } } },
};

/** Runs `gopdfrab invoice` with the arguments after it, and returns the exit code. */
export async function runInvoice([name, ...args]) {
  if (name === "help" || name === "-h" || name === "--help") {
    console.log(usage);
    return EXIT_VALID;
  }
  if (!name) return fail(`no invoice command\n\n${usage}`);
  if (!Object.hasOwn(commands, name)) {
    return fail(`unknown invoice command ${JSON.stringify(name)}\n\n${usage}`);
  }
  const { run, min, max, options } = commands[name];
  let parsed;
  try {
    parsed = parseArgs({ args, allowPositionals: true, options });
  } catch (err) {
    return fail(`${err.message}\n\n${usage}`);
  }
  const { values, positionals } = parsed;
  if (positionals.length < min || positionals.length > max) {
    return fail(`wrong number of files for invoice ${name}\n\n${usage}`);
  }
  try {
    return await run(positionals, values);
  } catch (err) {
    return fail(err.message);
  }
}

function fail(message) {
  console.error(`gopdfrab: ${message.replace(/^gopdfrab: /, "")}`);
  return EXIT_ERROR;
}

async function runVerify(paths, options) {
  let code = EXIT_VALID;
  const rows = [];
  for (const path of paths) {
    let row;
    try {
      const data = await readFile(path);
      const xml = isXML(data);
      const result = xml ? await verifyInvoiceXML(data) : await verifyInvoice(data);
      row = { path, ...result };
      if (!result.valid) code = Math.max(code, EXIT_INVALID);
      if (!options.json) printVerdict(path, result, xml);
    } catch (err) {
      row = { path, valid: false, error: err.message };
      code = EXIT_ERROR;
      if (!options.json) console.log(`ERROR ${path}\n  error ${JSON.stringify(err.message)}`);
    }
    rows.push(row);
  }
  if (options.json) console.log(JSON.stringify(rows, null, 2));
  return code;
}

function printVerdict(path, result, xml) {
  console.log(`${result.valid ? "PASS" : "FAIL"}  ${path}`);
  const { invoice } = result;
  if (invoice) {
    // For XML the flavor and profile are the verdict's own, for a PDF the
    // embedded invoice's.
    const { flavor, profile } = xml ? result : invoice;
    let line = `  invoice ${xml ? "xml" : invoice.fileName}`;
    line += ` flavor=${JSON.stringify(flavor)} profile=${JSON.stringify(profile)}`;
    if (!xml) line += ` relationship=${invoice.relationship}`;
    if (invoice.id) line += ` id=${JSON.stringify(invoice.id)}`;
    console.log(line);
  }
  printIssues(result.issues ?? []);
  if (invoice && !result.rulesChecked) {
    console.log("  en16931: not checked (applies to BASIC, EN 16931, EXTENDED and XRECHNUNG)");
  } else if (invoice && result.rules.length === 0) {
    console.log("  en16931: no rule broken");
  }
  printIssues(result.rules);
  if (result.visible) printVisible(result.visible);
  if (result.pdfa && !result.pdfa.valid) {
    console.log(`  pdfa3b: issues=${result.pdfa.issueCount}`);
    for (const issue of result.pdfa.issues) {
      const where = issue.documentLevel ? "doc" : `page ${issue.page}`;
      const message = issue.messages.join("; ") || issue.description;
      console.log(`  ${issue.clause}/${issue.subclause}  ${where}  ${JSON.stringify(message)}`);
    }
  }
}

function printIssues(issues) {
  for (const { severity, code, message } of issues) printLine(severity, code, message);
}

function printLine(kind, code, message) {
  console.log(`  ${kind.padEnd(7)} ${code.padEnd(22)} ${JSON.stringify(message)}`);
}

function printVisible({ hasText, fields }) {
  const missing = fields.filter((field) => !field.found);
  if (!hasText) {
    console.log("  visible: the PDF shows no readable text to compare with the XML");
  } else if (missing.length === 0) {
    console.log(`  visible: the PDF shows all ${fields.length} key values of the XML`);
  } else {
    console.log(`  visible: the PDF does not show ${missing.length} of ${fields.length} key values of the XML`);
    for (const { term, name, value } of missing) {
      printLine("check", term, `${name} ${value} not found in the PDF's text`);
    }
  }
}

async function runExtract([input], options) {
  const invoice = await extractInvoice(await readFile(input));
  if (!invoice) return noInvoice(input);
  // The embedded name is the document's to choose: keep its base name only, so
  // that it cannot point outside the input's directory.
  const out = options.output ?? join(dirname(input), basename(invoice.fileName));
  if (out === "-") {
    process.stdout.write(invoice.data);
    return EXIT_VALID;
  }
  await writeFile(out, invoice.data);
  console.log(`${input}: ${invoice.fileName} (${invoice.flavor}, profile ${invoice.profile}) -> ${out}`);
  return EXIT_VALID;
}

async function runEmbed([input, xmlPath, third], options) {
  if (third !== undefined && options.output !== undefined) {
    return fail(`the output is given twice\n\n${usage}`);
  }
  const out = third ?? options.output ?? input.replace(/\.pdf$/i, "") + ".invoice.pdf";
  const result = await convertInvoice(await readFile(input), await readFile(xmlPath));
  await writeFile(out, result.output);
  return reportConversion(result, { profile: "pdfa3b", input, output: out, json: options.json });
}

async function runShow([input], options) {
  const xml = await readInvoice(input);
  if (!xml) return noInvoice(input);
  const { html } = await renderInvoice(xml, options.lang);
  return write(html, options.output, input);
}

async function runExport(paths, options) {
  const { format } = options;
  if (format === "datev") return fail("DATEV export needs the native command line; see the README");
  if (format !== "json" && format !== "csv") return fail("invoice export needs --format json or csv");
  const texts = [];
  for (const path of paths) {
    // One file that cannot be read stops the export, so that no invoice is
    // left out of the books unnoticed.
    try {
      const xml = await readInvoice(path);
      if (!xml) throw new Error("the PDF carries no ZUGFeRD or Factur-X invoice");
      texts.push((await exportInvoice(xml, format)).text);
    } catch (err) {
      return fail(`${path}: ${err.message}`);
    }
  }
  return write(format === "csv" ? joinCSV(texts) : joinJSON(texts), options.output, paths.join(", "));
}

// One invoice is the document itself, several are an array of them.
function joinJSON(texts) {
  if (texts.length === 1) return texts[0];
  const documents = texts.map((text) => text.trim().replace(/^/gm, "  "));
  return `[\n${documents.join(",\n")}\n]\n`;
}

// Each text is a header row and one invoice; keep the first header.
function joinCSV(texts) {
  return texts.map((text, i) => (i === 0 ? text : text.slice(text.indexOf("\n") + 1))).join("");
}

// Returns the invoice XML of a PDF or XML file, or null for a PDF without one.
async function readInvoice(path) {
  const data = await readFile(path);
  if (isXML(data)) return data;
  return (await extractInvoice(data))?.data ?? null;
}

async function write(text, out, input) {
  if (out === undefined || out === "-") {
    process.stdout.write(text);
    return EXIT_VALID;
  }
  await writeFile(out, text);
  console.log(`${input} -> ${out}`);
  return EXIT_VALID;
}

function noInvoice(input) {
  console.error(`gopdfrab: ${input} carries no ZUGFeRD or Factur-X invoice`);
  return EXIT_INVALID;
}

// Tells XML from a PDF by what it starts with, not by the file's extension:
// after a byte order mark and whitespace, XML starts with "<".
function isXML(data) {
  const head = data.subarray(0, 1024).toString("latin1");
  return /^(\xef\xbb\xbf)?[ \t\r\n]*</.test(head);
}
