package xmlscan

import (
	"slices"
	"strconv"
	"strings"
)

// Cuts returns how many times a bound of the scanner cut or left out
// something of the input: attributes past MaxAttrs (AttrsCut), attribute
// values cut (ValuesCut), element names kept in part for their End tokens
// (NamesCut), namespace declarations not read (BindingsCut), references
// kept as written because expanding them would pass a bound
// (EntitiesCut), elements nested deeper than MaxDepth read as part of
// their ancestor (Flattened) or given as tokens with their end tags not
// matched (DeepNamed), namespace declarations of such elements not read
// (DeepBindings), and constructs longer than MaxTokenBytes:
// document type declarations (DoctypesCut), tags (TagsCut) and processing
// instructions (PIsCut) cut there, and references kept as written
// (RefsCut). Repairs and replaced characters are not cuts.
//
// A reader reports a non-zero count with the shared code limit.exceeded
// at severity error, as every cut a bound makes is reported (core README,
// Bounded input), with CutMessage as its message.
func (st *Stats) Cuts() int {
	return st.AttrsCut + st.ValuesCut + st.NamesCut + st.BindingsCut + st.EntitiesCut + st.Flattened + st.DeepNamed + st.DeepBindings +
		st.DoctypesCut + st.TagsCut + st.PIsCut + st.RefsCut
}

// cutCounts lists the counts Cuts adds up.
func (st *Stats) cutCounts() [12]*int {
	return [12]*int{&st.AttrsCut, &st.ValuesCut, &st.NamesCut, &st.BindingsCut, &st.EntitiesCut, &st.Flattened, &st.DeepNamed, &st.DeepBindings,
		&st.DoctypesCut, &st.TagsCut, &st.PIsCut, &st.RefsCut}
}

// AddCuts adds each of o's counts that Cuts adds up to st's: what the
// bounds of several scanners cut, summed. A reader that gathers the cuts
// of its scanners uses it (or MostCuts) rather than copying the counts one
// by one, so that a count a later version adds is gathered too. The other
// counts of st are left as they are.
func (st *Stats) AddCuts(o *Stats) {
	a, b := st.cutCounts(), o.cutCounts()
	for i := range a {
		*a[i] += *b[i]
	}
}

// MostCuts keeps, for each count Cuts adds up, the larger of st's and o's:
// for a stream read more than once, what its readings cut counted once.
// The other counts of st are left as they are.
func (st *Stats) MostCuts(o *Stats) {
	a, b := st.cutCounts(), o.cutCounts()
	for i := range a {
		*a[i] = max(*a[i], *b[i])
	}
}

// CutMessage describes the cuts Cuts counts, each with its number, in a
// fixed order, as the message of a limit.exceeded warning: "bounds of the
// XML scanner reached: 3 attributes past the most kept of one tag not
// read, 1 attribute value cut". It is "" when there is none.
func (st *Stats) CutMessage() string {
	var b strings.Builder
	add := func(n int, one, many string) {
		if n <= 0 {
			return
		}
		if b.Len() == 0 {
			b.WriteString("bounds of the XML scanner reached: ")
		} else {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Itoa(n))
		b.WriteByte(' ')
		if n == 1 {
			b.WriteString(one)
		} else {
			b.WriteString(many)
		}
	}
	add(st.AttrsCut, "attribute past the most kept of one tag not read", "attributes past the most kept of one tag not read")
	add(st.ValuesCut, "attribute value cut", "attribute values cut")
	add(st.NamesCut, "element name kept in part for its end tag", "element names kept in part for their end tags")
	add(st.BindingsCut, "namespace declaration not read", "namespace declarations not read")
	add(st.EntitiesCut, "entity reference kept as written, not expanded", "entity references kept as written, not expanded")
	add(st.Flattened, "element nested too deep read as part of its ancestor", "elements nested too deep read as part of their ancestor")
	add(st.DeepNamed, "element nested too deep read without its end tag matched to its start tag", "elements nested too deep read without their end tags matched to their start tags")
	add(st.DeepBindings, "namespace declaration of an element nested too deep not read", "namespace declarations of elements nested too deep not read")
	add(st.DoctypesCut, "document type declaration cut to the token limit", "document type declarations cut to the token limit")
	add(st.TagsCut, "tag longer than the token limit cut", "tags longer than the token limit cut")
	add(st.PIsCut, "processing instruction cut to the token limit", "processing instructions cut to the token limit")
	add(st.RefsCut, "reference longer than the token limit kept as written", "references longer than the token limit kept as written")
	return b.String()
}

