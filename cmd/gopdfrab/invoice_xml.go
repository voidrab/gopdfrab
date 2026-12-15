package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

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

// invoiceRoots are the namespaces and local names of the roots an invoice XML
// has: CII, ZUGFeRD 1.0 and UBL 2.1's Invoice and CreditNote.
var invoiceRoots = map[string]string{
	"urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100": "CrossIndustryInvoice",
	"urn:ferd:CrossIndustryDocument:invoice:1p0":                   "CrossIndustryDocument",
	"urn:oasis:names:specification:ubl:schema:xsd:Invoice-2":       "Invoice",
	"urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2":    "CreditNote",
}

// fileIsInvoiceXML reports whether the file at path is XML whose root element
// is an invoice's, by namespace and name: the test that picks the XML files
// out of a directory, where most XML is no invoice.
func fileIsInvoiceXML(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	dec := xml.NewDecoder(io.LimitReader(f, 1<<20))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		if se, ok := tok.(xml.StartElement); ok {
			return invoiceRoots[se.Name.Space] == se.Name.Local
		}
	}
}

// collectInvoiceFiles expands each argument into the files to read an invoice
// from. A file is kept as given, whatever it is. A directory is walked
// recursively for .pdf files and for .xml files whose root element is an
// invoice's, so that the XML that is no invoice, a sitemap or a pom, is not
// reported as an error.
func collectInvoiceFiles(args []string) ([]string, error) {
	var paths []string
	for _, root := range args {
		info, err := os.Stat(root)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			paths = append(paths, root)
			continue
		}
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".pdf":
				paths = append(paths, path)
			case ".xml":
				if fileIsInvoiceXML(path) {
					paths = append(paths, path)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return paths, nil
}

// xmlFlavor names what the XML is for a report: the flavor of a CII or
// ZUGFeRD 1.0 invoice, "UBL 2.1" for a UBL one, which no flavor covers.
func xmlFlavor(res gopdfrab.InvoiceXMLResult) string {
	if res.Data != nil && res.Data.Syntax == gopdfrab.InvoiceSyntaxUBL {
		return "UBL 2.1"
	}
	return res.Flavor.String()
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
		FileName: filepath.Base(path), Flavor: xmlFlavor(res), Profile: string(res.Profile),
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
