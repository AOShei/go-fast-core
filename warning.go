package gofastcore

import (
	"slices"
	"strconv"
	"strings"
)

// Warning records a non-fatal problem encountered during extraction.
//
// A warning states what happened. It never recommends what to do next:
// the go-fast libraries do no OCR and call no external service, so a code
// says "this part has images and no text", not "this part needs OCR".
// The caller decides what follows from the fact.
type Warning struct {
	// Code is a stable machine-readable identifier. The codes shared by
	// all extractors are the Warn* constants; an extractor may add its own
	// under a format prefix, e.g. "pdf.font_missing".
	Code string `json:"code"`
	// Severity says how the problem affects the output.
	Severity Severity `json:"severity"`
	// Message is free text for people. Programs should switch on Code.
	Message string `json:"message,omitempty"`
}

// Warning codes shared by all extractors. Each describes an observed fact
// about the input or the output.
const (
	// WarnPartFailed: the part could not be parsed. Its blocks are missing
	// or incomplete. Severity error.
	WarnPartFailed = "part.failed"

	// WarnPartNoText: the part was parsed and contains no text and no
	// images, e.g. a blank page or a page of vector drawing only.
	// Severity info: nothing is missing from the output.
	WarnPartNoText = "part.no_text"

	// WarnPartImageOnly: the part was parsed and contains no text, but
	// does contain image content. This is what a scanned page looks like.
	// It is reported whatever Options.Images is set to.
	WarnPartImageOnly = "part.image_only"

	// WarnTextUnmappedGlyphs: some text has no Unicode mapping in the
	// source and appears as U+FFFD or is absent.
	WarnTextUnmappedGlyphs = "text.unmapped_glyphs"

	// WarnTextControlCharactersRemoved: control characters (Unicode Cc)
	// with no meaning as text were removed from extracted text, as the
	// text conventions require: NUL, ESC, the C1 controls and the like.
	// Not counted are those the format reads as something: tab, line
	// ends (a carriage return), and white space or a break (a form feed
	// in HTML, or between pages). The message says how many. Severity
	// info. Every extractor that removes any raises it, once per part or
	// document with the count.
	WarnTextControlCharactersRemoved = "text.control_characters_removed"
	// WarnTextEncodingDetected: the input declares no character encoding
	// and is not valid UTF-8; it was read in the encoding its bytes were
	// recognised as, which the message names, with how to give one
	// instead. Severity warning: the encoding is not declared, though an
	// extractor uses one only where it is certain and refuses the input
	// otherwise.
	WarnTextEncodingDetected = "text.encoding_detected"
	// WarnTextTrackedChanges: the part has tracked changes. Its text is
	// given as if all were accepted; each deletion is kept as a note block
	// of type NoteDeletion.
	WarnTextTrackedChanges = "text.tracked_changes"

	// WarnHeadingLevelClamped: the part has headings deeper than six
	// levels. Each has Level 6 and its real level in Attrs[AttrLevel].
	// Severity info: nothing is lost.
	WarnHeadingLevelClamped = "structure.heading_level_clamped"

	// WarnImageUnsupportedEncoding: image data was requested
	// (ImagesData) and an image uses an encoding the extractor cannot
	// deliver; its block is present without data.
	WarnImageUnsupportedEncoding = "image.unsupported_encoding"

	// WarnInputRepaired: the input was structurally damaged and was read
	// by a recovery path. Severity info if nothing is known to be lost.
	// XML that breaks a rule of XML the scanner (xmlscan) reads past,
	// keeping what is written (Stats.Malformed), is reported with it at
	// severity warning, once per document (or once per part, for XML read
	// for that part alone), with Malformed.Message as the message.
	WarnInputRepaired = "input.repaired"

	// WarnInputUnreadContent: the input holds content of a kind the
	// extractor does not read (an equation, a sound or video clip, a
	// plug-in, a dialog sheet, code it does not read as text: see
	// WarnInputActiveContent); the message names the kind and how many,
	// worded by UnreadContentMessage. It is not in the output. Severity
	// warning.
	WarnInputUnreadContent = "input.unread_content"
	// WarnInputStreamDamaged: a stream or member of the file other than
	// its main content (styles, numbering, notes, document properties, a
	// manifest, a VBA project, an embedded object) could not be read to
	// its end; what was read before the damage is used. The message names
	// it. "Stream" is a piece of the file, not a Part of the document.
	// Severity warning.
	WarnInputStreamDamaged = "input.stream_damaged"
	// WarnInputDecrypted: the input was encrypted and was decrypted, and
	// Metadata.Encrypted is set. The message names the scheme, and which
	// password (the caller's, or one the format defines for files meant to
	// open without one) or certificate opened it. Severity info.
	WarnInputDecrypted = "input.decrypted"
	// WarnInputActiveContent: the input contains something meant to be
	// run, or an instruction to run something: macros, scripts, an action
	// that starts a program or opens a file (a PDF Launch action). It is
	// never run. Severity info: its code or script text is read as text
	// into the stored part (or, where it belongs to a page, onto that page,
	// marked StoredMacro; a field's instruction into the field's note,
	// StoredFieldCode), and only running it is withheld, so nothing is left
	// out. Code that is not read as text (a compiled or encrypted macro, a
	// binary OLE action, anything whose text is not given) is left out, and
	// is also counted in WarnInputUnreadContent, at severity warning. The
	// message is ActiveContentMessage's. An instruction that names a file
	// or address outside the input is also WarnInputExternalReference; the
	// two are separate facts.
	WarnInputActiveContent = "input.active_content"

	// WarnInputExternalReference: the input refers to a file or address
	// outside itself other than by an ordinary hyperlink: a remote
	// template, a linked picture, a linked object, an action that sends
	// form data to or loads data from an address. Nothing is fetched or
	// sent.
	WarnInputExternalReference = "input.external_reference"

	// WarnInputAmbiguous: the input can be read as two different
	// documents, depending on the program: an archive that names a member
	// twice in two ways, or has two members with one name. Which reading
	// this extractor takes is in its documentation.
	WarnInputAmbiguous = "input.ambiguous"

	// WarnInputTrailingData: data follows the logical end of the file
	// (after an RTF document's closing brace, after a PDF's last %%EOF,
	// appended to a zip archive). Its text is in the stored part with
	// Attrs[AttrStored] = StoredAfterEnd. The message says how many bytes
	// follow the end.
	WarnInputTrailingData = "input.trailing_data"

	// WarnTableRegionSplit: an area of a sheet whose cells are spread so
	// thinly that the rectangle around them is mostly empty was not
	// written as one table: each run of cells side by side in a row is a
	// table of one row. The message gives the sheet and the count.
	// Severity info: no cell is lost.
	WarnTableRegionSplit = "table.region_split"
	// WarnTableFormulaNoValue: cells hold formulas with no stored result
	// (a program wrote the file without calculating it), so they are
	// empty; formulas are not evaluated, and are in Table.Cells when
	// Options.Cells is set. One warning per part with the count.
	// Severity info.
	WarnTableFormulaNoValue = "table.formula_no_value"
	// WarnLimitExceeded: a limit was reached during extraction and the
	// output is cut or left out at that point. The limit is one of
	// Options.Limits or a fixed bound of the extractor (the longest field
	// instruction it keeps, the most columns of a table it reads); the
	// message says which, and what was left out. It covers anything that
	// would appear in the output: text, cells, notes, metadata values,
	// names, labels and addresses; a bound on data used only inside the
	// extractor needs no warning. Severity error, for every such cut. The
	// text and decode budgets are worded by TextLimitMessage and
	// DecodeLimitMessage, the cuts of the XML scanner's bounds by
	// xmlscan's Stats.CutMessage.
	WarnLimitExceeded = "limit.exceeded"

	// WarnWarningsOmitted: more warnings were raised on the part or the
	// document than MaxWarnings, and the rest are counted here instead of
	// listed. Part.Warn and Document.Warn add it at the end of the list
	// (warnings appended to the list directly can follow it); extractors
	// do not emit it themselves. Its message begins with the
	// number of warnings it counts, and its severity is the highest of
	// theirs.
	WarnWarningsOmitted = "warnings.omitted"

	// WarnChildNotExtracted: an embedded document is listed in Children
	// with its name and size but was not extracted, because no child
	// extractor was supplied or the extractor had nothing to hand over (a
	// limit stopped it first). The depth limit is WarnLimitExceeded.
	WarnChildNotExtracted = "child.not_extracted"

	// WarnChildUnsupported: no extractor handles the embedded document's
	// format, or it uses a feature that is not implemented. It is listed
	// in Children without content.
	WarnChildUnsupported = "child.unsupported"

	// WarnChildEncrypted: the embedded document is encrypted and was not
	// opened: no password was supplied, the one supplied does not open
	// it, or no key in Options.Keys matches a recipient it names.
	// Severity error.
	WarnChildEncrypted = "child.encrypted"

	// WarnChildFailed: extraction of an embedded document was attempted
	// and failed for any other reason. Severity error.
	WarnChildFailed = "child.failed"
)

