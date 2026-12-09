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
	// IMPORT. Raised as input.external_reference.
	External
	// Active is a field that asks another program for data: DDE,
	// DDEAUTO. Raised as input.active_content.
	Active
	// Macro is a field that runs a macro when it is clicked:
	// MACROBUTTON, whose instruction names the macro. Raised as
	// input.active_content, as a field that runs a macro (go-fast-odf's
	// kind for text:execute-macro, into which LibreOffice reads it).
	Macro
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
	}
	return "other"
}

// KindOf returns the kind of a field by its type, as Type returns it.
func KindOf(typ string) Kind {
	switch typ {
	case "INCLUDEPICTURE", "INCLUDETEXT", "INCLUDE", "LINK", "IMPORT":
		return External
	case "DDE", "DDEAUTO":
		return Active
	case "MACROBUTTON":
		return Macro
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
