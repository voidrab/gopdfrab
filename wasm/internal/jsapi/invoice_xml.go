//go:build js && wasm

package jsapi

import (
	"bytes"
	"errors"
	"fmt"
	"syscall/js"

	"github.com/voidrab/gopdfrab/verify"
)

// VerifyInvoiceXML implements:
//
//	gopdfrabVerifyInvoiceXML(bytes: Uint8Array) → Promise<InvoiceXMLVerdict>
//
// It judges a standalone invoice XML, a Cross Industry Invoice (ZUGFeRD 2,
// Factur-X, XRechnung) or a UBL 2.1 Invoice or CreditNote (XRechnung UBL,
// Peppol BIS Billing 3.0), against the EN 16931 business rules and, for an
// XRechnung, the KoSIT rules, as verify.VerifyInvoiceXML does. XML that is not an invoice
// rejects the promise. See InvoiceXMLVerdict for the shape.
func VerifyInvoiceXML(_ js.Value, args []js.Value) any {
	return NewPromise(func() (any, error) {
		if len(args) < 1 {
			return nil, fmt.Errorf("gopdfrabVerifyInvoiceXML: expected 1 argument")
		}
		res, err := verify.VerifyInvoiceXML(CopyBytes(args[0]))
		if err != nil {
			return nil, fmt.Errorf("verify invoice xml: %w", err)
		}
		return InvoiceXMLVerdict(res), nil
	})
}

// InvoiceXMLVerdict converts the verdict on a standalone invoice XML to:
//
//	{
//	  valid: boolean,            // no rule is an error
//	  flavor: string,            // such as "Factur-X / ZUGFeRD 2.1+", or "UBL 2.1"
//	  profile: string,           // the profile the guideline names, or ""
//	  guideline: string,         // the XML's guideline URN
//	  rules: InvoiceIssue[],     // the EN 16931 business rules broken, errors first
//	  rulesChecked: boolean,     // whether EN 16931 applied to the profile
//	  invoice: {                 // the key values, for a summary line
//	    id, typeCode, issueDate, currency, seller, buyer,
//	    grandTotal, duePayable   // strings, as the XML writes them
//	  }
//	}
//
// InvoiceIssue is as InvoiceVerdict documents it.
func InvoiceXMLVerdict(res verify.InvoiceXMLResult) map[string]any {
	rules := make([]any, 0, len(res.Rules))
	for _, iss := range res.Rules {
		rules = append(rules, map[string]any{
			"code":     iss.Code,
			"severity": iss.Severity.String(),
			"message":  iss.Message,
		})
	}
	d := res.Data
	return map[string]any{
		"valid":        res.Valid,
		"flavor":       xmlFlavor(res),
		"profile":      string(res.Profile),
		"guideline":    res.Guideline,
		"rules":        rules,
		"rulesChecked": res.RulesChecked,
		"invoice": map[string]any{
			"id":         d.ID,
			"typeCode":   d.TypeCode,
			"issueDate":  d.IssueDate.String(),
			"currency":   d.Currency,
			"seller":     d.Seller.Name,
			"buyer":      d.Buyer.Name,
			"grandTotal": d.Totals.GrandTotal.Text,
			"duePayable": d.Totals.DuePayable.Text,
		},
	}
}

// xmlFlavor names what the XML is: the flavor of a CII or ZUGFeRD 1.0
// invoice, "UBL 2.1" for a UBL one, which no flavor covers.
func xmlFlavor(res verify.InvoiceXMLResult) string {
	if res.Data != nil && res.Data.Syntax == verify.InvoiceSyntaxUBL {
		return "UBL 2.1"
	}
	return res.Flavor.String()
}

// RenderInvoice implements:
//
//	gopdfrabRenderInvoice(bytes: Uint8Array, lang?: string) → Promise<{
//	  html: string,
//	  source: "xml" | "pdf"
//	}>
//
// bytes is a PDF or an invoice XML, told apart by what they start with. For
// a PDF the embedded invoice is read, and a PDF without one rejects the
// promise. html is a self-contained page, as verify.RenderInvoiceHTML makes
// it, in lang: "de", the default, or "en".
func RenderInvoice(_ js.Value, args []js.Value) any {
	return NewPromise(func() (any, error) {
		if len(args) < 1 {
			return nil, fmt.Errorf("gopdfrabRenderInvoice: expected at least 1 argument")
		}
		lang := "de"
		if len(args) > 1 && !args[1].IsUndefined() && !args[1].IsNull() {
			if args[1].Type() != js.TypeString {
				return nil, fmt.Errorf("gopdfrabRenderInvoice: lang must be a string, got %s", args[1].Type())
			}
			lang = args[1].String()
		}
		data := CopyBytes(args[0])
		source := "xml"
		if !looksLikeXML(data) {
			source = "pdf"
			doc, err := verify.OpenBytes(data)
			if err != nil {
				return nil, fmt.Errorf("render invoice: %w", err)
			}
			defer doc.Close()
			inv, err := doc.Invoice()
			if err != nil {
				if errors.Is(err, verify.ErrNoInvoice) {
					return nil, fmt.Errorf("render invoice: the PDF carries no ZUGFeRD or Factur-X invoice")
				}
				return nil, fmt.Errorf("render invoice: %w", err)
			}
			data = inv.XML
		}
		c, err := verify.ReadInvoiceXML(data)
		if err != nil {
			return nil, fmt.Errorf("render invoice: %w", err)
		}
		page, err := verify.RenderInvoiceHTML(c, lang)
		if err != nil {
			return nil, fmt.Errorf("render invoice: %w", err)
		}
		return map[string]any{"html": string(page), "source": source}, nil
	})
}

// looksLikeXML reports whether data starts as XML does, after a byte order
// mark and whitespace, and not as a PDF.
func looksLikeXML(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	data = bytes.TrimLeft(data, " \t\r\n")
	return len(data) > 0 && data[0] == '<'
}
