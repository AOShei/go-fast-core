// The XML scanner of the go-fast libraries, merged from three copies:
// go-fast-ooxml's internal/xmlscan (the original), go-fast-odf's copy of
// it, and go-fast-xml's, which extended it for XML in general (MIT
// License, Copyright (c) 2025 Andrew O'Shei; see LICENSE).

// Package xmlscan is a streaming pull tokenizer for XML.
//
//   - It does not allocate per token. Names, attribute values and text are
//     slices of the scanner's window, valid until the next call to Next.
//   - It reads through a window that is refilled as it goes, so input of
//     any size is read in bounded memory. Text, CDATA and comments are
//     delivered in chunks when they do not fit. A tag, a processing
//     instruction, the document type declaration and a character
//     reference are read whole up to Options.MaxTokenBytes; one longer is
//     cut there, counted in Stats (TagsCut, PIsCut, DoctypesCut, RefsCut),
//     and the scan reads on after it (README.md, XML scanner, says what
//     each cut keeps). Input in memory (NewBytes) is read through a window
//     that slides over it, so that it is bounded as a reader's is.
//     Windows are pooled: Release hands one back.
//   - It reads UTF-8, UTF-16 and what an XML declaration names, decoded by
//     go-fast-core/charset (encoding.go).
//   - It resolves namespace prefixes, to the URI and to small numbers the
//     caller chooses.
//   - It never reads anything but its input. General entity references
//     other than the five predefined ones are given to Options.Resolve,
//     and a replacement read as markup is read from memory, within a bound
//     on nesting and on the bytes all expansions produce together.
//   - By default it reads well-formed XML and stops with ErrSyntax at the
//     first error. An end tag matches its start tag byte for byte, so two
//     names that differ in bytes that are not UTF-8 are two names although
//     both read as U+FFFD. A prefix that is not declared (Namespaces in
//     XML, Prefix Declared) is an error: an element's at its tag; an
//     attribute's when the attribute is read (Attr, AttrURI, AttrAny,
//     AttrAt, AttrURIAt), which ends the scan there, and not for an
//     attribute no caller reads, so that a tag's attributes are not all
//     looked up. With Options.Recover it reads on through damaged markup
//     the way a lenient reader does and counts each repair: an end tag
//     that matches an element further out closes what is inside it, one
//     that matches nothing is dropped, elements left open at the end are
//     closed, a "<" or "&" that starts no markup is text, an attribute
//     without a value or quotes is read as far as it goes, and elements
//     nested deeper than Options.MaxDepth are read as part of their
//     ancestor (their tags passed over, their text kept); a prefix not
//     declared is a namespace not known (SpaceUnknown). Options.FlattenDeep
//     reads elements nested too deep that way and nothing else;
//     Options.DeepNames gives them as tokens with their names instead,
//     in memory that does not grow with their depth.
//   - Comments, processing instructions and the document type declaration
//     are tokens with Options.Markup; otherwise they are passed over, and
//     a document type declaration is accepted only if it declares nothing
//     (no internal subset, before the root, only one).
package xmlscan

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
)

// Kind is the type of a token.
type Kind uint8

const (
	// EOF means the input ended or an error occurred. Err tells which.
	EOF Kind = iota
	// Start is a start tag. An empty-element tag (<a/>) gives Start and
	// then End.
	Start
	// End is an end tag.
	End
	// Text is character data or a CDATA section. One run of text in the
	// source may arrive as several Text tokens.
	Text
	// Comment is the content of a comment. A long comment arrives as
	// several Comment tokens; Final reports the last one.
	Comment
	// PI is a processing instruction: Target and Text.
	PI
	// Doctype is a document type declaration. Text is what lies between
	// "<!DOCTYPE" and the final ">".
	Doctype
)

// Space identifies an XML namespace. Callers number the namespaces they
// care about from FirstSpace and pass the numbering in Options.Spaces.
type Space uint16

const (
	// NoSpace is the absence of a namespace: an attribute without a
	// prefix, or an element where no default namespace is in force.
	NoSpace Space = iota
	// SpaceXML is the namespace of the reserved "xml" prefix (xml:space).
	SpaceXML
	// SpaceUnknown is any namespace not listed in Options.Spaces, and any
	// prefix that was never declared.
	SpaceUnknown
	// FirstSpace is the first number available to callers.
	FirstSpace
)

// The namespaces bound to the reserved prefixes.
const (
	XMLNamespace   = "http://www.w3.org/XML/1998/namespace"
	XMLNSNamespace = "http://www.w3.org/2000/xmlns/"
)

// Errors reported by Err. Syntax errors wrap ErrSyntax and carry the byte
// offset.
var (
	ErrSyntax = errors.New("xmlscan: malformed XML")
	// ErrDTD: without Options.Markup, a document type declaration with an
	// internal subset before the root element, the first one. One after
	// the root element has begun or after another is passed over and
	// counted (RuleDoctype, Stats.InternalSubsets).
	ErrDTD = errors.New("xmlscan: a document type declaration with an internal subset is not accepted")
	// ErrDepth: without Options.Recover, Options.FlattenDeep or
	// Options.DeepNames, elements nested deeper than Options.MaxDepth,
	// but inside an element Skip passes over.
	ErrDepth = errors.New("xmlscan: elements nested too deeply")
	// ErrTokenTooLarge is not returned: a construct longer than
	// Options.MaxTokenBytes is cut there and counted in Stats (TagsCut,
	// PIsCut, DoctypesCut, RefsCut), and the scan reads on. It is kept
	// so that code that tests for it still compiles; up to v0.6.2 it
	// ended the scan at such a construct.
	ErrTokenTooLarge = errors.New("xmlscan: a tag is larger than the token limit")
	// ErrEncoding: an XML declaration names an encoding that is not
	// decoded.
	ErrEncoding = errors.New("xmlscan: unsupported character encoding")
)

// ErrReferenceTooLarge is the ErrTokenTooLarge of a character reference
// longer than the token limit (leading zeros); errors.Is matches both. It
// is not returned either: such a reference is kept as written, counted in
// Stats.RefsCut.
var ErrReferenceTooLarge = fmt.Errorf("%w: a character reference", ErrTokenTooLarge)

// Resolution says how a general entity reference is read.
type Resolution uint8

const (
	// Keep keeps the reference in the text as written.
	Keep Resolution = iota
	// Insert puts the replacement in the text as it is, as characters.
	Insert
	// Expand reads the replacement in place of the reference, as markup.
	Expand
)

// Resolver decides how a general entity reference other than the five
// predefined ones is read, and gives its replacement.
type Resolver func(name []byte) (repl []byte, how Resolution)

// Options configures a Scanner. The zero value is usable.
type Options struct {
	// Spaces maps namespace URIs to the caller's numbers. It is only read.
	Spaces map[string]Space
	// MaxDepth bounds element nesting. Deeper is ErrDepth, or, with
	// Recover or FlattenDeep, an element read as part of its ancestor and
	// counted in Stats.Flattened, or, with DeepNames, an element given as
	// tokens and counted in Stats.DeepNamed. Inside an element Skip
	// passes over, deeper elements are passed over too, with none of these
	// options, and counted nowhere. Zero means DefaultMaxDepth.
	MaxDepth int
	// MaxTokenBytes bounds the size of one tag, processing instruction,
	// document type declaration or reference, read from a reader or from
	// memory alike: a longer one is cut there and counted in Stats
	// (TagsCut, PIsCut, DoctypesCut, RefsCut), and the scan reads on
	// after it. The window the scanner reads through holds no more. Zero
	// means DefaultMaxTokenBytes; a value below MinTokenBytes is
	// MinTokenBytes.
	MaxTokenBytes int
	// MaxAttrs bounds the attributes kept from one tag; the rest are
	// counted in Stats.AttrsCut. A namespace declaration among the rest
	// is not given as an attribute, but it is bound, as it changes what
	// the names around it mean. Zero means DefaultMaxAttrs.
	MaxAttrs int
	// BufferSize is the initial window size when reading from an
	// io.Reader. Zero means DefaultBufferSize.
	BufferSize int
	// Resolve decides general entity references other than the
	// predefined ones. Nil keeps them as written, counted as repairs.
	Resolve Resolver
	// MaxEntityDepth bounds how deeply replacements read as markup nest.
	// Zero means DefaultMaxEntityDepth.
	MaxEntityDepth int
	// ExpansionLimit bounds the bytes of replacement text read in place
	// of references, all expansions together. Zero means no expansion at
	// all; negative means no limit.
	ExpansionLimit int64
	// BaseOffset is the offset of the first byte read, added to every
	// offset the scanner reports.
	BaseOffset int64
	// MaxValueBytes bounds one decoded attribute value; a longer one is
	// cut and counted in Stats.ValuesCut. Zero means no bound but
	// MaxTokenBytes (DefaultMaxValueBytes is a bound for XML from
	// anywhere).
	MaxValueBytes int
	// Interrupt, if set, is called every 1,024 constructs Next passes
	// over without making a token, or that Skip and AppendText read
	// without giving them (tokens among them); an error it returns ends
	// the scan.
	Interrupt func() error
	// Recover makes the scanner read on through damaged markup (see the
	// package documentation), counting each repair in Stats.Repairs.
	// Without it the first error ends the scan with ErrSyntax.
	Recover bool
	// FlattenDeep reads elements nested deeper than MaxDepth as Recover
	// does, and changes nothing else: each is read as part of its
	// ancestor (its tag passed over, its text kept) and counted in
	// Stats.Flattened, and the scan reads on after it, where without it
	// the scan ends with ErrDepth. Damaged markup still ends the scan with
	// ErrSyntax, and input nested no deeper than MaxDepth is read the same
	// with it as without it. Inside an element read as part of its
	// ancestor, tags are checked for their syntax only: their names are
	// not kept, so end tags are counted, not matched to their start tags,
	// and prefixes are not looked up.
	FlattenDeep bool
	// DeepNames gives each element nested deeper than MaxDepth as a Start
	// and an End token with its name, where FlattenDeep passes over its
	// tags, and reads on past them as FlattenDeep does (it implies
	// FlattenDeep): text and attributes are read as any element's, and
	// input nested no deeper than MaxDepth is read the same with it as
	// without it. Such elements are not kept on the scanner's stack, so
	// the memory it takes is the same however deep they nest; each is
	// counted in Stats.DeepNamed, not in Stats.Flattened. Depth counts
	// them. Their end tags are counted, not matched: an end tag past the
	// bound closes the innermost element open there, whatever its name,
	// and its End token has the name the end tag writes. Their prefixes
	// are resolved with the namespace declarations in force at the bound;
	// a prefix not declared there is a namespace not known with Recover,
	// and ends the scan with ErrSyntax without it, as for any element.
	// The namespace declarations they make are not read, as there is no
	// room to keep them: each is counted in Stats.DeepBindings, and the
	// element that makes them, and every element and prefixed attribute
	// inside it, is in SpaceUnknown, its URI empty, until it ends. An
	// element left open past the bound at the end of the input is closed,
	// with Recover, by an End token with no name, in SpaceUnknown.
	DeepNames bool
	// Markup makes comments, processing instructions and the document
	// type declaration tokens (Comment, PI, Doctype). Without it they are
	// passed over, and a document type declaration is accepted only if it
	// declares nothing.
	Markup bool
	// Decoded says the input is UTF-8 already, whatever its XML
	// declaration says: it was decoded on the way in.
	Decoded bool
	// Spans makes Span report where each token is in the input. Without
	// it, Span reports it only for Comment, PI and Doctype tokens and
	// markup kept as text.
	Spans bool
	// Bindings are namespace declarations in scope before the input's
	// first element, as if an element around it had made them. They are
	// for XML read out of a larger document, such as a part of a Flat OPC
	// package, which may use a prefix that an ancestor in that document
	// declares.
	Bindings []Binding
}

// Binding declares a namespace: Prefix is "" for the default namespace.
type Binding struct{ Prefix, URI string }

// Defaults for Options.
const (
	DefaultMaxDepth      = 512
	DefaultMaxTokenBytes = 16 << 20
	// MinTokenBytes is the least Options.MaxTokenBytes: a window that
	// holds a character, the bytes that may start the end of a comment
	// and a few more, so that text, comments and CDATA sections are
	// always cut into pieces that make progress.
	MinTokenBytes         = 16
	DefaultBufferSize     = 64 << 10
	DefaultMaxAttrs       = 1024
	DefaultMaxEntityDepth = 16
	// MaxEntityName is the longest entity name looked up. A longer one is
	// not read as a reference.
	MaxEntityName = 64
	// DefaultMaxValueBytes is a bound on one decoded attribute value for
	// XML from anywhere (Options.MaxValueBytes).
	DefaultMaxValueBytes = 1 << 20
	// MaxNameKept bounds the bytes of an open element's name that are
	// kept, for its End token and for matching its end tag (two names
	// longer than this match when their kept starts and lengths do).
	// The Start token has the whole name; the End token of a longer one
	// has its first MaxNameKept bytes or fewer, cut where a character
	// starts.
	MaxNameKept = 1024
	// MaxBindingBytes bounds the prefixes and URIs of the namespace
	// declarations in scope.
	MaxBindingBytes = 16 << 20
)

// Stats counts what the scanner did besides reading well-formed input.
type Stats struct {
	// Repairs counts the places where damaged markup was read leniently,
	// and references kept as written (an unknown entity, a character
	// reference without its semicolon, a "&" that starts none). Malformed
	// counts those references too.
	Repairs int
	// Flattened counts elements nested deeper than Options.MaxDepth read
	// as part of their ancestor (Options.FlattenDeep, Options.Recover).
	Flattened int
	// DeepNamed counts elements nested deeper than Options.MaxDepth given
	// as tokens with Options.DeepNames, whose end tags are counted, not
	// matched to their start tags.
	DeepNamed int
	// DeepBindings counts namespace declarations of elements nested
	// deeper than Options.MaxDepth not read (Options.DeepNames): the names
	// inside such an element are in SpaceUnknown.
	DeepBindings int
	// AttrsCut counts attributes past Options.MaxAttrs, namespace
	// declarations among them, which are bound but not given as
	// attributes.
	AttrsCut int
	// EntitiesCut counts references kept as written because expanding
	// them would pass Options.MaxEntityDepth or Options.ExpansionLimit.
	EntitiesCut int
	// EntitiesRecursive counts references to an entity inside its own
	// replacement, kept as written.
	EntitiesRecursive int
	// Expanded is the bytes of replacement text read in place of
	// references.
	Expanded int64
	// ValuesCut counts attribute values cut to Options.MaxValueBytes, or
	// to what is left of MaxTokenBytes for all the values of one tag, as
	// they are read. A value cut where its tag is longer than
	// MaxTokenBytes is counted with the tag, in TagsCut, and not here.
	ValuesCut int
	// NamesCut counts element names longer than MaxNameKept, of which
	// only the start is kept for the End token.
	NamesCut int
	// BindingsCut counts namespace declarations not read because those
	// in scope already hold MaxBindingBytes.
	BindingsCut int
	// DoctypesCut counts document type declarations that do not end in
	// their first MaxTokenBytes bytes. With Options.Markup the Doctype
	// token holds those bytes (to a character's start), and the rest of
	// the declaration is passed over to its end, not read. Without
	// Markup, where it is passed over and is no token, it is read on to
	// its end as one that fits is (an internal subset is ErrDTD), and
	// what it breaks is not looked at.
	DoctypesCut int
	// InternalSubsets counts the document type declarations with an
	// internal subset that the scanner without Options.Markup passed
	// over: one out of place, after the root element has begun or after
	// another, which is read to its end by the grammar of declarations,
	// as with Markup, and counted in Malformed (RuleDoctype). Nothing it
	// declares is read: a reference to an entity it declares is kept as
	// written and counted as one to an entity not declared (RuleEntity).
	// Of one cut at MaxTokenBytes, the subset is seen where it starts.
	// InternalSubsetMessage words the count. (Before the root element,
	// the first declaration with an internal subset is ErrDTD.)
	InternalSubsets int
	// TagsCut counts tags longer than Options.MaxTokenBytes whose reading
	// the bound changes. Of a start tag, the element's name and attributes
	// are kept as far as MaxTokenBytes holds them, white space between them
	// taken as one byte: a value that does not fit, or is longer than
	// Options.MaxValueBytes, is cut where a character starts (and not inside
	// a reference; one without quotes, with Recover, cut to nothing is left
	// out with its name), the attributes after it are kept as far as there
	// is room, and the rest of the tag is passed over to its end by the
	// grammar of tags, not read (nothing in it is counted; without
	// Options.Recover an error in its syntax still ends the scan). With
	// Recover, a value in quotes that a '<' ends, its closing quote missing,
	// ends at its first '>', as without the bound, but the text between that
	// '>' and the '<' is passed over with the tag, and the tag counted. The
	// Start token's span is the whole tag. A start tag longer than the bound
	// only for its white space reads as it does when it fits, and is not
	// counted. Of an end tag, counted when its name runs past the bound, the
	// name is matched to its start tag by its first bytes (MaxNameKept) and
	// its length. Each is counted once; a tag the end of the input cuts
	// short is left out, counted here and in Repairs.
	TagsCut int
	// PIsCut counts processing instructions longer than
	// Options.MaxTokenBytes: the PI token, with Options.Markup, holds
	// what is in those bytes (to a character's start) and has their
	// span, and the rest is passed over to its "?>", not read. Of a
	// target in those bytes the rules of names are looked at; of the XML
	// declaration, its syntax and the encoding it names are not read.
	PIsCut int
	// RefsCut counts character references longer than
	// Options.MaxTokenBytes (written with that many digits), and, with a
	// bound smaller than MaxEntityName, entity references that do not
	// fit: each is kept as written, not decoded.
	RefsCut int
	// CharRefsReplaced counts character references to no character XML
	// allows anywhere (&#0;, a surrogate, a number past U+10FFFF), each
	// read as U+FFFD. Each is counted in Repairs too.
	CharRefsReplaced int
	// InvalidUTF8 counts the bytes of text, attribute values and names
	// read that are not part of a UTF-8 character, each read as U+FFFD
	// (input that is UTF-8 is handed on as it is, and need not be valid).
	// A name is counted once: an element's at its Start token, not again
	// at its End.
	InvalidUTF8 int
	// Malformed counts, by Rule, the places where the input breaks a
	// rule of XML that the scanner reads past, keeping what is written,
	// with or without Options.Recover. Malformed.Message words them for
	// the input.repaired warning. Reading such input is not changed by
	// counting it.
	Malformed Malformed
}

