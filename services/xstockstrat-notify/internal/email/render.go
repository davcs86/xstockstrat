// Package email renders the alert email and decides which provider carries it.
package email

import (
	"strings"
	"unicode/utf8"

	"github.com/xstockstrat/notify/internal/jscompat"
)

// Payload is what a fanout channel renders; only fields a producer actually set.
type Payload struct {
	Symbol     string // "" when the alert carries none
	Source     string
	Severity   string
	Conviction *float64
	Title      string
	Body       string
	Timestamp  string
}

type Email struct{ Subject, Text string }

const (
	// commsgun answers a permanent 422 to a subject with CR or LF or over 998 runes.
	subjectMaxRunes = 998
	// commsgun answers a permanent 413 above 256 KiB. The reserve holds the rest of the request: the
	// subject at up to 6 escaped bytes a rune, the recipient and the JSON keys.
	textMaxJSONBytes = 256*1024 - 8*1024
	truncatedMarker  = "\n[truncated]"
)

// Render is the one email renderer: SendGrid and commsgun must send the same subject and text.
func Render(p Payload) Email {
	symbol, conviction := p.Symbol, "(n/a)"
	if symbol == "" {
		symbol = "(n/a)"
	}
	if p.Conviction != nil {
		conviction = jscompat.FormatNumber(*p.Conviction)
	}
	text := strings.Join([]string{
		"Symbol: " + symbol,
		"Source: " + p.Source,
		"Severity: " + p.Severity,
		"Conviction: " + conviction,
		"Timestamp: " + p.Timestamp,
		"",
		p.Title,
		p.Body,
	}, "\n")
	return Email{Subject: subject("[" + p.Severity + "] " + p.Title), Text: truncateText(text)}
}

func subject(raw string) string {
	var b strings.Builder
	runes, inBreak := 0, false
	for _, r := range raw {
		if r == '\r' || r == '\n' {
			if inBreak {
				continue
			}
			inBreak, r = true, ' '
		} else {
			inBreak = false
		}
		if runes == subjectMaxRunes {
			break
		}
		b.WriteRune(r)
		runes++
	}
	return b.String()
}

// jsonBytes is the length of s inside a JSON string, the form commsgun receives.
func jsonBytes(s string) int { return len(jscompat.AppendString(nil, s)) - 2 }

func truncateText(raw string) string {
	if jsonBytes(raw) <= textMaxJSONBytes {
		return raw
	}
	budget := textMaxJSONBytes - jsonBytes(truncatedMarker)
	end, used := 0, 0
	for end < len(raw) {
		_, size := utf8.DecodeRuneInString(raw[end:])
		used += jsonBytes(raw[end : end+size])
		if used > budget {
			break
		}
		end += size
	}
	return raw[:end] + truncatedMarker
}
