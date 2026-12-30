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

type PdfBytes = Uint8Array | ArrayBuffer | ArrayBufferView;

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

/** Starts a module ahead of the first call to it. */
export function preload(which?: "verify" | "convert"): Promise<void>;

/**
 * Browser build only: sets where the modules are fetched from. Call it before
 * the first verify, convert or preload.
 */
export function setWasmUrls(urls: { verify?: string | URL; convert?: string | URL }): void;
