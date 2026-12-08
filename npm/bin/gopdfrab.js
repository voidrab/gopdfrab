#!/usr/bin/env node
// A small command-line front end to the WebAssembly build, for `npx gopdfrab`.
// It covers the common cases of the Go CLI with the same exit codes: 0
// conformant, 1 non-conformant, 2 error. For directories, --detail and the
// rest, install the native CLI (see the README).

import { readFile, writeFile } from "node:fs/promises";
import { parseArgs } from "node:util";
import { verify, convert, profiles } from "../src/node.js";

const usage = `usage:
  gopdfrab verify [--profile P] [--json] file.pdf...
  gopdfrab convert [--profile P] [-o out.pdf] file.pdf

profiles: ${profiles.join(", ")} (default pdfa1b)`;

const EXIT_VALID = 0;
const EXIT_INVALID = 1;
const EXIT_ERROR = 2;

async function main(argv) {
  const [command, ...rest] = argv;
  if (!command || command === "help" || command === "-h" || command === "--help") {
    console.log(usage);
    return command ? EXIT_VALID : EXIT_ERROR;
  }
  if (command !== "verify" && command !== "convert") {
    console.error(`gopdfrab: unknown command ${JSON.stringify(command)}\n\n${usage}`);
    return EXIT_ERROR;
  }

  let parsed;
  try {
    parsed = parseArgs({
      args: rest,
      allowPositionals: true,
      options: {
        profile: { type: "string", default: "pdfa1b" },
        json: { type: "boolean", default: false },
        output: { type: "string", short: "o" },
      },
    });
  } catch (err) {
    console.error(`gopdfrab: ${err.message}\n\n${usage}`);
    return EXIT_ERROR;
  }
  const { values, positionals } = parsed;
  if (!profiles.includes(values.profile)) {
    console.error(`gopdfrab: unknown profile ${JSON.stringify(values.profile)} (want ${profiles.join(", ")})`);
    return EXIT_ERROR;
  }
  if (positionals.length === 0) {
    console.error(`gopdfrab: no input files\n\n${usage}`);
    return EXIT_ERROR;
  }

  return command === "verify"
    ? runVerify(positionals, values)
    : runConvert(positionals, values);
}

async function runVerify(paths, { profile, json }) {
  let code = EXIT_VALID;
  const reports = [];
  const counts = { pass: 0, fail: 0, error: 0 };
  if (!json) console.log(`profile: ${profile}\n`);
  for (const path of paths) {
    try {
      const result = await verify(await readFile(path), profile);
      reports.push({ path, result });
      if (result.valid) {
        counts.pass++;
        if (!json) console.log(`PASS  ${path}`);
      } else {
        counts.fail++;
        code = Math.max(code, EXIT_INVALID);
        if (!json) {
          console.log(`FAIL  issues=${result.issueCount}  ${path}`);
          for (const issue of result.issues) {
            const where = issue.documentLevel ? "doc" : `page ${issue.page}`;
            console.log(`  ${issue.clause}/${issue.subclause}  ${where}  ${JSON.stringify(issue.messages.join("; ") || issue.description)}`);
          }
        }
      }
    } catch (err) {
      counts.error++;
      code = EXIT_ERROR;
      reports.push({ path, error: err.message });
      if (!json) console.log(`ERROR ${path}\n  error ${JSON.stringify(err.message)}`);
    }
  }
  if (json) {
    console.log(JSON.stringify({ profile, files: reports }, null, 2));
  } else {
    console.log(`\nsummary: pass=${counts.pass} fail=${counts.fail} error=${counts.error} files=${paths.length}`);
  }
  return code;
}

async function runConvert(paths, { profile, output, json }) {
  if (paths.length !== 1) {
    console.error("gopdfrab: convert takes exactly one input file");
    return EXIT_ERROR;
  }
  const [input] = paths;
  const out = output ?? input.replace(/\.pdf$/i, "") + ".pdfa.pdf";
  try {
    const result = await convert(await readFile(input), profile);
    await writeFile(out, result.output);
    if (json) {
      const { output: _bytes, ...rest } = result;
      console.log(JSON.stringify({ profile, input, output: out, ...rest }, null, 2));
    } else {
      console.log(`profile: ${profile}\ninput: ${input}\noutput: ${out}\niterations: ${result.iterations}`);
      if (result.rasterizedPages.length) console.log(`rasterized pages: ${result.rasterizedPages.join(", ")}`);
      if (result.valid) {
        console.log("result: conformant");
      } else {
        console.log(`result: ${result.residual.length} residual issues`);
        for (const issue of result.residual) {
          console.log(`  ${issue.clause}/${issue.subclause}  ${JSON.stringify(issue.messages.join("; ") || issue.description)}`);
        }
      }
    }
    return result.valid ? EXIT_VALID : EXIT_INVALID;
  } catch (err) {
    console.error(`gopdfrab: ${err.message}`);
    return EXIT_ERROR;
  }
}

process.exitCode = await main(process.argv.slice(2));