// Rule is a rule of XML 1.0 that the scanner reads past, keeping what the
// input holds, where the input breaks it: Stats.Malformed counts the
// places that break each. The rules the scanner does not read past end
// the scan with ErrSyntax (or, with Options.Recover, are repairs, counted
// in Stats.Repairs).
type Rule uint8

const (
	// RuleLessThanInValue: an attribute value holds "<" (well-formedness
	// constraint "No < in Attribute Values"). Without Options.Recover the
	// value is read as written, "<" and all; Recover ends the value
	// there and counts a repair instead. Counted once for each value that
	// is read (Attr and the others, or a namespace declaration).
	RuleLessThanInValue Rule = iota
	// RuleAmpersand: a "&" that starts no reference, kept as written, in
	// text or in an attribute value that is read. Counted in Stats.Repairs
	// too. One the end of the input cuts short ("&amp" at the end) is not
	// counted here (Malformed).
	RuleAmpersand
	// RuleCharRef: a character reference without its digits or its
	// ";", kept as written, in text or in an attribute value that is
	// read. Counted in Stats.Repairs too. One the end of the input cuts
	// short ("&#23" at the end) is not counted here (Malformed).
	RuleCharRef
	// RuleEntity: a reference to an entity that is not declared
	// (well-formedness constraint "Entity Declared"), kept as written:
	// one of a name other than the five predefined ones when
	// Options.Resolve is nil, in text or in an attribute value that is
	// read. Counted in Stats.Repairs too. Where Resolve is set, it
	// decides, and nothing is counted here.
	RuleEntity
	// RuleChar: a character XML does not allow ("Char"): a control
	// character (below U+0020, but tab, line feed and carriage return),
	// U+FFFE or U+FFFF, written as it is or by a character reference
	// ("Legal Character"), kept: in text, in an attribute value that is
	// read, in a comment, a processing instruction or a document type
	// declaration. Counted once for each character. A reference to U+0000, to a surrogate or past
	// U+10FFFF is read as U+FFFD and counted in CharRefsReplaced instead.
	// The text conventions remove control characters from extracted
	// text, and a library that does says so as well
	// (text.control_characters_removed).
	RuleChar
	// RuleAttrSpace: an attribute that follows the value of the one
	// before with no white space between them.
	RuleAttrSpace
	// RuleName: a name that holds a character a name may not hold, or
	// starts with one a name may not start with ("Name"): an element's,
	// in its start tag and in its end tag, an attribute's (of those kept,
	// MaxAttrs), or a processing instruction's target, or a processing
	// instruction with no target. Counted once for each name, of a start
	// tag and of an end tag each.
	RuleName
	// RuleDuplicateAttr: an attribute given twice in one start tag
	// ("Unique Att Spec"): by the same name, or, with two prefixes bound
	// to the same namespace, by the same namespace and local name
	// (Namespaces in XML, "Attributes Unique"). Both are kept, Attr finds
	// the first and AttrAt gives each. Counted once for each attribute
	// that repeats one before it, among those kept (MaxAttrs).
	RuleDuplicateAttr
	// RuleQName: a name that Namespaces in XML does not allow: an
	// element's name, in its start tag and in its end tag, or an
	// attribute's name with two colons, with nothing
	// before or after its colon, or whose part after it does not start
	// with a character a name may start with ("QName"); a colon in a
	// processing instruction's target, or in the name of an entity or a
	// notation a document type declaration declares ("No colons").
	// Counted once for each name, of a start tag and of an end tag each;
	// the name is read as written.
	RuleQName
	// RuleNamespace: a prefix or a namespace declaration that Namespaces
	// in XML does not allow, read past: a prefix not declared ("Prefix
	// Declared") of an attribute, counted as its tag is read (reading
	// its value then ends the scan with ErrSyntax, without
	// Options.Recover), or, with Options.Recover, of an element (without
	// it, ErrSyntax); a declaration that undeclares a prefix
	// (xmlns:p="", "No Prefix Undeclaring"), declares the prefix xmlns,
	// binds the prefix xml to another namespace or another prefix or the
	// default namespace to the namespace of xml or of xmlns ("Reserved
	// Prefixes and Namespace Names"); a namespace name that is not a URI
	// reference by the grammar of RFC 3986 (one Options.Spaces names is
	// taken to be one). Counted once for each.
	RuleNamespace
	// RuleComment: a comment that holds "--", or whose text ends with
	// "-". Counted once for each comment. Of a comment the end of the
	// input cuts short, the one or two "-" it ends with are not looked at:
	// they may start its "-->".
	RuleComment
	// RuleCDATAEnd: "]]>" in text, which XML does not allow outside a
	// CDATA section ("CharData"), read as text. Counted once for each,
	// in text as written ("]]&gt;" is allowed), wherever the text is cut
	// into tokens.
	RuleCDATAEnd
	// RuleEndTag: an end tag that holds more than its name and white
	// space.
	RuleEndTag
	// RuleTextOutside: text other than white space (its references
	// read), a CDATA section or a reference before or after the root
	// element. Text is counted once for each run of it between two
	// pieces of markup, a CDATA section once for each section. Markup
	// the end of the input cuts short, kept as text, is not counted.
	RuleTextOutside
	// RuleSecondRoot: an element after the root element has ended,
	// counted for each.
	RuleSecondRoot
	// RuleNoRoot: an input read to its end without any element: to a
	// clean end, not where a reader's error ended it (Err says so).
	RuleNoRoot
	// RuleDeclaration: a processing instruction whose target is "xml"
	// in any case (an XML declaration, a name XML reserves) anywhere but
	// at the very start of the input.
	RuleDeclaration
	// RuleDoctype: a document type declaration not written "<!DOCTYPE"
	// in capitals, or one after the root element has begun or after
	// another, passed over (without Options.Markup) or a token (with
	// it).
	RuleDoctype
	// RuleDeclarationSyntax: an XML declaration at the start of the input
	// not written as XML writes one ("XMLDecl"): a version "1." and
	// digits, then perhaps an encoding name and a standalone "yes" or
	// "no", in that order, each after white space, in quotes. Not what it
	// says: an encoding it names is read as the encoding (or not, as
	// Options says). Counted once for the declaration.
	RuleDeclarationSyntax
	// RuleEncoding: an XML declaration that names an encoding the input
	// is not in ("Encoding Declaration"), as its byte order mark or its
	// bytes show: another than UTF-8 after the byte order mark of UTF-8
	// (read in the encoding named, as before), another than UTF-16 in
	// input that is UTF-16 by its mark or its first bytes (read as
	// UTF-16), or UTF-16 in input that reads as ASCII (read as such).
	// Counted once for the declaration. An encoding no mark or byte
	// contradicts is taken as named; with Options.Decoded, the input was
	// decoded before the scanner, which does not look at it.
	RuleEncoding
	// RuleDoctypeSyntax: a document type declaration not written as XML
	// writes one ("doctypedecl"): a name, perhaps an external identifier,
	// perhaps an internal subset whose markup declarations, comments,
	// processing instructions and parameter-entity references are each
	// written as XML writes them, with no parameter-entity reference
	// inside a declaration ("PEs in Internal Subset"). Not what the
	// declarations mean: nothing is fetched or declared. Counted once
	// for the declaration; one the scanner repairs, its end not found
	// where it should be, is counted in Repairs instead, and one cut to
	// MaxTokenBytes (Stats.DoctypesCut) is not looked at.
	RuleDoctypeSyntax

	// NumRules is the number of rules Malformed counts.
	NumRules
)

