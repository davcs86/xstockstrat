package jscompat

import (
	"errors"
	"strings"
)

// JoinMetadata is what the Node gRPC runtime handed the service for one metadata key: a value with
// surrounding whitespace or a control character is dropped, the rest is joined, then validated as one text.
func JoinMetadata(values []string) string {
	kept := make([]string, 0, len(values))
	for _, v := range values {
		if strings.Trim(v, " \t") == v && !strings.ContainsFunc(v, func(r rune) bool { return r < ' ' && r != '\t' || r == 0x7f }) {
			kept = append(kept, v)
		}
	}
	joined := strings.Join(kept, ", ")
	if strings.ContainsFunc(joined, func(r rune) bool { return r < ' ' || r > '~' }) {
		return ""
	}
	return joined
}

var (
	// ErrHeaderValue is a value fetch refuses with a TypeError, which carries no code.
	ErrHeaderValue = errors.New("invalid header value")
	// ErrHeaderControl is a value the HTTP client refuses with UND_ERR_INVALID_ARG.
	ErrHeaderControl = errors.New("invalid header value: control character")
)

// HTTPHeaderValue converts s to the bytes fetch sends: surrounding HTTP whitespace is trimmed and each
// character is one latin-1 byte.
func HTTPHeaderValue(s string) (string, error) {
	s = strings.Trim(s, "\t\n\r ")
	out := make([]byte, 0, len(s))
	control := false
	for _, r := range s {
		switch {
		case r > 0xff, r == 0, r == '\r', r == '\n':
			return "", ErrHeaderValue
		case r < ' ' && r != '\t', r == 0x7f:
			control = true
		}
		out = append(out, byte(r))
	}
	if control {
		return "", ErrHeaderControl
	}
	return string(out), nil
}
