# Performance and fuzzing

[← README](../README.md)


The following measurements compare PDF/A-1b verification by gopdfrab with the
Java-based tools [veraPDF](https://verapdf.org/) and
[PDFBox Preflight](https://pdfbox.apache.org/) on the combined Isartor and
veraPDF test corpora of 773 files. The startup and single-file figures of both
Java tools include the startup time of the Java virtual machine.
[benchmarks/README.md](../benchmarks/README.md) describes the methodology.

| Benchmark                       | vs veraPDF  | vs PDFBox Preflight |
| ------------------------------- | ----------- | ------------------- |
| Startup time                    | 149x faster | 22x faster          |
| Single file (cold, median file) | 160x faster | 50x faster          |
| Batch throughput                | 20x faster  | 15x faster          |
| Batch peak memory               | 11x smaller | 15x smaller         |
| Deployment footprint            | 9x smaller  | 3x smaller          |

Because gopdfrab processes untrusted input, it is tested with fuzzing.
`internal/pdfgen` generates malformed PDF files from a seed for Go's native
fuzz targets, which cover the complete processing pipeline. The fuzz targets
also verify that repeated runs produce identical output and that a conversion
reported as valid passes verification again. All stored seeds are replayed on
every `go test` run.

```sh
go test -run '^$' -fuzz=FuzzOpenBytes        -fuzztime=60s ./internal/pdf/
go test -run '^$' -fuzz=FuzzConvertRoundTrip -fuzztime=60s .
```

