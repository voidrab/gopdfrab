package pdf

import (
	"fmt"
	"strconv"
)

// Check is a named, selectable PDF/A validation rule, identified by a
// (clause, subclause) pair and grouped into categories under Checks.
type Check struct {
	id          int    // unique, stable ID (never 0 for registered checks)
	name        string // CamelCase identifier
	description string // human-readable rule summary
	clause      string // PDF/A-1 clause, e.g. "6.4"
	subclause   int    // internal sub-rule number within the clause
	parts       parts  // the conformance levels the check belongs to
}

// parts is a set of conformance levels. A check's parts say which levels it
// is a rule of; a clause is only meaningful together with one of them.
type parts uint8

const (
	partA1A parts = 1 << iota // PDF/A-1a, which no profile verifies
	partA1B
	partObjectModel
	partA2B
	partA3B

	// partsA1 is every Part 1 level: a Level B rule binds Level A too.
	partsA1 = partA1A | partA1B
	// partsA2 is every level that numbers its clauses as ISO 19005-2 does:
	// ISO 19005-3 numbers them identically.
	partsA2 = partA2B | partA3B
	// partsAll is every level, for the object-model checks: a file of any
	// level must first be valid PDF.
	partsAll = partsA1 | partsA2 | partObjectModel
)

// partOf returns the part a level stands for, or 0 for a level with none.
func partOf(level LevelType) parts {
	switch level {
	case A1B:
		return partA1B
	case A2B:
		return partA2B
	case A3B:
		return partA3B
	case ObjectModel:
		return partObjectModel
	}
	return 0
}

// levelOf returns the level a part stands for, the inverse of partOf, or
// Undefined for none.
func levelOf(p parts) LevelType {
	switch p {
	case partA1B:
		return A1B
	case partA2B:
		return A2B
	case partA3B:
		return A3B
	case partObjectModel:
		return ObjectModel
	}
	return Undefined
}

// familyOf returns the set of levels whose rules a full profile of level
// enables. The Part 1 family includes PDF/A-1a, so a Part 1 profile also
// enables the Level A requirements. Parts 2 and 3 share their clause
// numbering but not every rule, so each is a family of its own level.
func familyOf(level LevelType) parts {
	if p := partOf(level); p&partsA1 != 0 {
		return partsA1
	}
	return partOf(level)
}

// Name returns the CamelCase identifier of this check (e.g. "ImageWithSoftMask").
func (c Check) Name() string { return c.name }

// Description returns a human-readable summary of what this check enforces
// under PDF/A-1.
func (c Check) Description() string { return c.description }

// DescriptionIn returns a summary of what c enforces under the given level.
// It returns the Part 1 description unless the level is a Part 2 or Part 3
// level that words the rule differently.
func (c Check) DescriptionIn(level LevelType) string {
	if partOf(level)&partsA2 != 0 {
		if d := part2Clauses[c.name].description; d != "" {
			return d
		}
	}
	return c.description
}

// Clause returns the PDF/A-1 specification clause number (e.g. "6.1.2").
func (c Check) Clause() string { return c.clause }

// Subclause returns the internal sub-rule index within the clause.
func (c Check) Subclause() int { return c.subclause }

// ID returns this check's unique registration ID, used by Profile as a
// compact key for its enabled-check set. IDs are stable: a check added later
// takes a new one rather than renumbering the others.
func (c Check) ID() int { return c.id }

// AppliesTo reports whether c is a rule of the given conformance level.
func (c Check) AppliesTo(level LevelType) bool {
	return c.parts&partOf(level) != 0
}

// ClauseIn returns the clause and subclause c enforces under the given level.
// ok is false when c is not a rule of that level.
func (c Check) ClauseIn(level LevelType) (clause string, subclause int, ok bool) {
	if !c.AppliesTo(level) {
		return "", 0, false
	}
	if partOf(level)&partsA2 != 0 {
		if ref, ok := part2Clauses[c.name]; ok {
			return ref.clause, ref.subclause, true
		}
	}
	return c.clause, c.subclause, true
}

// numberIn returns the clause and subclause that number c in a report under
// the given level: ClauseIn's, or the Part 1 ones when c is no rule of that
// level, as for a level-less PDFError.
func (c Check) numberIn(level LevelType) (clause string, subclause int) {
	if clause, subclause, ok := c.ClauseIn(level); ok {
		return clause, subclause
	}
	return c.clause, c.subclause
}

// formatClause renders a clause and subclause as "clause/subclause", or the
// clause alone when the subclause is 0.
func formatClause(clause string, subclause int) string {
	if subclause > 0 {
		return clause + "/" + strconv.Itoa(subclause)
	}
	return clause
}

// --- Check group types --------------------------------------------------

type structureChecks struct {
	// 6.1.2 File header
	FileHeaderSignature     Check
	FileHeaderComment       Check
	FileHeaderCommentLength Check
	FileHeaderCommentBytes  Check
	// 6.1.3 File trailer
	TrailerID      Check // merged with 6.1.3-4 (linearized PDF)
	TrailerEncrypt Check
	TrailerEOF     Check
	// 6.1.4 Cross-reference table
	XRefKeyword                Check
	XRefSubsectionHeader       Check
	XRefSubsectionHeaderFormat Check
	XRefStream                 Check
	// 6.1.5 Document information dictionary
	InfoDictUnreadable  Check
	InfoDictEmptyValues Check
	InfoDictXMPMismatch Check
	// 6.1.6 Metadata stream
	GraphResolutionFailure Check
	HexStringInvalidChar   Check
	HexStringOddLength     Check
	// 6.1.7 Stream objects (external file references, EOL framing)
	StreamFileSpec          Check
	StreamFileFilter        Check
	StreamFileDecodeParams  Check
	StreamKeywordEOL        Check
	EndstreamEOL            Check
	StreamLengthIncludesEOL Check
	StreamLengthMismatch    Check
	StreamUndecodable       Check
	// 6.1.8 Object framing
	ObjectFraming Check
	// 6.1.10 LZW compression
	StreamLZWFilter      Check
	InlineImageLZWFilter Check
	// 6.1.11 Embedded files
	EmbeddedFileSpec Check
	EmbeddedFiles    Check
	// 6.1.12 Architectural limits
	NameTooLong             Check
	IntegerOutOfRange       Check
	RealOutOfRange          Check
	ArrayTooLarge           Check
	DictTooLarge            Check
	CMapCIDOutOfRange       Check
	StringTooLong           Check
	DeviceNColorants        Check
	IndirectObjectsExceeded Check
	GraphicsStateNesting    Check
	// 6.1.13 Optional content
	OptionalContent Check
	// 6.1.2 File header — post-1.4 ViewerPreferences keys
	PostPDF14ViewerPref Check
	// Rules of ISO 19005-2 only: 6.1.8 Name objects, 6.1.12 Permissions and
	// 6.1.13 Implementation limits.
	NameNotUTF8              Check
	PermissionsKeys          Check
	SignatureReferenceDigest Check
	PageBoundarySize         Check
	// 6.1.7.2 Filters, 6.1.10 Inline image dictionaries and 6.1.13 again.
	StreamFilterNotAllowed      Check
	InlineImageFilterNotAllowed Check
	RealTooCloseToZero          Check
	// 6.9 Optional content, a clause of PDF/A-2 alone: the configuration
	// dictionaries of the catalog's OCProperties.
	OCConfigMissingName     Check
	OCConfigDuplicateName   Check
	OCConfigOrderIncomplete Check
	OCConfigAutoState       Check
	// 6.8 Embedded files, 6.10 Alternate presentations and transitions and
	// 6.11 Document requirements, clauses of PDF/A-2 and PDF/A-3 alone.
	// EmbeddedFileNotPDFA is a PDF/A-2 rule only; the three after it are
	// PDF/A-3 rules only.
	EmbeddedFileMissingNames   Check
	EmbeddedFileNotPDFA        Check
	EmbeddedFileMIMEType       Check
	EmbeddedFileAFRelationship Check
	EmbeddedFileNotAssociated  Check
	AlternatePresentations     Check
	PresentationSteps          Check
	CatalogRequirements        Check
}

