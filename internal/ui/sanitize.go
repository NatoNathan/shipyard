package ui

import (
	"strings"
	"unicode/utf8"
)

// SanitizeText makes untrusted text safe to print to a terminal.
//
// Consignment files are written by PR authors, so their summaries, package
// names, IDs and metadata must not be able to drive the reader's terminal
// (retitle the window, clear or rewrite lines, and so on). SanitizeText
// removes:
//
//   - ANSI escape sequences: CSI (ESC [ ... final), OSC (ESC ] ... BEL or ST),
//     DCS/SOS/PM/APC strings (terminated by ST), and other two-byte ESC
//     sequences, including their 8-bit C1 forms (U+009B, U+009D, ...)
//   - every other C0 control character (including CR, which can overwrite the
//     current line) and DEL, and every remaining C1 control character
//   - Unicode bidirectional override/isolate characters, which can visually
//     reorder text
//
// Newlines and tabs are kept. Invalid UTF-8 bytes become U+FFFD. Use it for
// terminal display only; never for data written to files or JSON output.
func SanitizeText(s string) string {
	if !needsSanitizing(s) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))

	const (
		stText      = iota
		stEsc       // after ESC, deciding the sequence type
		stCSI       // inside CSI, until a final byte 0x40-0x7E
		stString    // inside OSC/DCS/SOS/PM/APC, until BEL or ST
		stStringEsc // saw ESC inside a string; ESC \ ends it
	)
	state := stText

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError && size == 1 {
			if state == stText {
				b.WriteRune(utf8.RuneError)
			}
			continue
		}

		switch state {
		case stText:
			switch {
			case r == 0x1b:
				state = stEsc
			case r == 0x9b: // 8-bit CSI
				state = stCSI
			case r == 0x9d, r == 0x90, r == 0x98, r == 0x9e, r == 0x9f: // OSC, DCS, SOS, PM, APC
				state = stString
			case r == '\n' || r == '\t':
				b.WriteRune(r)
			case isDroppedRune(r):
				// drop
			default:
				b.WriteRune(r)
			}
		case stEsc:
			switch r {
			case '[':
				state = stCSI
			case ']', 'P', 'X', '^', '_':
				state = stString
			case 0x1b:
				// ESC ESC: stay in stEsc
			default:
				// Two-byte sequence (ESC c, ESC 7, ...) or an intermediate
				// byte sequence; consume this byte and resume.
				state = stText
			}
		case stCSI:
			if r >= 0x40 && r <= 0x7e {
				state = stText
			} else if r == 0x1b {
				state = stEsc
			}
		case stString:
			switch r {
			case 0x07, 0x9c: // BEL or 8-bit ST
				state = stText
			case 0x1b:
				state = stStringEsc
			}
		case stStringEsc:
			switch r {
			case '\\':
				state = stText
			case 0x1b:
				// stay
			default:
				state = stString
			}
		}
	}

	return b.String()
}

func needsSanitizing(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 || (c < 0x20 && c != '\n' && c != '\t') || c == 0x7f {
			return true
		}
	}
	return false
}

func isDroppedRune(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f: // C0 and DEL (newline and tab handled by the caller)
		return true
	case r >= 0x80 && r <= 0x9f: // C1
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069: // bidi override / isolate
		return true
	}
	return false
}

// SanitizeTexts returns a sanitized copy of each string in in.
func SanitizeTexts(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = SanitizeText(s)
	}
	return out
}