// ExternalReferenceMessage is the message of WarnInputExternalReference,
// worded the same in every library. n is the number of places in the
// input that refer outside it, counted as the README says (the same
// address used in two places counts twice). detail, when it is not
// empty, says what they are ("linked pictures, a template") and is put in
// brackets; a library that names a single reference (an attachment's
// path) gives n 1 and the name as detail.
func ExternalReferenceMessage(n int, detail string) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(n))
	if n == 1 {
		b.WriteString(" reference to a file or address outside the document")
	} else {
		b.WriteString(" references to files or addresses outside the document")
	}
	if detail != "" {
		b.WriteString(" (")
		b.WriteString(detail)
		b.WriteByte(')')
	}
	b.WriteString("; nothing was fetched")
	return b.String()
}

// Unread is a kind of content that is not read, and how many pieces of it
// the input holds, for UnreadContentMessage. One names a single piece
// ("text box drawn on a chart"), Many any other number ("text boxes drawn
// on a chart"); a kind is told apart by One.
type Unread struct {
	N         int
	One, Many string
}

// UnreadContentMessage is the message of WarnInputUnreadContent, worded
// the same in every library: each kind with how many there are, the most
// numerous first and kinds of the same number in the order of their
// names, as in "2 text boxes drawn on a chart, 1 equation". Entries of
// the same kind (the same One) are added together, and those with no
// pieces are left out. It returns "" when nothing is left, and then no
// warning is raised. A kind with no Many is named by One whatever the
// number.
func UnreadContentMessage(items []Unread) string {
	kinds := make([]counted, 0, len(items))
	for _, it := range items {
		kinds = append(kinds, counted{n: it.N, one: it.One, many: it.Many})
	}
	return countedList(kinds)
}