type colourChecks struct {
	// 6.2.2 OutputIntent
	OutputIntentNotArray          Check
	OutputIntentNotDict           Check
	OutputIntentInvalidS          Check
	OutputIntentWrongS            Check
	OutputIntentMissingIdentifier Check
	OutputIntentMultipleProfiles  Check
	OutputIntentUnresolvedProfile Check
	OutputIntentInvalidProfile    Check
	OutputIntentMissingN          Check
	OutputIntentInvalidN          Check
	OutputIntentICCVersion        Check // contains profile and components mismatch checks
	// 6.2.3.2 ICCBased colour spaces
	ICCBasedComponentsMismatch Check
	ICCBasedProfileInvalid     Check
	// 6.2.3.3 Device colour spaces
	DeviceColourSpaceUsage    Check
	DeviceColourContentStream Check
	// 6.2.3.4 Separation / DeviceN
	SeparationAlternateColour Check
	// 6.2.9 Rendering intent
	RenderingIntent Check
	// 6.2.10 PDF operators
	UndefinedOperator Check
	// Rules of ISO 19005-2 only: 6.2.2 Content streams, 6.2.3 Output intent
	// and 6.2.4 Colour spaces.
	InheritedResources               Check
	DeviceColourWithoutPDFAIntent    Check
	OutputIntentDestOutputProfileRef Check
	ICCBasedCMYKOverprint            Check
	DeviceNColorantsMissing          Check
	SeparationInconsistent           Check
	DeviceColourBase                 Check
}

type imageChecks struct {
	// 6.2.4 Image XObjects
	ImageInterpolate          Check
	ImageAlternates           Check
	ImageOPI                  Check
	ImageRenderingIntent      Check
	ImageBitsPerComponent     Check
	ImageMaskBitsPerComponent Check
	// 6.2.5 Form XObjects
	FormOPI        Check
	FormSubtype2PS Check // Subtype2=PS additional entry
	FormPSEntry    Check // PS passthrough key (also caught as 6.2.7 in strict profile)
	// 6.2.6 Reference XObjects
	ReferenceXObject Check
	// 6.2.7 PostScript XObjects
	FormPostScript    Check
	PostScriptXObject Check
	// Rules of ISO 19005-2 only: 6.2.8.3 JPEG2000.
	JPXColourChannels Check
	JPXColourSpecs    Check
	JPXColourMethod   Check
	JPXCIEJab         Check
	JPXBitDepth       Check
}

type transparencyChecks struct {
	// 6.2.8 Graphics state
	TransferFunction         Check
	DefaultTransferFunction  Check
	ExtGStateRenderingIntent Check
	// 6.4 Transparency (soft masks, blend modes, alpha, groups)
	SoftMaskExtGState Check
	BlendMode         Check
	StrokingAlpha     Check
	NonStrokingAlpha  Check
	TransparencyGroup Check
	ImageWithSoftMask Check
	// Rules of ISO 19005-2 only: 6.2.5 Extended graphics state.
	HalftoneExtGState        Check
	HalftoneType             Check
	HalftoneName             Check
	HalftoneTransferFunction Check
	// Rules of ISO 19005-2 only: 6.2.10 Transparency.
	TransparencyWithoutBlendingSpace Check
	DeviceBlendingColourSpace        Check
}

type fontChecks struct {
	// 6.3.2 Font dictionary and program validity
	FontType            Check // left to the object model, which requires /Type
	InvalidSubtype      Check
	FontBaseFont        Check
	SimpleFontFirstChar Check // left to the object model, which requires /FirstChar
	SimpleFontLastChar  Check // left to the object model, which requires /LastChar
	SimpleFontWidths    Check // left to the object model, which requires /Widths
	FontFileSubtype     Check
	InvalidProgram      Check
	// 6.3.3.1 CIDSystemInfo consistency
	CIDSystemInfoMismatch Check
	// 6.3.3.2 CIDToGIDMap
	CIDToGIDMapMissing Check
	// 6.3.3.3 CMap embedding
	CMapNotEmbedded       Check
	CMapWModeInconsistent Check
	// 6.3.4 Font embedding
	SimpleNotEmbedded Check
	CIDNotEmbedded    Check
	// 6.3.8 ToUnicode (Level A)
	ToUnicodeMissing Check // PDF/A-1a only; out of scope for 1b
	// 6.3.5 Subset coverage
	SubsetGlyphCoverage Check
	Type1SubsetCharSet  Check
	CIDSubsetCIDSet     Check
	// 6.3.6 Advance widths
	AdvanceWidthMismatch Check
	// 6.3.7 TrueType encoding
	TrueTypeEncoding         Check
	SymbolicTrueTypeEncoding Check
	SymbolicTrueTypeCmap     Check
	// PDF/A-2 rules: the CMaps a CMap uses, non-symbolic TrueType cmap tables,
	// and the .notdef glyph.
	UseCMapNotPredefined    Check
	NonSymbolicTrueTypeCmap Check
	NotdefGlyphReference    Check
}

type annotationChecks struct {
	// 6.5.2 Annotation subtypes
	DisallowedSubtype Check
	// 6.5.3 Annotation dictionaries
	PrintFlagNotSet        Check
	HiddenFlagSet          Check
	InvisibleFlagSet       Check
	NoViewFlagSet          Check
	OpacityNotOne          Check
	MissingAppearance      Check
	AppearanceMissingN     Check
	AppearanceExtraEntries Check
	AppearanceNNotStream   Check
	ColourWithoutIntent    Check
	// Checked under PDF/A-2 only (ISO 19005-2 6.3.2): the F key itself and the
	// ToggleNoView flag.
	AnnotationFlagsMissing Check
	ToggleNoViewFlagSet    Check
}

type actionChecks struct {
	// 6.6.1 Action types
	ForbiddenActionType   Check
	DisallowedNamedAction Check
	// 6.6.2 Additional actions
	AdditionalActions Check
}

type metadataChecks struct {
	// 6.7.2 Metadata stream
	MetadataMissing            Check
	MetadataFiltered           Check
	MetadataPropertyType       Check
	MetadataUndeclaredProperty Check
	// 6.7.3 Info / XMP synchronisation
	InfoXMPSync Check
	// 6.7.5 xpacket header
	XPacketBytesAttribute    Check
	XPacketEncodingAttribute Check
	ObjectXMPNoXPacket       Check
	// 6.7.8 Extension schemas
	ExtSchemaNamespace         Check
	ExtSchemaWrongPrefixURI    Check
	ExtSchemasNotBag           Check
	ExtPropertyMultipleName    Check
	ExtPropertyMissingField    Check
	ExtPropertyComplexAsSimple Check
	ExtTypeInvalid             Check
	ExtFieldInvalid            Check
	ExtPropertyUndocumented    Check
	ExtPropertyUndefinedType   Check
	// ExtSchemaDefinitionInvalid and ExtSchemaUndefinedField are rules of
	// ISO 19005-2 only, which checks each object of an extension schema.
	ExtSchemaDefinitionInvalid Check
	ExtSchemaUndefinedField    Check
	// 6.7.9 XMP well-formedness
	XMPStreamUnreadable    Check
	XMPNotWellFormed       Check
	XMPNoCorrespondingType Check
	// 6.7.11 PDF/A identifier
	PDFAIdentifierMissing           Check
	PDFAIdentifierNamespace         Check
	PDFAConformanceLevel            Check
	PDFAPartNumber                  Check
	PDFAIdentifierUndefinedProperty Check
}