// attr is an attribute of the current start tag, by its offsets in
// Scanner.tag: no pointers, so the list costs the collector nothing.
type attr struct {
	name, nameEnd   int32
	colon           int32 // offset of ':' in the name, or -1
	value, valueEnd int32
}

// readValue is a value that was decoded or cut the first time it was
// read, kept so that reading it again neither expands its entities again
// nor counts its cut again: attrs[i]'s value is tag or attrBuf[at:at+n].
type readValue struct {
	i, at, n int32
	raw      bool // in tag, from the value's start
}

// maxTag is the longest start tag whose attributes have offsets.
const maxTag = math.MaxInt32

const (
	bindNone       = -1 // no namespace
	bindXML        = -2 // the reserved xml prefix
	bindUndeclared = -3 // a prefix never declared
	bindEnded      = -4 // the End token of an element that declared its own namespace
)

// The int32 offsets cannot overflow: names keeps at most MaxNameKept
// bytes per open element and bindNames at most MaxBindingBytes.
type elem struct {
	nameStart int32 // offset of the qualified name in Scanner.names
	nameLen   int32 // the bytes kept, at most MaxNameKept
	fullLen   int32 // the length of the name as written; -1 where its end tag is looked at in endTag (the name as written is in Scanner.raws), which named matches to no end tag: where the name is mended, breaks a rule of names (RuleName) or is longer than MaxNameKept
	colon     int32 // index of ':' in the name, or -1
	bind      int32 // the binding of the element's namespace, or a bind* value
	space     Space // its number
	bindMark  int32 // len(binds) before this element's declarations
	bindBytes int32 // len(bindNames) before this element's declarations
}

// rawName is the name of an open element as written, where it is not
// valid UTF-8: end tags are matched to it byte for byte, so that two
// names that differ in bytes that are not UTF-8 do not match. The bytes
// kept follow the mended name in Scanner.names.
type rawName struct {
	start, kept, full int32
}

type binding struct {
	start, end int32 // prefix in Scanner.bindNames; empty for the default namespace
	uend       int32 // the URI follows the prefix, to uend
	space      Space
	slot       int32 // index in Scanner.heads of this prefix
	prev       int32 // the binding this one shadows, or -1
}

// maxSlotsKept is how many prefixes keep their slot when out of scope.
const maxSlotsKept = 256

// Above this many namespace declarations in scope, prefixes are looked up
// in a hash table.
const linearBindings = 8

type mode uint8

const (
	modeNormal mode = iota
	modeComment
	modeCDATA
	modeDoctype // the rest of a document type declaration cut at the token limit
	modeTag     // the rest of a start tag cut at the token limit
	modeEndTag  // the rest of an end tag cut at the token limit
	modePI      // the rest of a processing instruction cut at the token limit
)

// cutState is where the reading of a construct cut at the token limit is
// (modeTag, modeEndTag, modePI, modeDoctype), and what is kept of it.
type cutState struct {
	start   int64  // where the construct starts in the input
	full    int64  // the name as written, of an element or an end tag: its length so far
	vlen    int64  // modeTag: the length so far of the value being read, as written
	gt      int64  // modeTag, with Recover: where in that value its first '>' is, or -1
	mark    int    // modeTag: where in tagBuf the attribute being read starts
	value   int    // modeTag: where in tagBuf the value being read starts
	lost    int    // modeTag: how long tagBuf was when white space found no room in it, or -1
	state   uint8  // modeTag: where in the grammar of a tag the scan is (tag*)
	quote   byte   // modeTag: the quote of the value being read
	cut     bool   // something of the construct is cut or left out
	nameCut bool   // modeTag: the element's name is cut
	over    bool   // modeTag: tagBuf is full: the rest of the tag is passed over
	space   bool   // modeTag: white space is being passed over, its first byte kept
	vcut    bool   // modeTag: the value being read is cut
	inName  bool   // modeEndTag: the name runs on
	junk    bool   // modeEndTag: more than white space follows the name
	head    []byte // modeEndTag: the name's first bytes (MaxNameKept)
}

// Where in the grammar of a start tag the reading of one cut at the token
// limit is (cutState.state).
const (
	tagName      uint8 = iota // the element's name
	tagTop                    // between attributes
	tagSlash                  // after a '/' between attributes
	tagAttr                   // an attribute's name
	tagAfterName              // after it, before its '='
	tagAfterEq                // after the '=', before the value
	tagValue                  // a value in quotes
	tagBare                   // a value without quotes (Options.Recover)
)

// frame is the reading state saved while the replacement of an entity
// reference is read.
type frame struct {
	r        io.Reader
	buf      []byte
	pos, end int
	base     int64
	eof, own bool
	name     []byte
}

// Scanner reads XML tokens. Create one with New or NewBytes, or reuse one
// with Reset or ResetBytes, which keeps its buffers.
type Scanner struct {
	r    io.Reader
	buf  []byte // the window
	data []byte // the input in memory (NewBytes), over which the window slides
	pos  int    // start of the unconsumed input in buf
	end  int    // end of valid data in buf
	base int64  // offset in the input of buf[0]
	eof  bool   // the reader is exhausted
	own  bool   // buf belongs to the scanner and may be written
	err  error
	late error // an error the reader gave with its last bytes: met once they are scanned
	mode mode

	recover    bool
	flatten    bool // Options.FlattenDeep
	deepNames  bool // Options.DeepNames
	tokens     bool // Options.Markup
	spans      bool // Options.Spans
	decoded    bool
	baseOffset int64
	converted  bool        // the input is converted to UTF-8 on the way in
	started    bool        // the root element has begun
	doctyped   bool        // a document type declaration has been passed over, or read
	ended      bool        // the scan reached the end of its input, and counted an input with no element
	sniffing   bool        // sniff is reading the first bytes, in an encoding not yet known
	outside    bool        // the run of text being read is outside the root element, and counted
	cdataOut   bool        // the Text token is of a CDATA section outside the root element, counted at its start
	dashes     bool        // the comment being read holds "--"
	startAt    int64       // the offset of the input's first character, after a byte order mark
	sniffed    uint8       // what sniff found the input to be in (sniffedUTF8, ...)
	tagc       tagCounts   // what the start tag being read breaks (malformed.go)
	dt         doctypeScan // where the rest of a document type declaration cut is (modeDoctype)
	oddName    bool        // with namesHigh, the end tag of the element push opens is looked at in endTag (push)
	oddEnd     bool        // the input, UTF-16, ends in an odd byte, left out (unitReader): a repair, counted where the scan reaches the end
	//lint:ignore U1000 read and written with the xmlscanpoison tag (poison.go)
	poisoned int               // with the xmlscanpoison tag: the window is overwritten up to here
	held     []byte            // bytes endsHere read past a full window, for more to put in it (a view of probe)
	heldErr  error             // the reader's error that came with them
	probe    [utf8.UTFMax]byte // what endsHere reads into
	ct       cutState          // the construct cut at the token limit being read
	tagBuf   []byte            // the kept part of a start tag cut at the token limit, which attrs index then

	spaces    map[string]Space
	maxDepth  int
	maxToken  int
	maxAttrs  int
	resolve   Resolver
	maxEntity int
	expLeft   int64 // expansion bytes left; negative once a reference was refused
	closing   int   // elements still to be closed by a recovered end tag
	over      int   // open elements beyond maxDepth
	deepDecl  int   // with deepNames: over at the outermost open element beyond maxDepth that declares namespaces, or 0
	deep      int   // with deepNames: over, which Depth adds; 0 without it
	interrupt func() error
	skips     int // constructs passed over without a token
	maxValue  int
	valueEnd  int  // attrBuf may not grow past this while a value is decoded
	valueFull bool // the value being decoded reached valueEnd

	frames           []frame
	refStart, refEnd int64 // the outermost reference being expanded
	constructStart   int64 // where the current comment or CDATA section began

	// The current token.
	kind       Kind
	qname      []byte
	local      []byte
	bind       int32
	space      Space // the current token's namespace number
	text       []byte
	target     []byte
	final      bool
	tokStart   int64
	tokEnd     int64
	attrs      []attr
	lateDecls  []attr      // namespace declarations past MaxAttrs, bound all the same (push)
	read       []readValue // values of attrs decoded or cut
	tag        []byte      // the current start tag, which attrs index
	pendingEnd bool        // an empty-element tag still owes its End
	deepEnded  bool        // with deepNames: the next End, a closing one, is that of an empty-element tag past the bound

	stack     []elem
	names     []byte // qualified names of the open elements
	binds     []binding
	bindNames []byte
	slots     map[string]int32 // prefix -> index in heads
	heads     []int32          // per prefix: its innermost binding, or -1
	freeSlots []int32          // slots of heads no prefix in scope uses
	// The prefixes resolved last and their bindings, while the bindings
	// in scope are those of the generation kept with each: a document's
	// elements and attributes mostly use a few prefixes, which then cost
	// no lookup. known holds prefixes of up to knownBytes bytes, in the
	// place a hash of the prefix gives; lastPrefix the last longer one.
	known       [knownPrefixes]knownPrefix
	lastPrefix  []byte
	lastBind    int32
	lastGen     uint64
	gen         uint64    // changes whenever the bindings in scope change
	scratch     []byte    // decoded text of the current token
	attrBuf     []byte    // decoded attribute values of the current token
	fixed       []byte    // the text of the current token, made valid UTF-8 (validText)
	ascii       bool      // the text of the token being read is known to be ASCII
	cutBrackets uint8     // the ']' that end the last text cut short of a '<' (textEnds)
	cutEnd      int64     // where the text cutBrackets counts for ends (cutAt)
	fixValue    []byte    // an attribute value made valid UTF-8, before it is copied to attrBuf
	namesHigh   bool      // a name in the current start tag has a byte beyond ASCII, or the element's name breaks a rule of names (badElem): names to look at closer
	dupKeys     []dupKey  // the prints of a tag's attributes, sorted (dupSorted)
	dupLooks    int       // pairs of attributes dupSorted looked at, for the tests
	prefixed    bool      // an attribute of the current start tag has a prefix (attrFlaws)
	raws        []rawName // the names as written of the open elements that are mended
	skipping    bool      // Skip is passing over an element: text and attributes are not read
	inSkip      bool      // Skip is passing over an element, in either way: one past MaxDepth is no error
	attrFix     [][]byte  // the attribute names made valid UTF-8, by index; nil for one that is
	attrNested  [][]byte  // entities being expanded in an attribute value
	endURI      []byte
	endSpace    Space

	// Stats counts repairs, cuts and expansion.
	Stats Stats
}

// New returns a Scanner reading from r.
func New(r io.Reader, opts *Options) *Scanner {
	s := &Scanner{}
	s.Reset(r, opts)
	return s
}

// NewBytes returns a Scanner reading from data, which it does not modify
// or copy.
func NewBytes(data []byte, opts *Options) *Scanner {
	s := &Scanner{}
	s.ResetBytes(data, opts)
	return s
}

// windows keeps the windows of scanners released, by size: 4 KiB, 8, 16,
// 32 and 64 KiB, for the next stream read, of this document or another.
var windows [5]sync.Pool

// windowClass is the class of windows that holds size bytes, or -1.
func windowClass(size int) int {
	for c := range windows {
		if size <= 4096<<c {
			return c
		}
	}
	return -1
}

func getWindow(size int) []byte {
	c := windowClass(size)
	if c < 0 {
		return make([]byte, size)
	}
	if p, _ := windows[c].Get().(*[]byte); p != nil {
		return *p
	}
	return make([]byte, 4096<<c)
}

// Release hands the scanner's window back to be reused, and leaves the
// scanner at the end of its stream until it is Reset. What it read is a
// view of the window, so nothing of it may be held after: that holds
// already, since the window slides over the stream as it is read.
func (s *Scanner) Release() {
	if s.own {
		if poison {
			s.poisonReleased()
		}
		if c := windowClass(len(s.buf)); c >= 0 && len(s.buf) == 4096<<c && cap(s.buf) == len(s.buf) {
			b := s.buf
			windows[c].Put(&b)
		}
	}
	for i := range s.frames {
		// The windows of the input under entity replacements.
		if f := &s.frames[i]; f.own {
			if c := windowClass(len(f.buf)); c >= 0 && len(f.buf) == 4096<<c && cap(f.buf) == len(f.buf) {
				b := f.buf
				windows[c].Put(&b)
			}
		}
	}
	s.frames = s.frames[:0]
	s.buf, s.own, s.r, s.data = nil, false, nil, nil
	s.pos, s.end, s.eof = 0, 0, true
	s.held, s.heldErr = nil, nil
	s.qname, s.local, s.text, s.target = nil, nil, nil, nil
	s.attrs, s.tag = s.attrs[:0], nil
}

// Reset makes the scanner read from r, keeping its buffers.
func (s *Scanner) Reset(r io.Reader, opts *Options) {
	size := DefaultBufferSize
	if opts != nil && opts.BufferSize > 0 {
		size = opts.BufferSize
	}
	if !s.own || len(s.buf) < size || len(s.frames) > 0 {
		s.Release()
		s.buf = getWindow(size)
	}
	s.reset(opts)
	if len(s.buf) > s.maxToken {
		// A tag must not fit where the limit says it does not.
		s.buf = s.buf[:s.maxToken:s.maxToken]
	}
	s.r, s.own, s.data = r, true, nil
	if !s.decoded {
		s.sniff()
	}
	s.startAt = s.here()
}

// ResetBytes makes the scanner read from data, keeping its buffers.
func (s *Scanner) ResetBytes(data []byte, opts *Options) {
	if len(s.frames) > 0 {
		s.Release()
	}
	s.reset(opts)
	s.r, s.own = nil, false
	// The window is MaxTokenBytes of data at most, and slides over it as
	// a reader's window is refilled (slide): a construct is read from
	// the same bytes in view, and bounded the same, however the input
	// comes in. Data no larger, the usual case, is in view whole.
	end := min(len(data), s.maxToken)
	s.data, s.buf, s.end, s.eof = data, data[:end:end], end, end == len(data)
	if !s.decoded {
		s.sniff()
	}
	s.startAt = s.here()
}

func (s *Scanner) reset(opts *Options) {
	s.pos, s.end, s.eof, s.err, s.late, s.mode = 0, 0, false, nil, nil, modeNormal
	s.oddEnd = false
	s.held, s.heldErr = nil, nil
	if cap(s.tagBuf) > DefaultBufferSize {
		s.tagBuf = nil // a tag cut at a large limit: not kept for the next input
	}
	s.kind, s.pendingEnd, s.deepEnded, s.converted, s.started, s.doctyped = EOF, false, false, false, false, false
	s.ended, s.outside, s.cdataOut, s.dashes, s.tagc = false, false, false, false, tagCounts{}
	s.Stats = Stats{}
	// No view of the stream read before is left for the first tokens
	// to show.
	s.qname, s.local, s.text, s.target, s.final = nil, nil, nil, nil, false
	s.bind, s.space, s.tokStart, s.tokEnd = bindNone, NoSpace, 0, 0
	s.stack, s.names, s.binds, s.bindNames, s.raws = s.stack[:0], s.names[:0], s.binds[:0], s.bindNames[:0], s.raws[:0]
	s.gen++
	if len(s.slots) > maxSlotsKept {
		s.slots, s.heads, s.freeSlots = nil, s.heads[:0], s.freeSlots[:0] // do not carry a hostile file's prefixes around
	}
	for i := range s.heads {
		s.heads[i] = -1
	}
	s.attrs, s.scratch, s.attrBuf, s.tag, s.read = s.attrs[:0], s.scratch[:0], s.attrBuf[:0], nil, s.read[:0]
	s.lateDecls = s.lateDecls[:0]
	s.frames, s.attrNested = s.frames[:0], s.attrNested[:0]
	s.closing, s.over, s.deepDecl, s.deep, s.skips, s.cutBrackets = 0, 0, 0, 0, 0, 0

	s.maxDepth, s.maxToken, s.maxAttrs, s.maxEntity = DefaultMaxDepth, DefaultMaxTokenBytes, DefaultMaxAttrs, DefaultMaxEntityDepth
	s.maxValue = 0
	s.spaces, s.resolve, s.baseOffset, s.interrupt = nil, nil, 0, nil
	s.recover, s.tokens, s.decoded, s.spans, s.expLeft = false, false, false, false, 0
	s.flatten, s.deepNames = false, false
	if opts != nil {
		s.flatten, s.deepNames = opts.FlattenDeep || opts.DeepNames, opts.DeepNames
		s.spaces, s.resolve, s.baseOffset, s.interrupt = opts.Spaces, opts.Resolve, opts.BaseOffset, opts.Interrupt
		s.recover, s.tokens, s.decoded, s.spans = opts.Recover, opts.Markup, opts.Decoded, opts.Spans
		if opts.MaxDepth > 0 {
			s.maxDepth = opts.MaxDepth
		}
		if opts.MaxTokenBytes > 0 {
			s.maxToken = max(opts.MaxTokenBytes, MinTokenBytes)
		}
		if opts.MaxAttrs > 0 {
			s.maxAttrs = opts.MaxAttrs
		}
		if opts.MaxEntityDepth > 0 {
			s.maxEntity = opts.MaxEntityDepth
		}
		s.maxValue = opts.MaxValueBytes
		s.expLeft = opts.ExpansionLimit
		if s.expLeft < 0 {
			s.expLeft = math.MaxInt64
		}
		// Declarations made before the first element belong to no
		// element: none closes them.
		for _, b := range opts.Bindings {
			s.declare([]byte(b.Prefix), []byte(b.URI))
		}
	}
	if s.maxValue <= 0 {
		s.maxValue = s.maxToken
	}
	s.base = s.baseOffset
}

