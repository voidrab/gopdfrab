// What the commands of the command line share.

export const EXIT_VALID = 0;
export const EXIT_INVALID = 1;
export const EXIT_ERROR = 2;

/** Prints the result of a conversion that was written to output, and returns the exit code. */
export function reportConversion(result, { profile, input, output, json }) {
  if (json) {
    const { output: _bytes, ...rest } = result;
    console.log(JSON.stringify({ profile, input, output, ...rest }, null, 2));
  } else {
    console.log(`profile: ${profile}\ninput: ${input}\noutput: ${output}\niterations: ${result.iterations}`);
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
}
