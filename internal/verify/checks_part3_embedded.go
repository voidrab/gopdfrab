package verify

import (
	"regexp"

	"github.com/voidrab/gopdfrab/internal/pdf"
)

// 6.8 Embedded files (ISO 19005-3)
//
// Part 3 lets a file of any format be embedded and asks instead that each one
// say what it is and how it relates to the document: tests 1, 3 and 4 of
// 6.8, which veraPDF applies to the embedded file stream and to the file
// specification. Tests 1, 3 and 4 are made of file specifications that have
// an EF entry, as the clause is about embedded files: a file specification
// of a linked file, which holds no EF, is none of their business.

// mimeTypePattern is the form veraPDF accepts for the Subtype of an embedded
// file stream: two parts of name characters around a slash.
var mimeTypePattern = regexp.MustCompile(`^[-\w+.]+/[-\w+.]+$`)

// validMIMEType reports whether the embedded file stream ef gives its MIME
// type in a Subtype name, such as the text/plain of /text#2Fplain. The Subtype
// of the stream is read decoded, with its #XX escapes resolved.
func validMIMEType(ef pdf.PDFDict) bool {
	n, ok := ef.Entries.Get("Subtype").(pdf.PDFName)
	return ok && mimeTypePattern.Match(pdf.DecodePDFName(n.Value))
}

// checkAssociatedFileSpec applies tests 1 and 3 of ISO 19005-3 6.8 to the
// file specification fs, which has an EF entry: each of its embedded file
// streams must give a MIME type, and it must have an AFRelationship entry.
// veraPDF requires the entry to be present and does not look at its value, so
// a relationship of /Undefined passes. It notes fs for test 4, which can only
// be decided once the walk has met every AF entry; see
// unassociatedFilesRule.
func checkAssociatedFileSpec(fs pdf.PDFDict, ctx *ValidationContext) {
	for _, ef := range EmbeddedFileStreams(fs) {
		if !validMIMEType(ef) {
			ctx.Report(pdf.Checks.Structure.EmbeddedFileMIMEType, ef,
				"MIME type of an embedded file is missing or invalid")
		}
	}
	if fs.Entries.Get("AFRelationship") == nil {
		ctx.Report(pdf.Checks.Structure.EmbeddedFileAFRelationship, fs,
			"file specification of an embedded file lacks an AFRelationship entry")
	}
	ctx.awaitAssociation(fs)
}

// notAssociated is the check of test 4, held in a variable so that the code
// that notes a file specification and the rule that reports it both name it.
var notAssociated = pdf.Checks.Structure.EmbeddedFileNotAssociated

// awaitAssociation notes the file specification fs of an embedded file, once,
// for unassociatedFilesRule to report as a violation of notAssociated if no AF
// entry of the document holds it. A level the check is not a rule of notes
// nothing.
func (ctx *ValidationContext) awaitAssociation(fs pdf.PDFDict) {
	if !notAssociated.AppliesTo(ctx.Spec.Level) {
		return
	}
	if ctx.embeddedSpecs == nil {
		ctx.embeddedSpecs = map[pdf.Dict]bool{}
	}
	if !ctx.embeddedSpecs[fs.Entries] {
		ctx.embeddedSpecs[fs.Entries] = true
		ctx.awaiting = append(ctx.awaiting, fs)
	}
}

// collectAssociatedFiles records the file specifications the AF array of v
// holds, whatever v is: the catalog, a page, an annotation, an XObject, a
// structure element and the other dictionaries that may have one. A file
// specification of the array that has an EF entry is also judged as an
// embedded file even where it has no Filespec type for the walk to see it by.
func collectAssociatedFiles(v pdf.PDFDict, ctx *ValidationContext) {
	af, ok := v.Entries.Get("AF").(pdf.PDFArray)
	if !ok {
		return
	}
	if ctx.associated == nil {
		ctx.associated = map[pdf.Dict]bool{}
	}
	for _, e := range af {
		fs, ok := e.(pdf.PDFDict)
		if !ok {
			continue
		}
		ctx.associated[fs.Entries] = true
		if ctx.Spec.AssociatedFiles && !IsFileSpec(fs) && !ctx.embeddedSpecs[fs.Entries] {
			checkEmbeddedFileSpec(fs, ctx)
		}
	}
}

// unassociatedFilesRule reports test 4 of ISO 19005-3 6.8: each file
// specification of an embedded file the walk met must be in the AF array of
// some dictionary of the document.
func unassociatedFilesRule(_ *pdf.Reader, _ pdf.PDFValue, ctx *ValidationContext) []pdf.PDFError {
	for _, fs := range ctx.awaiting {
		if !ctx.associated[fs.Entries] {
			ctx.Report(notAssociated, fs,
				"file specification of an embedded file is not associated with the document through an AF entry")
		}
	}
	return nil
}