// SetResolver replaces Options.Resolve, as a reader does once it has read
// the document type declaration.
func (s *Scanner) SetResolver(r Resolver) { s.resolve = r }

// Err returns the error that ended the scan, or nil at a clean end of
// input.
func (s *Scanner) Err() error { return s.err }

// Offset returns the byte offset in the input of the next unread byte. While
// the replacement of an entity reference is read, it is the offset of the
// reference.
func (s *Scanner) Offset() int64 { return s.here() }

func (s *Scanner) here() int64 {
	if len(s.frames) > 0 {
		return s.refStart
	}
	return s.base + int64(s.pos)
}

// at is here for a position in the window read before.
func (s *Scanner) at(pos int) int64 {
	if len(s.frames) > 0 {
		return s.refStart
	}
	return s.base + int64(pos)
}

func (s *Scanner) hereEnd() int64 {
	if len(s.frames) > 0 {
		return s.refEnd
	}
	return s.base + int64(s.pos)
}

// Span returns the byte offsets in the input where the current token
// starts and ends, with Options.Spans. A token read from the replacement
// of an entity reference has the offsets of the outermost reference.
func (s *Scanner) Span() (start, end int64) { return s.tokStart, s.tokEnd }

// InEntity reports whether the current token comes from the replacement
// of an entity reference.
func (s *Scanner) InEntity() bool { return len(s.frames) > 0 }

// Depth returns the number of open elements. After a Start token it
// includes that element; after an End token it does not. With
// Options.DeepNames it counts the elements open past MaxDepth too; without
// it, elements read as part of their ancestor are not counted.
func (s *Scanner) Depth() int { return len(s.stack) + s.deep }

// Kind returns the kind of the current token, as last returned by Next.
func (s *Scanner) Kind() Kind { return s.kind }

// Local returns the local name of the current Start or End token. At an
// End token it is cut as Name is.
func (s *Scanner) Local() []byte { return s.local }

// Name returns the qualified name of the current Start or End token as it
// is written in the source, prefix included. It is valid UTF-8: a byte
// that is not part of a character is U+FFFD, counted in Stats.InvalidUTF8
// at the Start token. An end tag is matched to its start tag by the name
// as written, byte for byte, so two names that differ only in such bytes
// do not match although both read the same; a prefix is bound by its
// bytes as written. A Start token has the whole name. An
// End token has what was kept of its start tag's name: all of it, or the
// first MaxNameKept bytes or fewer of a longer one (Stats.NamesCut).
func (s *Scanner) Name() []byte { return s.qname }

// Space returns the namespace of the current Start or End token.
func (s *Scanner) Space() Space { return s.space }

// URI returns the namespace URI of the current Start or End token, empty
// for none or an undeclared prefix.
func (s *Scanner) URI() []byte { return s.uriOf(s.bind) }

func (s *Scanner) spaceOf(b int32) Space {
	switch b {
	case bindNone:
		return NoSpace
	case bindXML:
		return SpaceXML
	case bindUndeclared:
		return SpaceUnknown
	case bindEnded:
		return s.endSpace
	}
	return s.binds[b].space
}

var xmlNamespace = []byte(XMLNamespace)

func (s *Scanner) uriOf(b int32) []byte {
	switch b {
	case bindNone, bindUndeclared:
		return nil
	case bindXML:
		return xmlNamespace
	case bindEnded:
		return s.endURI
	}
	bd := &s.binds[b]
	return s.bindNames[bd.end:bd.uend]
}

// Text returns the content of the current Text, Comment, PI or Doctype
// token. Text has references decoded; all have line ends normalized to
// "\n", except Doctype, which is as written. It is valid UTF-8: a byte of
// the input that is not part of a character is U+FFFD, counted in
// Stats.InvalidUTF8.
func (s *Scanner) Text() []byte { return s.text }

// Target returns the target of the current PI token, valid UTF-8 as Name
// is.
func (s *Scanner) Target() []byte { return s.target }

// Final reports whether the current Comment token is the last piece of
// its comment.
func (s *Scanner) Final() bool { return s.final }

func (s *Scanner) fail(err error) {
	if s.err == nil {
		s.err = err
	}
	s.kind = EOF
}

// syntax ends the scan with ErrSyntax.
func (s *Scanner) syntax(what string) { s.syntaxAt(s.here(), what) }

// syntaxAt ends the scan with ErrSyntax at the offset at: where a
// construct cut at the token limit starts, which has left the window.
func (s *Scanner) syntaxAt(at int64, what string) {
	if s.late != nil {
		// The input stopped because the reader failed, not because the
		// XML is wrong: the reader's error is the one to give.
		s.fail(s.late)
		return
	}
	s.fail(fmt.Errorf("%w at byte %d: %s", ErrSyntax, at, what))
}

// repair counts one repair, with Options.Recover; without it, it ends
// the scan with ErrSyntax and reports false.
func (s *Scanner) repair(what string) bool { return s.repairAt(s.here(), what) }

// repairAt is repair at the offset at (syntaxAt).
func (s *Scanner) repairAt(at int64, what string) bool {
	if !s.recover {
		s.syntaxAt(at, what)
		return false
	}
	s.Stats.Repairs++
	return true
}

// Abort ends the scan: from now on Next returns EOF and Err returns err,
// unless the scan had failed already.
func (s *Scanner) Abort(err error) { s.fail(err) }

// cleanEnd reports whether the input has come to its end with no error
// from the reader, or the replacement text of an entity to its end: what
// runs to such an end is read as the end leaves it, markup kept as text,
// a comment or a CDATA section ended there. A reader's error ends the
// scan without reading so what it cuts short, as it ends the scan before
// a tag it cuts short.
func (s *Scanner) cleanEnd() bool {
	return s.eof && (s.late == nil || len(s.frames) > 0)
}

// more reads more input into the window, keeping the unconsumed part,
// which moves to the front. It reports whether any bytes were added.
func (s *Scanner) more() bool {
	if s.eof && s.late != nil && s.err == nil && len(s.frames) == 0 {
		// The bytes that came with the error have been scanned.
		s.fail(s.late)
	}
	if s.eof || s.err != nil {
		return false
	}
	if s.r == nil {
		return s.slide()
	}
	if s.pos > 0 {
		n := copy(s.buf, s.buf[s.pos:s.end])
		s.base += int64(s.pos)
		s.pos, s.end = 0, n
	}
	if s.end == len(s.buf) {
		if len(s.buf) >= s.maxToken {
			// The window is full at the token limit. Unless the input
			// ends with it, Next reads the construct it holds from its
			// start as one longer than the limit (overLimit).
			if len(s.held) == 0 {
				s.endsHere()
			}
			return false
		}
		grown := make([]byte, min(2*len(s.buf), s.maxToken))
		copy(grown, s.buf[:s.end])
		s.buf = grown
	}
	// Fill the window: a construct that did not fit is parsed again from
	// its start, so each call must at least double what it can see.
	added, start := false, s.end
	if len(s.held) > 0 {
		// What endsHere read past the window comes first.
		n := copy(s.buf[s.end:], s.held)
		s.end += n
		s.held = s.held[n:]
		added = true
		if len(s.held) > 0 {
			return true
		}
		if err := s.heldErr; err != nil {
			s.heldErr = nil
			return s.readEnd(err, added, start)
		}
	}
	for idle := 0; s.end < len(s.buf); {
		n, err := s.r.Read(s.buf[s.end:])
		s.end += n
		if n > 0 {
			added, idle = true, 0
		}
		if err != nil {
			return s.readEnd(err, added, start)
		}
		if n == 0 {
			if idle++; idle == 64 {
				if !added {
					s.fail(io.ErrNoProgress)
				}
				return added
			}
		}
	}
	return added
}

// readEnd takes the error a read of the input ended with, after the bytes
// from start to s.end were added to the window, and reports whether any
// bytes were added (added, or those).
func (s *Scanner) readEnd(err error, added bool, start int) bool {
	s.eof = true
	if err != io.EOF {
		// The bytes that came before the error, with it or in the window
		// still, are scanned first, so that where the input stops does
		// not depend on how the reader divides it; but for a character it
		// cuts short, which is left out, as the decoder of converted input
		// leaves one out.
		if !s.converted && !s.sniffing {
			s.end -= cutRune(s.buf[:s.end])
		}
		if s.end > 0 {
			s.late = err
			return s.end > start
		}
		s.fail(err)
		return false
	}
	return added
}

// endsHere finds out whether the input ends with the window, which is
// full at the token limit: a construct that runs to the end of the input
// there is not longer than the limit, and is read as input in memory that
// ends there is read (NewBytes, whose window slides over it). It reads
// with a few bytes of room; where the input goes on, the bytes it read
// are held (held, heldErr), for more to put in the window once what it
// holds is read. An error from the reader ends the input as more takes
// one.
func (s *Scanner) endsHere() {
	for idle := 0; idle < 64; idle++ {
		n, err := s.r.Read(s.probe[:])
		if n > 0 {
			s.held, s.heldErr = s.probe[:n], err
			return
		}
		if err != nil {
			s.readEnd(err, false, s.end)
			return
		}
	}
	s.fail(io.ErrNoProgress)
}

// tooLarge ends the scan where the window, at the token limit, holds
// from its start a construct that is not read on (overLimit): not met,
// a guard against a scan that would make no progress.
func (s *Scanner) tooLarge() {
	err := ErrTokenTooLarge
	if s.mode == modeNormal && s.end > s.pos && s.buf[s.pos] != '<' {
		// Text that cannot be cut: a character reference with more
		// digits than the window holds.
		err = ErrReferenceTooLarge
	}
	s.fail(fmt.Errorf("%w (%d bytes) at byte %d", err, s.maxToken, s.here()))
}

// slide moves the window over input in memory (NewBytes) to start where
// the unconsumed input starts, and to hold MaxTokenBytes of it, as more
// refills a reader's window: nothing is copied. It reports whether any
// bytes came into view.
func (s *Scanner) slide() bool {
	from := int(s.base-s.baseOffset) + s.pos
	to := min(len(s.data), from+s.maxToken)
	if to-from == s.end-s.pos {
		// The window holds MaxTokenBytes from where it starts: Next reads
		// the construct it holds as one longer than the limit (overLimit).
		return false
	}
	s.base += int64(s.pos)
	s.buf, s.pos, s.end = s.data[from:to:to], 0, to-from
	s.eof = to == len(s.data)
	return true
}

// Next advances to the next token and returns its kind.
func (s *Scanner) Next() Kind {
	if s.err != nil {
		// Also an error found between tokens (an attribute read whose
		// prefix is not declared): nothing more is given, not even the
		// End of an empty-element tag.
		return EOF
	}
	if s.pendingEnd {
		s.pendingEnd = false
		s.pop()
		s.kind = End
		s.tokStart = s.tokEnd
		return End
	}
	if s.err != nil {
		return EOF
	}
	if s.closing > 0 {
		s.closing--
		if s.over > 0 {
			s.deepClose() // DeepNames
		} else {
			s.pop()
		}
		s.kind = End
		s.tokStart = s.tokEnd
		return End
	}
	if poison {
		s.poisonViews()
	}
	s.attrs, s.attrBuf, s.tag, s.read = s.attrs[:0], s.attrBuf[:0], nil, s.read[:0]
	for {
		if s.pos >= s.end && !s.more() {
			if s.err != nil {
				return EOF
			}
			if s.oddEnd && len(s.frames) == 0 {
				// Counted here, where all the input before it is read,
				// not where it is read: the same however it comes in.
				s.oddEnd = false
				s.Stats.Repairs++
			}
			if s.mode != modeNormal {
				if s.unterminatedMode() {
					return s.kind
				}
				continue
			}
			if len(s.frames) > 0 {
				s.popFrame()
				continue
			}
			if len(s.stack) > 0 {
				// Close what the input left open.
				if !s.repair("unexpected end of input") {
					return EOF
				}
				s.closing = len(s.stack) - 1
				if s.deepNames && s.over > 0 {
					// The elements open past the bound are closed
					// first, with End tokens of no name.
					s.closing += s.over
					s.deepUnnamed()
				} else {
					s.over = 0
					s.pop()
				}
				s.kind = End
				s.tokStart, s.tokEnd = s.here(), s.here()
				return End
			}
			if !s.ended {
				s.ended = true
				if !s.started {
					s.Stats.Malformed[RuleNoRoot]++
				}
			}
			s.kind = EOF
			return EOF
		}
		var status scanStatus
		s.ascii = false // set by decodeText for the token it reads
		switch {
		case s.mode != modeNormal:
			// One test for the three modes, the usual case none.
			switch s.mode {
			case modeComment:
				status = s.comment()
			case modeCDATA:
				status = s.cdata()
			case modeDoctype:
				status = s.doctypeRest(false)
			case modeTag:
				status = s.tagRest()
			case modeEndTag:
				status = s.endRest()
			default:
				status = s.piRest()
			}
		case s.buf[s.pos] != '<':
			status = s.charData()
		default:
			status = s.markup()
		}
	handle:
		switch status {
		case emitted:
			if s.kind >= Text && !s.ascii {
				s.text = s.validText(s.text, s.kind == Text)
			}
			if len(s.stack) == 0 && s.kind == Text {
				s.textOutside(s.text)
			}
			return s.kind
		case failed:
			return EOF
		case needMore:
			atEnd := s.eof
			if !s.more() {
				if s.err != nil {
					return EOF
				}
				if atEnd {
					// Markup that runs to the end of the input (or of a
					// replacement) is not markup: it is kept as text.
					if !s.repair("unexpected end of input") {
						return EOF
					}
					if len(s.frames) > 0 {
						// Of the input, what the end cuts short is not
						// looked at; a replacement text is whole.
						s.textEnds(s.buf[s.pos:s.end])
					}
					s.text = s.validText(s.decodeLiteral(s.buf[s.pos:s.end]), true)
					s.tokStart = s.here()
					s.pos = s.end
					s.tokEnd = s.hereEnd()
					s.kind = Text
					return Text
				}
				if !s.eof {
					// The window is full at the token limit and the input
					// goes on: what it holds is cut there.
					if status = s.overLimit(); status == needMore {
						s.tooLarge()
						return EOF
					}
					goto handle
				}
			}
		}
		// skipped: go round again, asking now and then whether to stop.
		if s.skips++; s.skips&1023 == 0 && s.interrupt != nil {
			if err := s.interrupt(); err != nil {
				s.fail(err)
				return EOF
			}
		}
	}
}

type scanStatus uint8

const (
	emitted  scanStatus = iota // a token is ready
	skipped                    // input was consumed without producing a token
	needMore                   // the window ends inside the construct
	failed                     // the scan has failed
)

// unterminatedMode ends a comment, a CDATA section or the rest of a
// document type declaration cut that runs to the end of the input, and
// reports whether that made a token.
func (s *Scanner) unterminatedMode() bool {
	switch s.mode {
	case modeTag, modeEndTag, modePI:
		// What is kept of the tag is left out; a processing instruction
		// was handed out, or passed over, at its cut.
		if s.mode != modePI {
			s.Stats.TagsCut++
		}
		s.mode = modeNormal
		s.repairAt(s.ct.start, "unexpected end of input")
		return false
	case modeDoctype:
		s.mode = modeNormal
		if !s.tokens && !s.dt.grammar {
			// Passed over, as one that fits and runs to the end is
			// kept as text: a repair. One out of place is ended as
			// with Markup.
			s.repairAt(s.ct.start, "unexpected end of input")
			return false
		}
		// It ends there, as doctypeEnd ends one at a clean end: a
		// repair where it is inside a literal, a comment or a
		// processing instruction, else markup cut off at the end.
		if s.dt.in == 0 && !s.repair("unexpected end of input") {
			return false
		}
		if s.dt.in != 0 {
			s.Stats.Repairs++
		}
		return false
	}
	what := "comment is not terminated"
	if s.mode == modeCDATA {
		what = "CDATA section is not terminated"
	}
	if !s.repair(what) {
		return false
	}
	m := s.mode
	s.mode = modeNormal
	if m == modeComment && s.tokens {
		s.text, s.final, s.kind = nil, true, Comment
		s.tokStart, s.tokEnd = s.constructStart, s.hereEnd()
		return true
	}
	return false
}

