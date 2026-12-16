# Command-line tool

[← README](../README.md)


```bash
gopdfrab verify docs/                     # verify every PDF in a directory
gopdfrab verify --json report.pdf         # machine-readable output
gopdfrab convert in.pdf out.pdf           # convert to PDF/A-1b
gopdfrab convert --profile pdfa2b in.pdf  # convert to PDF/A-2b
gopdfrab convert --dpi 300 in.pdf         # set the resolution of the raster fallback
```

The subcommands are `verify`, `convert`, `invoice`, `version` and `help`. `invoice` has the subcommands `verify`, `extract`, `embed`, `show` and `export`, which [e-invoicing.md](e-invoicing.md) describes. The
exit code is `0` for a conformant file, `1` for a non-conformant file and `2`
for an error. `verify` searches directories recursively and prints its results
in a format that scripts can parse.

```text
profile: pdfa1b

FAIL  issues=974 distinct=36  docs/L34a.pdf
  6.1.2/5     count=1    pages=doc        objs=1    "ViewerPreferences entry /PrintScaling requires PDF 1.5 or later"
  6.3.4/1     count=3    pages=doc,1      objs=3    "font Courier-Bold is not embedded"
PASS  docs/ok.pdf
ERROR docs/broken.pdf
  error "failed to parse structure: pdf: not a PDF document: no %PDF- header"

summary: pass=1 fail=1 error=1 files=3
```

Each issue line combines all reports of the same check and message. It shows
the clause and subclause, the number of reports, the affected pages (`doc` for
the document level) and the number of distinct objects. With `--detail` the
output contains one line per page and object, and `--json` lists every
occurrence. `convert` prints the profile, the input and output paths and the
number of iterations, followed by any rasterized pages, removed features and
lost objects, and finally `result: conformant` or the issues that remain.

| Flag                | Meaning                                                                                 |
| ------------------- | --------------------------------------------------------------------------------------- |
| `--profile`         | `pdfa1b` (default), `legacy1b`, `pdfa2b`, `pdfa3b`, or `pdf`                            |
| `--password`        | password for an encrypted input; visible in `ps`, so prefer `$GOPDFRAB_PASSWORD`        |
| `--max-decoded-mb`  | cap a single stream's decoded output in MB (0 = default 256)                            |
| `--max-resident-mb` | cap a document's rebuildable caches in MB (0 = default 64)                              |
| `--json`            | emit machine-readable JSON                                                              |
| `--detail`          | list every page and object an issue was found on                                        |
| `--dpi`             | `convert` only: raster fallback resolution (0 = default 150)                            |
| `--max-iterations`  | `convert` only: verify/fix loop bound (0 = default 4)                                   |
| `-o`                | `convert` only: output path (default: the input with a `.pdfa.pdf`/`.fixed.pdf` suffix) |

