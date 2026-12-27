package jsvalue

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// CompareUTF16 orders valid UTF-8 strings as JavaScript does, by UTF-16 code unit.
func CompareUTF16(a, b string) int {
	for a != "" && b != "" {
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		if ra != rb {
			if (ra > math.MaxUint16) == (rb > math.MaxUint16) {
				return cmp.Compare(ra, rb)
			}
			return cmp.Compare(firstUnit(ra), firstUnit(rb))
		}
		a, b = a[na:], b[nb:]
	}
	return cmp.Compare(len(a), len(b))
}

func firstUnit(r rune) rune {
	if r > math.MaxUint16 {
		r, _ = utf16.EncodeRune(r)
	}
	return r
}

// PropertyOrder returns distinct keys, given in insertion order, in the order Object.keys lists them:
// array indices ascending, then the rest as inserted.
func PropertyOrder(keys []string) []string {
	type index struct {
		key   string
		value uint64
	}
	var indices []index
	rest := make([]string, 0, len(keys))
	for _, key := range keys {
		if n, err := strconv.ParseUint(key, 10, 32); err == nil && n < math.MaxUint32 && strconv.FormatUint(n, 10) == key {
			indices = append(indices, index{key, n})
		} else {
			rest = append(rest, key)
		}
	}
	slices.SortFunc(indices, func(a, b index) int { return cmp.Compare(a.value, b.value) })
	ordered := make([]string, 0, len(keys))
	for _, i := range indices {
		ordered = append(ordered, i.key)
	}
	return append(ordered, rest...)
}