func (s *Scanner) popFrame() {
	f := s.frames[len(s.frames)-1]
	s.frames = s.frames[:len(s.frames)-1]
	s.r, s.buf, s.pos, s.end, s.base, s.eof, s.own = f.r, f.buf, f.pos, f.end, f.base, f.eof, f.own
	s.cutBrackets = 0
}

// charData scans text up to the next '<'.
func (s *Scanner) charData() scanStatus {
	b := s.buf[s.pos:s.end]
	if s.skipping {
		// Skip passes over text to the next '<', or over all the window
		// holds, without decoding it.
		if n := bytes.IndexByte(b, '<'); n >= 0 {
			s.pos += n
		} else {
			s.pos = s.end
		}
		return skipped
	}
	if s.resolve == nil && !s.spans && len(b) <= MaxChunk {
		// The usual case, as below with what does nothing here left
		// out: no references to resolve, no span, and no more than one
		// piece of text in view.
		n := bytes.IndexByte(b, '<')
		if n < 0 {
			switch {
			case s.eof:
				n = len(b)
			case s.pos > 0 || s.end < len(s.buf):
				return needMore
			default:
				if n = cutText(b); n == 0 {
					return needMore
				}
				// Cut short of a '<': more text follows.
				text, used := s.decodeText(b[:n])
				s.pos += used
				if used == n {
					s.cutBrackets, s.cutEnd = brackets(b[:n]), s.cutAt()
				}
				if len(text) == 0 {
					return skipped
				}
				s.text = text
				s.kind = Text
				return emitted
			}
		}
		text, used := s.decodeText(b[:n])
		s.pos += used
		if len(text) == 0 {
			return skipped
		}
		s.text = text
		s.kind = Text
		return emitted
	}
	// A complete reference at the start is looked at before the text is
	// measured: measuring looks for white space to cut at, and a long run
	// of references would pay for that once per reference.
	if s.resolve != nil && len(b) > 0 && b[0] == '&' {
		if _, m, ok := refName(b); ok {
			if st, done := s.entityRef(b[:m], s.here()); done {
				return st
			}
		}
	}
	// Look no further than one token can take: a long text from memory
	// would otherwise be searched to its end once for each piece.
	look := b
	if len(look) > MaxChunk+1 {
		look = look[:MaxChunk+1]
	}
	n := bytes.IndexByte(look, '<')
	cut := false // short of a '<': more text follows
	if n < 0 && len(look) < len(b) {
		n = len(look) // more than a piece of text: cut below
	}
	if n < 0 {
		switch {
		case s.eof:
			n = len(b)
		case s.pos > 0 || s.end < len(s.buf):
			return needMore // there is room to look further before splitting
		default:
			// The window is full of text. Hand over what can be cut
			// cleanly and carry on; text need not fit in the window.
			if n = cutText(b); n == 0 {
				return needMore
			}
			cut = true
		}
	}
	if n > MaxChunk {
		cut = true // no '<' in look
		if m := cutText(b[:n]); m > 0 {
			n = m
		}
	}
	raw := b[:n]
	from := s.pos
	if s.resolve != nil && raw[0] == '&' {
		if st, done := s.entityRef(raw, s.here()); done {
			return st
		}
	}
	text, used := s.decodeText(raw)
	s.pos += used
	if cut && used == n {
		s.cutBrackets, s.cutEnd = brackets(raw), s.cutAt()
	}
	if s.spans {
		s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
	}
	if len(text) == 0 {
		return skipped
	}
	s.text = text
	s.kind = Text
	return emitted
}

// cutAt is where the scanner is, in the input or in the replacement text
// being read, with how many replacement texts are being read in the top
// bits: text cut short goes on there.
func (s *Scanner) cutAt() int64 {
	return s.base + int64(s.pos) | int64(len(s.frames))<<56
}

// refName returns the name of the named reference at the start of raw
// (raw[0] is '&') and the length of the reference, or false.
func refName(raw []byte) ([]byte, int, bool) {
	if len(raw) < 3 || raw[1] == '#' {
		return nil, 0, false
	}
	for i := 1; i < len(raw) && i <= MaxEntityName+1; i++ {
		switch raw[i] {
		case ';':
			if i < 2 {
				return nil, 0, false
			}
			return raw[1:i], i + 1, true
		case '&', '<', '>', '"', '\'', ' ', '\t', '\n', '\r', '#':
			return nil, 0, false
		}
	}
	return nil, 0, false
}

func predefined(name []byte) byte {
	switch string(name) {
	case "lt":
		return '<'
	case "gt":
		return '>'
	case "amp":
		return '&'
	case "quot":
		return '"'
	case "apos":
		return '\''
	}
	return 0
}

// entityRef handles a general entity reference at the start of raw other
// than a predefined one. A replacement to insert, or the reference kept as
// written, is a Text token. A replacement read as markup is started, or,
// when a bound or recursion refuses it, the reference as written is a Text
// token. It reports false when raw does not start with such a reference.
func (s *Scanner) entityRef(raw []byte, start int64) (scanStatus, bool) {
	name, n, ok := refName(raw)
	if !ok || predefined(name) != 0 {
		return 0, false
	}
	if len(s.stack) == 0 {
		s.textOutside(raw[:n])
	}
	repl, how := s.resolve(name)
	if how != Expand {
		s.text = raw[:n]
		if how == Insert {
			s.text = repl
		}
		s.pos += n
		s.tokStart, s.tokEnd = start, s.hereEnd()
		if len(s.text) == 0 {
			return skipped, true
		}
		s.kind = Text
		return emitted, true
	}
	refused := false
	for i := range s.frames {
		if bytes.Equal(s.frames[i].name, name) {
			s.Stats.EntitiesRecursive++
			refused = true
			break
		}
	}
	if !refused && (len(s.frames) >= s.maxEntity || s.expLeft < int64(len(repl))) {
		s.Stats.EntitiesCut++
		s.expLeft = -1 // a bound reached cuts there: no expansion after it
		refused = true
	}
	if refused {
		s.text = raw[:n]
		s.pos += n
		s.tokStart, s.tokEnd = start, s.hereEnd()
		s.kind = Text
		return emitted, true
	}
	s.expLeft -= int64(len(repl))
	s.Stats.Expanded += int64(len(repl))
	if len(s.frames) == 0 {
		s.refStart, s.refEnd = start, start+int64(n)
	}
	s.pos += n
	s.frames = append(s.frames, frame{r: s.r, buf: s.buf, pos: s.pos, end: s.end, base: s.base, eof: s.eof, own: s.own, name: name})
	s.cutBrackets = 0 // "]]" before a reference and ">" after it are no "]]>"
	s.r, s.buf, s.pos, s.end, s.base, s.eof, s.own = nil, repl, 0, len(repl), 0, true, false
	return skipped, true
}

// cutText returns how much of the text b to hand over as one token: at
// most MaxChunk bytes, cut after white space where there is some, else
// as much as safeCut allows.
func cutText(b []byte) int {
	n := min(len(b), MaxChunk)
	if m := safeCut(b[:afterSpace(b, n)]); m > 0 {
		return m
	}
	return safeCut(b)
}

// safeCut returns how much of b can be delivered as a text chunk without
// splitting a UTF-8 sequence, an entity reference or a CR LF pair.
func safeCut(b []byte) int {
	n := safeCutRef(b)
	if n > 0 && b[n-1] == '\r' {
		n-- // what was cut back may have left a CR at the end
	}
	return n
}

func safeCutRef(b []byte) int {
	n := len(b)
	if n > 0 && b[n-1] == '\r' {
		n--
	}
	// An incomplete multi-byte sequence at the end.
	for back := 1; back <= 3 && back <= n; back++ {
		c := b[n-back]
		if c < 0x80 {
			break
		}
		if c >= 0xC0 { // a lead byte: is its sequence complete?
			need := 2
			if c >= 0xF0 {
				need = 4
			} else if c >= 0xE0 {
				need = 3
			}
			if back < need {
				n -= back
			}
			break
		}
	}
	// An entity reference that has started but not ended.
	from := max(0, n-MaxEntityName-2)
	if i := bytes.LastIndexByte(b[from:n], '&'); i >= 0 {
		if bytes.IndexByte(b[from+i:n], ';') < 0 {
			n = from + i
		}
		return n
	}
	// And further back, a character written by its number with many
	// zeros in front: "&#", then digits to the end.
	if i := bytes.LastIndexByte(b[:n], '&'); i >= 0 && i+1 < n && b[i+1] == '#' {
		for _, c := range b[i+2 : n] {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == 'x' || c == 'X') {
				return n
			}
		}
		n = i
	}
	return n
}

// MaxChunk bounds the text of one Text or Comment token read from the
// input: longer character data, CDATA sections and comments come in
// pieces, cut at white space where there is some. A consumer that puts
// block boundaries only between tokens then has a source offset for
// each.
const MaxChunk = 64 << 10

// chunkEnd returns where to end a piece of comment or CDATA content b at
// most n bytes long: before a possible partial terminator at the end of
// b, after the last white space if there is some, and never inside a CR
// LF pair or a UTF-8 sequence.
func chunkEnd(b []byte, n int) int {
	n = min(n, len(b)-2)
	if n <= 0 {
		return 0
	}
	n = afterSpace(b, n)
	// Back to the start of a character the cut would split: one that
	// starts in the three bytes before n and runs past it, or may, the
	// bytes that would tell not yet in b. A byte that continues no
	// character, or starts none, splits nothing:
	// v0.6.2 went back to where a character starts, over any number of
	// bytes that continue one, to before the white space it had cut
	// after, and a comment or CDATA section with a run of MaxChunk of
	// them, or a window full of them after a line break, ended the scan
	// with ErrTokenTooLarge.
	for back := 1; back <= 3 && back <= n; back++ {
		if c := b[n-back]; utf8.RuneStart(c) {
			if c >= utf8.RuneSelf {
				if _, size := utf8.DecodeRune(b[n-back:]); size > back || !utf8.FullRune(b[n-back:]) {
					n -= back
				}
			}
			break
		}
	}
	if n > 0 && b[n-1] == '\r' {
		n--
	}
	return n
}

// afterSpace returns the offset just after the last white space other
// than CR in b[:n], or n if there is none.
func afterSpace(b []byte, n int) int {
	for i := n - 1; i > 0; i-- {
		if c := b[i]; c == ' ' || c == '\n' || c == '\t' {
			return i + 1
		}
	}
	return n
}

// section finds the next piece of a comment or CDATA section ending in
// term. It returns the piece's length, how much input it takes, whether
// it is the last piece, and false when more input is needed.
func (s *Scanner) section(term []byte) (n, used int, final, ok bool) {
	b := s.buf[s.pos:s.end]
	// Look no further than the end of a piece: a long section in memory
	// would otherwise be searched to its end once for each piece.
	lim := min(len(b), MaxChunk+len(term))
	i := bytes.Index(b[:lim], term)
	whole := lim == len(b) // all there is in view was searched
	switch {
	case i >= 0 && i <= MaxChunk:
		return i, i + len(term), true, true
	case i < 0 && whole && s.cleanEnd() && len(b) <= MaxChunk:
		// Not terminated: what there is is the content. Without Recover
		// it is read first, and the end of the input is then ErrSyntax
		// (unterminatedMode), so that what is read and counted before
		// the error does not depend on how much of it was in view.
		if !s.recover {
			return len(b), len(b), false, true
		}
		what := "comment is not terminated"
		if term[0] == ']' {
			what = "CDATA section is not terminated"
		}
		if !s.repair(what) {
			return 0, 0, false, false
		}
		return len(b), len(b), true, true
	case i < 0 && whole && !s.eof && (s.pos > 0 || s.end < len(s.buf)):
		return 0, 0, false, false // there is room to look further
	}
	n = chunkEnd(b, MaxChunk)
	return n, n, false, n > 0
}

// comment delivers the content of a comment, in pieces of at most
// MaxChunk bytes, each with its own span.
func (s *Scanner) comment() scanStatus {
	if !s.tokens {
		return s.skipComment()
	}
	n, used, final, ok := s.section([]byte("-->"))
	if s.err != nil {
		return failed
	}
	if !ok {
		return needMore
	}
	s.commentFlaws(s.buf[s.pos:s.end], n, final, final && used == n && len(s.frames) == 0)
	s.text = s.normalizeLines(s.buf[s.pos : s.pos+n])
	s.pos += used
	if final {
		s.mode = modeNormal
	}
	s.final, s.kind = final, Comment
	s.tokStart, s.tokEnd = s.constructStart, s.hereEnd()
	s.constructStart = s.tokEnd
	return emitted
}

// cdata delivers the content of a CDATA section as text, in pieces of at
// most MaxChunk bytes. The first piece's span starts at "<![CDATA[".
func (s *Scanner) cdata() scanStatus {
	n, used, final, ok := s.section([]byte("]]>"))
	if s.err != nil {
		return failed
	}
	if !ok {
		return needMore
	}
	s.text = s.normalizeLines(s.buf[s.pos : s.pos+n])
	s.pos += used
	if final {
		s.mode = modeNormal
	}
	start := s.constructStart
	s.constructStart = s.hereEnd()
	if n == 0 {
		return skipped
	}
	s.cdataOut = len(s.stack) == 0 // counted at its start (markup)
	s.tokStart, s.tokEnd = start, s.hereEnd()
	s.kind = Text
	return emitted
}

// skipComment passes over a comment, which may be larger than the window,
// when comments are not tokens.
func (s *Scanner) skipComment() scanStatus {
	b := s.buf[s.pos:s.end]
	if i := bytes.Index(b, []byte("-->")); i >= 0 {
		s.commentFlaws(b, i, true, false)
		s.pos += i + 3
		s.mode = modeNormal
		return skipped
	}
	if s.cleanEnd() {
		if !s.recover {
			// Read first, as in pieces; the end of the input is then
			// ErrSyntax (unterminatedMode).
			s.commentFlaws(b, len(b), false, false)
			s.pos = s.end
			return skipped
		}
		s.repair("comment is not terminated")
		s.commentFlaws(b, len(b), true, len(s.frames) == 0)
		s.pos, s.mode = s.end, modeNormal
		return skipped
	}
	// Keep the last two bytes: they may be the start of the terminator.
	if len(b) > 2 {
		s.commentFlaws(b, len(b)-2, false, false)
		s.pos = s.end - 2
	}
	return needMore
}

var (
	cdataOpen   = []byte("<![CDATA[")
	commentOpen = []byte("<!--")
	doctypeOpen = []byte("<!DOCTYPE")
)

func isNameStart(c byte) bool { return nameStarts[c] }

// nameStarts marks the bytes a name may start with.
var nameStarts = func() (t [256]bool) {
	for c := range 256 {
		b := byte(c)
		t[c] = b >= 0x80 || b|0x20 >= 'a' && b|0x20 <= 'z' || b == '_' || b == ':'
	}
	return
}()

// asciiStarts marks the ASCII bytes a name may start with: a name whose
// part after its colon starts with another is looked at by qnameBad.
var asciiStarts = func() (t [256]bool) {
	for c := range 0x80 {
		t[c] = nameStarts[c]
	}
	return
}()

// stray makes a '<' that starts no markup a Text token of its own.
func (s *Scanner) stray() scanStatus {
	if !s.repair("a '<' that starts no markup") {
		return failed
	}
	s.tokStart = s.here()
	s.text = s.buf[s.pos : s.pos+1]
	s.pos++
	s.tokEnd = s.hereEnd()
	s.kind = Text
	return emitted
}

