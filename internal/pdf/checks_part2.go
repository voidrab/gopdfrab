package pdf

// clauseRef is a clause and subclause of one ISO 19005 part, with the rule's
// description where it differs from the check's Part 1 one.
type clauseRef struct {
	clause      string
	subclause   int
	description string
}

// part2Clauses numbers, by check name, the checks that are rules of ISO 19005-2
// too. ISO 19005-3 numbers its clauses exactly as Part 2 does, so the same
// entries serve both. The subclause is the number of the rule's test, so several checks that
// together enforce one test share its number; a check with no test of its own,
// or one that enforces several, has subclause 0. A check missing here is no
// rule of the Part 2 levels.
var part2Clauses = map[string]clauseRef{
	// 6.1.2 File header.
	"FileHeaderSignature":     {"6.1.2", 1, "The file header must be %PDF-1.n, n from 0 to 7, at the start of the file"},
	"FileHeaderComment":       {"6.1.2", 2, ""},
	"FileHeaderCommentLength": {"6.1.2", 2, ""},
	"FileHeaderCommentBytes":  {"6.1.2", 2, ""},
	// 6.1.3 File trailer.
	"TrailerID":      {"6.1.3", 1, "The trailer dictionary must contain an ID entry"},
	"TrailerEncrypt": {"6.1.3", 2, ""},
	"TrailerEOF":     {"6.1.3", 3, ""},
	// 6.1.4 Cross reference table.
	"XRefKeyword":          {"6.1.4", 2, ""},
	"XRefSubsectionHeader": {"6.1.4", 2, ""},
	// 6.1.6 String objects.
	"GraphResolutionFailure": {"6.1.6", 0, ""},
	"HexStringOddLength":     {"6.1.6", 1, ""},
	"HexStringInvalidChar":   {"6.1.6", 2, ""},
	// 6.1.7.1 Stream objects.
	"StreamUndecodable":       {"6.1.7.1", 0, ""},
	"StreamLengthMismatch":    {"6.1.7.1", 1, ""},
	"StreamLengthIncludesEOL": {"6.1.7.1", 1, ""},
	"StreamKeywordEOL":        {"6.1.7.1", 2, ""},
	"EndstreamEOL":            {"6.1.7.1", 2, ""},
	"StreamFileSpec":          {"6.1.7.1", 3, ""},
	"StreamFileFilter":        {"6.1.7.1", 3, ""},
	"StreamFileDecodeParams":  {"6.1.7.1", 3, ""},
	// 6.1.7.2 Filters.
	"StreamLZWFilter":        {"6.1.7.2", 1, ""},
	"StreamFilterNotAllowed": {"6.1.7.2", 1, ""},
	// 6.1.8 Name objects.
	"NameNotUTF8": {"6.1.8", 1, ""},
	// 6.1.9 Indirect objects.
	"ObjectFraming": {"6.1.9", 1, ""},
	// 6.1.10 Inline image dictionaries.
	"InlineImageLZWFilter":        {"6.1.10", 1, ""},
	"InlineImageFilterNotAllowed": {"6.1.10", 1, ""},
	// 6.1.12 Permissions.
	"PermissionsKeys":          {"6.1.12", 1, ""},
	"SignatureReferenceDigest": {"6.1.12", 2, ""},
	// 6.1.13 Implementation limits.
	"IntegerOutOfRange":       {"6.1.13", 1, ""},
	"RealOutOfRange":          {"6.1.13", 2, "Real values must have an absolute value not exceeding 3.403 x 10^38"},
	"StringTooLong":           {"6.1.13", 3, "String objects must not exceed 32,767 bytes"},
	"NameTooLong":             {"6.1.13", 4, ""},
	"RealTooCloseToZero":      {"6.1.13", 5, ""},
	"IndirectObjectsExceeded": {"6.1.13", 7, ""},
	"GraphicsStateNesting":    {"6.1.13", 8, ""},
	"DeviceNColorants":        {"6.1.13", 9, "DeviceN colour spaces must not exceed 32 colorants"},
	"CMapCIDOutOfRange":       {"6.1.13", 10, ""},
	"PageBoundarySize":        {"6.1.13", 11, ""},
	// 6.2.2 Content streams.
	"UndefinedOperator":  {"6.2.2", 1, "Content streams must not use operators not defined in ISO 32000-1, even between BX and EX"},
	"RenderingIntent":    {"6.2.2", 0, ""},
	"InheritedResources": {"6.2.2", 2, ""},
	// 6.2.3 Output intent.
	"OutputIntentNotArray":             {"6.2.3", 0, ""},
	"OutputIntentNotDict":              {"6.2.3", 0, ""},
	"OutputIntentInvalidS":             {"6.2.3", 0, ""},
	"OutputIntentMissingIdentifier":    {"6.2.3", 0, ""},
	"OutputIntentUnresolvedProfile":    {"6.2.3", 0, ""},
	"DeviceColourWithoutPDFAIntent":    {"6.2.3", 0, ""},
	"OutputIntentInvalidProfile":       {"6.2.3", 1, ""},
	"OutputIntentMissingN":             {"6.2.3", 1, ""},
	"OutputIntentInvalidN":             {"6.2.3", 1, ""},
	"OutputIntentICCVersion":           {"6.2.3", 1, "The OutputIntent ICC profile must be an output or monitor profile of version 4.x or earlier"},
	"OutputIntentMultipleProfiles":     {"6.2.3", 2, ""},
	"OutputIntentDestOutputProfileRef": {"6.2.3", 3, ""},
	// 6.2.4.2 ICCBased colour spaces.
	"ICCBasedComponentsMismatch": {"6.2.4.2", 1, ""},
	"ICCBasedProfileInvalid":     {"6.2.4.2", 1, "An ICCBased colour space's embedded ICC profile must be of version 4.x or earlier, with a device class and colour space ISO 19005-2 allows"},
	"ICCBasedCMYKOverprint":      {"6.2.4.2", 2, ""},
	// 6.2.4.3 Uncalibrated device colour spaces.
	"DeviceColourSpaceUsage":    {"6.2.4.3", 0, ""},
	"DeviceColourContentStream": {"6.2.4.3", 0, ""},
	// 6.2.4.4 Separation and DeviceN colour spaces.
	"SeparationAlternateColour": {"6.2.4.4", 0, ""},
	"DeviceNColorantsMissing":   {"6.2.4.4", 1, ""},
	"SeparationInconsistent":    {"6.2.4.4", 2, ""},
	// 6.2.4.5 Indexed and Pattern colour spaces.
	"DeviceColourBase": {"6.2.4.5", 0, ""},
	// 6.2.5 Extended graphics state.
	"TransferFunction":         {"6.2.5", 1, ""},
	"DefaultTransferFunction":  {"6.2.5", 2, ""},
	"HalftoneExtGState":        {"6.2.5", 3, ""},
	"HalftoneType":             {"6.2.5", 4, ""},
	"HalftoneName":             {"6.2.5", 5, ""},
	"HalftoneTransferFunction": {"6.2.5", 6, ""},
	"ExtGStateRenderingIntent": {"6.2.5", 0, ""},
	// 6.2.6 Rendering intents.
	"ImageRenderingIntent": {"6.2.6", 1, ""},
	// 6.2.8 Image dictionaries.
	"ImageAlternates":           {"6.2.8", 1, ""},
	"ImageOPI":                  {"6.2.8", 2, ""},
	"ImageInterpolate":          {"6.2.8", 3, ""},
	"ImageBitsPerComponent":     {"6.2.8", 4, "An image XObject BitsPerComponent value must be 1, 2, 4, 8 or 16"},
	"ImageMaskBitsPerComponent": {"6.2.8", 5, ""},
	// 6.2.8.3 JPEG2000.
	"JPXColourChannels": {"6.2.8.3", 1, ""},
	"JPXColourSpecs":    {"6.2.8.3", 2, ""},
	"JPXColourMethod":   {"6.2.8.3", 3, ""},
	"JPXCIEJab":         {"6.2.8.3", 4, ""},
	"JPXBitDepth":       {"6.2.8.3", 5, ""},
	// 6.2.9 XObjects.
	"FormOPI":           {"6.2.9", 1, ""},
	"FormSubtype2PS":    {"6.2.9", 1, ""},
	"FormPSEntry":       {"6.2.9", 1, ""},
	"ReferenceXObject":  {"6.2.9", 2, "Reference XObjects (/Ref) are not permitted"},
	"PostScriptXObject": {"6.2.9", 3, "PostScript XObjects (/Subtype /PS) are not permitted"},
	// 6.2.10 Transparency.
	"BlendMode":                        {"6.2.10", 1, "ExtGState blend mode (BM) must be one ISO 32000-1 defines"},
	"TransparencyWithoutBlendingSpace": {"6.2.10", 2, ""},
	"DeviceBlendingColourSpace":        {"6.2.10", 0, ""},
	// 6.2.11.2 General.
	"FontType":            {"6.2.11.2", 1, ""},
	"InvalidSubtype":      {"6.2.11.2", 2, ""},
	"FontBaseFont":        {"6.2.11.2", 3, ""},
	"SimpleFontFirstChar": {"6.2.11.2", 4, ""},
	"SimpleFontLastChar":  {"6.2.11.2", 5, ""},
	"SimpleFontWidths":    {"6.2.11.2", 6, ""},
	"FontFileSubtype":     {"6.2.11.2", 7, "An embedded font file Subtype, when present, must be Type1C, CIDFontType0C or OpenType"},
	"InvalidProgram":      {"6.2.11.2", 0, ""},
	// 6.2.11.3 Composite fonts.
	"CIDSystemInfoMismatch": {"6.2.11.3.1", 1, "An embedded CMap's CIDSystemInfo must have the descendant CIDFont's Registry and Ordering, and a Supplement no lower"},
	"CIDToGIDMapMissing":    {"6.2.11.3.2", 1, "An embedded CIDFontType2 font must have a CIDToGIDMap that is a stream or Identity"},
	"CMapNotEmbedded":       {"6.2.11.3.3", 1, "A CMap must be embedded unless it is one ISO 32000-1 Table 118 lists"},
	"CMapWModeInconsistent": {"6.2.11.3.3", 2, ""},
	"UseCMapNotPredefined":  {"6.2.11.3.3", 3, ""},
	// 6.2.11.4 Embedding.
	"SimpleNotEmbedded":   {"6.2.11.4.1", 1, ""},
	"CIDNotEmbedded":      {"6.2.11.4.1", 1, ""},
	"SubsetGlyphCoverage": {"6.2.11.4.1", 2, ""},
	"Type1SubsetCharSet":  {"6.2.11.4.2", 1, "A Type 1 subset font descriptor's CharSet, when present, must list every glyph of the embedded program"},
	"CIDSubsetCIDSet":     {"6.2.11.4.2", 2, "A CID subset font descriptor's CIDSet, when present, must identify every CID of the embedded program"},
	// 6.2.11.5 Font metrics.
	"AdvanceWidthMismatch": {"6.2.11.5", 1, ""},
	// 6.2.11.6 Character encodings.
	"NonSymbolicTrueTypeCmap":  {"6.2.11.6", 1, ""},
	"TrueTypeEncoding":         {"6.2.11.6", 2, "Non-symbolic TrueType fonts must use MacRomanEncoding or WinAnsiEncoding, as the Encoding or its BaseEncoding, with Differences only of Adobe Glyph List names"},
	"SymbolicTrueTypeEncoding": {"6.2.11.6", 3, ""},
	"SymbolicTrueTypeCmap":     {"6.2.11.6", 4, "Symbolic TrueType fonts must have exactly one cmap subtable, or a Microsoft Symbol (3,0) one"},
	// 6.2.11.8 Use of .notdef glyph.
	"NotdefGlyphReference": {"6.2.11.8", 1, ""},
	// 6.3.1 Annotation types.
	"DisallowedSubtype": {"6.3.1", 1, "Only annotation types ISO 32000-1 defines may be used, other than 3D, Sound, Screen and Movie"},
	// 6.3.2 Annotation dictionaries.
	"AnnotationFlagsMissing": {"6.3.2", 1, ""},
	"PrintFlagNotSet":        {"6.3.2", 2, "An annotation's F key, when present, must have the Print flag set"},
	"HiddenFlagSet":          {"6.3.2", 2, ""},
	"InvisibleFlagSet":       {"6.3.2", 2, ""},
	"NoViewFlagSet":          {"6.3.2", 2, ""},
	"ToggleNoViewFlagSet":    {"6.3.2", 2, ""},
	// 6.3.3 Annotation appearances.
	"MissingAppearance":      {"6.3.3", 1, "Annotations other than Popup and Link ones, and those whose Rect has no width and height, must have an appearance dictionary"},
	"AppearanceMissingN":     {"6.3.3", 2, ""},
	"AppearanceExtraEntries": {"6.3.3", 2, ""},
	"AppearanceNNotStream":   {"6.3.3", 0, ""},
	// 6.4.1 Interactive forms, general.
	"FieldAction":            {"6.4.1", 1, ""},
	"FieldAdditionalActions": {"6.4.1", 0, ""},
	"NeedAppearances":        {"6.4.1", 3, ""},
	// 6.4.2 XFA forms.
	"XFA":            {"6.4.2", 1, ""},
	"NeedsRendering": {"6.4.2", 2, ""},
	// 6.4.3 Digital signatures.
	"SignatureByteRange":   {"6.4.3", 1, ""},
	"SignatureCertificate": {"6.4.3", 2, ""},
	"SignatureSigners":     {"6.4.3", 3, ""},
	// 6.5.1 Actions, general.
	"ForbiddenActionType":   {"6.5.1", 1, "Only the GoTo, GoToR, GoToE, Thread, URI, Named and SubmitForm actions are permitted"},
	"DisallowedNamedAction": {"6.5.1", 2, ""},
	// 6.5.2 Trigger events.
	"AdditionalActions": {"6.5.2", 0, "The document catalog and page dictionaries must not contain an AA entry"},
	// 6.6.2.1 Metadata streams, general.
	"MetadataMissing":          {"6.6.2.1", 1, "The document catalog must contain a Metadata entry whose value is a metadata stream"},
	"XPacketBytesAttribute":    {"6.6.2.1", 2, ""},
	"XPacketEncodingAttribute": {"6.6.2.1", 3, ""},
	"XMPStreamUnreadable":      {"6.6.2.1", 4, ""},
	"XMPNotWellFormed":         {"6.6.2.1", 4, "Every metadata stream must hold well-formed XMP"},
	// 6.6.2.3.1 Schemas, general.
	"MetadataUndeclaredProperty": {"6.6.2.3.1", 1, "XMP properties must be predefined by XMP 2005 or ISO 19005, or defined by an extension schema"},
	"XMPNoCorrespondingType":     {"6.6.2.3.1", 2, "XMP properties must have the value type their schema defines"},
	// 6.6.2.3.2 Extension schemas.
	"ExtSchemaUndefinedField": {"6.6.2.3.2", 1, ""},
	// 6.6.2.3.3 Extension schema container schemas.
	"ExtSchemasNotBag":           {"6.6.2.3.3", 1, "The pdfaExtension:schemas container must be an rdf:Bag with the pdfaExtension prefix"},
	"ExtSchemaDefinitionInvalid": {"6.6.2.3.3", 0, ""},
	"ExtPropertyMissingField":    {"6.6.2.3.3", 0, "Extension schema property entries must give name, category (external or internal) and description as pdfaProperty Text fields"},
	"ExtPropertyUndefinedType":   {"6.6.2.3.3", 8, "Extension schema property entries must give a defined value type as a pdfaProperty Text valueType field"},
	"ExtTypeInvalid":             {"6.6.2.3.3", 0, "Extension schema value-type entries must give type, namespaceURI, prefix and description as pdfaType fields, and field as a pdfaType Seq"},
	"ExtFieldInvalid":            {"6.6.2.3.3", 0, "Extension schema field entries must give name, a defined valueType and description as pdfaField Text fields"},
	// 6.6.4 Version and conformance level identification.
	"PDFAIdentifierMissing":   {"6.6.4", 1, "XMP metadata must contain properties of the PDF/A identification schema"},
	"PDFAPartNumber":          {"6.6.4", 2, "The pdfaid:part value must be 2"},
	"PDFAConformanceLevel":    {"6.6.4", 3, "The pdfaid:conformance value must be A, B or U"},
	"PDFAIdentifierNamespace": {"6.6.4", 0, "The PDF/A identification properties must use the pdfaid prefix"},
	// 6.9 Optional content.
	"OCConfigMissingName":     {"6.9", 1, ""},
	"OCConfigDuplicateName":   {"6.9", 2, ""},
	"OCConfigOrderIncomplete": {"6.9", 3, ""},
	"OCConfigAutoState":       {"6.9", 4, ""},
	// 6.8 Embedded files.
	"EmbeddedFileMissingNames": {"6.8", 2, ""},
	"EmbeddedFileNotPDFA":      {"6.8", 5, ""},
	// Rules of PDF/A-3 only.
	"EmbeddedFileMIMEType":       {"6.8", 1, ""},
	"EmbeddedFileAFRelationship": {"6.8", 3, ""},
	"EmbeddedFileNotAssociated":  {"6.8", 4, ""},
	// 6.10 Alternate presentations and transitions.
	"AlternatePresentations": {"6.10", 1, ""},
	"PresentationSteps":      {"6.10", 2, ""},
	// 6.11 Document requirements.
	"CatalogRequirements": {"6.11", 1, ""},
}
