package pycompat

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var errNotUTF8 = errors.New("invalid UTF-8")

// JSONRows is len(json.loads(raw)) for an array and 1 for any other document.
func JSONRows(raw []byte) (int, error) {
	v, err := DecodeJSON(strings.TrimPrefix(string(raw), "\ufeff"))
	if err != nil {
		return 0, err
	}
	if list, ok := v.([]any); ok {
		return len(list), nil
	}
	return 1, nil
}

// csvFieldLimit is csv.field_size_limit()'s default.
const csvFieldLimit = 131072

type csvState int

const (
	csvStartRecord csvState = iota
	csvStartField
	csvInField
	csvInQuotes
	csvQuoteInQuotes
	csvEatNewline
)

// csvEnd is fed after each input line, as the C reader does.
const csvEnd = -1

// CSVRows counts csv.DictReader's rows. encoding/csv is not used: it skips a blank header line and
// rejects quotes that Python accepts.
func CSVRows(raw []byte) (int, error) {
	if !utf8.Valid(raw) {
		return 0, errNotUTF8
	}
	rows, header := 0, true
	state, fields, field := csvStartRecord, 0, 0
	record := func() {
		// A blank line is the header when it comes first and is skipped afterwards.
		if header {
			header = false
		} else if fields > 0 {
			rows++
		}
		fields, field = 0, 0
	}
	endField := func(c rune) {
		fields, field = fields+1, 0
		switch c {
		case csvEnd:
			state = csvStartRecord
		case '\n', '\r':
			state = csvEatNewline
		default:
			state = csvStartField
		}
	}
	feed := func(c rune) error {
		terminal := c == csvEnd || c == '\n' || c == '\r'
		if state == csvStartRecord {
			if c == csvEnd {
				return nil
			}
			if terminal {
				state = csvEatNewline
				return nil
			}
			state = csvStartField
		}
		add := func(next csvState) error {
			if field++; field > csvFieldLimit {
				return errors.New("field larger than field limit (131072)")
			}
			state = next
			return nil
		}
		switch state {
		case csvStartField, csvInField:
			switch {
			case terminal || c == ',':
				endField(c)
			case c == '"' && state == csvStartField:
				state = csvInQuotes
			default:
				return add(csvInField)
			}
		case csvInQuotes:
			switch c {
			case csvEnd:
			case '"':
				state = csvQuoteInQuotes
			default:
				return add(csvInQuotes)
			}
		case csvQuoteInQuotes:
			switch {
			case c == '"':
				return add(csvInQuotes)
			case terminal || c == ',':
				endField(c)
			default:
				return add(csvInField)
			}
		case csvEatNewline:
			switch {
			case c == csvEnd:
				state = csvStartRecord
			case !terminal:
				return errors.New("new-line character seen in unquoted field")
			}
		}
		return nil
	}
	for line := range strings.SplitAfterSeq(string(raw), "\n") {
		if line == "" {
			break
		}
		for _, c := range line {
			if err := feed(c); err != nil {
				return 0, err
			}
		}
		if err := feed(csvEnd); err != nil {
			return 0, err
		}
		if state == csvStartRecord {
			record()
		}
	}
	if field > 0 || state == csvInQuotes {
		fields++
		record()
	}
	return rows, nil
}
