//go:build js && wasm

package jsapi

import (
	"fmt"
	"syscall/js"

	"github.com/voidrab/gopdfrab/verify"
)

// VerifyInvoice implements:
//
//	gopdfrabVerifyInvoice(bytes: Uint8Array) → Promise<InvoiceVerdict>
//
// It judges the document as a ZUGFeRD or Factur-X invoice, against PDF/A-3b,
// the invoice container rules and the EN 16931 business rules, as
// verify.VerifyInvoiceBytes does. A document without an invoice is a
// verdict, not an error: it fails with the no-invoice issue. See
// InvoiceVerdict for the shape.
func VerifyInvoice(this js.Value, args []js.Value) any {
	return VerifyInvoiceWith(verify.VerifyInvoiceBytes)(this, args)
}

// VerifyInvoiceWith is VerifyInvoice judging with fn: the full build passes
// gopdfrab.VerifyInvoiceBytes, which also compares the XML with the PDF's
// text and so fills the verdict's visible field.
func VerifyInvoiceWith(fn func([]byte) (verify.InvoiceResult, error)) func(js.Value, []js.Value) any {
	return func(_ js.Value, args []js.Value) any {
		return verifyInvoice(fn, args)
	}
}

func verifyInvoice(fn func([]byte) (verify.InvoiceResult, error), args []js.Value) any {
	return NewPromise(func() (any, error) {
		if len(args) < 1 {
			return nil, fmt.Errorf("gopdfrabVerifyInvoice: expected 1 argument")
		}
		data := CopyBytes(args[0])
		res, err := fn(data)
		if err != nil {
			return nil, fmt.Errorf("verify invoice: %w", err)
		}
		v := InvoiceVerdict(res)
		v["doc"] = DocInfo(data)
		return v, nil
	})
}

// InvoiceVerdict converts an invoice verdict to:
//
//	{
//	  valid: boolean,            // PDF/A-3b conformant, no invoice or rule error
//	  invoice?: InvoiceInfo,     // absent when the document carries none
//	  issues: InvoiceIssue[],    // the invoice container rules broken, errors first
//	  rules: InvoiceIssue[],     // the EN 16931 business rules broken, errors first
//	  rulesChecked: boolean,     // whether EN 16931 applied to the profile
//	  visible?: {                // the XML's key values in the PDF's text;
//	    hasText: boolean,        // absent from the verify-only build
//	    fields: { term, name, value, found, page? }[]
//	  },
//	  pdfa: { valid, summary, profile, issueCount, issues: Issue[] }
//	}
//
// InvoiceIssue is { code, severity: "error" | "warning", message }, code
// a container rule such as "xmp-file-name" or an EN 16931 rule such as
// "BR-CO-15"; see InvoiceInfo for InvoiceInfo and Issue for Issue.
func InvoiceVerdict(res verify.InvoiceResult) map[string]any {
	list := func(in []verify.InvoiceIssue) []any {
		out := make([]any, 0, len(in))
		for _, iss := range in {
			out = append(out, map[string]any{
				"code":     iss.Code,
				"severity": iss.Severity.String(),
				"message":  iss.Message,
			})
		}
		return out
	}
	out := map[string]any{
		"valid":        res.Valid,
		"issues":       list(res.Issues),
		"rules":        list(res.Rules),
		"rulesChecked": res.RulesChecked,
		"pdfa": map[string]any{
			"valid":      res.PDFA.Valid,
			"summary":    res.PDFA.Summary(),
			"profile":    string(res.PDFA.Type),
			"issueCount": res.PDFA.Count(),
			"issues":     Issues(res.PDFA.Issues),
		},
	}
	if res.Invoice != nil {
		out["invoice"] = InvoiceInfo(res.Invoice)
	}
	if v := res.Visible; v.Checked {
		fields := make([]any, 0, len(v.Fields))
		for _, f := range v.Fields {
			m := map[string]any{"term": f.Term, "name": f.Name, "value": f.Value, "found": f.Found}
			if f.Page > 0 {
				m["page"] = f.Page
			}
			fields = append(fields, m)
		}
		out["visible"] = map[string]any{"hasText": v.HasText, "fields": fields}
	}
	return out
}

// InvoiceInfo converts the invoice a document carries to:
//
//	{ fileName, relationship, mimeType, flavor, profile, guideline, id, typeCode, xml }
//
// flavor is the generation of the standard as text, such as
// "Factur-X / ZUGFeRD 2.1+"; xml is the embedded invoice as a string.
func InvoiceInfo(inv *verify.Invoice) map[string]any {
	return map[string]any{
		"fileName":     inv.FileName,
		"relationship": inv.Relationship,
		"mimeType":     inv.MIMEType,
		"flavor":       inv.Flavor.String(),
		"profile":      string(inv.Profile),
		"guideline":    inv.Guideline,
		"id":           inv.ID,
		"typeCode":     inv.TypeCode,
		"xml":          string(inv.XML),
	}
}