type logicalStructureChecks struct {
	// 6.8.2.2 Tagged PDF
	TaggedMarkInfo Check // PDF/A-1a only; out of scope for 1b
	// 6.8.3.3 Structure tree
	StructTreeRoot Check // PDF/A-1a only; out of scope for 1b
	// 6.8.3.4 Role map
	RoleMapStandardType Check // PDF/A-1a only; out of scope for 1b
	RoleMapCircular     Check // PDF/A-1a only; out of scope for 1b
	// 6.8.4 Natural language
	LangIdentifier Check // PDF/A-1a only; out of scope for 1b
}

type formChecks struct {
	// 6.9 Interactive forms
	NeedAppearances         Check
	XFA                     Check
	FieldAction             Check
	FieldAdditionalActions  Check
	WidgetMissingAppearance Check
	// NeedsRendering is the catalog's NeedsRendering entry. Only PDF/A-2
	// checks it.
	NeedsRendering Check
	// SignatureByteRange, SignatureCertificate and SignatureSigners check the
	// digital signatures of signature fields (PDF/A-2 6.4.3).
	SignatureByteRange   Check
	SignatureCertificate Check
	SignatureSigners     Check
}

// ObjectModelClause is the synthetic clause the generic object-model checks
// register under, distinguishing them from numeric PDF/A clauses.
const ObjectModelClause = "objmodel"

// objectModelChecks are generic ISO 32000 object-model checks, driven by the
// Arlington PDF Model table (internal/arlington) rather than by hand-written
// per-clause logic. They catch files that are not valid PDF at all,
// independently of the PDF/A-specific restrictions the other check groups
// enforce.
type objectModelChecks struct {
	MissingRequiredKey      Check
	WrongValueType          Check
	DisallowedValue         Check
	IndirectRequired        Check
	KeyIntroducedAfterPDF14 Check
	ConstraintViolated      Check
}

type checksRegistry struct {
	Structure        structureChecks
	Colour           colourChecks
	Image            imageChecks
	Transparency     transparencyChecks
	Font             fontChecks
	LogicalStructure logicalStructureChecks
	Annotation       annotationChecks
	Action           actionChecks
	Metadata         metadataChecks
	Form             formChecks
	ObjectModel      objectModelChecks
}

var Checks checksRegistry

var catalogByPair map[string]Check

var catalogByID map[int]Check

var allChecksCatalog []Check

// AllChecks returns every registered check in catalog order.
func AllChecks() []Check {
	out := make([]Check, len(allChecksCatalog))
	copy(out, allChecksCatalog)
	return out
}

// CheckByClause looks up the registered check for a specific (clause,
// subclause) pair, e.g. CheckByClause("6.3.4", 1). ok is false if no check is
// registered for that pair.
func CheckByClause(clause string, subclause int) (c Check, ok bool) {
	key := clause + "/" + strconv.Itoa(subclause)
	c, ok = catalogByPair[key]
	return c, ok
}

// ChecksForClause returns every registered check under the given clause
// (e.g. "6.3.4"), in catalog order.
func ChecksForClause(clause string) []Check {
	var out []Check
	for _, c := range allChecksCatalog {
		if c.clause == clause {
			out = append(out, c)
		}
	}
	return out
}

// CheckByClauseIn looks up the check that enforces (clause, subclause) under
// the given conformance level. Under a Part 2 level several checks may enforce
// one rule together; CheckByClauseIn returns the first of them in catalogue
// order, and ChecksForClauseIn returns them all. ok is false if no check of
// that level enforces the rule.
func CheckByClauseIn(level LevelType, clause string, subclause int) (c Check, ok bool) {
	for _, c := range allChecksCatalog {
		if cl, sub, ok := c.ClauseIn(level); ok && cl == clause && sub == subclause {
			return c, true
		}
	}
	return Check{}, false
}

// ChecksForClauseIn returns every check that enforces the given clause under
// the given conformance level, in catalog order.
func ChecksForClauseIn(level LevelType, clause string) []Check {
	var out []Check
	for _, c := range allChecksCatalog {
		if cl, _, ok := c.ClauseIn(level); ok && cl == clause {
			out = append(out, c)
		}
	}
	return out
}

// newCheck registers a check under its stable id. A PDF/A clause makes it a
// Part 1 rule, and a rule of the Part 2 levels too when part2Clauses numbers
// it; the object-model clause makes it a rule of every level.
func newCheck(id int, name, description, clause string, subclause int) Check {
	p := partsA1
	if _, ok := part2Clauses[name]; ok {
		p |= partsA2
	}
	if clause == ObjectModelClause {
		p = partsAll
	}
	return register(Check{id: id, name: name, description: description, clause: clause, subclause: subclause, parts: p})
}

// newPart2Check registers a check that is a rule of ISO 19005-2 and
// ISO 19005-3 only. It has no Part 1 clause; part2Clauses numbers it.
func newPart2Check(id int, name, description string) Check {
	return newPartCheck(id, name, description, partsA2)
}

// newPartCheck registers a check that is a rule of the given levels only,
// none of them a Part 1 level. It has no Part 1 clause; part2Clauses numbers
// it for every level of p.
func newPartCheck(id int, name, description string, p parts) Check {
	if _, ok := part2Clauses[name]; !ok {
		panic(fmt.Sprintf("checks_catalog: Part 2 check %s has no Part 2 clause", name))
	}
	return register(Check{id: id, name: name, description: description, parts: p})
}

// newLevelACheck registers a PDF/A-1a requirement, which binds no level a
// profile verifies.
func newLevelACheck(id int, name, description, clause string, subclause int) Check {
	return register(Check{id: id, name: name, description: description, clause: clause, subclause: subclause, parts: partA1A})
}

func register(c Check) Check {
	key := c.clause + "/" + strconv.Itoa(c.subclause)
	if _, exists := catalogByPair[key]; exists && c.clause != "" {
		panic(fmt.Sprintf("checks_catalog: duplicate registration for %s", key))
	}
	if dup, exists := catalogByID[c.id]; exists {
		panic(fmt.Sprintf("checks_catalog: %s reuses the ID %d of %s", c.name, c.id, dup.name))
	}
	if c.clause != "" {
		catalogByPair[key] = c
	}
	catalogByID[c.id] = c
	allChecksCatalog = append(allChecksCatalog, c)
	return c
}

