package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/voidrab/gopdfrab"
)

// runInvoice dispatches the invoice subcommands, for ZUGFeRD and Factur-X
// electronic invoices: verify, extract, embed, show and export.
func runInvoice(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		invoiceUsage(stderr)
		return exitError
	}
	switch args[0] {
	case "verify":
		return runInvoiceVerify(ctx, args[1:], stdout, stderr)
	case "extract":
		return runInvoiceExtract(args[1:], stdout, stderr)
	case "embed":
		return runInvoiceEmbed(ctx, args[1:], stdout, stderr)
	case "show":
		return runInvoiceShow(args[1:], stdout, stderr)
	case "export":
		return runInvoiceExport(args[1:], stdout, stderr)
	case "help", "-h", "-help", "--help":
		invoiceUsage(stdout)
		return exitValid
	default:
		fmt.Fprintf(stderr, "gopdfrab: unknown invoice command %q\n\n", args[0])
		invoiceUsage(stderr)
		return exitError
	}
}

func invoiceUsage(w io.Writer) {
	fmt.Fprint(w, `gopdfrab invoice -- ZUGFeRD and Factur-X electronic invoices

usage:
  gopdfrab invoice verify  [flags] <pdf-or-xml>...       judge PDFs or plain CII and UBL XML files as electronic invoices
                                                         (a directory is walked for .pdf files and invoice .xml files)
  gopdfrab invoice extract [flags] <pdf>                 write out the embedded invoice XML
  gopdfrab invoice embed   [flags] <pdf> <xml> [output]  make a PDF/A-3b invoice from a PDF and CII XML (not UBL)
  gopdfrab invoice show    [flags] <pdf-or-xml>          write the invoice as a readable HTML page (--lang de|en)
  gopdfrab invoice export  --format json|csv|datev [flags] <pdf-or-xml>...
                                                         write the invoices' content as JSON, CSV or a DATEV Buchungsstapel

exit codes: 0 valid, 1 invalid, 2 error
`)
}

// invoiceJSON is the wire shape of one file's `invoice verify --json` row.
type invoiceJSON struct {
	Path    string                  `json:"path"`
	Error   string                  `json:"error,omitempty"`
	Valid   bool                    `json:"valid"`
	PDFA    *gopdfrab.Result        `json:"pdfa,omitempty"`
	Invoice *invoiceInfoJSON        `json:"invoice,omitempty"`
	Issues  []gopdfrab.InvoiceIssue `json:"issues"`
	// Rules are the EN 16931 business rules broken; rulesChecked says
	// whether EN 16931 applied to the invoice's profile.
	Rules        []gopdfrab.InvoiceIssue  `json:"rules"`
	RulesChecked bool                     `json:"rulesChecked"`
	Visible      *gopdfrab.InvoiceVisible `json:"visible,omitempty"`
}

// invoiceInfoJSON is what verify reports of the invoice it found.
type invoiceInfoJSON struct {
	FileName     string `json:"fileName"`
	Relationship string `json:"relationship"`
	Flavor       string `json:"flavor"`
	Profile      string `json:"profile"`
	Guideline    string `json:"guideline"`
	ID           string `json:"id,omitempty"`
	TypeCode     string `json:"typeCode,omitempty"`
}

