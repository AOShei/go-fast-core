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
// (EntitiesCut), and elements nested deeper than MaxDepth read as part of
// their ancestor (Flattened). Repairs and replaced characters are not
// cuts.
//
// A reader reports a non-zero count with the shared code limit.exceeded
// at severity error, as every cut a bound makes is reported (core README,
// Bounded input), with CutMessage as its message.
func (st *Stats) Cuts() int {
	return st.AttrsCut + st.ValuesCut + st.NamesCut + st.BindingsCut + st.EntitiesCut + st.Flattened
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
	// too.
	RuleAmpersand
	// RuleCharRef: a character reference without its digits or its
	// ";", kept as written, in text or in an attribute value that is
	// read. Counted in Stats.Repairs too.
	RuleCharRef
	// RuleEntity: a reference to an entity that is not declared
	// (well-formedness constraint "Entity Declared"), kept as written:
	// one of a name other than the five predefined ones when
	// Options.Resolve is nil, in text or in an attribute value that is
	// read. Counted in Stats.Repairs too. Where Resolve is set, it
	// decides, and nothing is counted here.
	RuleEntity
	// RuleNonCharacter: U+FFFE or U+FFFF, which XML does not allow
	// ("Char"), written as it is or by a character reference ("Legal
	// Character"), kept: in text, in an attribute value that is read, in
	// a comment or a processing instruction. Counted once for each
	// character. A reference to U+0000, to a surrogate or past U+10FFFF
	// is read as U+FFFD and counted in CharRefsReplaced instead. The
	// control characters XML does not allow (all below U+0020 but tab,
	// line feed and carriage return) are kept and not counted: the text
	// conventions remove them from extracted text, and a library that
	// does says so (text.control_characters_removed).
	RuleNonCharacter
	// RuleAttrSpace: an attribute that follows the value of the one
	// before with no white space between them.
	RuleAttrSpace
	// RuleName: a name that holds a character a name may not hold, or
	// starts with one a name may not start with ("Name"): an element's,
	// an attribute's (of those kept, MaxAttrs), or a processing
	// instruction's target, or a processing instruction with no target.
	// Counted once for each name.
	RuleName
	// RuleComment: a comment that holds "--", or whose text ends with
	// "-". Counted once for each comment.
	RuleComment
	// RuleEndTag: an end tag that holds more than its name and white
	// space.
	RuleEndTag
	// RuleTextOutside: text other than white space (its references
	// read), a CDATA section or a reference before or after the root
	// element. Text is counted once for each run of it between two
	// pieces of markup, a CDATA section once for each section.
	RuleTextOutside
	// RuleSecondRoot: an element after the root element has ended,
	// counted for each.
	RuleSecondRoot
	// RuleNoRoot: an input read to its end without any element.
	RuleNoRoot
	// RuleDeclaration: a processing instruction whose target is "xml"
	// in any case (an XML declaration, a name XML reserves) anywhere but
	// at the very start of the input.
	RuleDeclaration
	// RuleDoctype: a document type declaration not written "<!DOCTYPE"
	// in capitals, or, with Options.Markup, one after the root element
	// has begun or after another (without Markup those end the scan with
	// ErrDTD).
	RuleDoctype

	// NumRules is the number of rules Malformed counts.
	NumRules
)

// Malformed counts, for each Rule, the places where the input breaks it
// and the scanner reads past it, keeping what is written. Nothing inside
// an element that Scanner.Skip passes over without reading it is counted,
// nor an attribute value that is not read, nor the name of an attribute
// past MaxAttrs. Some rules are not counted: README.md, XML scanner,
// lists them.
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
	RuleLessThanInValue: {`attribute value holding "<"`, `attribute values holding "<"`},
	RuleAmpersand:       {`"&" that starts no reference`, `"&" that start no reference`},
	RuleCharRef:         {`character reference without its digits or ";"`, `character references without their digits or ";"`},
	RuleEntity:          {"reference to an entity that is not declared", "references to entities that are not declared"},
	RuleNonCharacter:    {"noncharacter U+FFFE or U+FFFF, which XML does not allow", "noncharacters U+FFFE or U+FFFF, which XML does not allow"},
	RuleAttrSpace:       {"attribute with no white space before it", "attributes with no white space before them"},
	RuleName:            {"name holding a character names may not hold", "names holding characters names may not hold"},
	RuleComment:         {`comment holding "--"`, `comments holding "--"`},
	RuleEndTag:          {"end tag holding more than its name", "end tags holding more than their names"},
	RuleTextOutside:     {"piece of text outside the root element", "pieces of text outside the root element"},
	RuleSecondRoot:      {"element after the root element", "elements after the root element"},
	RuleNoRoot:          {"XML stream with no element", "XML streams with no element"},
	RuleDeclaration:     {`XML declaration ("<?xml") not at the start`, `XML declarations ("<?xml") not at the start`},
	RuleDoctype:         {`document type declaration out of place or not written "<!DOCTYPE"`, `document type declarations out of place or not written "<!DOCTYPE"`},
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