// Malformed counts, for each Rule, the places where the input breaks it
// and the scanner reads past it, keeping what is written. Nothing inside
// an element that Scanner.Skip passes over without reading it is counted,
// nor an attribute value that is not read, nor the name of an attribute
// past MaxAttrs. Some rules are not counted: README.md, XML scanner,
// lists them. A place is counted only where the bytes read show the rule
// broken, whatever bytes would follow them: what the end of the input
// cuts short is not counted (README.md, "At the end of the input"), so
// XML that breaks no rule, cut anywhere by a limit, counts none.
type Malformed [NumRules]int

// Total returns the places counted, of every rule.
func (m *Malformed) Total() int {
	n := 0
	for _, c := range m {
		n += c
	}
	return n
}

// Add adds the counts of o to m.
func (m *Malformed) Add(o *Malformed) {
	for i := range m {
		m[i] += o[i]
	}
}

// Most sets each count of m to the larger of it and o's: for one input
// read twice, counted once.
func (m *Malformed) Most(o *Malformed) {
	for i := range m {
		m[i] = max(m[i], o[i])
	}
}

// ruleNames words each rule's places for Message: one place, and any
// other number.
var ruleNames = [NumRules][2]string{
	RuleLessThanInValue:   {`attribute value holding "<"`, `attribute values holding "<"`},
	RuleAmpersand:         {`"&" that starts no reference`, `"&" that start no reference`},
	RuleCharRef:           {`character reference without its digits or ";"`, `character references without their digits or ";"`},
	RuleEntity:            {"reference to an entity that is not declared", "references to entities that are not declared"},
	RuleChar:              {"character XML does not allow (a control character, U+FFFE or U+FFFF)", "characters XML does not allow (control characters, U+FFFE or U+FFFF)"},
	RuleAttrSpace:         {"attribute with no white space before it", "attributes with no white space before them"},
	RuleName:              {"name holding a character names may not hold", "names holding characters names may not hold"},
	RuleDuplicateAttr:     {"attribute given twice in one tag", "attributes given twice in one tag"},
	RuleQName:             {"name with a colon out of place", "names with a colon out of place"},
	RuleNamespace:         {"prefix not declared or namespace declaration not allowed", "prefixes not declared or namespace declarations not allowed"},
	RuleComment:           {`comment holding "--"`, `comments holding "--"`},
	RuleCDATAEnd:          {`"]]>" in text`, `"]]>" in text`},
	RuleEndTag:            {"end tag holding more than its name", "end tags holding more than their names"},
	RuleTextOutside:       {"piece of text outside the root element", "pieces of text outside the root element"},
	RuleSecondRoot:        {"element after the root element", "elements after the root element"},
	RuleNoRoot:            {"XML stream with no element", "XML streams with no element"},
	RuleDeclaration:       {`XML declaration ("<?xml") not at the start`, `XML declarations ("<?xml") not at the start`},
	RuleDoctype:           {`document type declaration out of place or not written "<!DOCTYPE"`, `document type declarations out of place or not written "<!DOCTYPE"`},
	RuleDeclarationSyntax: {"XML declaration not written as one must be", "XML declarations not written as one must be"},
	RuleEncoding:          {"XML declaration naming an encoding the input is not in", "XML declarations naming an encoding the input is not in"},
	RuleDoctypeSyntax:     {"document type declaration not written as one must be", "document type declarations not written as one must be"},
}