func runInvoiceVerify(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("invoice verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	password := fs.String("password", "", passwordFlagHelp)
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	detail := fs.Bool("detail", false, "list every page and object a PDF/A issue was found on")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: gopdfrab invoice verify [flags] <pdf-or-xml>...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return exitError
	}
	paths, err := collectInvoiceFiles(fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "gopdfrab: %v\n", err)
		return exitError
	}

	opts := gopdfrab.Options{Password: passwordBytes(*password)}
	code := exitValid
	var rows []invoiceJSON
	for _, path := range paths {
		if x, _ := fileIsXML(path); x {
			row, c := verifyInvoiceXMLFile(ctx, path)
			if c == exitError || (c == exitInvalid && code == exitValid) {
				code = c
			}
			rows = append(rows, row)
			if !*jsonOut {
				printInvoiceXMLText(stdout, row)
			}
			continue
		}
		res, err := gopdfrab.VerifyInvoiceContext(ctx, path, opts)
		row := invoiceJSON{Path: path, Issues: res.Issues, Rules: res.Rules, RulesChecked: res.RulesChecked}
		switch {
		case err != nil:
			row.Error = err.Error()
			code = exitError
		default:
			row.Valid = res.Valid
			row.PDFA = &res.PDFA
			if inv := res.Invoice; inv != nil {
				row.Invoice = &invoiceInfoJSON{
					FileName: inv.FileName, Relationship: inv.Relationship,
					Flavor: inv.Flavor.String(), Profile: string(inv.Profile),
					Guideline: inv.Guideline, ID: inv.ID, TypeCode: inv.TypeCode,
				}
			}
			if res.Visible.Checked {
				v := res.Visible
				row.Visible = &v
			}
			if !res.Valid && code == exitValid {
				code = exitInvalid
			}
		}
		if row.Issues == nil {
			row.Issues = []gopdfrab.InvoiceIssue{}
		}
		if row.Rules == nil {
			row.Rules = []gopdfrab.InvoiceIssue{}
		}
		rows = append(rows, row)
		if !*jsonOut {
			printInvoiceText(stdout, row, res, *detail)
		}
	}
	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rows); err != nil {
			fmt.Fprintf(stderr, "gopdfrab: %v\n", err)
			return exitError
		}
	}
	return code
}

// printInvoiceText prints one file's verdict: a status line, the invoice
// found, the invoice issues, then the PDF/A-3b issues as verify prints them.
func printInvoiceText(w io.Writer, row invoiceJSON, res gopdfrab.InvoiceResult, detail bool) {
	switch {
	case row.Error != "":
		fmt.Fprintf(w, "ERROR %s\n  error %q\n", row.Path, row.Error)
		return
	case row.Valid:
		fmt.Fprintf(w, "PASS  %s\n", row.Path)
	default:
		fmt.Fprintf(w, "FAIL  %s\n", row.Path)
	}
	if inv := row.Invoice; inv != nil {
		fmt.Fprintf(w, "  invoice %s flavor=%q profile=%q relationship=%s", inv.FileName, inv.Flavor, inv.Profile, inv.Relationship)
		if inv.ID != "" {
			fmt.Fprintf(w, " id=%q", inv.ID)
		}
		fmt.Fprintln(w)
	}
	for _, iss := range row.Issues {
		fmt.Fprintf(w, "  %-7s %-22s %q\n", iss.Severity, iss.Code, iss.Message)
	}
	if inv := row.Invoice; inv != nil {
		if !row.RulesChecked {
			fmt.Fprintf(w, "  en16931: not checked (applies to BASIC, EN 16931, EXTENDED and XRECHNUNG)\n")
		} else if len(row.Rules) == 0 {
			fmt.Fprintf(w, "  en16931: no rule broken\n")
		}
	}
	for _, iss := range row.Rules {
		fmt.Fprintf(w, "  %-7s %-22s %q\n", iss.Severity, iss.Code, iss.Message)
	}
	if v := row.Visible; v != nil {
		missing := v.Missing()
		switch {
		case !v.HasText:
			fmt.Fprintf(w, "  visible: the PDF shows no readable text to compare with the XML\n")
		case len(missing) == 0:
			fmt.Fprintf(w, "  visible: the PDF shows all %d key values of the XML\n", len(v.Fields))
		default:
			fmt.Fprintf(w, "  visible: the PDF does not show %d of %d key values of the XML\n", len(missing), len(v.Fields))
			for _, f := range missing {
				fmt.Fprintf(w, "  %-7s %-22s %q\n", "check", f.Term, f.Name+" "+f.Value+" not found in the PDF's text")
			}
		}
	}
	if !res.PDFA.Valid {
		writeIssueList(w, res.PDFA.Issues, detail, func(distinct int) string {
			return fmt.Sprintf("  pdfa3b: issues=%d distinct=%d", len(res.PDFA.Issues), distinct)
		})
	}
}