// counted is a kind with its number, as the messages that list kinds
// have it.
type counted struct {
	n         int
	one, many string
	stored    bool
}

// countedList words kinds with their numbers as UnreadContentMessage
// describes, merging those of one kind (stored if any is), with " (read
// as text into the stored part)" after a stored one.
func countedList(items []counted) string {
	kinds := make([]counted, 0, len(items))
	for _, it := range items {
		if it.n <= 0 {
			continue
		}
		if i := slices.IndexFunc(kinds, func(k counted) bool { return k.one == it.one }); i >= 0 {
			kinds[i].n += it.n
			if kinds[i].many == "" {
				kinds[i].many = it.many
			}
			kinds[i].stored = kinds[i].stored || it.stored
			continue
		}
		kinds = append(kinds, it)
	}
	slices.SortFunc(kinds, func(a, b counted) int {
		if a.n != b.n {
			return b.n - a.n
		}
		return strings.Compare(a.one, b.one)
	})
	var b strings.Builder
	for i, k := range kinds {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Itoa(k.n))
		b.WriteByte(' ')
		if k.n == 1 || k.many == "" {
			b.WriteString(k.one)
		} else {
			b.WriteString(k.many)
		}
		if k.stored {
			b.WriteString(" (read as text into the stored part)")
		}
	}
	return b.String()
}

// Active is a kind of active content the input holds, and how many, for
// ActiveContentMessage: One names one of them ("VBA project (macros)"),
// Many any other number ("VBA projects (macros)"). Stored says its code
// or text is read as text into the stored part (as a macro or script
// block), which the message then says. A kind that is not Stored either
// has its text given elsewhere (a field's instruction, in the field's
// note) or is not read as text, and is then also counted in
// WarnInputUnreadContent.
type Active struct {
	N         int
	One, Many string
	Stored    bool
}

// ActiveContentMessage is the message of WarnInputActiveContent, worded
// the same in every library: each kind with how many there are, as
// UnreadContentMessage has them (the most numerous first, entries of one
// kind added together), whether it was read as text into the stored part,
// and that none of it is run: "3 scripts (read as text into the stored
// part), 1 DDE field; none of it is run". It returns "" when nothing is
// counted, and then no warning is raised. The warning is SeverityInfo
// (WarnInputActiveContent says why).
func ActiveContentMessage(items []Active) string {
	kinds := make([]counted, 0, len(items))
	for _, it := range items {
		kinds = append(kinds, counted{n: it.N, one: it.One, many: it.Many, stored: it.Stored})
	}
	list := countedList(kinds)
	if list == "" {
		return ""
	}
	return list + "; none of it is run"
}

// TextLimitMessage is the message of WarnLimitExceeded when the text
// budget (Limits.MaxTextBytes) runs out, worded the same in every
// library: "the limit on text (Limits.MaxTextBytes) was reached; " and
// then what, which says what is cut or left out there ("the sheet is cut
// off there", "messages from 12 on are not read"). An empty what leaves
// the first clause alone.
func TextLimitMessage(what string) string {
	return limitMessage("the limit on text (Limits.MaxTextBytes) was reached", what)
}

// DecodeLimitMessage is the message of WarnLimitExceeded when the decode
// budget (Limits.MaxDecodedBytes: what the input may decompress or decode
// to) runs out, worded the same in every library: "the limit on decoded
// bytes (Limits.MaxDecodedBytes) was reached; " and then what, as for
// TextLimitMessage ("pictures from there on are named and not read").
func DecodeLimitMessage(what string) string {
	return limitMessage("the limit on decoded bytes (Limits.MaxDecodedBytes) was reached", what)
}

func limitMessage(limit, what string) string {
	if what == "" {
		return limit
	}
	return limit + "; " + what
}
