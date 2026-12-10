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
// It judges the document as a ZUGFeRD or Factur-X invoice, against PDF/A-3b
// and the invoice container rules, as verify.VerifyInvoiceBytes does. A
// document without an invoice is a verdict, not an error: it fails with the
// no-invoice issue. See InvoiceVerdict for the shape.
func VerifyInvoice(_ js.Value, args []js.Value) any {
	return NewPromise(func() (any, error) {
		if len(args) < 1 {
			return nil, fmt.Errorf("gopdfrabVerifyInvoice: expected 1 argument")
		}
		data := CopyBytes(args[0])
		res, err := verify.VerifyInvoiceBytes(data)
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
//	  valid: boolean,            // PDF/A-3b conformant and no invoice error
//	  invoice?: InvoiceInfo,     // absent when the document carries none
//	  issues: InvoiceIssue[],    // the invoice rules broken, errors first
//	  pdfa: { valid, summary, profile, issueCount, issues: Issue[] }
//	}
//
// InvoiceIssue is { code, severity: "error" | "warning", message }; see
// InvoiceInfo for InvoiceInfo and Issue for Issue.
func InvoiceVerdict(res verify.InvoiceResult) map[string]any {
	issues := make([]any, 0, len(res.Issues))
	for _, iss := range res.Issues {
		issues = append(issues, map[string]any{
			"code":     iss.Code,
			"severity": iss.Severity.String(),
			"message":  iss.Message,
		})
	}
	out := map[string]any{
		"valid":  res.Valid,
		"issues": issues,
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