func runInvoiceExtract(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("invoice extract", flag.ContinueOnError)
	fs.SetOutput(stderr)
	password := fs.String("password", "", passwordFlagHelp)
	outPath := fs.String("o", "", "output path (default: the embedded file's name beside the input; - for stdout)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: gopdfrab invoice extract [flags] <pdf>")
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
	doc, err := gopdfrab.OpenWithPassword(input, passwordBytes(*password))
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
	out := *outPath
	if out == "" {
		// The embedded name is the document's to choose: keep its base
		// name only, so it cannot point outside the input's directory.
		out = filepath.Join(filepath.Dir(input), filepath.Base(filepath.Clean("/"+inv.FileName)))
	}
	if out == "-" {
		if _, err := stdout.Write(inv.XML); err != nil {
			fmt.Fprintf(stderr, "gopdfrab: %v\n", err)
			return exitError
		}
		return exitValid
	}
	if err := os.WriteFile(out, inv.XML, 0o644); err != nil {
		fmt.Fprintf(stderr, "gopdfrab: write %s: %v\n", out, err)
		return exitError
	}
	fmt.Fprintf(stdout, "%s: %s (%s, profile %s) -> %s\n", input, inv.FileName, inv.Flavor, inv.Profile, out)
	return exitValid
}

func runInvoiceEmbed(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("invoice embed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	password := fs.String("password", "", passwordFlagHelp)
	profile := fs.String("profile", "", "invoice profile, when the XML's guideline names none (e.g. \"EN 16931\")")
	relationship := fs.String("relationship", "", "AFRelationship: Alternative, Data or Source (default Data)")
	name := fs.String("name", "", "embedded file name (default by flavor, e.g. factur-x.xml)")
	dpi := fs.Int("dpi", 0, "raster fallback resolution in DPI (0 = default 150)")
	maxIter := fs.Int("max-iterations", 0, "verify/fix loop bound (0 = default 4)")
	outPath := fs.String("o", "", "output path (default: <input> with a .invoice.pdf suffix)")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	detail := fs.Bool("detail", false, "list every page and object an issue was found on")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: gopdfrab invoice embed [flags] <pdf> <xml> [output]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() < 2 || fs.NArg() > 3 || (fs.NArg() == 3 && *outPath != "") {
		fs.Usage()
		return exitError
	}
	input, xmlPath := fs.Arg(0), fs.Arg(1)
	output := *outPath
	if fs.NArg() == 3 {
		output = fs.Arg(2)
	}
	if output == "" {
		output = strings.TrimSuffix(input, filepath.Ext(input)) + ".invoice.pdf"
	}
	xml, err := os.ReadFile(xmlPath)
	if err != nil {
		fmt.Fprintf(stderr, "gopdfrab: %v\n", err)
		return exitError
	}

	inv := gopdfrab.Invoice{
		XML:          xml,
		FileName:     *name,
		Relationship: *relationship,
		Profile:      gopdfrab.InvoiceProfile(strings.ToUpper(*profile)),
	}
	opts := gopdfrab.Options{Password: passwordBytes(*password), RasterDPI: *dpi, MaxIterations: *maxIter}
	cr, err := gopdfrab.ConvertInvoiceContext(ctx, input, inv, opts)
	if err != nil {
		fmt.Fprintf(stderr, "gopdfrab: embed %s in %s: %v\n", xmlPath, input, err)
		return exitError
	}
	defer cr.Close()
	if err := cr.Save(output); err != nil {
		fmt.Fprintf(stderr, "gopdfrab: write %s: %v\n", output, err)
		return exitError
	}
	if *jsonOut {
		return printConvertJSON(input, output, cr, stdout, stderr)
	}
	return printConvertText(input, output, "pdfa3b", *detail, cr, stdout)
}
