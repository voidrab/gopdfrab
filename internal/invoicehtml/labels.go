package invoicehtml

import "github.com/voidrab/gopdfrab/internal/einvoice"

// text holds the words of one language.
type text struct {
	lang string // the HTML lang attribute

	invoice, credit string
	number, typ     string
	issueDate       string
	deliveryDate    string
	period          string
	dueDate         string
	buyerRef        string
	contractRef     string
	currency        string
	preceding       string
	guideline       string

	seller, buyer, payee, taxRep, shipTo string
	vatID, taxNumber, legalID, email     string
	endpoint                             string
	phone, contact, ids                  string
	tradingName                          string

	lines                               string
	pos, item, qty, price, vat, lineNet string
	allowances, charges                 string
	reason, amount, base, percent       string
	vatBreakdown                        string
	category, rate, basis, tax, exempt  string
	totals                              string
	lineTotal, allowanceTotal           string
	chargeTotal, taxBasis, taxTotal     string
	taxTotalAcct, grandTotal, prepaid   string
	rounding, duePayable                string
	payment, means, iban, bic, accName  string
	account, mandate, creditorRef, card string
	debitIBAN                           string
	terms, notes                        string
	unknownType                         string
	fromTo                              func(from, to string) string
	generated                           string

	types      map[string]string
	categories map[string]string
	means58    map[string]string
	units      map[string]string
}

var german = text{
	lang:    "de",
	invoice: "Rechnung", credit: "Gutschrift",
	number: "Rechnungsnummer", typ: "Dokumenttyp",
	issueDate: "Rechnungsdatum", deliveryDate: "Lieferdatum", period: "Leistungszeitraum",
	dueDate: "Fälligkeitsdatum", buyerRef: "Käuferreferenz / Leitweg-ID", contractRef: "Vertragsnummer",
	currency: "Währung", preceding: "Vorherige Rechnung", guideline: "Spezifikation",

	seller: "Verkäufer", buyer: "Käufer", payee: "Zahlungsempfänger", taxRep: "Steuervertreter", shipTo: "Lieferanschrift",
	vatID: "USt-IdNr.", taxNumber: "Steuernummer", legalID: "Registernummer", email: "E-Mail", endpoint: "Elektronische Adresse",
	phone: "Telefon", contact: "Kontakt", ids: "Kennung", tradingName: "Handelsname",

	lines: "Positionen",
	pos:   "Pos.", item: "Bezeichnung", qty: "Menge", price: "Einzelpreis", vat: "USt", lineNet: "Nettobetrag",
	allowances: "Nachlässe", charges: "Zuschläge",
	reason: "Grund", amount: "Betrag", base: "Basis", percent: "Prozent",
	vatBreakdown: "Umsatzsteuer",
	category:     "Kategorie", rate: "Satz", basis: "Bemessungsgrundlage", tax: "Steuerbetrag", exempt: "Befreiungsgrund",
	totals:    "Summen",
	lineTotal: "Summe der Positionen", allowanceTotal: "Nachlässe gesamt",
	chargeTotal: "Zuschläge gesamt", taxBasis: "Gesamtbetrag ohne USt", taxTotal: "USt gesamt",
	taxTotalAcct: "USt gesamt in Abrechnungswährung", grandTotal: "Gesamtbetrag mit USt", prepaid: "Bereits gezahlt",
	rounding: "Rundungsbetrag", duePayable: "Zahlbetrag",
	payment: "Zahlung", means: "Zahlungsart", iban: "IBAN", bic: "BIC", accName: "Kontoinhaber",
	account: "Konto", mandate: "Mandatsreferenz", creditorRef: "Gläubiger-ID", card: "Karte",
	debitIBAN: "Belastetes Konto",
	terms:     "Zahlungsbedingungen", notes: "Hinweise",
	unknownType: "Dokumenttyp",
	fromTo:      func(from, to string) string { return from + " bis " + to },
	generated:   "Lesbare Ansicht einer elektronischen Rechnung. Maßgeblich ist die XML-Datei.",

	types: map[string]string{
		"380": "Rechnung", "381": "Gutschrift", "383": "Belastungsanzeige", "384": "Korrekturrechnung",
		"386": "Vorauszahlungsrechnung", "389": "Gutschriftsverfahren", "326": "Teilrechnung",
		"751": "Rechnungsinformation", "875": "Teilrechnung (Bau)", "876": "Teilschlussrechnung (Bau)",
		"877": "Schlussrechnung (Bau)", "393": "Factoring-Rechnung", "396": "Factoring-Gutschrift",
		"500": "Selbst ausgestellte Rechnung", "261": "Selbst ausgestellte Gutschrift",
	},
	categories: map[string]string{
		"S": "Normalsatz", "Z": "Nullsatz", "E": "Befreit", "AE": "Reverse Charge", "K": "Innergemeinschaftliche Lieferung",
		"G": "Ausfuhr", "O": "Nicht steuerbar", "L": "Kanarische Inseln (IGIC)", "M": "Ceuta und Melilla (IPSI)", "B": "Italienisches Reverse Charge",
	},
	means58: map[string]string{
		"10": "Barzahlung", "30": "Überweisung", "42": "Zahlung auf Bankkonto", "48": "Kartenzahlung",
		"49": "Lastschrift", "54": "Kreditkarte", "57": "Dauerauftrag", "58": "SEPA-Überweisung",
		"59": "SEPA-Lastschrift", "97": "Verrechnung",
	},
	units: map[string]string{
		"C62": "Stück", "H87": "Stück", "XPP": "Packstück", "EA": "Stück", "HUR": "Stunde", "DAY": "Tag", "WEE": "Woche",
		"MON": "Monat", "ANN": "Jahr", "MIN": "Minute", "SEC": "Sekunde", "KGM": "kg", "GRM": "g", "TNE": "t",
		"MTR": "m", "KMT": "km", "CMT": "cm", "MMT": "mm", "MTK": "m²", "MTQ": "m³", "LTR": "l", "MLT": "ml",
		"KWH": "kWh", "LS": "Pauschale", "SET": "Satz", "P1": "Prozent", "NPR": "Paar", "XBX": "Karton", "XPK": "Paket",
	},
}

