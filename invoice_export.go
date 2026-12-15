package gopdfrab

import (
	"io"

	"github.com/voidrab/gopdfrab/internal/invoiceexport"
)

// Exporting invoices.
//
// The content ReadInvoiceXML reads, or Document.Invoice and ReadInvoiceXML
// read from a PDF, can be handed on to bookkeeping and spreadsheet software
// as JSON, as a CSV table or as a DATEV Buchungsstapel. The export writes the
// content as the invoice states it and does not judge it: call
// VerifyInvoiceXML first for that.

type (
	// InvoiceCSVOptions controls WriteInvoiceCSV. The zero value writes what
	// German Excel opens directly: semicolons, decimal commas, one row per
	// invoice.
	//
	// Fields:
	//
	//	Separator    the field separator, ';' when zero
	//	DecimalPoint amounts with a point, as the XML has them, instead of a
	//	             decimal comma
	//	Lines        one row per invoice line, each with the columns of its
	//	             invoice in front, instead of one row per invoice
	InvoiceCSVOptions = invoiceexport.CSVOptions

	// InvoiceDATEVOptions controls WriteInvoiceDATEV. The zero value needs
	// only ConsultantNumber and ClientNumber, the Beraternummer and
	// Mandantennummer of the client in DATEV, and books to SKR03 with the
	// defaults below. The account numbers and BU keys are starting points to
	// be confirmed with the tax advisor; they are not tax advice.
	//
	// Fields:
	//
	//	ConsultantNumber, ClientNumber  as the DATEV software knows the client
	//	FiscalYearStart       first day of the fiscal year, 1 January of the
	//	                      earliest invoice's year when zero
	//	AccountLength         length of the ledger accounts, 4 to 8, 4 when zero
	//	Label                 names the batch, 30 characters at most
	//	Currency              the batch's currency, the first invoice's when
	//	                      empty; every invoice must be in it
	//	Created               the time in the header, now when zero
	//	SKR                   the chart of accounts, "03" or "04", which only
	//	                      labels the batch
	//	CreditorAccount       the Gegenkonto, 70000 when zero
	//	ExpenseAccounts       the expense account by VAT rate such as "19", or
	//	                      by category code such as "O"
	//	DefaultExpenseAccount the expense account for the rest, 4900 when zero
	//	BUKeys                the BU key by VAT rate of category S, 9 for 19
	//	                      and 8 for 7 by default
	//	CategoryBUKeys        the BU key by category other than S; an AE or K
	//	                      invoice has no default and needs one
	InvoiceDATEVOptions = invoiceexport.DATEVOptions
)

// ErrInvoiceBUKeyRequired is returned by WriteInvoiceDATEV, wrapped, for an
// invoice whose VAT needs a BU key the options do not give: a rate without an
// entry in InvoiceDATEVOptions.BUKeys, or a reverse charge (AE) or
// intra-community (K) category without one in CategoryBUKeys. Guessing a key
// would book the input VAT wrongly, so the export stops. Use errors.Is.
var ErrInvoiceBUKeyRequired = invoiceexport.ErrBUKeyRequired

// InvoiceJSON returns data as an indented JSON document ending in a newline,
// for software that takes JSON. The keys are camelCase and fixed: number,
// typeCode, issueDate, dueDate, currency, buyerReference, seller and buyer
// (name, vatId, taxRegistration, address, email, contactEmail), payment
// (terms and accounts), lines, vatBreakdown and totals. A text that is empty
// is left out and the lists are always there. Dates are ISO 8601, and
// amounts, quantities and rates are strings holding the number as the XML
// wrote it, never a float. It returns an error for a nil data.
func InvoiceJSON(data *InvoiceData) ([]byte, error) { return invoiceexport.JSON(data) }

// WriteInvoiceCSV writes a header row and then a row for each invoice in
// data, or for each of their lines with o.Lines, to w. The columns are
// number, issueDate, dueDate, sellerName, sellerVatId, buyerName, currency,
// netTotal, vatTotal, grossTotal, amountDue, iban (the first payment
// account's) and buyerReference; with o.Lines lineId, lineName, quantity,
// unitCode, netPrice, vatCategory, vatRate and lineNetAmount follow. Dates
// are ISO 8601.
//
// A text that starts with =, +, - or @, a tab or a carriage return is written
// with a leading apostrophe so that a spreadsheet does not run it as a
// formula. Amounts and dates are written as they are, a negative amount
// included. It returns an error for a nil invoice in data and for a failed
// write.
func WriteInvoiceCSV(w io.Writer, data []*InvoiceData, o InvoiceCSVOptions) error {
	return invoiceexport.CSV(data, w, o)
}

// WriteInvoiceDATEV writes invoices received, as a DATEV Buchungsstapel in
// the EXTF format, category 21, format version 700, in Windows-1252, to w.
// data is a list of incoming invoices: the seller is the creditor.
//
// The file has the header line, a line of column names, and one booking per
// VAT category and rate of each invoice, from the expense account to the
// creditor, for the gross amount of that rate. Rounding and prepayments are
// not booked, and a credit note books to the credit side. A rate without a BU
// key, and an AE or K invoice without a category key, fail with
// ErrInvoiceBUKeyRequired; see InvoiceDATEVOptions.
//
// The account numbers and BU keys are defaults for a start, and only the
// client's tax advisor can confirm them. The layout was written from the
// format description without the current specification at hand: import a
// first export into the DATEV software as a test before relying on it.
func WriteInvoiceDATEV(w io.Writer, data []*InvoiceData, o InvoiceDATEVOptions) error {
	return invoiceexport.DATEV(data, w, o)
}
