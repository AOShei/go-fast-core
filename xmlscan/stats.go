package xmlscan

import (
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
