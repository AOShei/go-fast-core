// Package fieldcode reads the instruction of a Word field as far as the
// go-fast libraries need it: the field's type, and whether the field
// refers to something outside the document or runs something.
//
// Word writes one field language in all its formats: the instruction of
// { INCLUDEPICTURE "logo.png" \d } is the same text in a .doc file, in
// the w:instrText of a .docx file and in the \fldinst of an .rtf file.
// So go-fast-msbin, go-fast-ooxml and go-fast-rtf read it here, the same
// way, and raise the same warnings for the same field.
//
// The field's type is the first word of its instruction, which Word
// writes in English. Old localized versions of Word wrote it in their
// language (INCLUREIMAGE for INCLUDEPICTURE); a .doc file also stores
// the type as a number that does not depend on the language, which
// KindOfNumber reads. The other formats have only the word.
package fieldcode

import "strings"

// MaxType is the longest field type Type returns; a first word longer
// than this is not a field type, and Type returns "".
const MaxType = 64

// Type returns the type of the field whose instruction is code: its first
// word, in capitals. White space before it is passed over. The word ends
// at white space, at a backslash (the start of a switch) or at a quote
// (the start of an argument). A first word in quotes is the text between
// them, with a doubled backslash in it read as one. It returns "" when
// the instruction is empty or its first word is longer than MaxType.
func Type[T string | []byte](code T) string {
	i := 0
	for i < len(code) && space(code[i]) {
		i++
	}
	if i == len(code) {
		return ""
	}
	var buf [MaxType]byte
	w := buf[:0]
	if code[i] == '"' {
		for i++; i < len(code) && code[i] != '"'; i++ {
			c := code[i]
			if c == '\\' && i+1 < len(code) && code[i+1] == '\\' {
				i++
			}
			if len(w) == MaxType {
				return ""
			}
			w = append(w, c)
		}
	} else {
		for ; i < len(code) && !space(code[i]) && code[i] != '\\' && code[i] != '"'; i++ {
			if len(w) == MaxType {
				return ""
			}
			w = append(w, code[i])
		}
	}
	return strings.ToUpper(string(w))
}