var english = text{
	lang:    "en",
	invoice: "Invoice", credit: "Credit note",
	number: "Invoice number", typ: "Document type",
	issueDate: "Issue date", deliveryDate: "Delivery date", period: "Invoicing period",
	dueDate: "Due date", buyerRef: "Buyer reference / Leitweg-ID", contractRef: "Contract reference",
	currency: "Currency", preceding: "Preceding invoice", guideline: "Specification",

	seller: "Seller", buyer: "Buyer", payee: "Payee", taxRep: "Tax representative", shipTo: "Deliver to",
	vatID: "VAT ID", taxNumber: "Tax number", legalID: "Registration number", email: "Email", endpoint: "Electronic address",
	phone: "Phone", contact: "Contact", ids: "Identifier", tradingName: "Trading name",

	lines: "Lines",
	pos:   "No.", item: "Description", qty: "Quantity", price: "Unit price", vat: "VAT", lineNet: "Net amount",
	allowances: "Allowances", charges: "Charges",
	reason: "Reason", amount: "Amount", base: "Base", percent: "Percent",
	vatBreakdown: "VAT breakdown",
	category:     "Category", rate: "Rate", basis: "Taxable amount", tax: "VAT amount", exempt: "Exemption reason",
	totals:    "Totals",
	lineTotal: "Sum of lines", allowanceTotal: "Total allowances",
	chargeTotal: "Total charges", taxBasis: "Total without VAT", taxTotal: "Total VAT",
	taxTotalAcct: "Total VAT in accounting currency", grandTotal: "Total with VAT", prepaid: "Paid already",
	rounding: "Rounding", duePayable: "Amount due",
	payment: "Payment", means: "Payment means", iban: "IBAN", bic: "BIC", accName: "Account name",
	account: "Account", mandate: "Mandate reference", creditorRef: "Creditor identifier", card: "Card",
	debitIBAN: "Debited account",
	terms:     "Payment terms", notes: "Notes",
	unknownType: "Document type",
	fromTo:      func(from, to string) string { return from + " to " + to },
	generated:   "Readable view of an electronic invoice. The XML file is the invoice.",

	types: map[string]string{
		"380": "Commercial invoice", "381": "Credit note", "383": "Debit note", "384": "Corrected invoice",
		"386": "Prepayment invoice", "389": "Self-billed invoice", "326": "Partial invoice",
		"751": "Invoice information for accounting", "875": "Partial construction invoice",
		"876": "Partial final construction invoice", "877": "Final construction invoice",
		"393": "Factored invoice", "396": "Factored credit note",
		"500": "Self-billed invoice", "261": "Self-billed credit note",
	},
	categories: map[string]string{
		"S": "Standard rate", "Z": "Zero rated", "E": "Exempt", "AE": "Reverse charge", "K": "Intra-community supply",
		"G": "Export outside the EU", "O": "Not subject to VAT", "L": "Canary Islands (IGIC)", "M": "Ceuta and Melilla (IPSI)", "B": "Italian reverse charge",
	},
	means58: map[string]string{
		"10": "Cash", "30": "Credit transfer", "42": "Payment to bank account", "48": "Bank card",
		"49": "Direct debit", "54": "Credit card", "57": "Standing order", "58": "SEPA credit transfer",
		"59": "SEPA direct debit", "97": "Clearing between partners",
	},
	units: map[string]string{
		"C62": "piece", "H87": "piece", "XPP": "package", "EA": "each", "HUR": "hour", "DAY": "day", "WEE": "week",
		"MON": "month", "ANN": "year", "MIN": "minute", "SEC": "second", "KGM": "kg", "GRM": "g", "TNE": "t",
		"MTR": "m", "KMT": "km", "CMT": "cm", "MMT": "mm", "MTK": "m²", "MTQ": "m³", "LTR": "l", "MLT": "ml",
		"KWH": "kWh", "LS": "lump sum", "SET": "set", "P1": "percent", "NPR": "pair", "XBX": "box", "XPK": "pack",
	},
}

// day writes a date the way the language does: German as 10.12.2026,
// English as ISO 8601, which reads the same everywhere. A date that is
// not one is kept as Date.String gives it.
func (t *text) day(d einvoice.Date) string {
	if t.lang == "de" && d.Set && d.Format == "102" {
		return d.Time.Format("02.01.2006")
	}
	return d.String()
}
