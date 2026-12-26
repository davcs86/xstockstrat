// Package jscompat reproduces the JavaScript text, number and coercion semantics that stored rows and
// outbound bytes depend on. Expected values in testdata were produced by Node.
package jscompat

import (
	"strings"
	"time"
	"unicode/utf16"
)

// TrimSpace is ECMAScript String.prototype.trim: unlike strings.TrimSpace it keeps U+0085 and strips U+FEFF.
func TrimSpace(s string) string { return strings.TrimFunc(s, isSpace) }

func isSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// UTF16Len is String.prototype.length.
func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// TruncateMillis drops what a JavaScript Date cannot hold.
func TruncateMillis(t time.Time) time.Time { return t.UTC().Truncate(time.Millisecond) }

// ISOMillis is Date.prototype.toISOString.
func ISOMillis(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
