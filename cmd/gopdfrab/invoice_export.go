package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/voidrab/gopdfrab"
)

// listFlag is a flag that may be given more than once.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

// errNoInvoice is the reason readInvoiceFile finds no invoice in a PDF.
var errNoInvoice = errors.New("the PDF carries no ZUGFeRD or Factur-X invoice")

// readInvoiceFile reads the invoice content of the file at path: the XML
// itself, told from a PDF by what the file starts with, or the invoice a PDF
// carries.
func readInvoiceFile(path string, password []byte) (*gopdfrab.InvoiceData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !isXML(data[:min(len(data), sniffLen)]) {
		doc, err := gopdfrab.OpenBytesWithPassword(data, password)
		if err != nil {
			return nil, err
		}
		defer doc.Close()
		inv, err := doc.Invoice()
		if errors.Is(err, gopdfrab.ErrNoInvoice) {
			return nil, errNoInvoice
		}
		if err != nil {
			return nil, err
		}
		data = inv.XML
	}
	return gopdfrab.ReadInvoiceXML(data)
}

// runInvoiceExport writes the content of invoices as JSON, CSV or DATEV.
func runInvoiceExport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("invoice export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	password := fs.String("password", "", passwordFlagHelp)
	format := fs.String("format", "", "export format: json, csv or datev (required)")
	outPath := fs.String("o", "", "output path (default or -: stdout)")
	lines := fs.Bool("lines", false, "csv: one row per invoice line instead of per invoice")
	point := fs.Bool("decimal-point", false, "csv: write amounts with a decimal point instead of a comma")
	separator := fs.String("separator", ";", "csv: field separator, one character")
	consultant := fs.Int("consultant", 0, "datev: consultant number, the Beraternummer (required)")
	client := fs.Int("client", 0, "datev: client number, the Mandantennummer (required)")
	fiscalYear := fs.String("fiscal-year-start", "", "datev: first day of the fiscal year, YYYY-MM-DD (default: 1 January of the earliest invoice's year)")
	creditor := fs.Int("creditor-account", 0, "datev: the creditor's account, the Gegenkonto (default 70000)")
	expense := fs.Int("expense-account", 0, "datev: default expense account (default 4900)")
	var buKeys listFlag
	fs.Var(&buKeys, "bu-key", "datev: a BU key, as RATE=KEY such as 19=9 or CATEGORY=KEY such as AE=94; repeatable")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: gopdfrab invoice export --format json|csv|datev [flags] <pdf-or-xml-or-dir>...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return exitError
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "gopdfrab: "+format+"\n", a...)
		return exitError
	}
	switch *format {
	case "json", "csv", "datev":
	case "":
		return fail("invoice export needs --format json, csv or datev")
	default:
		return fail("unknown export format %q: use json, csv or datev", *format)
	}
	var sep rune
	if r := []rune(*separator); len(r) == 1 {
		sep = r[0]
	} else {
		return fail("--separator must be one character, not %q", *separator)
	}
	var dopts gopdfrab.InvoiceDATEVOptions
	if *format == "datev" {
		if *consultant <= 0 || *client <= 0 {
			return fail("the datev format needs --consultant and --client, the consultant and client numbers DATEV knows the client by")
		}
		dopts = gopdfrab.InvoiceDATEVOptions{
			ConsultantNumber: *consultant, ClientNumber: *client,
			CreditorAccount: *creditor, DefaultExpenseAccount: *expense,
		}
		if *fiscalYear != "" {
			t, err := time.Parse("2006-01-02", *fiscalYear)
			if err != nil {
				return fail("--fiscal-year-start %q is not a date YYYY-MM-DD", *fiscalYear)
			}
			dopts.FiscalYearStart = t
		}
		for _, kv := range buKeys {
			k, v, ok := strings.Cut(kv, "=")
			key, err := strconv.Atoi(v)
			if !ok || k == "" || err != nil {
				return fail("--bu-key %q is not RATE=KEY or CATEGORY=KEY", kv)
			}
			if _, err := strconv.ParseFloat(k, 64); err == nil {
				if dopts.BUKeys == nil {
					dopts.BUKeys = map[string]int{}
				}
				dopts.BUKeys[k] = key
			} else {
				if dopts.CategoryBUKeys == nil {
					dopts.CategoryBUKeys = map[string]int{}
				}
				dopts.CategoryBUKeys[strings.ToUpper(k)] = key
			}
		}
	}

	paths, err := collectInvoiceFiles(fs.Args())
	if err != nil {
		return fail("%v", err)
	}
	if len(paths) == 0 {
		return fail("no invoice found in %s", strings.Join(fs.Args(), ", "))
	}
	named := map[string]bool{}
	for _, a := range fs.Args() {
		if info, err := os.Stat(a); err == nil && !info.IsDir() {
			named[a] = true
		}
	}
	var invoices []*gopdfrab.InvoiceData
	var sources []string
	for _, p := range paths {
		c, err := readInvoiceFile(p, passwordBytes(*password))
		if errors.Is(err, errNoInvoice) && !named[p] {
			// A PDF found in a directory need not be an invoice.
			fmt.Fprintf(stderr, "gopdfrab: skipped %s: %v\n", p, err)
			continue
		}
		if err != nil {
			// An export that skips an invoice would leave it out of the books.
			return fail("%s: %v", p, err)
		}
		invoices = append(invoices, c)
		sources = append(sources, p)
	}

	if len(invoices) == 0 {
		return fail("no invoice found in %s", strings.Join(fs.Args(), ", "))
	}
	var out bytes.Buffer
	switch *format {
	case "json":
		// One invoice is the document itself, several are an array of them.
		docs := make([]json.RawMessage, len(invoices))
		for i, c := range invoices {
			b, err := gopdfrab.InvoiceJSON(c)
			if err != nil {
				return fail("%s: %v", sources[i], err)
			}
			docs[i] = bytes.TrimSpace(b)
		}
		if len(docs) == 1 {
			out.Write(docs[0])
			out.WriteByte('\n')
		} else {
			b, err := json.MarshalIndent(docs, "", "  ")
			if err != nil {
				return fail("%v", err)
			}
			out.Write(b)
			out.WriteByte('\n')
		}
	case "csv":
		err = gopdfrab.WriteInvoiceCSV(&out, invoices, gopdfrab.InvoiceCSVOptions{Separator: sep, DecimalPoint: *point, Lines: *lines})
	case "datev":
		err = gopdfrab.WriteInvoiceDATEV(&out, invoices, dopts)
		if errors.Is(err, gopdfrab.ErrInvoiceBUKeyRequired) {
			return fail("%v\n  give the key with --bu-key, after asking the tax advisor which one applies", err)
		}
	}
	if err != nil {
		return fail("%v", err)
	}
	if *outPath == "" || *outPath == "-" {
		if _, err := stdout.Write(out.Bytes()); err != nil {
			return fail("%v", err)
		}
		return exitValid
	}
	if err := os.WriteFile(*outPath, out.Bytes(), 0o644); err != nil {
		return fail("write %s: %v", *outPath, err)
	}
	fmt.Fprintf(stdout, "%d invoice(s) -> %s\n", len(invoices), *outPath)
	return exitValid
}