// Message describes the places m counts, as the message of the
// input.repaired warning a reader raises for them (severity warning),
// worded the same in every library: how many places there are, that
// what they hold was read as written, and each rule with its number, the
// most numerous first and rules of the same number in the order of their
// names: `3 places break the rules of XML, read as written: 2 attribute
// values holding "<", 1 "&" that starts no reference`. It is "" when
// there is none.
func (m *Malformed) Message() string {
	total := m.Total()
	if total <= 0 {
		return ""
	}
	order := make([]Rule, 0, NumRules)
	for r := range NumRules {
		if m[r] > 0 {
			order = append(order, r)
		}
	}
	slices.SortFunc(order, func(a, b Rule) int {
		if m[a] != m[b] {
			return m[b] - m[a]
		}
		return strings.Compare(ruleNames[a][0], ruleNames[b][0])
	})
	var b strings.Builder
	b.WriteString(strconv.Itoa(total))
	if total == 1 {
		b.WriteString(" place breaks the rules of XML, read as written: ")
	} else {
		b.WriteString(" places break the rules of XML, read as written: ")
	}
	for i, r := range order {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Itoa(m[r]))
		b.WriteByte(' ')
		if m[r] == 1 {
			b.WriteString(ruleNames[r][0])
		} else {
			b.WriteString(ruleNames[r][1])
		}
	}
	return b.String()
}
