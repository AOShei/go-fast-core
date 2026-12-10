package xmlscan

import "strconv"

// A reader that scans with Options.Markup and passes over the Doctype
// token, as it passes over a comment, reads on after a document type
// declaration that the scanner without Markup stops at (ErrDTD): the
// first, before the root element, with an internal subset. One out of
// place, inside the root element or after another, the scanner without
// Markup passes over itself, and counts in Stats.InternalSubsets when it
// has an internal subset. Nothing the declaration declares is read: Resolve stays nil, so no
// entity is expanded but the five of XML and nothing is fetched; a
// reference to an entity it declares is kept as written and counted as
// one to an entity not declared (RuleEntity), and one out of place is
// counted as such (RuleDoctype). That the internal subset was not read
// is said with InternalSubsetMessage.

// InternalSubset reports whether d, what a document type declaration
// holds between "<!DOCTYPE" and its final ">" (Scanner.Text of a Doctype
// token), has an internal subset: a "[" outside the quotes of its
// external identifier, as the scanner tells one without Markup (ErrDTD,
// or Stats.InternalSubsets).
func InternalSubset(d []byte) bool {
	var quote byte
	for _, c := range d {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			return true
		}
	}
	return false
}

// InternalSubsetMessage says that n document type declarations with an
// internal subset were passed over, as part of the message of the
// input.repaired warning a reader raises for them (severity warning),
// worded the same in every library. It is "" when n is not positive.
func InternalSubsetMessage(n int) string {
	switch {
	case n <= 0:
		return ""
	case n == 1:
		return "1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared"
	}
	return strconv.Itoa(n) + " document type declarations with an internal subset passed over: nothing they declare is read, so a reference to an entity they declare is kept as written and counted as one to an entity not declared"
}
