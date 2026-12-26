package pycompat

import (
	"math"
	"strconv"
	"strings"
)

// FloatText is repr(f), which is also json.dumps' text for a finite float.
func FloatText(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	mark := strings.LastIndexByte(s, 'e')
	exp, _ := strconv.Atoi(s[mark+1:])
	if exp < -4 || exp >= 16 {
		return s
	}
	s = strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// DecimalText is the exact decimal expansion of f. asyncpg binds a float to NUMERIC this way, so
// 0.0045 rounds to 0.004 in NUMERIC(4,3); the shortest text would round to 0.005.
func DecimalText(f float64) string {
	s := strconv.FormatFloat(f, 'f', 1074, 64)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}
