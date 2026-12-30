//go:build js && wasm

// Command wasm is the full browser build: a syscall/js thin wrapper around
// gopdfrab that exposes VerifyBytes, ConvertBytes and the invoice functions
// as awaitable JavaScript functions registered on the global object. A host that only verifies should
// load the smaller verify-only module in ./wasm/verify instead, and this one
// only when it converts.
//
// Build with:
//
//	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o gopdfrab.wasm ./wasm
package main

import (
	"fmt"
	"syscall/js"

	"github.com/voidrab/gopdfrab"
	"github.com/voidrab/gopdfrab/wasm/internal/jsapi"
)

func main() {
	js.Global().Set("gopdfrabVerify", js.FuncOf(jsapi.Verify))
	js.Global().Set("gopdfrabConvert", js.FuncOf(jsConvert))
	js.Global().Set("gopdfrabVerifyInvoice", js.FuncOf(jsapi.VerifyInvoiceWith(gopdfrab.VerifyInvoiceBytes)))
	js.Global().Set("gopdfrabConvertInvoice", js.FuncOf(jsConvertInvoice))
	js.Global().Set("gopdfrabVerifyInvoiceXML", js.FuncOf(jsapi.VerifyInvoiceXML))
	js.Global().Set("gopdfrabExtractInvoice", js.FuncOf(jsapi.ExtractInvoice))
	js.Global().Set("gopdfrabRenderInvoice", js.FuncOf(jsapi.RenderInvoice))
	js.Global().Set("gopdfrabExportInvoice", js.FuncOf(jsapi.ExportInvoice))

	// Signal readiness to the worker host.
	jsapi.Ready("convert")

	// Block forever to keep the WASM instance alive.
	select {}
}

// jsConvert implements:
//
//	gopdfrabConvert(bytes: Uint8Array, profile?: string) → Promise<{
//	  valid: boolean,
//	  iterations: number,
//	  output: Uint8Array,
//	  doc: DocInfo,
//	  before: { valid: boolean, issueCount: number },
//	  resolved: Issue[],
//	  residual: Issue[],
//	  rasterizedPages: number[],
//	  rasterDrops: Array<{ page: number, features: string[] }>,
//	  lostObjects: Issue[]
//	}>
//
// profile names the target profile, as gopdfrabVerify's does, and defaults
// to "pdfa1b". The input is verified against profile before conversion, so
// the caller can tell which of its original defects were resolved;
// ConvertResult reports only what is left over. jsapi.Issue and
// jsapi.DocInfo document the Issue and DocInfo shapes.
func jsConvert(_ js.Value, args []js.Value) any {
	return jsapi.NewPromise(func() (any, error) {
		data, profile, err := jsapi.InputArgs("gopdfrabConvert", args)
		if err != nil {
			return nil, err
		}

		cr, err := gopdfrab.ConvertBytes(data, profile)
		if err != nil {
			return nil, fmt.Errorf("convert: %w", err)
		}
		defer cr.Close()
		return convertResult(data, profile, cr)
	})
}

// convertResult builds the gopdfrabConvert result for cr, the conversion of
// data towards profile. data is verified against profile first, so the
// result can say which of its original defects were resolved;
// ConvertResult reports only what is left over.
func convertResult(data []byte, profile *gopdfrab.Profile, cr gopdfrab.ConvertResult) (map[string]any, error) {
	// One parse serves both the document facts and the pre-conversion
	// verify. A file too damaged to open still converts: Convert does its
	// own recovery, so a failure here only costs the "resolved" list.
	var before gopdfrab.Result
	beforeOK := false
	if doc, err := gopdfrab.OpenBytes(data); err == nil {
		before, err = doc.Verify(profile)
		beforeOK = err == nil
		doc.Close()
	}

	residual := cr.Residual()

	// Resolved = everything the input violated that the output no longer
	// does, keyed by check so repeat occurrences collapse to one entry.
	var resolved []gopdfrab.PDFError
	if beforeOK {
		left := make(map[gopdfrab.Check]bool, len(residual))
		for _, iss := range residual {
			left[iss.Check()] = true
		}
		seen := make(map[gopdfrab.Check]bool)
		for _, iss := range before.Issues {
			c := iss.Check()
			if !left[c] && !seen[c] {
				seen[c] = true
				resolved = append(resolved, iss)
			}
		}
	}

	rasterDrops := make([]any, 0, len(cr.RasterDrops))
	for _, d := range cr.RasterDrops {
		rasterDrops = append(rasterDrops, map[string]any{
			"page":     d.Page,
			"features": jsapi.Strings(d.Features),
		})
	}

	// Copy output bytes into a JS Uint8Array. On wasm the output always
	// stays in memory (no filesystem to spill to), so Output never errors.
	outBytes, err := cr.Output()
	if err != nil {
		return nil, err
	}
	jsOut := js.Global().Get("Uint8Array").New(len(outBytes))
	js.CopyBytesToJS(jsOut, outBytes)

	result := map[string]any{
		"valid":           cr.Result.Valid,
		"iterations":      cr.Iterations,
		"output":          jsOut,
		"doc":             jsapi.DocInfo(data),
		"resolved":        jsapi.Issues(resolved),
		"residual":        jsapi.Issues(residual),
		"rasterizedPages": jsapi.Ints(cr.RasterizedPages),
		"rasterDrops":     rasterDrops,
		"lostObjects":     jsapi.Issues(cr.LostObjects),
	}
	if beforeOK {
		result["before"] = map[string]any{
			"valid":      before.Valid,
			"issueCount": before.Count(),
		}
	}
	return result, nil
}

// jsConvertInvoice implements:
//
//	gopdfrabConvertInvoice(pdf: Uint8Array, xml: Uint8Array) → Promise<{
//	  ...the gopdfrabConvert result, at PDF/A-3b,
//	  invoice: InvoiceVerdict   // the output judged as an invoice
//	}>
//
// It makes a ZUGFeRD or Factur-X invoice from any PDF and a CII invoice, as
// gopdfrab.ConvertInvoiceBytes does: the profile, file name, relationship
// and metadata are taken from the XML. XML it cannot embed is an error
// matching gopdfrab.ErrInvalidInvoice. jsapi.InvoiceVerdict documents the
// InvoiceVerdict shape.
func jsConvertInvoice(_ js.Value, args []js.Value) any {
	return jsapi.NewPromise(func() (any, error) {
		if len(args) < 2 {
			return nil, fmt.Errorf("gopdfrabConvertInvoice: expected 2 arguments")
		}
		data := jsapi.CopyBytes(args[0])
		xml := jsapi.CopyBytes(args[1])

		cr, err := gopdfrab.ConvertInvoiceBytes(data, gopdfrab.Invoice{XML: xml})
		if err != nil {
			return nil, fmt.Errorf("convert invoice: %w", err)
		}
		defer cr.Close()

		result, err := convertResult(data, gopdfrab.PDFA3B, cr)
		if err != nil {
			return nil, err
		}
		out, err := cr.Output()
		if err != nil {
			return nil, err
		}
		verdict, err := gopdfrab.VerifyInvoiceBytes(out)
		if err != nil {
			return nil, fmt.Errorf("verify invoice: %w", err)
		}
		result["invoice"] = jsapi.InvoiceVerdict(verdict)
		return result, nil
	})
}