// markup scans a construct that starts with '<'.
func (s *Scanner) markup() scanStatus {
	b := s.buf[s.pos:s.end]
	s.outside = false // markup ends a run of text
	if len(b) < 2 {
		return s.markupShort(b)
	}
	// A start tag, the most frequent construct, is tested first; its span
	// is set here, so that startTag pays nothing for spans when they are
	// off.
	if nameStarts[b[1]] {
		if !s.spans {
			return s.startTag(b)
		}
		from := s.pos
		st := s.startTag(b)
		if st == emitted {
			s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
		}
		return st
	}
	switch c := b[1]; {
	case c == '/':
		// The usual case, here rather than in endTag: the end tag of the
		// innermost element, written with no space. Compare it in place.
		if n := len(s.stack); n > 0 && s.over == 0 {
			top := &s.stack[n-1]
			end := 2 + int(top.fullLen)
			if end < len(b) && b[end] == '>' && s.named(n-1, b[2:end]) {
				from := s.pos
				s.pos += end + 1
				s.pop()
				s.kind = End
				if s.spans {
					s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
				}
				return emitted
			}
		}
		return s.endTag(b)
	case c == '?':
		return s.pi(b)
	case c == '!':
		switch {
		case bytes.HasPrefix(b, commentOpen):
			s.dashes = false
			s.constructStart = s.here()
			s.pos += len(commentOpen)
			s.mode = modeComment
			return skipped
		case bytes.HasPrefix(b, cdataOpen):
			if len(s.stack) == 0 {
				// Counted here, an empty section too, its text not
				// again (cdata).
				s.Stats.Malformed[RuleTextOutside]++
			}
			s.constructStart = s.here()
			s.pos += len(cdataOpen)
			s.mode = modeCDATA
			return skipped
		case len(b) >= len(doctypeOpen) && bytes.EqualFold(b[:len(doctypeOpen)], doctypeOpen):
			if !s.tokens {
				return s.doctype(b)
			}
			// The declaration's own window is the token limit: one that
			// does not end in it is cut (doctypeCut), whether or not
			// the input ends there, so that it is cut the same however
			// the input comes in. final: no more input will come into
			// view, at a clean end.
			cut := len(b) >= s.maxToken
			win := b
			if cut {
				win = b[:s.maxToken]
			}
			n, repaired := doctypeEnd(win, s.cleanEnd() && !cut, cut)
			if n < 0 {
				if cut {
					return s.doctypeCut(win, true)
				}
				return needMore
			}
			if repaired {
				s.Stats.Repairs++ // and not looked at again (RuleDoctypeSyntax)
			} else {
				s.doctypeFlaws(b[:n])
			}
			if s.started || s.doctyped || !bytes.HasPrefix(b, doctypeOpen) {
				s.Stats.Malformed[RuleDoctype]++
			}
			s.doctyped = true
			s.tokStart = s.here()
			s.text = bytes.TrimSuffix(b[len(doctypeOpen):n], []byte(">"))
			s.pos += n
			s.tokEnd = s.hereEnd()
			s.kind = Doctype
			return emitted
		case len(b) < len(doctypeOpen):
			return s.markupShort(b)
		}
		return s.stray()
	}
	return s.stray()
}

// markupShort scans markup too short to tell what it is, b, at the end of
// the window: more is needed, or at a clean end it is kept as text. What
// the end of the input cuts short is not counted as text outside the root
// element. Not inlined: markup's hot path stays as short as it was.
//
//go:noinline
func (s *Scanner) markupShort(b []byte) scanStatus {
	if !s.cleanEnd() {
		return needMore
	}
	if len(s.frames) == 0 && opensMarkup(b) {
		s.outside = true
	}
	return s.stray()
}

// doctype passes over a document type declaration when it is not a
// token. The first one, before the root element, with no internal subset,
// names the root element and perhaps an external DTD, which is never
// fetched, so passing over it changes nothing that is read; one with an
// internal subset is ErrDTD: the subset is where entities are declared,
// and a reader that reads on reads with Markup. One out of place is
// passed over by doctypeOutOfPlace. b starts at "<!DOCTYPE".
func (s *Scanner) doctype(b []byte) scanStatus {
	if s.started || s.doctyped {
		return s.doctypeOutOfPlace(b)
	}
	var quote byte
	for i := len(doctypeOpen); i < len(b); i++ {
		switch c := b[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			s.fail(fmt.Errorf("%w (at byte %d)", ErrDTD, s.here()))
			return failed
		case c == '<':
			s.syntax("unterminated document type declaration")
			return failed
		case c == '>':
			if !bytes.HasPrefix(b, doctypeOpen) {
				s.Stats.Malformed[RuleDoctype]++
			}
			s.doctypeFlaws(b[:i+1])
			s.doctyped = true
			s.pos += i + 1
			return skipped
		}
	}
	return needMore
}

// doctypeOutOfPlace passes over a document type declaration out of place,
// when it is not a token: after the root element has begun or after
// another. It is read to its end as with Markup (doctypeEnd), counted as
// one out of place (RuleDoctype) with what else it breaks, and in
// Stats.InternalSubsets when it has an internal subset, whose
// declarations are not read; one that does not end in its first
// MaxTokenBytes bytes is passed over to its end as with Markup
// (doctypeCut). b starts at "<!DOCTYPE".
func (s *Scanner) doctypeOutOfPlace(b []byte) scanStatus {
	cut := len(b) >= s.maxToken
	win := b
	if cut {
		win = b[:s.maxToken]
	}
	n, repaired := doctypeEnd(win, s.cleanEnd() && !cut, cut)
	if n < 0 {
		if cut {
			return s.doctypeCut(win, false)
		}
		return needMore
	}
	if repaired {
		s.Stats.Repairs++ // and not looked at again (RuleDoctypeSyntax)
	} else {
		s.doctypeFlaws(b[:n])
	}
	s.Stats.Malformed[RuleDoctype]++
	if InternalSubset(b[len(doctypeOpen):n]) {
		s.Stats.InternalSubsets++
	}
	s.doctyped = true
	s.pos += n
	return skipped
}

// doctypeCut emits the Doctype token of a declaration that does not end in
// win, the window at the token limit (Options.MaxTokenBytes): it holds
// what is in win, to a character's start, and the rest is passed over to
// the declaration's end (doctypeRest), which more input shows: a bound's
// cut, counted in Stats.DoctypesCut, not read as text. What a declaration
// cut breaks is not looked at, but for the characters XML does not allow
// in what the token holds: its syntax cannot be told from a part of it.
// Not token: a declaration out of place without Markup
// (doctypeOutOfPlace), passed over the same, and no token.
func (s *Scanner) doctypeCut(win []byte, token bool) scanStatus {
	s.dt = doctypeScan{grammar: !token}
	n, done := s.dt.step(win[len(doctypeOpen):], false, true)
	if done {
		// doctypeEnd and step end a declaration alike: not met.
		return needMore
	}
	n += len(doctypeOpen)
	n -= cutRune(win[:n])
	m := &s.Stats.Malformed
	if s.started || s.doctyped || !bytes.HasPrefix(win, doctypeOpen) {
		m[RuleDoctype]++
	}
	m[RuleChar] += nonchars(win, n) + controls(win[:n])
	s.Stats.DoctypesCut++
	s.doctyped = true
	if !token {
		s.noteSubset()
		s.pos += n
		s.mode = modeDoctype
		return skipped
	}
	s.tokStart = s.here()
	s.text = win[len(doctypeOpen):n]
	s.pos += n
	s.tokEnd = s.hereEnd()
	s.kind = Doctype
	s.mode = modeDoctype
	return emitted
}

// doctypeRest passes over the rest of a document type declaration cut
// (doctypeCut, or without Markup doctypePlainCut), to its end. full: the
// window is full at the token limit and the input goes on (overLimit).
func (s *Scanner) doctypeRest(full bool) scanStatus {
	if !s.tokens && !s.dt.grammar {
		return s.doctypePlainRest()
	}
	n, done := s.dt.step(s.buf[s.pos:s.end], s.cleanEnd(), full)
	s.pos += n
	s.noteSubset()
	if done {
		s.mode = modeNormal
		return skipped
	}
	if s.pos < s.end && (!full || n == 0) {
		// What is left may start a "-->", "?>" or "<!--", or is a
		// literal that what is in view does not decide.
		return needMore
	}
	return skipped
}

// doctypeScan is where a scan of a document type declaration is, read a
// piece at a time, by doctypeEnd's grammar: the depth of its internal
// subset, and what it is in: a literal (its quote), a comment ('-') or a
// processing instruction ('?'), or nothing (0).
type doctypeScan struct {
	depth int
	in    byte

	grammar bool // passed over out of place without Markup (doctypeOutOfPlace)
	subset  bool // an internal subset has started
	counted bool // and is counted in Stats.InternalSubsets
}

// noteSubset counts in Stats.InternalSubsets the internal subset of a
// declaration out of place, passed over without Markup, once it starts.
func (s *Scanner) noteSubset() {
	if d := &s.dt; d.grammar && d.subset && !d.counted {
		d.counted = true
		s.Stats.InternalSubsets++
	}
}

// step scans b, the declaration from where the scan is, and reports how
// many bytes it took and whether the declaration ends there: after its
// '>', or before a '<' that starts no comment or processing instruction
// outside the internal subset and outside a literal, or where a literal
// there ends it (outerLiteral), as doctypeEnd ends it. Unless final, it
// takes none of the last bytes that may start a "-->", a "?>" or a "<!--"
// more bytes complete; unless final or full (the window is full at the
// token limit), it takes nothing of a literal outside the internal subset
// that what is in view does not decide.
func (d *doctypeScan) step(b []byte, final, full bool) (n int, done bool) {
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch d.in {
		case '"', '\'':
			if c == d.in {
				d.in = 0
			}
		case '-':
			if c == '-' {
				if i+2 >= len(b) && !final {
					return i, false
				}
				if i+2 < len(b) && b[i+1] == '-' && b[i+2] == '>' {
					d.in = 0
					i += 2
				}
			}
		case '?':
			if c == '?' {
				if i+1 >= len(b) && !final {
					return i, false
				}
				if i+1 < len(b) && b[i+1] == '>' {
					d.in = 0
					i++
				}
			}
		default:
			switch c {
			case '"', '\'':
				if d.depth > 0 {
					d.in = c
					break
				}
				switch n, how := outerLiteral(b[i:], final, full); how {
				case literalMore:
					return i, false
				case literalEnds:
					return i + n, true
				case literalWhole:
					i += n - 1
				default: // literalOpen
					d.in = c
				}
			case '<':
				if i+3 >= len(b) && !final {
					return i, false
				}
				switch {
				case bytes.HasPrefix(b[i:], commentOpen):
					d.in = '-'
					i += len(commentOpen) - 1
				case i+1 < len(b) && b[i+1] == '?':
					d.in = '?'
					i++
				case d.depth == 0:
					return i, true
				}
			case '[':
				d.subset = true
				d.depth++
			case ']':
				if d.depth > 0 {
					d.depth--
				}
			case '>':
				if d.depth == 0 {
					return i + 1, true
				}
			}
		}
	}
	return len(b), false
}

// How outerLiteral reads a literal.
const (
	literalWhole = iota // to its closing quote, as the grammar reads it
	literalEnds         // a quote left open: the declaration ends in it
	literalOpen         // not closed in view, and read on to its quote
	literalMore         // what is in view does not decide: more is needed
)

// outerLiteral reads a quoted literal outside the internal subset of a
// document type declaration (a system or public identifier), b from its
// opening quote, and returns how (literalWhole, literalEnds, literalOpen,
// literalMore) and how many bytes it takes. final: no more input will
// come; full: no more will come into view (the window is full at the
// token limit).
//
// A literal holds anything but its quote, '<', '>', '[', ']' and the
// other quote among them, and is read to its closing quote, as the
// grammar reads it. A '<' in it may also be the sign of a quote left
// open, the declaration running into the document's first tag
// (`SYSTEM "a.dtd><r>`): a literal that holds a '<' is read to its
// closing quote when what follows it is what the grammar allows after a
// literal: a '>', a '[', or white space and then one of those or another
// quote (the system identifier after a public one). When what follows it
// is something else, or the input ends with the literal open, its quote
// is taken to be left open, and the declaration ends at the first '>' in
// the literal before the '<', or else before the '<'. What decides it
// must be in view: when the window is full at the token limit before
// it is, the literal is read to its closing quote.
func outerLiteral(b []byte, final, full bool) (n, how int) {
	q := b[0]
	lit := b[1:]
	j := bytes.IndexByte(lit, q)
	if j >= 0 {
		lit = lit[:j]
	}
	lt := bytes.IndexByte(lit, '<')
	switch {
	case lt < 0 && j >= 0:
		return j + 2, literalWhole
	case lt < 0 && (final || full):
		return 0, literalOpen
	case lt < 0:
		return 0, literalMore
	}
	if j >= 0 {
		after := j + 2
		k := after
		for k < len(b) && isSpace(b[k]) {
			k++
		}
		switch {
		case k < len(b):
			if c := b[k]; c == '>' || c == '[' || k > after && (c == '"' || c == '\'') {
				return after, literalWhole
			}
		case full && !final:
			return after, literalWhole
		case !final:
			return 0, literalMore
		}
	} else if full && !final {
		return 0, literalOpen
	} else if !final {
		return 0, literalMore
	}
	if gt := bytes.IndexByte(lit[:lt], '>'); gt >= 0 {
		return 1 + gt + 1, literalEnds
	}
	return 1 + lt, literalEnds
}

// doctypeEnd returns the length of the document type declaration at the
// start of b, or -1 if it does not end in b. Quoted strings, comments and
// processing instructions in its internal subset may hold '>'; a literal
// outside it is read by outerLiteral, and one whose quote is left open
// ends it, which repaired reports. final: no more input will come; full:
// no more will come into view.
//
// Inside the internal subset, a comment, processing instruction or
// literal that is not closed in b when final ends at the subset's "]>"
// after it when there is one, else at the end of b; repaired reports
// that too, and the document after it is read.
func doctypeEnd(b []byte, final, full bool) (n int, repaired bool) {
	depth := 0
	unclosed := func(i int) (int, bool) {
		if !final {
			return -1, false
		}
		if depth > 0 {
			if j := bytes.Index(b[i:], []byte("]>")); j >= 0 {
				return i + j + 2, true
			}
		}
		return len(b), true
	}
	for i := len(doctypeOpen); i < len(b); i++ {
		switch c := b[i]; c {
		case '"', '\'':
			if depth == 0 {
				switch n, how := outerLiteral(b[i:], final, full); how {
				case literalWhole:
					i += n - 1
					continue
				case literalEnds:
					return i + n, true
				case literalMore:
					return -1, false
				}
				return unclosed(i)
			}
			j := bytes.IndexByte(b[i+1:], c)
			if j < 0 {
				return unclosed(i)
			}
			i += j + 1
		case '<':
			if rest := b[i:]; len(rest) < len(commentOpen) && bytes.HasPrefix(commentOpen, rest) {
				return unclosed(i) // what follows decides: see more first
			}
			if bytes.HasPrefix(b[i:], commentOpen) {
				j := bytes.Index(b[i+4:], []byte("-->"))
				if j < 0 {
					return unclosed(i)
				}
				i += 4 + j + 2
			} else if i+1 < len(b) && b[i+1] == '?' {
				j := bytes.Index(b[i+2:], []byte("?>"))
				if j < 0 {
					return unclosed(i)
				}
				i += 2 + j + 1
			} else if depth == 0 {
				return i, true // cut off by the next tag
			}
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case '>':
			if depth == 0 {
				return i + 1, false
			}
		}
	}
	return -1, false
}

// pi scans a processing instruction.
func (s *Scanner) pi(b []byte) scanStatus {
	i := bytes.Index(b[2:], []byte("?>"))
	if i < 0 {
		return needMore
	}
	i += 2
	body := b[2:i]
	s.piFlaws(body)
	if !s.tokens {
		s.pos += i + 2
		return skipped
	}
	t := 0
	for t < len(body) && !isSpace(body[t]) {
		t++
	}
	s.target = body[:t]
	if !charset.ValidUTF8(s.target) {
		s.target, _ = mendName(s.target, &s.Stats.InvalidUTF8)
	}
	data := body[t:]
	for len(data) > 0 && isSpace(data[0]) {
		data = data[1:]
	}
	s.tokStart = s.here()
	s.text = s.normalizeLines(data)
	s.pos += i + 2
	s.tokEnd = s.hereEnd()
	s.kind = PI
	return emitted
}

// endTag scans an end tag.
func (s *Scanner) endTag(b []byte) scanStatus {
	from := s.pos
	// The usual case: the end tag of the innermost element, written with
	// no space. Compare it in place.
	if n := len(s.stack); n > 0 && s.over == 0 {
		top := &s.stack[n-1]
		end := 2 + int(top.fullLen)
		if end < len(b) && b[end] == '>' && s.named(n-1, b[2:end]) {
			s.pos += end + 1
			s.pop()
			s.kind = End
			if s.spans {
				s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
			}
			return emitted
		}
	}
	if len(b) < 3 {
		return needMore
	}
	if !isNameStart(b[2]) {
		return s.stray()
	}
	i := bytes.IndexByte(b, '>')
	if i < 0 {
		return needMore
	}
	name := b[2:i]
	for j, c := range name {
		if isSpace(c) {
			name = name[:j]
			break
		}
	}
	s.endName(name)
	if 2+len(name) < i {
		s.endTagFlaws(b[2+len(name) : i])
	}
	if s.over > 0 {
		s.pos += i + 1
		if s.deepNames {
			// The innermost element open past the bound ends.
			s.deepEnd(name)
			if s.spans {
				s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
			}
			return emitted
		}
		// Inside elements read as part of their ancestor.
		s.over--
		return skipped
	}
	matched := len(s.stack) - 1
	if !s.recover && matched >= 0 && !s.endMatches(matched, name) {
		top := &s.stack[matched]
		shown := name
		if !charset.ValidUTF8(shown) {
			shown, _ = mendName(shown, nil) // for the message only
		}
		s.syntax(fmt.Sprintf("end tag </%s> does not match <%s>", clip(shown), clip(s.names[top.nameStart:top.nameStart+top.nameLen])))
		return failed
	}
	for ; matched >= 0 && !s.endMatches(matched, name); matched-- {
	}
	if matched < 0 {
		// An end tag that closes nothing is dropped.
		if !s.repair("end tag without a start tag") {
			return failed
		}
		s.pos += i + 1
		return skipped
	}
	// Close the elements left open inside the matched one first; closing
	// is then non-zero and Next hands out their Ends.
	s.closing = len(s.stack) - 1 - matched
	if s.closing > 0 {
		s.Stats.Repairs++
	}
	s.pos += i + 1
	s.pop()
	s.kind = End
	if s.spans {
		s.tokStart, s.tokEnd = s.at(from), s.hereEnd()
	}
	return emitted
}

