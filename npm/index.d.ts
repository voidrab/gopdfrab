/** A ready-made conformance profile, as the CLI's --profile flag takes it. */
export type Profile = "pdfa1b" | "legacy1b" | "pdfa2b" | "pdfa3b" | "pdf";

/** The ready-made profiles, in the order the CLI lists them. */
export const profiles: readonly Profile[];

/** One violation of one check. */
export interface Issue {
  /** The clause of the standard, e.g. "6.3.4". */
  clause: string;
  /** The rule within the clause. */
  subclause: number;
  /** The check's name. */
  name: string;
  /** What the check requires. */
  description: string;
  /** The check's group, e.g. "Font" or "Colour". */
  group: string;
  /** The page the issue is on; 0 when it concerns the whole document. */
  page: number;
  documentLevel: boolean;
  messages: string[];
}

/** What the file says about itself. Every field is best-effort. */
export interface DocInfo {
  pageCount?: number;
  version?: string;
  claimedPart?: string;
  claimedLevel?: string;
  title?: string;
  author?: string;
}

export interface VerifyResult {
  valid: boolean;
  summary: string;
  /** The level verified against, e.g. "A-1b" (not the profile's flag name). */
  profile: string;
  issueCount: number;
  doc: DocInfo;
  issues: Issue[];
}

export interface ConvertResult {
  /** Whether the output conforms to the profile. */
  valid: boolean;
  /** How many verify-and-fix rounds the conversion took. */
  iterations: number;
  /** The converted PDF. */
  output: Uint8Array;
  doc: DocInfo;
  /** The input's verdict; absent when the input could not be opened. */
  before?: { valid: boolean; issueCount: number };
  /** Issues of the input that the output no longer has, one per check. */
  resolved: Issue[];
  /** Issues the output still has. */
  residual: Issue[];
  /** Pages that were replaced by an image of themselves. */
  rasterizedPages: number[];
  /** What each rasterized page lost. */
  rasterDrops: Array<{ page: number; features: string[] }>;
  /** Objects the conversion could not keep. */
  lostObjects: Issue[];
}

/** One broken rule of an invoice. */
export interface InvoiceIssue {
  /** A container rule, e.g. "xmp-file-name", or a business rule, e.g. "BR-CO-15". */
  code: string;
  severity: "error" | "warning";
  message: string;
}

/** The invoice a PDF carries. */
export interface InvoiceInfo {
  /** The name of the embedded file, e.g. "factur-x.xml". */
  fileName: string;
  relationship: string;
  mimeType: string;
  /** The generation of the standard, e.g. "Factur-X / ZUGFeRD 2.1+". */
  flavor: string;
  /** The profile, e.g. "EN 16931". */
  profile: string;
  guideline: string;
  id: string;
  typeCode: string;
  /** The embedded XML as text. See extractInvoice for the file as it is. */
  xml: string;
}

export interface ExtractedInvoice extends InvoiceInfo {
  /** The embedded file, byte for byte. */
  data: Uint8Array;
}

/** The verdict on a PDF as a ZUGFeRD or Factur-X invoice. */
export interface InvoiceResult {
  /** Conforms to PDF/A-3b, carries an invoice and breaks no rule with severity "error". */
  valid: boolean;
  /** Absent when the PDF carries no invoice. */
  invoice?: InvoiceInfo;
  /** Broken rules on how the invoice is embedded, errors first. */
  issues: InvoiceIssue[];
  /** Broken EN 16931 business rules, errors first. */
  rules: InvoiceIssue[];
  /** Whether the EN 16931 rules apply to the invoice's profile. */
  rulesChecked: boolean;
  /** The XML's key values, looked for in the text of the PDF. Does not affect valid. */
  visible?: {
    hasText: boolean;
    fields: Array<{ term: string; name: string; value: string; found: boolean; page?: number }>;
  };
  pdfa: { valid: boolean; summary: string; profile: string; issueCount: number; issues: Issue[] };
  doc: DocInfo;
}

/** The verdict on a standalone invoice XML. */
export interface InvoiceXMLResult {
  /** Breaks no rule with severity "error". */
  valid: boolean;
  /** E.g. "Factur-X / ZUGFeRD 2.1+" or "UBL 2.1". */
  flavor: string;
  /** The profile the guideline names, or "". */
  profile: string;
  guideline: string;
  rules: InvoiceIssue[];
  rulesChecked: boolean;
  /** The key values, as the XML writes them. */
  invoice: {
    id: string;
    typeCode: string;
    issueDate: string;
    currency: string;
    seller: string;
    buyer: string;
    grandTotal: string;
    duePayable: string;
  };
}

export interface ConvertInvoiceResult extends ConvertResult {
  /** The verdict on the output as an invoice. */
  invoice: Omit<InvoiceResult, "doc">;
}

type PdfBytes = Uint8Array | ArrayBuffer | ArrayBufferView;

/** Invoice XML as bytes, or as a string, which is encoded as UTF-8. */
type XmlInput = PdfBytes | string;

/**
 * Verifies a PDF against a profile (default "pdfa1b"). Loads the smaller
 * verify-only module on first use, unless the full module is already running.
 */
export function verify(pdf: PdfBytes, profile?: Profile): Promise<VerifyResult>;

/**
 * Converts a PDF towards a profile (default "pdfa1b"). Loads the full module
 * on first use.
 */
export function convert(pdf: PdfBytes, profile?: Profile): Promise<ConvertResult>;

/**
 * Verifies a PDF as a ZUGFeRD or Factur-X invoice: PDF/A-3b, how the invoice is
 * embedded, and the EN 16931 business rules. A PDF without an invoice is not
 * valid; it does not reject. Loads the full module on first use.
 */
export function verifyInvoice(pdf: PdfBytes): Promise<InvoiceResult>;

/**
 * Verifies a standalone invoice XML, CII or UBL, against the EN 16931 business
 * rules and, for an XRechnung, the KoSIT rules. Rejects when the XML is not an
 * invoice.
 */
export function verifyInvoiceXML(xml: XmlInput): Promise<InvoiceXMLResult>;

/**
 * Reads the invoice a PDF carries, without verifying it. Resolves to null when
 * there is none.
 */
export function extractInvoice(pdf: PdfBytes): Promise<ExtractedInvoice | null>;

/**
 * Makes a ZUGFeRD or Factur-X invoice, a PDF/A-3b file with the XML embedded,
 * from a PDF and a CII invoice XML. Loads the full module on first use.
 */
export function convertInvoice(pdf: PdfBytes, xml: XmlInput): Promise<ConvertInvoiceResult>;

/**
 * Renders an invoice, given as a PDF or as XML, as a self-contained HTML page
 * in German (the default) or English.
 */
export function renderInvoice(
  invoice: XmlInput,
  lang?: "de" | "en",
): Promise<{ html: string; source: "xml" | "pdf" }>;

/**
 * Exports the data of an invoice, given as a PDF or as XML, as JSON (the
 * default) or as CSV with semicolons and decimal commas.
 */
export function exportInvoice(
  invoice: XmlInput,
  format?: "json" | "csv",
): Promise<{ text: string; format: "json" | "csv"; source: "xml" | "pdf" }>;

/** Starts a module ahead of the first call to it. */
export function preload(which?: "verify" | "convert"): Promise<void>;

/**
 * Browser build only: sets where the modules are fetched from. Call it before
 * the first call to any other function.
 */
export function setWasmUrls(urls: { verify?: string | URL; convert?: string | URL }): void;
