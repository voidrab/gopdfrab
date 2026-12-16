# Profiles and checks

[← README](../README.md)


gopdfrab provides five predefined profiles, `PDFA1B`, `Legacy1B`, `PDFA2B`,
`PDFA3B` and `PDF`. The `--profile` flag of the command-line tool refers to
them as `pdfa1b`, `legacy1b`, `pdfa2b`, `pdfa3b` and `pdf`, and the functions
`ProfileByName`, `Profiles` and `Profile.Name` map between the two. `Legacy1B`
reproduces the results of the older Isartor test suite. Profiles are
immutable, so `AddCheck`, `RemoveCheck` and `Clear` return a modified copy.

```go
p := gopdfrab.PDFA1B.RemoveCheck(gopdfrab.Checks.Font.SimpleNotEmbedded)

p := gopdfrab.PDFA1B.Clear().AddCheck(
    gopdfrab.Checks.Transparency.ImageWithSoftMask,
    gopdfrab.Checks.Metadata.PDFAIdentifierMissing,
)

p := gopdfrab.NewProfile(gopdfrab.A1B).AddCheck(gopdfrab.Checks.Font.SimpleNotEmbedded)

res, err := doc.Verify(p)
```

| Registry field        | Spec area                                                    |
| --------------------- | ------------------------------------------------------------ |
| `Checks.Structure`    | 6.1.x file header, trailer, xref, object framing, limits     |
| `Checks.Colour`       | 6.2.2 OutputIntent, 6.2.3.x device colours, 6.2.9–10         |
| `Checks.Image`        | 6.2.4–6.2.7 image, form and PostScript XObjects              |
| `Checks.Transparency` | 6.2.8 transfer functions, 6.4 soft masks, blend modes, alpha |
| `Checks.Font`         | 6.3.x embedding, subsets, metrics, encoding                  |
| `Checks.Annotation`   | 6.5.x annotation types and dictionaries                      |
| `Checks.Action`       | 6.6.x action types and additional actions                    |
| `Checks.Metadata`     | 6.7.x XMP metadata, extension schemas, PDF/A identifier      |
| `Checks.Form`         | 6.9 interactive forms                                        |
| `Checks.ObjectModel`  | ISO 32000 object-model conformance, independent of PDF/A     |

An eleventh group, `Checks.LogicalStructure` (6.8.x), applies only to
PDF/A-1a. `AllChecks()` therefore returns 207 checks over all eleven groups, 202 over the ten above.

Because clause numbers differ between the parts of PDF/A, a lookup by clause
requires the conformance level, as in `CheckByClauseIn(gopdfrab.A1B, "6.3.4", 1)`,
`ChecksForClauseIn` and `check.ClauseIn(level)`. The table above uses the
PDF/A-1 numbering. An issue reports the clause of the level under which it was
found (`PDFError.Level`). The older functions `CheckByClause` and
`ChecksForClause` are deprecated.

## PDF object-model conformance

`Checks.ObjectModel` contains six checks derived from the
[Arlington PDF Model](https://github.com/pdf-association/arlington-pdf-model),
a machine-readable form of the ISO 32000 object model. These checks determine
whether a file is a valid PDF, independently of PDF/A. The `PDF` profile
enables only these checks, and `ObjectModelOnly()` returns a separate copy of
that profile.

```go
res, err := gopdfrab.VerifyObjectModel(path) // or VerifyObjectModelBytes, doc.VerifyObjectModel
cr, err := gopdfrab.ConvertObjectModel(path) // or ConvertObjectModelBytes, doc.ConvertObjectModel
```

`ConvertObjectModel` applies every repair that is safe and preserves the
meaning of the document, and reports all other problems as residual issues.

