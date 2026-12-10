# ZUGFeRD and Factur-X sample corpus

The official example invoices of the standard, to test the invoice functions
against files gopdfrab did not make. `TestZUGFeRDSamples` (`invoice_samples_test.go`)
runs on every file of `manifest.json` that is present and skips the rest.

## The PDFs are not committed; the manifest is

FeRD publishes its example package without a licence, so its files are not
redistributed here, as for the real-world corpus. `manifest.json` pins each
file by its sha256 and says where to get it. `scripts/fetch-zugferd-samples.sh`
downloads them: from FeRD's own package when its site can be reached, otherwise
from a pinned npm package that carries some of the same files byte for byte.
Every file is checked against its hash either way.

The test skips when no file is present. `--strict` makes a missing file an
error instead; the Linux build in CI uses it, with the files cached by the
manifest's hash, so CI cannot pass by skipping the test.

```sh
scripts/fetch-zugferd-samples.sh
go test -run TestZUGFeRDSamples -v .
```

## What the test holds them to

The official files are not all conformant, so the manifest records what each
one is: its profile, the invoice issue codes `VerifyInvoice` must report
(`severity:code`, the errors only), and the PDF/A-3b checks it must fail
(`clause/subclause`). The test fails when gopdfrab's verdict on a file
changes either way, and each entry's `note` says why the expected issues are
right. Every verdict recorded here was cross-checked with Mustang 2.26, which
runs veraPDF; where the two differ, the note says why.

Each file is then repaired: `ConvertInvoice` with the file's own XML must give
a conformant invoice, with no issue at all, that carries the same XML.

## Adding files

The FeRD package holds many more examples (EXTENDED, XRECHNUNG, credit notes,
ZUGFeRD-only variants). With the package at hand,
`scripts/fetch-zugferd-samples.sh --list path/to/ZUGFeRD_2.5.2_DE_examples.zip`
prints each PDF in it with its sha256, for a new manifest entry. Run the test
to see what gopdfrab says of it, and check that with Mustang before recording
it as the expected verdict.