func space(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// Kind says what a field does beyond showing its result.
type Kind uint8

const (
	// Other is a field that neither refers outside the document nor runs
	// anything (its result may still come from the document, as PAGE's).
	Other Kind = iota
	// External is a field that takes its result from a file or address
	// outside the document: INCLUDEPICTURE, INCLUDETEXT, INCLUDE, LINK,
	// IMPORT; DATABASE, the result of a query of a database or another
	// data source; RD, a file whose entries a table of contents or an
	// index takes in. Raised as input.external_reference.
	External
	// Active is a field that asks another program for data: DDE,
	// DDEAUTO. Raised as input.active_content.
	Active
	// Macro is a field that runs a macro when it is clicked:
	// MACROBUTTON, whose instruction names the macro. Raised as
	// input.active_content, as a field that runs a macro (go-fast-odf's
	// kind for text:execute-macro, into which LibreOffice reads it).
	Macro
	// Control is a field that stands for an ActiveX control, whose
	// result is the control's object: CONTROL, HTMLCONTROL. Raised as
	// input.active_content, as an ActiveX control (go-fast-rtf's kind
	// for \objocx).
	Control
	// Print is a field that sends code to the printer when the document
	// is printed (printer escape codes, or PostScript with \p): PRINT.
	// Raised as input.active_content, as a "field that sends code to the
	// printer"; its instruction, which holds the code, is its note.
	Print
	// Script is a HYPERLINK field whose address runs a script when the
	// link is followed, a javascript: or vbscript: address (ScriptLink).
	// Raised as input.active_content. KindOf and KindOfNumber, which read
	// only the type, never give it.
	Script
)

// String returns the name of the kind.
func (k Kind) String() string {
	switch k {
	case External:
		return "external"
	case Active:
		return "active"
	case Macro:
		return "macro"
	case Control:
		return "control"
	case Print:
		return "print"
	case Script:
		return "script"
	}
	return "other"
}

// KindOf returns the kind of a field by its type, as Type returns it.
func KindOf(typ string) Kind {
	switch typ {
	case "INCLUDEPICTURE", "INCLUDETEXT", "INCLUDE", "LINK", "IMPORT", "DATABASE", "RD":
		return External
	case "DDE", "DDEAUTO":
		return Active
	case "MACROBUTTON":
		return Macro
	case "CONTROL", "HTMLCONTROL":
		return Control
	case "PRINT":
		return Print
	}
	return Other
}

// KindOfNumber returns the kind of a field by the type number a .doc file
// stores where the field begins ([MS-DOC] 2.9.90, flt: "the kind of field
// this was the last time that an application parsed it"). The number does
// not depend on the language the instruction is written in.
func KindOfNumber(flt byte) Kind {
	switch flt {
	case 0x43, 0x44, 0x24, 0x38, 0x37: // INCLUDEPICTURE, INCLUDETEXT, INCLUDE, LINK, IMPORT
		return External
	case 0x2D, 0x2E: // DDE, DDEAUTO
		return Active
	case 0x33: // MACROBUTTON
		return Macro
	case 0x57, 0x5B: // CONTROL, HTMLCONTROL
		return Control
	case 0x30: // PRINT
		return Print
	}
	return Other
}

// KnownNumber reports whether flt is one of the field types [MS-DOC]
// lists, so that KindOfNumber's answer can be taken over the word's.
// 0x01 and 0x02 say the field was not a known type when last parsed.
func KnownNumber(flt byte) bool {
	return flt >= 0x03 && flt <= 0x5F && known[flt]
}

var known = func() (k [0x60]bool) {
	for _, n := range []byte{
		0x03, 0x05, 0x06, 0x07, 0x08, 0x0A, 0x0C, 0x0D, 0x0E, 0x0F,
		0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19, 0x1A, 0x1B, 0x1C, 0x1D, 0x1E, 0x1F,
		0x20, 0x21, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x29, 0x2A, 0x2B, 0x2C, 0x2D, 0x2E, 0x2F,
		0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3A, 0x3B, 0x3C, 0x3D, 0x3E, 0x3F,
		0x40, 0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48, 0x49, 0x4B, 0x4F,
		0x50, 0x51, 0x53, 0x54, 0x55, 0x57, 0x58, 0x59, 0x5A, 0x5B, 0x5C, 0x5D, 0x5E, 0x5F,
	} {
		k[n] = true
	}
	return k
}()

// ScriptLink reports whether the field whose instruction is code is a
// HYPERLINK field whose address runs a script when the link is followed
// (ScriptAddress). The address is the field's first argument that is not
// a switch or the argument of one (\l, the place in the target; \o, the
// tip; \t, the target frame). An argument in quotes is the text between
// them; one without ends at white space or a quote.
func ScriptLink[T string | []byte](code T) bool {
	if Type(code) != "HYPERLINK" {
		return false
	}
	s := string(code)
	_, i := argument(s, 0, true) // the type
	for {
		for i < len(s) && space(s[i]) {
			i++
		}
		if i == len(s) {
			return false
		}
		quoted := s[i] == '"'
		var arg string
		arg, i = argument(s, i, false)
		if quoted || !strings.HasPrefix(arg, `\`) {
			return ScriptAddress(arg)
		}
		switch strings.ToLower(arg) {
		case `\l`, `\o`, `\t`:
			_, i = argument(s, i, false)
		}
	}
}

// argument reads the word or quoted argument of s that starts at i, white
// space before it passed over, and returns it and where it ends. A quoted
// argument is the text between its quotes; a word ends at white space or
// a quote, and the first word of an instruction (typ) at a backslash too,
// as Type reads it.
func argument(s string, i int, typ bool) (string, int) {
	for i < len(s) && space(s[i]) {
		i++
	}
	if i < len(s) && s[i] == '"' {
		end := strings.IndexByte(s[i+1:], '"')
		if end < 0 {
			return s[i+1:], len(s)
		}
		return s[i+1 : i+1+end], i + 2 + end
	}
	j := i
	for j < len(s) && !space(s[j]) && s[j] != '"' && !(typ && j > i && s[j] == '\\') {
		j++
	}
	return s[i:j], j
}

// ScriptAddress reports whether a link's address runs a script when the
// link is followed: its scheme is javascript or vbscript, in any case. As
// browsers read an address (the WHATWG URL Standard), control characters
// and spaces before it are passed over, and tabs and line breaks in it
// are ignored. Only the start of the address is read.
func ScriptAddress(addr string) bool {
	i := 0
	for i < len(addr) && addr[i] <= ' ' {
		i++
	}
	var b [len("javascript:")]byte
	n := 0
	for ; i < len(addr) && n < len(b); i++ {
		if c := addr[i]; c != '\t' && c != '\n' && c != '\r' {
			b[n] = c
			n++
		}
	}
	return hasScheme(b[:n], "javascript:") || hasScheme(b[:n], "vbscript:")
}

func hasScheme(b []byte, scheme string) bool {
	return len(b) >= len(scheme) && strings.EqualFold(string(b[:len(scheme)]), scheme)
}