// named reports whether the open element at stack index i has the given
// qualified name. A mended name matches none (see endMatches).
func (s *Scanner) named(i int, name []byte) bool {
	e := &s.stack[i]
	return len(name) == int(e.fullLen) && string(s.names[e.nameStart:e.nameStart+e.nameLen]) == string(name[:e.nameLen])
}

// endMatches reports whether an end tag's name, as written, is that of
// the open element at stack index i: named, or for an element whose name
// is mended (whose fullLen is -1, which named never matches), the name as
// written, byte for byte.
func (s *Scanner) endMatches(i int, name []byte) bool {
	if s.stack[i].fullLen >= 0 {
		return s.named(i, name)
	}
	r := s.rawOf(i)
	return len(name) == int(r.full) && string(s.names[r.start:r.start+r.kept]) == string(name[:r.kept])
}

// rawOf returns the name as written of the open element at stack index
// i, which is mended: the raws of the mended elements are in stack order.
func (s *Scanner) rawOf(i int) rawName {
	k := len(s.raws) - 1
	for j := len(s.stack) - 1; j > i; j-- {
		if s.stack[j].fullLen < 0 {
			k--
		}
	}
	return s.raws[k]
}

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' }

func clip(b []byte) []byte {
	if len(b) > 40 {
		return append(append([]byte{}, b[:40]...), "..."...)
	}
	return b
}

// nameEnds marks the bytes that end a tag's name, and ':' and the bytes
// beyond ASCII, which are noted on the way; attrNameEnds the same for an
// attribute's name, which '=' also ends. One look-up a byte rather than a
// comparison for each: a name of ASCII, the usual case, pays nothing for
// the UTF-8 check.
var nameEnds, attrNameEnds = func() (n, a [256]bool) {
	for _, c := range []byte(">/<: \n\t\r") {
		n[c], a[c] = true, true
	}
	a['='] = true
	for c := 0x80; c < 0x100; c++ {
		n[c], a[c] = true, true // not an end: noted, for the UTF-8 check
	}
	return
}()

// startTag parses a start tag or empty-element tag beginning at b[0]. The
// whole tag must be in the window. markup sets its span.
func (s *Scanner) startTag(b []byte) scanStatus {
	if len(b) > maxTag {
		b = b[:maxTag]
	}
	i, colon := 1, -1
	s.namesHigh, s.tagc.live, s.prefixed = false, false, false
	for ; i < len(b); i++ {
		if k := tagNameClass[b[i]]; k != nameChar {
			if k == nameEnd {
				break
			}
			switch k {
			case nameColon:
				if colon < 0 {
					colon = i - 1
				} else {
					s.badElemQName() // a second colon
				}
			case nameHigh:
				s.namesHigh = true // to be checked for UTF-8
			default:
				s.badElem()
			}
		}
	}
	if i == len(b) {
		s.untag() // the tag is read again from its start
		return needMore
	}
	name := b[1:i]
	s.attrs, s.lateDecls = s.attrs[:0], s.lateDecls[:0]
	var selfClose, declares bool
	switch {
	case b[i] == '>':
		i++ // no attributes, the usual case: no call
	case b[i] == '/' && i+1 < len(b) && b[i+1] == '>':
		selfClose = true
		i += 2
	default:
		var st scanStatus
		switch {
		case s.skipping:
			i, selfClose, st = s.tagEnd(b, i)
		case s.recover:
			i, selfClose, declares, st = s.attrsLenient(b, i)
		default:
			i, selfClose, declares, st = s.attrsStrict(b, i)
		}
		if st != emitted {
			if st == needMore {
				s.untag() // the tag is read again from its start
			}
			return st
		}
	}
	// One test for the root element and for one too deep: len(s.stack)-1
	// is below MaxDepth-1 for neither.
	if uint(len(s.stack)-1) >= uint(s.maxDepth-1) || s.over > 0 {
		if len(s.stack) == 0 && s.over == 0 {
			s.root()
			goto push
		}
		if !s.recover && !s.flatten && !s.inSkip {
			s.fail(fmt.Errorf("%w (limit %d) at byte %d", ErrDepth, s.maxDepth, s.here()))
			return failed
		}
		return s.tooDeep(b, len(name), colon, i, selfClose, declares)
	}
push:
	s.tag = b[:i]
	s.push(name, colon, declares)
	if s.bind == bindUndeclared && !s.skipping {
		if s.recover {
			s.Stats.Malformed[RuleNamespace]++ // read as a namespace not known
			goto declared
		}
		// Namespaces in XML, Prefix Declared; an attribute's prefix is
		// checked when the attribute is read (attrBind).
		prefix := s.qname[:bytes.IndexByte(s.qname, ':')]
		if !charset.ValidUTF8(prefix) {
			prefix, _ = mendName(prefix, nil) // for the message only
		}
		s.syntax(fmt.Sprintf("prefix %q is not declared", clip(prefix)))
		return failed
	}
declared:
	if s.prefixed {
		s.attrFlaws(colon)
	} else if len(s.attrs) > 1 {
		s.dupAttrs(false) // no prefixes: by their names alone
	}
	s.pos += i
	s.pendingEnd = selfClose
	s.kind = Start
	return emitted // markup sets the span
}

// tooDeep reads the start tag of an element nested deeper than MaxDepth,
// b[:i], whose name, b[1:1+n], is written with a colon at colon (or -1).
// It is a function of its own, and the name is passed as a length, so as
// to cost startTag, on the path every start tag takes, as little as can be.
func (s *Scanner) tooDeep(b []byte, n, colon, i int, selfClose, declares bool) scanStatus {
	name := b[1 : 1+n]
	if s.deepNames {
		return s.deepStart(b, name, colon, i, selfClose, declares)
	}
	// Too deep: read as part of the ancestor.
	if s.namesHigh {
		s.highNames(b, name)
	}
	if colon >= 0 {
		s.elemQName(name, colon)
	}
	s.tag = b[:i]
	if s.prefixed {
		s.attrQNames()
	}
	if len(s.attrs) > 1 {
		s.dupAttrs(false)
	}
	s.Stats.Flattened++
	if !selfClose {
		s.over++
	}
	s.pos += i
	s.attrs = s.attrs[:0]
	return skipped
}

// attrBind resolves the prefix of an attribute that is read. In
// well-formed reading a prefix that is not declared (Namespaces in XML,
// Prefix Declared) ends the scan with ErrSyntax, and ok is false: the
// prefix of an attribute is checked when the attribute is read, not for
// every attribute of every tag. With Recover it is a namespace not known.
// The prefix xmlns, which declares, is not looked up as a namespace.
func (s *Scanner) attrBind(a *attr) (b int32, ok bool) {
	prefix := s.attrPrefix(a)
	if s.deepDecl > 0 && s.over > 0 && len(prefix) > 0 && string(prefix) != "xmlns" && string(prefix) != "xml" {
		// An attribute of an element past the bound, inside one that
		// declares namespaces not read (DeepNames).
		return bindUndeclared, true
	}
	b = s.resolveBind(prefix, false)
	if b != bindUndeclared || s.recover || string(prefix) == "xmlns" {
		return b, true
	}
	if s.err == nil {
		shown := prefix
		if !charset.ValidUTF8(shown) {
			shown, _ = mendName(shown, nil) // for the message only
		}
		s.syntax(fmt.Sprintf("prefix %q is not declared", clip(shown)))
	}
	return b, false
}

// tagEnd finds the end of a start tag from b[i:] for Skip, which passes
// over the attributes without reading them. It follows attrsStrict's
// grammar exactly (a name, '=', a quoted value, as many times as there
// are), so that a quote, a '>' or a '<' is read as attrsStrict reads it:
// a quote in a name is part of the name, and anything in a value is the
// value's. It neither records the attributes nor counts what they hold.
// Where attrsStrict finds an error, tagEnd hands it the tag, which says
// what is wrong. No namespace is declared: what a skipped element
// declares is in scope only inside it.
func (s *Scanner) tagEnd(b []byte, i int) (int, bool, scanStatus) {
	start := i
	for {
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, needMore
		}
		switch b[i] {
		case '>':
			return i + 1, false, emitted
		case '/':
			if i+1 == len(b) {
				return i, false, needMore
			}
			if b[i+1] == '>' {
				return i + 2, true, emitted
			}
			return s.tagError(b, start)
		case '<':
			return s.tagError(b, start)
		}
		// An attribute: name, '=', quoted value.
		name := i
		for i < len(b) && !attrNameStops[b[i]] {
			i++
		}
		if i == len(b) {
			return i, false, needMore
		}
		nameEnd := i
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, needMore
		}
		if b[i] != '=' || nameEnd == name {
			return s.tagError(b, start)
		}
		i++
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, needMore
		}
		quote := b[i]
		if quote != '"' && quote != '\'' {
			return s.tagError(b, start)
		}
		i++
		n := bytes.IndexByte(b[i:], quote)
		if n < 0 {
			return i, false, needMore
		}
		i += n + 1
	}
}

// tagError reads a start tag tagEnd found an error in with attrsStrict,
// from its first attribute, so that the error is what reading the tag
// gives.
func (s *Scanner) tagError(b []byte, i int) (int, bool, scanStatus) {
	i, selfClose, _, st := s.attrsStrict(b, i)
	return i, selfClose, st
}

// attrNameStops are the bytes that end an attribute's name in
// attrsStrict: attrNameEnds less ':' and the bytes beyond ASCII, which
// are part of a name.
var attrNameStops = func() (a [256]bool) {
	for c := range 0x80 {
		a[c] = attrNameEnds[c] && c != ':'
	}
	return
}()