func init() {
	catalogByPair = make(map[string]Check)
	catalogByID = make(map[int]Check)

	Checks = checksRegistry{
		Structure: structureChecks{
			FileHeaderSignature: newCheck(1,
				"FileHeaderSignature",
				"The file header must begin with the %PDF-1.x signature",
				"6.1.2", 1),
			FileHeaderComment: newCheck(2,
				"FileHeaderComment",
				"The file header must be followed by a comment line starting with %",
				"6.1.2", 2),
			FileHeaderCommentLength: newCheck(3,
				"FileHeaderCommentLength",
				"The header comment line must be at least 5 characters long",
				"6.1.2", 3),
			FileHeaderCommentBytes: newCheck(4,
				"FileHeaderCommentBytes",
				"All bytes in the header comment must have a value greater than 127 (binary file indicator)",
				"6.1.2", 4),
			TrailerID: newCheck(5,
				"TrailerID",
				"The trailer dictionary must contain an ID entry; in linearized files ID[0] must be consistent across all trailers",
				"6.1.3", 1),
			TrailerEncrypt: newCheck(6,
				"TrailerEncrypt",
				"The trailer dictionary must not contain an Encrypt entry",
				"6.1.3", 2),
			TrailerEOF: newCheck(7,
				"TrailerEOF",
				"No data shall follow the last %%EOF marker except a single optional end-of-line marker",
				"6.1.3", 3),
			XRefKeyword: newCheck(8,
				"XRefKeyword",
				"The cross-reference section must begin with the xref keyword",
				"6.1.4", 1),
			XRefSubsectionHeader: newCheck(9,
				"XRefSubsectionHeader",
				"The xref keyword must be followed by a cross-reference subsection header",
				"6.1.4", 2),
			XRefSubsectionHeaderFormat: newCheck(10,
				"XRefSubsectionHeaderFormat",
				"The cross-reference subsection header must match the 'startObj count' format with a single space separator",
				"6.1.4", 3),
			XRefStream: newCheck(11,
				"XRefStream",
				"Cross-reference streams must not be used",
				"6.1.4", 4),
			InfoDictUnreadable: newCheck(12,
				"InfoDictUnreadable",
				"The document information dictionary must be readable",
				"6.1.5", 1),
			InfoDictEmptyValues: newCheck(13,
				"InfoDictEmptyValues",
				"Document information dictionary entries must not have empty string values",
				"6.1.5", 2),
			InfoDictXMPMismatch: newCheck(14,
				"InfoDictXMPMismatch",
				"Document information dictionary entries must match the corresponding XMP metadata values",
				"6.1.5", 3),
			GraphResolutionFailure: newCheck(15,
				"GraphResolutionFailure",
				"The document object graph must be fully resolvable",
				"6.1.6", 0),
			HexStringInvalidChar: newCheck(16,
				"HexStringInvalidChar",
				"Hexadecimal strings must contain only valid hex characters (0-9, A-F, a-f)",
				"6.1.6", 1),
			HexStringOddLength: newCheck(17,
				"HexStringOddLength",
				"Hexadecimal strings must contain an even number of non-white-space characters",
				"6.1.6", 2),
			StreamFileSpec: newCheck(18,
				"StreamFileSpec",
				"Stream objects must not specify an external file reference via the F key",
				"6.1.7", 1),
			StreamFileFilter: newCheck(19,
				"StreamFileFilter",
				"Stream objects must not specify external filters via the FFilter key",
				"6.1.7", 2),
			StreamFileDecodeParams: newCheck(20,
				"StreamFileDecodeParams",
				"Stream objects must not specify external decode parameters via the FDecodeParms key",
				"6.1.7", 3),
			StreamKeywordEOL: newCheck(21,
				"StreamKeywordEOL",
				"The 'stream' keyword must be followed by a single EOL marker (CRLF or LF)",
				"6.1.7", 4),
			EndstreamEOL: newCheck(22,
				"EndstreamEOL",
				"The 'endstream' keyword must be preceded by an EOL marker",
				"6.1.7", 5),
			StreamLengthIncludesEOL: newCheck(23,
				"StreamLengthIncludesEOL",
				"The stream Length value must not include the EOL marker preceding endstream",
				"6.1.7", 6),
			StreamLengthMismatch: newCheck(24,
				"StreamLengthMismatch",
				"The stream Length value must match the actual number of bytes between stream and endstream",
				"6.1.7", 7),
			StreamUndecodable: newCheck(25,
				"StreamUndecodable",
				"A stream object's filter chain must decode; a stream whose data cannot be read cannot be verified",
				"6.1.7", 8),
			ObjectFraming: newCheck(26,
				"ObjectFraming",
				"Objects must follow the 'N G obj … endobj' framing syntax",
				"6.1.8", 1),
			StreamLZWFilter: newCheck(27,
				"StreamLZWFilter",
				"Stream objects must not use the LZWDecode filter",
				"6.1.10", 1),
			InlineImageLZWFilter: newCheck(28,
				"InlineImageLZWFilter",
				"Inline images must not use the LZW filter",
				"6.1.10", 2),
			EmbeddedFileSpec: newCheck(29,
				"EmbeddedFileSpec",
				"Dictionaries must not contain an EF (embedded file specification) key",
				"6.1.11", 1),
			EmbeddedFiles: newCheck(30,
				"EmbeddedFiles",
				"Dictionaries must not contain an EmbeddedFiles key",
				"6.1.11", 2),
			NameTooLong: newCheck(31,
				"NameTooLong",
				"Name objects and dictionary keys must not exceed 127 bytes",
				"6.1.12", 1),
			IntegerOutOfRange: newCheck(32,
				"IntegerOutOfRange",
				"Integer values must be within the range [-2^31, 2^31-1]",
				"6.1.12", 2),
			RealOutOfRange: newCheck(33,
				"RealOutOfRange",
				"Real values must have an absolute value not exceeding 32,767.0",
				"6.1.12", 8),
			ArrayTooLarge: newCheck(34,
				"ArrayTooLarge",
				"Arrays must not contain more than 8,191 elements",
				"6.1.12", 3),
			DictTooLarge: newCheck(35,
				"DictTooLarge",
				"Dictionaries must not contain more than 4,095 entries",
				"6.1.12", 4),
			CMapCIDOutOfRange: newCheck(36,
				"CMapCIDOutOfRange",
				"CMap character identifier (CID) values must not exceed 65,535",
				"6.1.12", 5),
			StringTooLong: newCheck(37,
				"StringTooLong",
				"String objects must not exceed 65,535 bytes",
				"6.1.12", 6),
			DeviceNColorants: newCheck(38,
				"DeviceNColorants",
				"DeviceN colour spaces must not exceed 8 colorants",
				"6.1.12", 7),
			IndirectObjectsExceeded: newCheck(39,
				"IndirectObjectsExceeded",
				"The number of indirect objects in the file must not exceed 8,388,607",
				"6.1.12", 9),
			GraphicsStateNesting: newCheck(40,
				"GraphicsStateNesting",
				"Graphics state nesting via q/Q operators must not exceed 28 levels",
				"6.1.12", 10),
			OptionalContent: newCheck(41,
				"OptionalContent",
				"The document catalog must not contain an OCProperties entry (optional content is not permitted in PDF/A-1)",
				"6.1.13", 1),
			PostPDF14ViewerPref: newCheck(42,
				"PostPDF14ViewerPref",
				"ViewerPreferences must not contain keys introduced after PDF 1.4 (e.g. PrintScaling, PickTrayByPDFSize)",
				"6.1.2", 5),
			NameNotUTF8: newPart2Check(160,
				"NameNotUTF8",
				"Font names, Separation and DeviceN colorant names and structure type names must be valid UTF-8"),
			PermissionsKeys: newPart2Check(161,
				"PermissionsKeys",
				"A permissions dictionary must contain no keys other than UR3 and DocMDP"),
			SignatureReferenceDigest: newPart2Check(162,
				"SignatureReferenceDigest",
				"With DocMDP permissions, signature references must not contain DigestLocation, DigestMethod or DigestValue"),
			PageBoundarySize: newPart2Check(163,
				"PageBoundarySize",
				"Each page boundary must be at least 3 and at most 14,400 units in either direction"),
			StreamFilterNotAllowed: newPart2Check(164,
				"StreamFilterNotAllowed",
				"Streams must use only the standard filters other than LZWDecode, and the Crypt filter only as Identity"),
			InlineImageFilterNotAllowed: newPart2Check(165,
				"InlineImageFilterNotAllowed",
				"Inline images must use only the standard filters other than LZW, JBIG2Decode, JPXDecode and Crypt"),
			RealTooCloseToZero: newPart2Check(166,
				"RealTooCloseToZero",
				"Nonzero real values must have an absolute value of at least 1.175 x 10^-38"),
			OCConfigMissingName: newPart2Check(193,
				"OCConfigMissingName",
				"Each optional content configuration dictionary must have a non-empty Name string"),
			OCConfigDuplicateName: newPart2Check(194,
				"OCConfigDuplicateName",
				"The Name of each optional content configuration dictionary must be unique"),
			OCConfigOrderIncomplete: newPart2Check(195,
				"OCConfigOrderIncomplete",
				"An optional content configuration dictionary's Order array must list every optional content group"),
			OCConfigAutoState: newPart2Check(196,
				"OCConfigAutoState",
				"Optional content configuration dictionaries must not contain an AS entry"),
			EmbeddedFileMissingNames: newPart2Check(197,
				"EmbeddedFileMissingNames",
				"The file specification dictionary of an embedded file must contain F and UF strings"),
			EmbeddedFileNotPDFA: newPartCheck(198,
				"EmbeddedFileNotPDFA",
				"Under PDF/A-2, each embedded file must comply with PDF/A-1 or PDF/A-2 (PDF/A-2 only)",
				partA2B),
			EmbeddedFileMIMEType: newPartCheck(205,
				"EmbeddedFileMIMEType",
				"Each embedded file stream must give its MIME type in a Subtype entry",
				partA3B),
			EmbeddedFileAFRelationship: newPartCheck(206,
				"EmbeddedFileAFRelationship",
				"The file specification dictionary of an embedded file must contain an AFRelationship entry",
				partA3B),
			EmbeddedFileNotAssociated: newPartCheck(207,
				"EmbeddedFileNotAssociated",
				"The file specification dictionary of an embedded file must be associated with the document or a part of it through an AF entry",
				partA3B),
			AlternatePresentations: newPart2Check(199,
				"AlternatePresentations",
				"The name dictionary must not contain an AlternatePresentations entry"),
			PresentationSteps: newPart2Check(200,
				"PresentationSteps",
				"Page dictionaries must not contain a PresSteps entry"),
			CatalogRequirements: newPart2Check(201,
				"CatalogRequirements",
				"The document catalog must not contain a Requirements entry"),
		},

		Colour: colourChecks{
			OutputIntentNotArray: newCheck(43,
				"OutputIntentNotArray",
				"The OutputIntents entry must be an array",
				"6.2.2", 1),
			OutputIntentNotDict: newCheck(44,
				"OutputIntentNotDict",
				"Each OutputIntents array entry must be a dictionary",
				"6.2.2", 2),
			OutputIntentInvalidS: newCheck(45,
				"OutputIntentInvalidS",
				"Each OutputIntent dictionary must have a valid S (subtype) name entry",
				"6.2.2", 3),
			OutputIntentWrongS: newCheck(46,
				"OutputIntentWrongS",
				"The OutputIntent S entry must be /GTS_PDFA1",
				"6.2.2", 4),
			OutputIntentMissingIdentifier: newCheck(47,
				"OutputIntentMissingIdentifier",
				"Each OutputIntent must contain an OutputConditionIdentifier entry",
				"6.2.2", 5),
			OutputIntentMultipleProfiles: newCheck(48,
				"OutputIntentMultipleProfiles",
				"When multiple OutputIntents contain a DestOutputProfile, all must reference the same indirect object",
				"6.2.2", 6),
			OutputIntentUnresolvedProfile: newCheck(49,
				"OutputIntentUnresolvedProfile",
				"The OutputIntent DestOutputProfile must be resolvable",
				"6.2.2", 7),
			OutputIntentInvalidProfile: newCheck(50,
				"OutputIntentInvalidProfile",
				"The OutputIntent DestOutputProfile must be a dictionary",
				"6.2.2", 8),
			OutputIntentMissingN: newCheck(51,
				"OutputIntentMissingN",
				"The OutputIntent ICC profile stream must contain an N (number of colour components) entry",
				"6.2.2", 9),
			OutputIntentInvalidN: newCheck(52,
				"OutputIntentInvalidN",
				"The OutputIntent ICC profile N must be 1, 3, or 4",
				"6.2.2", 10),
			OutputIntentICCVersion: newCheck(53,
				"OutputIntentICCVersion",
				"The OutputIntent ICC profile must conform to ICC.1:2003-09 (version ≤ 2.x)",
				"6.2.2", 11),
			ICCBasedComponentsMismatch: newCheck(54,
				"ICCBasedComponentsMismatch",
				"An ICCBased colour space N entry must be 1, 3, or 4 and match the component count of the embedded ICC profile",
				"6.2.3.2", 1),
			ICCBasedProfileInvalid: newCheck(55,
				"ICCBasedProfileInvalid",
				"An ICCBased colour space's embedded ICC profile must be version 2.x with a device class and colour space PDF/A-1 permits",
				"6.2.3.2", 2),
			DeviceColourSpaceUsage: newCheck(56,
				"DeviceColourSpaceUsage",
				"Device colour spaces used in image or shading XObjects require a matching OutputIntent",
				"6.2.3.3", 1),
			DeviceColourContentStream: newCheck(57,
				"DeviceColourContentStream",
				"Device colour spaces used in content streams require a matching OutputIntent",
				"6.2.3.3", 2),
			SeparationAlternateColour: newCheck(58,
				"SeparationAlternateColour",
				"Separation and DeviceN alternate colour spaces must not reduce to an uncovered device colour space",
				"6.2.3.4", 1),
			RenderingIntent: newCheck(59,
				"RenderingIntent",
				"Rendering intent must be one of AbsoluteColorimetric, RelativeColorimetric, Saturation, or Perceptual",
				"6.2.9", 1),
			UndefinedOperator: newCheck(60,
				"UndefinedOperator",
				"Content streams must not use operators not defined in the PDF Reference",
				"6.2.10", 1),
			InheritedResources: newPart2Check(167,
				"InheritedResources",
				"A content stream must find the resources it names in its own Resources dictionary, not inherit them"),
			DeviceColourWithoutPDFAIntent: newPart2Check(168,
				"DeviceColourWithoutPDFAIntent",
				"A file that uses device colour spaces must have a PDF/A output intent; output intents of other kinds do not cover them"),
			OutputIntentDestOutputProfileRef: newPart2Check(169,
				"OutputIntentDestOutputProfileRef",
				"A PDF/X output intent must not contain a DestOutputProfileRef entry"),
			ICCBasedCMYKOverprint: newPart2Check(170,
				"ICCBasedCMYKOverprint",
				"Overprint mode must not be 1 when an ICCBased CMYK colour space is used with overprinting on"),
			DeviceNColorantsMissing: newPart2Check(171,
				"DeviceNColorantsMissing",
				"Each spot colour of a DeviceN colour space must have an entry in its Colorants dictionary"),
			SeparationInconsistent: newPart2Check(172,
				"SeparationInconsistent",
				"Separation colour spaces with the same colorant name must have the same alternate space and tint transform"),
			DeviceColourBase: newPart2Check(173,
				"DeviceColourBase",
				"The base space of an Indexed or Pattern colour space must not be an uncovered device colour space"),
		},

		Image: imageChecks{
			ImageInterpolate: newCheck(61,
				"ImageInterpolate",
				"Image XObject Interpolate entry must not be true",
				"6.2.4", 1),
			ImageAlternates: newCheck(62,
				"ImageAlternates",
				"Image XObjects must not contain an Alternates entry",
				"6.2.4", 2),
			ImageOPI: newCheck(63,
				"ImageOPI",
				"Image XObjects must not contain an OPI entry",
				"6.2.4", 3),
			ImageRenderingIntent: newCheck(64,
				"ImageRenderingIntent",
				"Image XObject Intent must be a valid PDF rendering intent",
				"6.2.4", 4),
			ImageBitsPerComponent: newCheck(65,
				"ImageBitsPerComponent",
				"An image XObject BitsPerComponent value must be 1, 2, 4, or 8",
				"6.2.4", 5),
			ImageMaskBitsPerComponent: newCheck(66,
				"ImageMaskBitsPerComponent",
				"An image mask BitsPerComponent value must be 1",
				"6.2.4", 6),
			FormOPI: newCheck(67,
				"FormOPI",
				"Form XObjects must not contain an OPI entry",
				"6.2.5", 1),
			FormSubtype2PS: newCheck(68,
				"FormSubtype2PS",
				"Form XObjects must not have a Subtype2=PS entry",
				"6.2.5", 2),
			FormPSEntry: newCheck(69,
				"FormPSEntry",
				"Form XObjects must not contain a PostScript passthrough (PS) entry",
				"6.2.5", 3),
			ReferenceXObject: newCheck(70,
				"ReferenceXObject",
				"Reference XObjects (/Ref) are not permitted in PDF/A-1",
				"6.2.6", 1),
			FormPostScript: newCheck(71,
				"FormPostScript",
				"Form XObjects must not contain a PostScript passthrough (PS) entry",
				"6.2.7", 1),
			PostScriptXObject: newCheck(72,
				"PostScriptXObject",
				"PostScript XObjects (/Subtype /PS) are not permitted in PDF/A-1",
				"6.2.7", 2),
			JPXColourChannels: newPart2Check(180,
				"JPXColourChannels",
				"JPEG 2000 image data must have 1, 3 or 4 colour channels"),
			JPXColourSpecs: newPart2Check(181,
				"JPXColourSpecs",
				"JPEG 2000 image data without a ColorSpace entry must have one colour specification, or exactly one with APPROX 1"),
			JPXColourMethod: newPart2Check(182,
				"JPXColourMethod",
				"The colour specification method of JPEG 2000 image data without a ColorSpace entry must be 1, 2 or 3"),
			JPXCIEJab: newPart2Check(183,
				"JPXCIEJab",
				"JPEG 2000 image data without a ColorSpace entry must not use the enumerated colour space CIEJab"),
			JPXBitDepth: newPart2Check(184,
				"JPXBitDepth",
				"JPEG 2000 image data must have one bit depth, from 1 to 38, for all its colour channels"),
		},

		Transparency: transparencyChecks{
			TransferFunction: newCheck(73,
				"TransferFunction",
				"ExtGState dictionaries must not contain a TR (transfer function) entry",
				"6.2.8", 1),
			DefaultTransferFunction: newCheck(74,
				"DefaultTransferFunction",
				"ExtGState TR2 entry, when present, must be /Default",
				"6.2.8", 2),
			ExtGStateRenderingIntent: newCheck(75,
				"ExtGStateRenderingIntent",
				"ExtGState RI entry, when present, must be one of the four standard rendering intents",
				"6.2.8", 3),
			SoftMaskExtGState: newCheck(76,
				"SoftMaskExtGState",
				"ExtGState SMask entry must be /None (soft masks introduce transparency)",
				"6.4", 1),
			BlendMode: newCheck(77,
				"BlendMode",
				"ExtGState blend mode (BM) must be /Normal or /Compatible",
				"6.4", 2),
			StrokingAlpha: newCheck(78,
				"StrokingAlpha",
				"ExtGState stroking alpha (CA) must be 1.0",
				"6.4", 3),
			NonStrokingAlpha: newCheck(79,
				"NonStrokingAlpha",
				"ExtGState non-stroking alpha (ca) must be 1.0",
				"6.4", 4),
			TransparencyGroup: newCheck(80,
				"TransparencyGroup",
				"Transparency groups (/Group with /S /Transparency) are not permitted in PDF/A-1",
				"6.4", 5),
			ImageWithSoftMask: newCheck(81,
				"ImageWithSoftMask",
				"Image XObjects must not contain a soft mask (SMask) other than /None",
				"6.4", 6),
			HalftoneExtGState: newPart2Check(174,
				"HalftoneExtGState",
				"ExtGState dictionaries must not contain an HTP entry"),
			HalftoneType: newPart2Check(175,
				"HalftoneType",
				"A halftone's HalftoneType must be 1 or 5"),
			HalftoneName: newPart2Check(176,
				"HalftoneName",
				"Halftones must not contain a HalftoneName entry"),
			HalftoneTransferFunction: newPart2Check(177,
				"HalftoneTransferFunction",
				"A halftone must have a TransferFunction only for a non-primary colorant, as ISO 32000-1 requires"),
			TransparencyWithoutBlendingSpace: newPart2Check(178,
				"TransparencyWithoutBlendingSpace",
				"A page that contains transparency must have a Group with a CS entry when the file has no PDF/A output intent"),
			DeviceBlendingColourSpace: newPart2Check(179,
				"DeviceBlendingColourSpace",
				"A transparency group's blending colour space must not be an uncovered device colour space"),
		},

		Font: fontChecks{
			FontType: newCheck(82,
				"FontType",
				"A font dictionary must have a Type entry with the value Font",
				"6.3.2", 1),
			InvalidSubtype: newCheck(83,
				"InvalidSubtype",
				"Font dictionaries must have a valid Subtype entry (Type1, MMType1, TrueType, Type3, Type0, CIDFontType0, CIDFontType2)",
				"6.3.2", 2),
			FontBaseFont: newCheck(84,
				"FontBaseFont",
				"A font dictionary must have a BaseFont name entry (except Type3 fonts)",
				"6.3.2", 3),
			SimpleFontFirstChar: newCheck(85,
				"SimpleFontFirstChar",
				"A non-standard simple font dictionary must have a FirstChar entry",
				"6.3.2", 4),
			SimpleFontLastChar: newCheck(86,
				"SimpleFontLastChar",
				"A non-standard simple font dictionary must have a LastChar entry",
				"6.3.2", 5),
			SimpleFontWidths: newCheck(87,
				"SimpleFontWidths",
				"A non-standard simple font dictionary must have a Widths array of size LastChar − FirstChar + 1",
				"6.3.2", 6),
			FontFileSubtype: newCheck(88,
				"FontFileSubtype",
				"An embedded font file Subtype, when present, must be Type1C or CIDFontType0C",
				"6.3.2", 7),
			InvalidProgram: newCheck(89,
				"InvalidProgram",
				"Embedded font programs must be valid according to their respective font format specifications",
				"6.3.2", 8),
			CIDSystemInfoMismatch: newCheck(90,
				"CIDSystemInfoMismatch",
				"An embedded CMap's CIDSystemInfo must match the descendant CIDFont's CIDSystemInfo",
				"6.3.3.1", 1),
			CIDToGIDMapMissing: newCheck(91,
				"CIDToGIDMapMissing",
				"CIDFontType2 fonts must specify a CIDToGIDMap",
				"6.3.3.2", 1),
			CMapNotEmbedded: newCheck(92,
				"CMapNotEmbedded",
				"CMap references must be one of the predefined CMaps or embedded in the file",
				"6.3.3.3", 1),
			CMapWModeInconsistent: newCheck(93,
				"CMapWModeInconsistent",
				"An embedded CMap's WMode must be consistent with the font's actual writing mode",
				"6.3.3.3", 2),
			SimpleNotEmbedded: newCheck(94,
				"SimpleNotEmbedded",
				"Type1, MMType1, and TrueType font programs must be embedded",
				"6.3.4", 1),
			CIDNotEmbedded: newCheck(95,
				"CIDNotEmbedded",
				"CIDFont programs (CIDFontType0, CIDFontType2) must be embedded",
				"6.3.4", 2),
			SubsetGlyphCoverage: newCheck(96,
				"SubsetGlyphCoverage",
				"Subset fonts must embed all glyphs referenced in the document",
				"6.3.5", 1),
			Type1SubsetCharSet: newCheck(97,
				"Type1SubsetCharSet",
				"Type1 subset font descriptors must include a CharSet entry listing the embedded glyph names",
				"6.3.5", 2),
			CIDSubsetCIDSet: newCheck(98,
				"CIDSubsetCIDSet",
				"CID subset font descriptors must include a CIDSet entry",
				"6.3.5", 3),
			AdvanceWidthMismatch: newCheck(99,
				"AdvanceWidthMismatch",
				"Advance widths in the embedded font program must match the PDF Widths array",
				"6.3.6", 1),
			TrueTypeEncoding: newCheck(100,
				"TrueTypeEncoding",
				"Non-symbolic TrueType fonts must use MacRomanEncoding or WinAnsiEncoding",
				"6.3.7", 1),
			SymbolicTrueTypeEncoding: newCheck(101,
				"SymbolicTrueTypeEncoding",
				"Symbolic TrueType fonts must not specify an Encoding entry",
				"6.3.7", 2),
			SymbolicTrueTypeCmap: newCheck(102,
				"SymbolicTrueTypeCmap",
				"Symbolic TrueType fonts must have exactly one cmap subtable",
				"6.3.7", 3),
			UseCMapNotPredefined: newPart2Check(185,
				"UseCMapNotPredefined",
				"A CMap may only use (UseCMap) one of the CMaps ISO 32000-1 Table 118 lists"),
			NonSymbolicTrueTypeCmap: newPart2Check(186,
				"NonSymbolicTrueTypeCmap",
				"The embedded program of a non-symbolic TrueType font must have a cmap subtable other than the Microsoft Symbol (3,0) one"),
			NotdefGlyphReference: newPart2Check(187,
				"NotdefGlyphReference",
				"Text showing operators must not reference the .notdef glyph"),
			ToUnicodeMissing: newLevelACheck(103,
				"ToUnicodeMissing",
				"Fonts must include a ToUnicode CMap unless they use a predefined encoding or character collection (Level A)",
				"6.3.8", 1),
		},

		LogicalStructure: logicalStructureChecks{
			TaggedMarkInfo: newLevelACheck(104,
				"TaggedMarkInfo",
				"The document catalog must include a MarkInfo dictionary with Marked set to true (Level A)",
				"6.8.2.2", 1),
			StructTreeRoot: newLevelACheck(105,
				"StructTreeRoot",
				"The document catalog must contain a StructTreeRoot entry describing the structure hierarchy (Level A)",
				"6.8.3.3", 1),
			RoleMapStandardType: newLevelACheck(106,
				"RoleMapStandardType",
				"Non-standard structure types must be mapped to a standard type in the role map (Level A)",
				"6.8.3.4", 1),
			RoleMapCircular: newLevelACheck(107,
				"RoleMapCircular",
				"The structure type role map must not contain a circular mapping (Level A)",
				"6.8.3.4", 2),
			LangIdentifier: newLevelACheck(108,
				"LangIdentifier",
				"A Lang entry, where present, must be a valid RFC 1766 language identifier (Level A)",
				"6.8.4", 1),
		},

		Annotation: annotationChecks{
			DisallowedSubtype: newCheck(109,
				"DisallowedSubtype",
				"Only annotation subtypes permitted by PDF/A-1 may be used",
				"6.5.2", 1),
			PrintFlagNotSet: newCheck(110,
				"PrintFlagNotSet",
				"Annotations must have the Print flag set",
				"6.5.3", 1),
			HiddenFlagSet: newCheck(111,
				"HiddenFlagSet",
				"Annotations must not have the Hidden flag set",
				"6.5.3", 2),
			InvisibleFlagSet: newCheck(112,
				"InvisibleFlagSet",
				"Annotations must not have the Invisible flag set",
				"6.5.3", 3),
			NoViewFlagSet: newCheck(113,
				"NoViewFlagSet",
				"Annotations must not have the NoView flag set",
				"6.5.3", 4),
			OpacityNotOne: newCheck(114,
				"OpacityNotOne",
				"Annotation constant opacity (CA) must be 1.0",
				"6.5.3", 5),
			MissingAppearance: newCheck(115,
				"MissingAppearance",
				"Non-Popup/Link annotations must have an appearance dictionary containing a normal (N) appearance stream",
				"6.5.3", 6),
			AppearanceMissingN: newCheck(116,
				"AppearanceMissingN",
				"Annotation appearance dictionaries must contain an N entry",
				"6.5.3", 7),
			AppearanceExtraEntries: newCheck(117,
				"AppearanceExtraEntries",
				"Annotation appearance dictionaries must only contain the N entry",
				"6.5.3", 8),
			AppearanceNNotStream: newCheck(118,
				"AppearanceNNotStream",
				"Annotation appearance N value must be a stream",
				"6.5.3", 9),
			ColourWithoutIntent: newCheck(119,
				"ColourWithoutIntent",
				"Annotation colour arrays must only use device colour models covered by an OutputIntent",
				"6.5.3", 10),
			AnnotationFlagsMissing: newPart2Check(188,
				"AnnotationFlagsMissing",
				"Annotations other than Popup ones must contain an F key"),
			ToggleNoViewFlagSet: newPart2Check(189,
				"ToggleNoViewFlagSet",
				"Annotations must not have the ToggleNoView flag set"),
		},

		Action: actionChecks{
			ForbiddenActionType: newCheck(120,
				"ForbiddenActionType",
				"Forbidden action types (Launch, Sound, Movie, JavaScript, etc.) must not be used",
				"6.6.1", 1),
			DisallowedNamedAction: newCheck(121,
				"DisallowedNamedAction",
				"Named actions must use only permitted names: NextPage, PrevPage, FirstPage, LastPage",
				"6.6.1", 2),
			AdditionalActions: newCheck(122,
				"AdditionalActions",
				"Additional-actions (AA) dictionaries are not permitted in PDF/A-1",
				"6.6.2", 1),
		},

		Metadata: metadataChecks{
			MetadataMissing: newCheck(123,
				"MetadataMissing",
				"The document catalog must contain a Metadata entry pointing to an XMP metadata stream; the rdf:RDF root element must be present with the correct prefix",
				"6.7.2", 1),
			MetadataFiltered: newCheck(124,
				"MetadataFiltered",
				"The Metadata stream must not be filtered; xmp:Title is not a valid XMP property (use dc:title instead)",
				"6.7.2", 2),
			MetadataPropertyType: newCheck(125,
				"MetadataPropertyType",
				"dc:description must use the LangAlt (rdf:Alt) value type, not plain text",
				"6.7.2", 3),
			MetadataUndeclaredProperty: newCheck(126,
				"MetadataUndeclaredProperty",
				"Custom-namespace XMP properties require an extension schema declaration (pdfaExtension:schemas)",
				"6.7.2", 4),
			InfoXMPSync: newCheck(127,
				"InfoXMPSync",
				"Document information dictionary text and date entries must be synchronized with their XMP counterparts",
				"6.7.3", 1),
			XPacketBytesAttribute: newCheck(128,
				"XPacketBytesAttribute",
				"The XMP xpacket processing instruction must not contain a bytes attribute",
				"6.7.5", 1),
			XPacketEncodingAttribute: newCheck(129,
				"XPacketEncodingAttribute",
				"The XMP xpacket processing instruction must not contain an encoding attribute",
				"6.7.5", 2),
			ObjectXMPNoXPacket: newCheck(130,
				"ObjectXMPNoXPacket",
				"Non-catalog XMP metadata streams must be wrapped in xpacket processing instructions (6.7.5)",
				"6.7.5", 3),
			ExtSchemaNamespace: newCheck(131,
				"ExtSchemaNamespace",
				"Custom-namespace properties require extension schema declarations; extension-schema namespace URIs must use their conventional prefixes",
				"6.7.8", 1),
			ExtSchemaWrongPrefixURI: newCheck(132,
				"ExtSchemaWrongPrefixURI",
				"Extension-schema prefixes must be bound to their designated namespace URIs",
				"6.7.8", 2),
			ExtSchemasNotBag: newCheck(133,
				"ExtSchemasNotBag",
				"The pdfaExtension:schemas container must be an rdf:Bag, not an rdf:Seq",
				"6.7.8", 3),
			ExtPropertyMultipleName: newCheck(134,
				"ExtPropertyMultipleName",
				"Each extension schema property entry must have exactly one pdfaProperty:name element",
				"6.7.8", 4),
			ExtPropertyMissingField: newCheck(135,
				"ExtPropertyMissingField",
				"Extension schema property entries must provide name, valueType, category, and description",
				"6.7.8", 5),
			ExtPropertyComplexAsSimple: newCheck(136,
				"ExtPropertyComplexAsSimple",
				"Properties declared with a complex value type must use rdf:parseType='Resource' in the XMP data",
				"6.7.8", 6),
			ExtTypeInvalid: newCheck(137,
				"ExtTypeInvalid",
				"Extension schema value-type entries must provide typeName, namespaceURI, prefix, and description",
				"6.7.8", 7),
			ExtFieldInvalid: newCheck(138,
				"ExtFieldInvalid",
				"Extension schema field entries must provide a valid name, valueType, and description",
				"6.7.8", 8),
			ExtPropertyUndocumented: newCheck(139,
				"ExtPropertyUndocumented",
				"Properties used under a custom namespace must be documented in the extension schema",
				"6.7.8", 9),
			ExtPropertyUndefinedType: newCheck(140,
				"ExtPropertyUndefinedType",
				"Extension schema properties must reference only built-in or explicitly defined value types",
				"6.7.8", 10),
			ExtSchemaDefinitionInvalid: newPart2Check(191,
				"ExtSchemaDefinitionInvalid",
				"An extension schema must give its schema, namespaceURI and prefix as pdfaSchema Text fields, and its property and valueType as pdfaSchema Seq fields"),
			ExtSchemaUndefinedField: newPart2Check(192,
				"ExtSchemaUndefinedField",
				"An extension schema, property, value type or field may only contain the fields its PDF/A value type defines"),
			XMPStreamUnreadable: newCheck(141,
				"XMPStreamUnreadable",
				"The XMP metadata stream must be readable",
				"6.7.9", 1),
			XMPNotWellFormed: newCheck(142,
				"XMPNotWellFormed",
				"The XMP metadata must be well-formed XML",
				"6.7.9", 2),
			XMPNoCorrespondingType: newCheck(143,
				"XMPNoCorrespondingType",
				"XMP property does not correspond to defined type",
				"6.7.9", 3),
			PDFAIdentifierMissing: newCheck(144,
				"PDFAIdentifierMissing",
				"XMP metadata must contain the pdfaid namespace with pdfaid:part and pdfaid:conformance entries",
				"6.7.11", 1),
			PDFAIdentifierNamespace: newCheck(145,
				"PDFAIdentifierNamespace",
				"The pdfaid namespace URI must be the correct PDF/A identifier namespace",
				"6.7.11", 2),
			PDFAConformanceLevel: newCheck(146,
				"PDFAConformanceLevel",
				"The pdfaid:conformance value must be 'A' or 'B'",
				"6.7.11", 3),
			PDFAPartNumber: newCheck(147,
				"PDFAPartNumber",
				"The pdfaid:part value must be '1'",
				"6.7.11", 4),
			PDFAIdentifierUndefinedProperty: newCheck(148,
				"PDFAIdentifierUndefinedProperty",
				"The pdfaid namespace must only contain the part, conformance, and amd properties",
				"6.7.11", 5),
		},

		Form: formChecks{
			NeedAppearances: newCheck(149,
				"NeedAppearances",
				"The AcroForm NeedAppearances entry must not be true",
				"6.9", 1),
			XFA: newCheck(150,
				"XFA",
				"The AcroForm must not contain an XFA entry",
				"6.9", 2),
			FieldAction: newCheck(151,
				"FieldAction",
				"Form fields and widget annotations must not contain an A (action) entry",
				"6.9", 3),
			FieldAdditionalActions: newCheck(152,
				"FieldAdditionalActions",
				"Form fields and widget annotations must not contain an AA (additional actions) entry",
				"6.9", 4),
			WidgetMissingAppearance: newCheck(153,
				"WidgetMissingAppearance",
				"Form field widget annotations (with FT) must have an appearance dictionary (AP)",
				"6.9", 5),
			NeedsRendering: newPart2Check(190,
				"NeedsRendering",
				"The document catalog's NeedsRendering entry, when present, must be false"),
			SignatureByteRange: newPart2Check(202,
				"SignatureByteRange",
				"A signature's ByteRange must cover the whole of its revision except the signature value"),
			SignatureCertificate: newPart2Check(203,
				"SignatureCertificate",
				"A signature's PKCS#7 object must include the signer's X.509 certificate"),
			SignatureSigners: newPart2Check(204,
				"SignatureSigners",
				"A signature's PKCS#7 object must have exactly one signer"),
		},

		ObjectModel: objectModelChecks{
			MissingRequiredKey: newCheck(154,
				"MissingRequiredKey",
				"A dictionary is missing a key the ISO 32000 object model requires for its type",
				ObjectModelClause, 1),
			WrongValueType: newCheck(155,
				"WrongValueType",
				"A key's value is not one of the ISO 32000 object model's allowed types for it",
				ObjectModelClause, 2),
			DisallowedValue: newCheck(156,
				"DisallowedValue",
				"A key's value is not one of the ISO 32000 object model's enumerated legal values for it (only name, integer, and boolean enums are enforced)",
				ObjectModelClause, 3),
			IndirectRequired: newCheck(157,
				"IndirectRequired",
				"A key whose value the ISO 32000 object model requires to be an indirect reference is a direct object",
				ObjectModelClause, 4),
			KeyIntroducedAfterPDF14: newCheck(158,
				"KeyIntroducedAfterPDF14",
				"A dictionary contains a key the ISO 32000 object model introduced after PDF 1.4",
				ObjectModelClause, 5),
			ConstraintViolated: newCheck(159,
				"ConstraintViolated",
				"A key's value violates an ISO 32000 object-model consistency constraint (an Arlington SpecialCase rule, e.g. coupled array lengths)",
				ObjectModelClause, 6),
		},
	}
}
