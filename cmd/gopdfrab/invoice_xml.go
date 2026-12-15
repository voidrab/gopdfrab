package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/voidrab/gopdfrab"
)

// sniffLen is how much of a file isXML looks at.
const sniffLen = 1024

// isXML reports whether data is XML rather than a PDF, by what it starts
// with and not by the file's extension: after a byte order mark and
// whitespace, XML starts with '<'. A PDF starts with %PDF-, though readers
// accept it within the first kilobyte.
func isXML(head []byte) bool {
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	head = bytes.TrimLeft(head, " \t\r\n")
	return len(head) > 0 && head[0] == '<'
}

// fileIsXML reports whether the file at path starts as XML does.
func fileIsXML(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	head := make([]byte, sniffLen)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false, err
	}
	return isXML(head[:n]), nil
}

// verifyInvoiceXMLFile judges the invoice XML at path and returns its row
// and the exit code it adds: the PDF rows' shape, without the PDF/A parts.
func verifyInvoiceXMLFile(ctx context.Context, path string) (invoiceJSON, int) {
	row := invoiceJSON{Path: path, Issues: []gopdfrab.InvoiceIssue{}, Rules: []gopdfrab.InvoiceIssue{}}
	data, err := os.ReadFile(path)
	var res gopdfrab.InvoiceXMLResult
	if err == nil {
		res, err = gopdfrab.VerifyInvoiceXMLContext(ctx, data)
	}
	if err != nil {
		row.Error = err.Error()
		return row, exitError
	}
	row.Valid, row.RulesChecked = res.Valid, res.RulesChecked
	if res.Rules != nil {
		row.Rules = res.Rules
	}
	row.Invoice = &invoiceInfoJSON{
		FileName: filepath.Base(path), Flavor: res.Flavor.String(), Profile: string(res.Profile),
		Guideline: res.Guideline, ID: res.Data.ID, TypeCode: res.Data.TypeCode,
	}
	if !res.Valid {
		return row, exitInvalid
	}
	return row, exitValid
}

// printInvoiceXMLText prints one XML invoice's verdict, as printInvoiceText
// prints a PDF's: a status line, the invoice, the EN 16931 line and the
// rules broken.
func printInvoiceXMLText(w io.Writer, row invoiceJSON) {
	switch {
	case row.Error != "":
		fmt.Fprintf(w, "ERROR %s\n  error %q\n", row.Path, row.Error)
		return
	case row.Valid:
		fmt.Fprintf(w, "PASS  %s\n", row.Path)
	default:
		fmt.Fprintf(w, "FAIL  %s\n", row.Path)
	}
	inv := row.Invoice
	fmt.Fprintf(w, "  invoice xml flavor=%q profile=%q", inv.Flavor, inv.Profile)
	if inv.ID != "" {
		fmt.Fprintf(w, " id=%q", inv.ID)
	}
	fmt.Fprintln(w)
	switch {
	case !row.RulesChecked:
		fmt.Fprintf(w, "  en16931: not checked (applies to BASIC, EN 16931, EXTENDED and XRECHNUNG)\n")
	case len(row.Rules) == 0:
		fmt.Fprintf(w, "  en16931: no rule broken\n")
	}
	for _, iss := range row.Rules {
		fmt.Fprintf(w, "  %-7s %-22s %q\n", iss.Severity, iss.Code, iss.Message)
	}
}

// runInvoiceShow writes an invoice as a readable HTML page.
func runInvoiceShow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("invoice show", flag.ContinueOnError)
	fs.SetOutput(stderr)
	password := fs.String("password", "", passwordFlagHelp)
	lang := fs.String("lang", "de", "language of the page: de or en")
	outPath := fs.String("o", "", "output path (default or -: stdout)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: gopdfrab invoice show [flags] <pdf-or-xml>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return exitError
	}
	input := fs.Arg(0)
	data, err := os.ReadFile(input)
	if err != nil {
		fmt.Fprintf(stderr, "gopdfrab: %v\n", err)
		return exitError
	}
	xml := data
	if !isXML(data[:min(len(data), sniffLen)]) {
		doc, err := gopdfrab.OpenBytesWithPassword(data, passwordBytes(*password))
		if err != nil {
			fmt.Fprintf(stderr, "gopdfrab: open %s: %v\n", input, err)
			return exitError
		}
		defer doc.Close()
		inv, err := doc.Invoice()
		if errors.Is(err, gopdfrab.ErrNoInvoice) {
			fmt.Fprintf(stderr, "gopdfrab: %s carries no ZUGFeRD or Factur-X invoice\n", input)
			return exitInvalid
		}
		if err != nil {
			fmt.Fprintf(stderr, "gopdfrab: %s: %v\n", input, err)
			return exitError
		}
		xml = inv.XML
	}
	c, err := gopdfrab.ReadInvoiceXML(xml)
	if err != nil {
		fmt.Fprintf(stderr, "gopdfrab: %s: %v\n", input, err)
		return exitError
	}
	page, err := gopdfrab.RenderInvoiceHTML(c, *lang)
	if err != nil {
		fmt.Fprintf(stderr, "gopdfrab: %v\n", err)
		return exitError
	}
	if *outPath == "" || *outPath == "-" {
		if _, err := stdout.Write(page); err != nil {
			fmt.Fprintf(stderr, "gopdfrab: %v\n", err)
			return exitError
		}
		return exitValid
	}
	if err := os.WriteFile(*outPath, page, 0o644); err != nil {
		fmt.Fprintf(stderr, "gopdfrab: write %s: %v\n", *outPath, err)
		return exitError
	}
	fmt.Fprintf(stdout, "%s -> %s\n", input, *outPath)
	return exitValid
}