// attrsStrict reads the attributes of a start tag from b[i:], up to and
// including the tag's end, as well-formed XML has them: any error ends the
// scan. It returns where the tag ends, whether it is an empty-element tag,
// whether an attribute may declare a namespace, and emitted, or what to
// do instead. It is go-fast-ooxml's loop, in a function of its own so
// that it keeps its variables in registers; measured, it is slower in
// startTag, and slower merged with attrsLenient.
func (s *Scanner) attrsStrict(b []byte, i int) (int, bool, bool, scanStatus) {
	declares := false
	for {
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		switch b[i] {
		case '>':
			return i + 1, false, declares, emitted
		case '/':
			if i+1 == len(b) {
				return i, false, false, needMore
			}
			if b[i+1] != '>' {
				s.syntax("stray / in a tag")
				return i, false, false, failed
			}
			return i + 2, true, declares, emitted
		case '<':
			s.syntax("tag is not closed")
			return i, false, false, failed
		}
		// An attribute: name, '=', quoted value.
		start, acolon := i, -1
		for ; i < len(b); i++ {
			if k := attrNameClass[b[i]]; k != nameChar {
				if k == nameEnd {
					break
				}
				switch k {
				case nameColon:
					if acolon < 0 {
						acolon = i - start
						s.prefixed = true
					} else {
						s.badAttrQName(start) // a second colon
					}
				case nameHigh:
					s.namesHigh = true // to be checked for UTF-8
				default:
					s.badAttrName(start)
				}
			}
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		nameEnd := i
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		if b[i] != '=' || nameEnd == start {
			s.syntax("attribute without a value")
			return i, false, false, failed
		}
		i++
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		quote := b[i]
		if quote != '"' && quote != '\'' {
			s.syntax("attribute value is not quoted")
			return i, false, false, failed
		}
		i++
		// Most values are a few bytes long: look by hand first, and only
		// call out for the long ones.
		n, limit := 0, min(len(b)-i, 24)
		for n < limit && b[i+n] != quote {
			n++
		}
		if n == limit {
			m := bytes.IndexByte(b[i+n:], quote)
			if m < 0 {
				return i, false, false, needMore
			}
			n += m
		}
		if len(s.attrs) >= s.maxAttrs {
			s.attrCut()
			if isDeclaration(b[start:nameEnd]) {
				s.lateDecl(start, nameEnd, acolon, i, i+n)
				declares = true
			}
		} else {
			if f := attrFirst[b[start]]; f != 0 {
				if f == firstX {
					declares = declares || nameEnd-start >= 5
				} else {
					s.badAttrName(start)
				}
			}
			s.attrs = append(s.attrs, attr{int32(start), int32(nameEnd), int32(acolon), int32(i), int32(i + n)})
		}
		i += n + 1
		if i < len(b) && notAfterValue[b[i]] {
			s.attrSpace()
		}
	}
}

// attrsLenient reads the attributes of a start tag from b[i:], up to and
// including the tag's end, for Options.Recover: it reads on through damaged
// attributes, counting each repair. It returns where the tag ends, whether
// it is an empty-element tag, whether an attribute may declare a
// namespace, and emitted, or what to do instead.
func (s *Scanner) attrsLenient(b []byte, i int) (int, bool, bool, scanStatus) {
	selfClose, declares := false, false
	repairs, cut := 0, 0
	prevEnd := -1 // where the last quoted value ended
	for {
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		c := b[i]
		if c == '>' {
			i++
			break
		}
		if c == '<' {
			// A tag that never closed: it ends where the next begins.
			repairs++
			break
		}
		if c == '/' {
			if i+1 == len(b) {
				return i, false, false, needMore
			}
			if b[i+1] == '>' {
				selfClose = true
				i += 2
				break
			}
			repairs++
			i++
			continue
		}
		// An attribute: name, '=', quoted value.
		start, acolon := i, -1
		for ; i < len(b); i++ {
			if k := attrNameClass[b[i]]; k != nameChar {
				if k == nameEnd {
					break
				}
				switch k {
				case nameColon:
					if acolon < 0 {
						acolon = i - start
						s.prefixed = true
					} else {
						s.badAttrQName(start) // a second colon
					}
				case nameHigh:
					s.namesHigh = true // to be checked for UTF-8
				}
			}
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		nameEnd := i
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		if b[i] != '=' {
			repairs++
			continue
		}
		i++
		for i < len(b) && isSpace(b[i]) {
			i++
		}
		if i == len(b) {
			return i, false, false, needMore
		}
		var vs, ve int
		if quote := b[i]; quote == '"' || quote == '\'' {
			i++
			// Most values are a few bytes long: look by hand first, and
			// only call out for the long ones.
			n, limit := 0, min(len(b)-i, 24)
			for n < limit && b[i+n] != quote && b[i+n] != '<' {
				n++
			}
			if n == limit {
				m := bytes.IndexByte(b[i+n:], quote)
				if m < 0 {
					m = len(b) - i - n
				}
				if lt := bytes.IndexByte(b[i+n:i+n+m], '<'); lt >= 0 {
					m = lt
				} else if i+n+m == len(b) && !s.cleanEnd() {
					return i, false, false, needMore
				}
				n += m
			}
			if i+n < len(b) && b[i+n] == quote {
				vs, ve = i, i+n
				i += n + 1
			} else {
				// A value can hold no '<': the closing quote is
				// missing. The value ends at the first '>', which
				// ends the tag, or else where the next tag begins.
				repairs++
				if gt := bytes.IndexByte(b[i:i+n], '>'); gt >= 0 {
					n = gt
				}
				vs, ve = i, i+n
				i += n
				if i == len(b) {
					return i, false, false, needMore // at the end of the input: Next keeps it as text
				}
			}
		} else {
			repairs++ // a value without quotes runs to white space or '>'
			vs = i
			for i < len(b) && !isSpace(b[i]) && b[i] != '>' {
				i++
			}
			if i == len(b) {
				return i, false, false, needMore
			}
			ve = i
		}
		if nameEnd == start {
			repairs++
			continue
		}
		if start == prevEnd {
			s.attrSpace()
		}
		if asciiBad(b[start:nameEnd]) {
			s.badAttrName(start)
		}

		if b[ve] == '"' || b[ve] == '\'' {
			prevEnd = ve + 1
		}
		if len(s.attrs) >= s.maxAttrs {
			cut++
			if isDeclaration(b[start:nameEnd]) {
				s.lateDecl(start, nameEnd, acolon, vs, ve)
				declares = true
			}
			continue
		}
		if b[start] == 'x' && nameEnd-start >= 5 {
			declares = true
		}
		s.attrs = append(s.attrs, attr{int32(start), int32(nameEnd), int32(acolon), int32(vs), int32(ve)})
	}
	s.Stats.Repairs += repairs
	s.Stats.AttrsCut += cut
	return i, selfClose, declares, emitted
}

var xmlnsPrefix = []byte("xmlns")

// isDeclaration reports whether an attribute's name is that of a namespace
// declaration: "xmlns" or "xmlns:" and a prefix.
func isDeclaration(name []byte) bool {
	return bytes.HasPrefix(name, xmlnsPrefix) && (len(name) == 5 || name[5] == ':')
}

// lateDecl keeps a namespace declaration past MaxAttrs, to be bound by
// push. Not inlined: the loops over the attributes stay as short as they
// were.
//
//go:noinline
func (s *Scanner) lateDecl(name, nameEnd, colon, value, valueEnd int) {
	s.lateDecls = append(s.lateDecls, attr{int32(name), int32(nameEnd), int32(colon), int32(value), int32(valueEnd)})
}

// bindDecl binds prefix ("" for the default namespace) to uri, for a
// declaration of the tag push opens.
func (s *Scanner) bindDecl(prefix, uri []byte) {
	s.declFlaws(prefix, uri)
	if s.declare(prefix, uri) == SpaceUnknown && !uriRef(uri) {
		// A namespace name the reader names (Options.Spaces) is a URI
		// reference; another is looked at here.
		s.Stats.Malformed[RuleNamespace]++
	}
}

// push opens an element: it records the namespace declarations among the
// attributes just parsed, resolves the element's own namespace and puts
// the element on the stack. colon is the index of ':' in name, or -1.
// declares says an attribute name starts with "x" and is long enough to
// be "xmlns", the only way the tag can hold a namespace declaration.
func (s *Scanner) push(name []byte, colon int, declares bool) {
	full, fcolon := name, colon
	// The end tag of an element whose name breaks a rule of names or of
	// qualified names, or is longer than MaxNameKept, is looked at in
	// endTag, where its own name is counted (endName): fullLen is -1,
	// which no end tag matches in place, and its name as written is in
	// raws, as that of an element whose name is mended; a name not
	// mended is its kept bytes, not copied again. The usual tag pays no
	// test for it: badElem and badElemQName set namesHigh, and oddName
	// is set where a long name is cut and where elemQName counts.
	if s.namesHigh {
		s.oddName = s.highNames(s.tag, name) || s.tagc.live && (s.tagc.elem || s.tagc.elemQ)
		full, fcolon = s.fixNames(name, colon)
	}
	flen := int32(len(full))
	kept, long := full, false
	if len(kept) > MaxNameKept {
		// Cut where a character starts, as charset.CutUTF8 does, written
		// out: a call here costs every tag, cut or not.
		n := MaxNameKept
		for n > 0 && !utf8.RuneStart(kept[n]) {
			n--
		}
		kept = kept[:n]
		long = true
		if s.namesHigh {
			s.oddName = true
		} else {
			s.raws = append(s.raws, rawName{int32(len(s.names)), int32(n), int32(len(name))})
			flen = -1
		}
		s.Stats.NamesCut++
	}
	e := elem{
		nameStart: int32(len(s.names)),
		nameLen:   int32(len(kept)),
		fullLen:   flen,
		colon:     int32(fcolon),
		bindMark:  int32(len(s.binds)),
		bindBytes: int32(len(s.bindNames)),
	}
	for i := 0; declares && i < len(s.attrs); i++ {
		a := &s.attrs[i]
		aname := s.attrName(a)
		if len(aname) < 5 || aname[0] != 'x' || !bytes.HasPrefix(aname, xmlnsPrefix) {
			continue
		}
		var prefix []byte
		switch {
		case len(aname) == 5:
		case aname[5] == ':':
			prefix = aname[6:]
		default:
			continue // an ordinary attribute whose name starts with "xmlns"
		}
		s.bindDecl(prefix, s.attrValue(i))
	}
	for i := range s.lateDecls {
		// Past MaxAttrs, not given as attributes, but bound: a
		// declaration changes what the names around it mean.
		a := &s.lateDecls[i]
		var prefix []byte
		if aname := s.attrName(a); len(aname) > 5 {
			prefix = aname[6:]
		}
		s.bindDecl(prefix, s.decodeValue(s.tag[a.value:a.valueEnd]))
	}
	if int(e.bindMark) != len(s.binds) {
		s.gen++
	}

	// The prefix as written: declarations bind prefixes as written.
	var prefix []byte
	if colon >= 0 {
		prefix = name[:colon]
		// What follows the colon (what follows the name, if nothing) is
		// to start a name; else elemQName looks closer. The tag may end
		// with the name, where Recover ends it at a "<" that follows.
		if colon == 0 || colon+2 >= len(s.tag) || !asciiStarts[s.tag[colon+2]] {
			if s.elemQName(name, colon) {
				// Its end tag is looked at in endTag, as for RuleName:
				// the names of the tag are then to look at closer. Of a
				// tag all ASCII, none is mended (attrFix).
				s.oddName = true
				if !s.namesHigh {
					s.namesHigh, s.attrFix = true, s.attrFix[:0]
				}
			}
		}
	}
	// A child usually has its parent's prefix. If this tag declared
	// nothing, the parent's answer is the answer.
	if n := len(s.stack); n > 0 && int(e.bindMark) == len(s.binds) && s.stack[n-1].nameLen == s.stack[n-1].fullLen {
		p := &s.stack[n-1]
		var parentPrefix []byte
		if p.colon >= 0 {
			parentPrefix = s.names[p.nameStart : p.nameStart+p.colon]
		}
		if string(parentPrefix) == string(prefix) {
			e.bind, e.space = p.bind, p.space
			goto resolved
		}
	}
	e.bind = s.resolveBind(prefix, true)
	e.space = s.spaceOf(e.bind)
resolved:
	s.names = append(s.names, kept...)
	if s.namesHigh && len(name) > 0 {
		if len(full) != len(name) || &full[0] != &name[0] {
			// Mended: the name as written follows, for its end tag.
			raw := name[:min(len(name), MaxNameKept)]
			s.raws = append(s.raws, rawName{int32(len(s.names)), int32(len(raw)), int32(len(name))})
			s.names = append(s.names, raw...)
			e.fullLen = -1
		} else if s.oddName {
			s.raws = append(s.raws, rawName{e.nameStart, e.nameLen, int32(len(name))})
			e.fullLen = -1
		}
	}
	s.stack = append(s.stack, e)
	// The Start token has the whole name; only the End token has the
	// kept one. Measured, a flag and a local name cost the least here.
	q := s.names[e.nameStart : e.nameStart+e.nameLen]
	if long {
		q = wholeName(full)
	}
	s.qname, s.local = q, localOf(q, e.colon)
	s.bind, s.space = e.bind, e.space
}

// wholeName copies the whole name of an element longer than MaxNameKept
// for its Start token: a copy of its own, not the tag's bytes in the
// window, which the next read may move, so that a reader holding the
// name of an open element finds it unchanged, as it finds a kept name.
// Kept out of push, which every tag runs.
//
//go:noinline
func wholeName(full []byte) []byte { return bytes.Clone(full) }

// declare binds prefix ("" for the default namespace) to uri, until the
// element being opened, if any, closes, and returns the Space of uri.
func (s *Scanner) declare(prefix, uri []byte) Space {
	space := SpaceUnknown
	if len(uri) == 0 {
		space = NoSpace // xmlns="" undeclares the default namespace
	} else if v, ok := s.spaces[string(uri)]; ok {
		space = v
	}
	if len(s.bindNames)+len(prefix)+len(uri) > MaxBindingBytes {
		s.Stats.BindingsCut++
		return space
	}
	slot, known := s.slots[string(prefix)]
	if !known {
		if s.slots == nil {
			s.slots = map[string]int32{}
		}
		if n := len(s.freeSlots); n > 0 {
			slot = s.freeSlots[n-1]
			s.freeSlots = s.freeSlots[:n-1]
		} else {
			slot = int32(len(s.heads))
			s.heads = append(s.heads, -1)
		}
		s.slots[string(prefix)] = slot
	}
	start := int32(len(s.bindNames))
	s.bindNames = append(s.bindNames, prefix...)
	end := int32(len(s.bindNames))
	s.bindNames = append(s.bindNames, uri...)
	s.binds = append(s.binds, binding{start, end, int32(len(s.bindNames)), space, slot, s.heads[slot]})
	s.heads[slot] = int32(len(s.binds) - 1)
	s.gen++
	return space
}

// localOf returns the local part of a kept name; empty when the name was
// cut before its colon.
func localOf(qname []byte, colon int32) []byte {
	return qname[min(int(colon)+1, len(qname)):]
}

// resolveBind returns the binding of prefix. An element without a prefix
// takes the default namespace; an attribute without one has none.
func (s *Scanner) resolveBind(prefix []byte, element bool) int32 {
	if len(prefix) == 0 && !element {
		return bindNone
	}
	n := len(prefix)
	if n > knownBytes {
		if s.lastGen == s.gen && s.lastPrefix != nil && string(s.lastPrefix) == string(prefix) {
			return s.lastBind
		}
		b := s.lookupBind(prefix)
		s.lastPrefix, s.lastBind, s.lastGen = append(s.lastPrefix[:0], prefix...), b, s.gen
		return b
	}
	k := &s.known[0]
	if n > 0 {
		k = &s.known[(n+int(prefix[0])+int(prefix[n-1]))%knownPrefixes]
	}
	if k.gen == s.gen && int(k.n) == n+1 && string(k.prefix[:n]) == string(prefix) {
		return k.bind
	}
	b := s.lookupBind(prefix)
	k.gen, k.bind, k.n = s.gen, b, uint8(n+1)
	copy(k.prefix[:], prefix)
	return b
}

const (
	knownPrefixes = 8  // the prefixes resolveBind keeps the binding of
	knownBytes    = 16 // the longest prefix kept among them
)

// knownPrefix is a prefix resolved, its binding, and the generation of
// the bindings in scope then. n is the prefix's length plus one, zero for
// a place that holds none.
type knownPrefix struct {
	gen    uint64
	bind   int32
	n      uint8
	prefix [knownBytes]byte
}

// lookupBind is resolveBind without the last answer kept.
func (s *Scanner) lookupBind(prefix []byte) int32 {
	if len(s.binds) <= linearBindings {
		for i := len(s.binds) - 1; i >= 0; i-- {
			b := &s.binds[i]
			if string(s.bindNames[b.start:b.end]) == string(prefix) {
				return s.emptyIsNone(int32(i))
			}
		}
	} else if slot, ok := s.slots[string(prefix)]; ok && s.heads[slot] >= 0 {
		return s.emptyIsNone(s.heads[slot])
	}
	switch {
	case len(prefix) == 0:
		return bindNone
	case string(prefix) == "xml":
		return bindXML
	}
	return bindUndeclared
}

func (s *Scanner) emptyIsNone(i int32) int32 {
	if b := &s.binds[i]; b.uend == b.end {
		return bindNone
	}
	return i
}

// pop closes the innermost element and makes it the current token.
func (s *Scanner) pop() {
	e := s.stack[len(s.stack)-1]
	s.stack = s.stack[:len(s.stack)-1]
	if e.fullLen < 0 {
		s.raws = s.raws[:len(s.raws)-1]
	}
	s.qname = s.names[e.nameStart : e.nameStart+e.nameLen]
	s.local = localOf(s.qname, e.colon)
	s.bind, s.space = e.bind, e.space
	// The name stays readable until the next push: names are only
	// truncated here, and qname points below the new length.
	s.names = s.names[:e.nameStart]
	if int(e.bindMark) == len(s.binds) {
		return
	}
	if e.bind >= e.bindMark {
		// The element declared its own namespace, which goes out of
		// scope here: keep a copy for the End token.
		s.endURI = append(s.endURI[:0], s.uriOf(e.bind)...)
		s.endSpace = s.binds[e.bind].space
		s.bind = bindEnded
	}
	for i := len(s.binds) - 1; i >= int(e.bindMark); i-- {
		b := &s.binds[i]
		s.heads[b.slot] = b.prev // what this element shadowed is visible again
		if b.prev < 0 && len(s.slots) > maxSlotsKept {
			// The prefix is out of scope. A document that keeps
			// declaring new prefixes makes its slot free again, so the
			// table holds only the prefixes of the open elements; the
			// few a document uses throughout are kept, so they cost no
			// map entry each time.
			delete(s.slots, string(s.bindNames[b.start:b.end]))
			s.freeSlots = append(s.freeSlots, b.slot)
		}
	}
	s.binds = s.binds[:e.bindMark]
	s.bindNames = s.bindNames[:e.bindBytes]
	s.gen++
}

// Is reports whether the current Start or End token is the element with
// the given namespace and local name.
func (s *Scanner) Is(space Space, local string) bool {
	return s.space == space && string(s.local) == local
}

// localIs reports whether the local name of a is local: the length and
// the first byte before the rest, so that most attributes, which differ
// in one of them, are passed over without a call to compare the names.
func (s *Scanner) localIs(a *attr, local string) bool {
	l := a.name + a.colon + 1
	n := int(a.nameEnd - l)
	return n == len(local) && (n == 0 || s.tag[l] == local[0] && (n == 1 || string(s.tag[l+1:a.nameEnd]) == local[1:]))
}

func (s *Scanner) attrName(a *attr) []byte  { return s.tag[a.name:a.nameEnd] }
func (s *Scanner) attrLocal(a *attr) []byte { return s.tag[a.name+a.colon+1 : a.nameEnd] }
func (s *Scanner) attrPrefix(a *attr) []byte {
	if a.colon < 0 {
		return nil
	}
	return s.tag[a.name : a.name+a.colon]
}

// Attr returns the value of the attribute with the given namespace and
// local name on the current Start token. An attribute written without a
// prefix has namespace NoSpace. By default, an attribute of that local
// name whose prefix is not declared ends the scan with ErrSyntax, as
// reading such an attribute does with AttrURI, AttrAny, AttrAt and
// AttrURIAt; with Recover its namespace is SpaceUnknown. The value has references decoded, is
// valid UTF-8 as Text is, and is good until the next call to Next.
func (s *Scanner) Attr(space Space, local string) ([]byte, bool) {
	attrs := s.attrs
	for i := range attrs {
		a := &attrs[i]
		if !s.localIs(a, local) {
			continue
		}
		if a.colon < 0 {
			// No prefix, the usual case: no namespace, and nothing to
			// look up.
			if space != NoSpace {
				continue
			}
			return s.attrValue(i), true
		}
		b, ok := s.attrBind(a)
		if !ok {
			return nil, false
		}
		if s.spaceOf(b) != space {
			continue
		}
		return s.attrValue(i), true
	}
	return nil, false
}

// AttrURI returns the value of the attribute with the given namespace URI
// (empty for none) and local name on the current Start token.
func (s *Scanner) AttrURI(uri, local string) ([]byte, bool) {
	for i := range s.attrs {
		a := &s.attrs[i]
		if !s.localIs(a, local) {
			continue
		}
		if string(s.attrURI(a)) == uri {
			return s.attrValue(i), true
		}
	}
	return nil, false
}

// AttrAny returns the value of the first attribute with the given local
// name, whatever its namespace. It is for attributes that producers write
// both with and without a prefix.
func (s *Scanner) AttrAny(local string) ([]byte, bool) {
	for i := range s.attrs {
		a := &s.attrs[i]
		if s.localIs(a, local) {
			if a.colon >= 0 {
				if _, ok := s.attrBind(a); !ok {
					return nil, false
				}
			}
			return s.attrValue(i), true
		}
	}
	return nil, false
}

// NumAttr returns the number of attributes kept on the current Start
// token, namespace declarations included.
func (s *Scanner) NumAttr() int { return len(s.attrs) }

// AttrNameAt returns the qualified name of the i-th attribute of the
// current Start token as written in the source, prefix included. It is
// valid UTF-8 as Name is.
func (s *Scanner) AttrNameAt(i int) []byte {
	if s.namesHigh && i < len(s.attrFix) && s.attrFix[i] != nil {
		return s.attrFix[i]
	}
	return s.attrName(&s.attrs[i])
}

// fixedLocal returns the local name of the i-th attribute made valid
// UTF-8, or local when it is: for a start tag with a name beyond ASCII,
// out of line so that the usual case costs a test.
func (s *Scanner) fixedLocal(i int, local []byte) []byte {
	if i < len(s.attrFix) && s.attrFix[i] != nil {
		f := s.attrFix[i]
		return f[bytes.IndexByte(f, ':')+1:]
	}
	return local
}

// AttrAt returns the i-th attribute of the current Start token: its
// namespace, local name and decoded value. A namespace declaration's
// namespace is that of the prefix "xmlns" (SpaceUnknown), or NoSpace for
// the default namespace's.
func (s *Scanner) AttrAt(i int) (space Space, local, value []byte) {
	a := &s.attrs[i]
	local = s.attrLocal(a)
	if s.namesHigh {
		local = s.fixedLocal(i, local)
	}
	b, _ := s.attrBind(a)
	return s.spaceOf(b), local, s.attrValue(i)
}

// AttrURIAt returns the i-th attribute of the current Start token: its
// namespace URI (empty for none), local name and decoded value. A
// namespace declaration has the xmlns namespace.
func (s *Scanner) AttrURIAt(i int) (uri, local, value []byte) {
	a := &s.attrs[i]
	local = s.attrLocal(a)
	if s.namesHigh {
		local = s.fixedLocal(i, local)
	}
	return s.attrURI(a), local, s.attrValue(i)
}

func (s *Scanner) attrURI(a *attr) []byte {
	prefix := s.attrPrefix(a)
	switch {
	case a.colon < 0 && string(s.attrName(a)) == "xmlns":
		return xmlnsNamespace
	case a.colon >= 0 && string(prefix) == "xmlns":
		return xmlnsNamespace
	case a.colon >= 0:
		b, _ := s.attrBind(a)
		return s.uriOf(b)
	}
	return nil
}

var xmlnsNamespace = []byte(XMLNSNamespace)

// attrValue decodes an attribute's value, within the bounds: one value to
// Options.MaxValueBytes, all those read from one tag together to
// Options.MaxTokenBytes.
func (s *Scanner) attrValue(i int) []byte {
	a := &s.attrs[i]
	raw := s.tag[a.value:a.valueEnd]
	if len(raw) <= s.maxValue && !needsAttrDecode(raw) {
		return raw // the usual case: nothing to decode or cut
	}
	for _, r := range s.read {
		if int(r.i) == i {
			if r.raw {
				return raw[:r.n]
			}
			return s.attrBuf[r.at : r.at+r.n]
		}
	}
	start := len(s.attrBuf)
	v := s.decodeValue(raw)
	r := readValue{i: int32(i), at: int32(start), n: int32(len(v))}
	r.raw = len(v) == 0 || &v[0] == &raw[0]
	s.read = append(s.read, r)
	return v
}

// decodeValue returns the decoded form of a raw attribute value, cut to
// the bounds and counted when it passes them.
func (s *Scanner) decodeValue(raw []byte) []byte {
	if bytes.IndexByte(raw, '<') >= 0 {
		s.Stats.Malformed[RuleLessThanInValue]++
	}
	if bytes.IndexByte(raw, '&') < 0 && !hasAttrSpace(raw) {
		// Nothing to decode: bytes beyond ASCII, which must be UTF-8,
		// or '<'.
		v := raw
		s.valueChars(v)
		if !charset.ValidUTF8(v) {
			start := len(s.attrBuf)
			s.attrBuf = s.appendValid(s.attrBuf, v)
			v = s.attrBuf[start:]
		}
		if len(v) > s.maxValue {
			s.Stats.ValuesCut++
			v = charset.CutUTF8(v, s.maxValue)
		}
		return v
	}
	room := min(s.maxValue, max(s.maxToken-len(s.attrBuf), 0))
	start := len(s.attrBuf)
	s.valueEnd, s.valueFull = start+room, false
	s.attrBuf = s.decodeAttr(s.attrBuf, raw)
	v := s.attrBuf[start:]
	s.valueChars(v)
	if !charset.ValidUTF8(v) {
		s.fixValue = s.appendValid(s.fixValue[:0], v)
		s.attrBuf = append(s.attrBuf[:start], s.fixValue...)
		v = s.attrBuf[start:]
	}
	if s.valueFull || len(v) > room {
		s.Stats.ValuesCut++
		v = charset.CutUTF8(v, room)
		s.attrBuf = s.attrBuf[:start+len(v)]
	}
	// A value that needed decoding may leave attrBuf's backing array when
	// it grows; earlier values keep pointing at the old array, which stays
	// valid, so they are unaffected.
	return v
}

// needsAttrDecode reports whether a value holds '&', a byte below 0x20
// (tab, line feed and carriage return become spaces; the others, control
// characters, decodeValue counts), '<' (which a value may not hold:
// decodeValue counts it) or a byte beyond ASCII (UTF-8, to be checked),
// looking at eight bytes at a time. A value of printable ASCII other than
// '<' is used as it stands.
func needsAttrDecode(v []byte) bool {
	const ones, highs = 0x0101010101010101, 0x8080808080808080
	for len(v) >= 8 {
		x := binary.LittleEndian.Uint64(v)
		y := x ^ (0x26 * ones) // '&' becomes zero
		z := x ^ (0x3C * ones) // '<' becomes zero
		if ((y-ones)&^y|(z-ones)&^z|(x-0x20*ones)&^x|x)&highs != 0 {
			break
		}
		v = v[8:]
	}
	for _, c := range v {
		if attrStops[c] {
			return true
		}
	}
	return false
}

// attrStops marks the bytes of a value that needsAttrDecode looks for.
var attrStops = func() (t [256]bool) {
	for c := range 256 {
		t[c] = c == '&' || c == '<' || c < 0x20 || c >= 0x80
	}
	return
}()

// hasAttrSpace reports whether a value holds a tab, a line feed or a
// carriage return, which become spaces.
func hasAttrSpace(v []byte) bool {
	for _, c := range v {
		if c == '\t' || c == '\n' || c == '\r' {
			return true
		}
	}
	return false
}

// validText returns t, or, when t is not valid UTF-8, a copy in which
// each byte that is not part of a character is U+FFFD. For text (count),
// U+FFFE and U+FFFF are counted.
func (s *Scanner) validText(t []byte, count bool) []byte {
	if valid, bad := validChars(t); valid {
		if count {
			s.Stats.Malformed[RuleChar] += bad
		}
		return t
	}
	if count {
		s.nonchars(t)
		s.Stats.Malformed[RuleChar] += controls(t)
	}
	s.fixed = s.appendValid(s.fixed[:0], t)
	return s.fixed
}

// appendValid appends b to dst with each byte that is not part of a UTF-8
// character replaced by U+FFFD, and counts those bytes in
// Stats.InvalidUTF8.
func (s *Scanner) appendValid(dst, b []byte) []byte {
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if r == utf8.RuneError && n == 1 {
			dst = utf8.AppendRune(dst, utf8.RuneError)
			s.Stats.InvalidUTF8++
		} else {
			dst = append(dst, b[:n]...)
		}
		b = b[n:]
	}
	return dst
}

// mendName returns a copy of name with each byte that is not part of a
// UTF-8 character replaced by U+FFFD, and its local part (after the
// first ':'), adding the bytes replaced to *count when count is not nil.
// It is for names, which are rarely not ASCII and more rarely not valid:
// the copy is not kept for reuse, so a name handed out stays as it was.
func mendName(name []byte, count *int) (qname, local []byte) {
	n := 0
	q := make([]byte, 0, len(name)+8)
	for b := name; len(b) > 0; {
		r, m := utf8.DecodeRune(b)
		if r == utf8.RuneError && m == 1 {
			q = utf8.AppendRune(q, utf8.RuneError)
			n++
		} else {
			q = append(q, b[:m]...)
		}
		b = b[m:]
	}
	if count != nil {
		*count += n
	}
	return q, q[bytes.IndexByte(q, ':')+1:]
}

// fixNames makes the names of the start tag being read valid UTF-8, those
// that are not. It returns the element's name and the offset of its ':',
// mended: kept so, the element has it at its Start and its End, and
// endTag mends an end tag's name to match. Its attributes' names are kept
// in attrFix.
func (s *Scanner) fixNames(name []byte, colon int) ([]byte, int) {
	if !charset.ValidUTF8(name) {
		name, _ = mendName(name, &s.Stats.InvalidUTF8)
		colon = bytes.IndexByte(name, ':')
	}
	s.attrFix = s.attrFix[:0]
	for i := range s.attrs {
		var f []byte
		if an := s.attrName(&s.attrs[i]); !charset.ValidUTF8(an) {
			f, _ = mendName(an, &s.Stats.InvalidUTF8)
		}
		s.attrFix = append(s.attrFix, f)
	}
	return name, colon
}

// decodeAttr appends the decoded form of raw to buf. White space
// characters written literally become spaces, as XML requires for
// attribute values. Entities to expand are expanded here, as text.
func (s *Scanner) decodeAttr(buf, raw []byte) []byte {
	for i := 0; i < len(raw); {
		switch c := raw[i]; c {
		case '&':
			if len(buf) > s.valueEnd {
				// Past the bound: nothing more is expanded or kept.
				s.valueFull = true
				return buf
			}
			if name, n, ok := refName(raw[i:]); ok && predefined(name) == 0 && s.resolve != nil {
				switch repl, how := s.resolve(name); how {
				case Expand:
					buf = s.expandAttr(buf, raw[i:i+n], name, repl)
				case Insert:
					buf = append(buf, repl...)
				default:
					buf = append(buf, raw[i:i+n]...)
				}
				i += n
				continue
			}
			var n int
			buf, n, _ = s.reference(buf, raw[i:])
			i += n
		case '\r':
			// Line ends are normalized first, so CR LF is one line end
			// and becomes one space.
			buf = append(buf, ' ')
			i++
			if i < len(raw) && raw[i] == '\n' {
				i++
			}
		case '\t', '\n':
			buf = append(buf, ' ')
			i++
		default:
			buf = append(buf, c)
			i++
		}
	}
	return buf
}

// expandAttr appends the expansion of an entity reference in an
// attribute value, or the reference as written where a bound or
// recursion refuses it.
func (s *Scanner) expandAttr(buf, ref, name, repl []byte) []byte {
	for _, open := range s.attrNested {
		if bytes.Equal(open, name) {
			s.Stats.EntitiesRecursive++
			return append(buf, ref...)
		}
	}
	if len(s.attrNested)+len(s.frames) >= s.maxEntity || s.expLeft < int64(len(repl)) {
		s.Stats.EntitiesCut++
		s.expLeft = -1
		return append(buf, ref...)
	}
	s.expLeft -= int64(len(repl))
	s.Stats.Expanded += int64(len(repl))
	s.attrNested = append(s.attrNested, name)
	buf = s.decodeAttr(buf, repl)
	s.attrNested = s.attrNested[:len(s.attrNested)-1]
	return buf
}

// decodeText returns raw with references decoded and line ends
// normalized, and how much of raw it took: it stops before a reference
// whose replacement is read as markup.
func (s *Scanner) decodeText(raw []byte) ([]byte, int) {
	if len(raw) <= 32 {
		// Short text, the usual case in a spreadsheet: one look by hand
		// is cheaper than two calls. It also finds text that is ASCII,
		// which Next need not check for UTF-8.
		plain, marked, high := true, false, byte(0)
		for _, c := range raw {
			if k := textStops[c]; k != 0 {
				if k == textStop {
					plain = false
					break
				}
				marked = true // '>'
			}
			high |= c
		}
		if plain {
			s.ascii = high < 0x80
			if marked {
				if s.ascii {
					s.textMarks(raw) // validText looks at text beyond ASCII
				} else {
					s.textEnds(raw)
				}
			}
			return raw, len(raw)
		}
	}
	// "]]>" is counted here, in the text as written: in what validText
	// is given, references may stand for it.
	gt := bytes.IndexByte(raw, '>') >= 0
	if bytes.IndexByte(raw, '&') < 0 {
		if gt {
			s.textEnds(raw)
		}
		return s.normalizeLines(raw), len(raw)
	}
	buf := s.scratch[:0]
	i := 0
	for i < len(raw) {
		switch c := raw[i]; c {
		case '&':
			var n int
			var stop bool
			buf, n, stop = s.reference(buf, raw[i:])
			if stop {
				if gt {
					s.textEnds(raw[:i])
				}
				s.scratch = buf
				return buf, i
			}
			i += n
		case '\r':
			buf = append(buf, '\n')
			i++
			if i < len(raw) && raw[i] == '\n' {
				i++
			}
		default:
			// Copy the run up to the next special byte in one go.
			j := i + 1
			for j < len(raw) && raw[j] != '&' && raw[j] != '\r' {
				j++
			}
			buf = append(buf, raw[i:j]...)
			i = j
		}
	}
	if gt {
		s.textEnds(raw[:i])
	}
	s.scratch = buf
	return buf, i
}

// decodeLiteral returns raw with line ends normalized and nothing else
// decoded, for markup kept as text.
func (s *Scanner) decodeLiteral(raw []byte) []byte { return s.normalizeLines(raw) }

// normalizeLines turns CR LF and lone CR into LF, as XML requires.
func (s *Scanner) normalizeLines(raw []byte) []byte {
	if bytes.IndexByte(raw, '\r') < 0 {
		return raw
	}
	buf := s.scratch[:0]
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\r' {
			c = '\n'
			if i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
		}
		buf = append(buf, c)
	}
	s.scratch = buf
	return buf
}

