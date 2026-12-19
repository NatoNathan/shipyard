package ui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "fix: handle nil pointer", "fix: handle nil pointer"},
		{"unicode kept", "café ✓ 日本語", "café ✓ 日本語"},
		{"newline and tab kept", "a\n\tb", "a\n\tb"},
		{"OSC title BEL", "before\x1b]0;pwned\x07after", "beforeafter"},
		{"OSC title ST", "before\x1b]0;pwned\x1b\\after", "beforeafter"},
		{"OSC hyperlink", "\x1b]8;;http://evil\x07click\x1b]8;;\x07", "click"},
		{"CSI erase line", "x\x1b[2Ky", "xy"},
		{"CSI colour", "\x1b[31;1mred\x1b[0m", "red"},
		{"CSI cursor movement", "a\x1b[10A\x1b[5Gb", "ab"},
		{"DCS string", "a\x1bP1$rpayload\x1b\\b", "ab"},
		{"APC string", "a\x1b_payload\x07b", "ab"},
		{"two byte ESC", "a\x1bcb", "ab"},
		{"unterminated OSC", "a\x1b]0;title", "a"},
		{"unterminated CSI", "a\x1b[31", "a"},
		{"8-bit CSI", "a\u009b2Kb", "ab"},
		{"8-bit OSC", "a\u009d0;title\u009cb", "ab"},
		{"lone C1", "a\u0085b", "ab"},
		{"carriage return", "visible\rhidden", "visiblehidden"},
		{"CRLF", "a\r\nb", "a\nb"},
		{"backspace bell NUL DEL", "a\b\a\x00\x7fb", "ab"},
		{"form feed vertical tab", "a\f\vb", "ab"},
		{"bidi override", "abc\u202edef", "abcdef"},
		{"invalid utf8", "a\xffb", "a\ufffdb"},
		{"nested ESC in CSI restarts", "a\x1b[\x1b[31mb", "ab"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, SanitizeText(tt.in))
		})
	}
}

func TestSanitizeTexts(t *testing.T) {
	got := SanitizeTexts([]string{"a\x1b[2K", "b"})
	assert.Equal(t, []string{"a", "b"}, got)
}
