package convert

import (
	"path"
	"regexp"
	"strings"

	"github.com/voidrab/gopdfrab/internal/pdf"
	"github.com/voidrab/gopdfrab/internal/verify"
)

// --- 6.8 Embedded files (PDF/A-3) ---
//
// PDF/A-3 lets a file of any format be embedded, so none of these fixers drops
// or converts a file. They add what the clause requires around it: the MIME
// type of the stream, the relationship to the document, and the association
// with the document or one of its parts. Each runs only when its own check was
// reported, so none acts below PDF/A-3.

// embeddedSpecs returns the file specifications that have an EF entry, those
// found by their Filespec type and those in the EmbeddedFiles name tree, each
// once, the tree's first.
func embeddedSpecs(trailer pdf.PDFDict) []pdf.PDFDict {
	var specs []pdf.PDFDict
	seen := map[pdf.Dict]bool{}
	add := func(fs pdf.PDFDict) {
		if _, ok := fs.Entries.Lookup("EF"); ok && !seen[fs.Entries] {
			seen[fs.Entries] = true
			specs = append(specs, fs)
		}
	}
	root, _ := trailer.Entries.Get("Root").(pdf.PDFDict)
	for _, named := range verify.EmbeddedFilesTree(root) {
		add(named.Spec)
	}
	walkDicts(trailer, map[uintptr]bool{}, func(d pdf.PDFDict) {
		if verify.IsFileSpec(d) {
			add(d)
		}
	})
	return specs
}

// --- MIME type (6.8 test 1) ---

// mimeTypeRE is the form a Subtype name must have: type and subtype separated
// by one slash.
var mimeTypeRE = regexp.MustCompile(`^[-\w+.]+/[-\w+.]+$`)

// octetStream is the type ISO 19005-3 prescribes when none is known.
const octetStream = "application/octet-stream"

// mimeByExt maps file name extensions to MIME types. It is a fixed table, so a
// conversion gives the same answer on every platform.
var mimeByExt = map[string]string{
	".pdf":  "application/pdf",
	".xml":  "text/xml",
	".txt":  "text/plain",
	".csv":  "text/csv",
	".json": "application/json",
	".html": "text/html",
	".htm":  "text/html",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".tif":  "image/tiff",
	".tiff": "image/tiff",
	".zip":  "application/zip",
	".wav":  "audio/wav",
	".mp3":  "audio/mpeg",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

// guessMIMEType gives the MIME type of the file that fs embeds, by the
// extension of its Unicode file name or else its file name.
func guessMIMEType(fs pdf.PDFDict) string {
	for _, key := range []string{"UF", "F"} {
		name := pdf.DecodeInfoTextString(fs.Entries.Get(key))
		if t, ok := mimeByExt[strings.ToLower(path.Ext(name))]; ok {
			return t
		}
	}
	return octetStream
}

// validMIMEType reports whether v is a name of the form type/subtype. A name
// is held as written, so its #XX escapes are decoded first.
func validMIMEType(v pdf.PDFValue) bool {
	n, ok := v.(pdf.PDFName)
	return ok && mimeTypeRE.Match(pdf.DecodePDFName(n.Value))
}

// embeddedMIMETypeFixer gives each embedded file stream the Subtype it lacks,
// or has in a form that is not a MIME type, guessed from the file name. A
// valid Subtype is kept.
type embeddedMIMETypeFixer struct{}

func (embeddedMIMETypeFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.Structure.EmbeddedFileMIMEType
}

func (embeddedMIMETypeFixer) Fix(trailer *pdf.PDFDict, issues []pdf.PDFError) (bool, error) {
	if !reportedChecks(issues)[pdf.Checks.Structure.EmbeddedFileMIMEType] {
		return false, nil
	}
	changed := false
	for _, fs := range embeddedSpecs(*trailer) {
		for _, ef := range verify.EmbeddedFileStreams(fs) {
			if validMIMEType(ef.Entries.Get("Subtype")) {
				continue
			}
			ef.Entries.Set("Subtype", pdf.PDFName{Value: pdf.EncodePDFName([]byte(guessMIMEType(fs)))})
			changed = true
		}
	}
	return changed, nil
}

// --- AFRelationship (6.8 test 3) ---

// embeddedRelationshipFixer gives each file specification of an embedded file
// the AFRelationship it lacks, Unspecified, since the file's role is unknown.
// A name already there is kept.
type embeddedRelationshipFixer struct{}

func (embeddedRelationshipFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.Structure.EmbeddedFileAFRelationship
}

func (embeddedRelationshipFixer) Fix(trailer *pdf.PDFDict, issues []pdf.PDFError) (bool, error) {
	if !reportedChecks(issues)[pdf.Checks.Structure.EmbeddedFileAFRelationship] {
		return false, nil
	}
	changed := false
	for _, fs := range embeddedSpecs(*trailer) {
		if _, ok := fs.Entries.Get("AFRelationship").(pdf.PDFName); ok {
			continue
		}
		fs.Entries.Set("AFRelationship", pdf.PDFName{Value: "Unspecified"})
		changed = true
	}
	return changed, nil
}

// --- Association (6.8 test 4) ---

// embeddedAssociationFixer associates each file specification of an embedded
// file that no AF array lists with the document, by appending it to the
// catalog's AF array, which it creates when missing. The array is replaced by
// a longer copy, so one shared with another entry is left as it was there.
type embeddedAssociationFixer struct{}

func (embeddedAssociationFixer) Applies(c pdf.Check) bool {
	return c == pdf.Checks.Structure.EmbeddedFileNotAssociated
}

func (embeddedAssociationFixer) Fix(trailer *pdf.PDFDict, issues []pdf.PDFError) (bool, error) {
	if !reportedChecks(issues)[pdf.Checks.Structure.EmbeddedFileNotAssociated] {
		return false, nil
	}
	root, ok := trailer.Entries.Get("Root").(pdf.PDFDict)
	if !ok {
		return false, nil
	}
	associated := map[pdf.Dict]bool{}
	walkDicts(*trailer, map[uintptr]bool{}, func(d pdf.PDFDict) {
		af, _ := d.Entries.Get("AF").(pdf.PDFArray)
		for _, v := range af {
			if fs, ok := v.(pdf.PDFDict); ok {
				associated[fs.Entries] = true
			}
		}
	})
	af, _ := root.Entries.Get("AF").(pdf.PDFArray)
	grown := false
	for _, fs := range embeddedSpecs(*trailer) {
		if associated[fs.Entries] {
			continue
		}
		af = append(af[:len(af):len(af)], fs)
		associated[fs.Entries] = true
		grown = true
	}
	if grown {
		root.Entries.Set("AF", af)
	}
	return grown, nil
}