// reference decodes the entity or character reference at the start of raw
// (raw[0] is '&'), appends the result to buf and returns how many bytes of
// raw it consumed. It reports stop, consuming nothing, for a reference
// whose replacement is read as markup. A reference that cannot be decoded
// is kept as written.
func (s *Scanner) reference(buf, raw []byte) ([]byte, int, bool) {
	if len(raw) >= 2 && raw[1] == '#' {
		// A character by its number, which may be written with any
		// number of zeros in front: the digits run to the semicolon.
		i, base := 2, rune(10)
		if i < len(raw) && (raw[i] == 'x' || raw[i] == 'X') {
			base, i = 16, i+1
		}
		first := i
		var r rune
	digits:
		for ; i < len(raw); i++ {
			var d rune
			switch c := raw[i]; {
			case c >= '0' && c <= '9':
				d = rune(c - '0')
			case base == 16 && c >= 'a' && c <= 'f':
				d = rune(c-'a') + 10
			case base == 16 && c >= 'A' && c <= 'F':
				d = rune(c-'A') + 10
			default:
				break digits
			}
			if r = r*base + d; r > utf8.MaxRune {
				r = utf8.MaxRune + 1
			}
		}
		if i == first || i == len(raw) || raw[i] != ';' {
			if i < len(raw) || !s.cutByError(raw) {
				s.Stats.Repairs++
			}
			if i < len(raw) || !s.endsInput(raw) {
				// Not a reference the end of the input cuts short, which
				// more digits and a ';' could complete.
				s.Stats.Malformed[RuleCharRef]++
			}
			return append(buf, '&'), 1, false
		}
		if r == 0 || r > utf8.MaxRune || (r >= 0xD800 && r <= 0xDFFF) {
			// Not a character XML allows anywhere.
			s.Stats.Repairs++
			s.Stats.CharRefsReplaced++
			r = utf8.RuneError
		}
		// A reference to another control character gives the character;
		// the text conventions are applied where text is made.
		return utf8.AppendRune(buf, r), i + 1, false
	}
	name, n, ok := refName(raw)
	if !ok {
		if !refOpen(raw) || !s.cutByError(raw) {
			s.Stats.Repairs++
		}
		if !refOpen(raw) || !s.endsInput(raw) {
			s.Stats.Malformed[RuleAmpersand]++
		}
		return append(buf, '&'), 1, false
	}
	if c := predefined(name); c != 0 {
		return append(buf, c), n, false
	}
	if s.resolve == nil {
		s.Stats.Repairs++
		s.Stats.Malformed[RuleEntity]++
		return append(buf, raw[:n]...), n, false
	}
	// The reference is read by entityRef, as a token of its own.
	return buf, 0, true
}

// Skip reads past the end of the element whose Start token is current. It
// reports false if the input ended first.
//
// It reads no more than the structure: the start and end tags, as deep as
// they nest, and the comments, processing instructions and CDATA sections
// that could hide one. The text inside is passed over without being
// decoded or checked, and the attributes by their syntax alone (a name,
// '=', a quoted value), their values not decoded: Stats counts nothing in
// them (an unknown reference, a byte that is not UTF-8, an attribute or
// value cut, an element nested past MaxDepth, which is no error here
// without FlattenDeep too, a tag or processing instruction past
// MaxTokenBytes), and an error in the text or in a value
// is not found, where an error in a tag's syntax is; nor is a prefix not
// declared, since the declarations inside are not read. The rest of the
// scan is as if the element had been read token by token. With Recover or
// Resolve, where what is inside can change the structure, Skip reads it
// token by token, and counts what it reads, but for the cuts of the
// bounds (Stats.Cuts): nothing inside is given, so a bound cuts nothing
// the caller is given. Interrupt is asked as Next asks it, the tokens
// Skip reads counted with the constructs.
func (s *Scanner) Skip() bool {
	depth := s.Depth()
	s.skipping = !s.recover && s.resolve == nil
	s.inSkip = true
	st := s.Stats
	defer func() {
		if s.skipping {
			// Nothing inside is counted: what is read of it is its
			// structure.
			s.Stats = st
		} else {
			cur, was := s.Stats.cutCounts(), st.cutCounts()
			for i := range cur {
				*cur[i] = *was[i]
			}
		}
		s.skipping, s.inSkip = false, false
	}()
	for s.Depth() >= depth {
		if !s.askNow() || s.Next() == EOF {
			return false
		}
	}
	return true
}

// askNow counts a token read by Skip or AppendText, which make tokens the
// caller does not see, and every 1,024 constructs (with those Next passes
// over) asks Options.Interrupt whether to stop. It reports false, the scan
// ended, if it says so.
func (s *Scanner) askNow() bool {
	if s.skips++; s.skips&1023 == 0 && s.interrupt != nil {
		if err := s.interrupt(); err != nil {
			s.fail(err)
			return false
		}
	}
	return true
}

// AppendText reads to the end of the element whose Start token is current
// and appends all character data inside it, at any depth, to dst.
func (s *Scanner) AppendText(dst []byte) []byte {
	depth := s.Depth()
	for s.Depth() >= depth {
		if !s.askNow() {
			return dst
		}
		switch s.Next() {
		case Text:
			dst = append(dst, s.text...)
		case EOF:
			return dst
		}
	}
	return dst
}
