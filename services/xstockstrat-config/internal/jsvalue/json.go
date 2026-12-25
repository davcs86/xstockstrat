package jsvalue

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"google.golang.org/protobuf/types/known/structpb"
)

// AppendNumber appends JSON.stringify(f).
func AppendNumber(dst []byte, f float64) []byte {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return append(dst, "null"...)
	}
	return append(dst, FormatNumber(f)...)
}

// AppendString appends JSON.stringify(s), which leaves <, >, &, U+2028 and U+2029 unescaped.
func AppendString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	for i := range len(s) {
		switch c := s[i]; c {
		case '"', '\\':
			dst = append(dst, '\\', c)
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		default:
			if c < 0x20 {
				dst = fmt.Appendf(dst, `\u%04x`, c)
			} else {
				dst = append(dst, c)
			}
		}
	}
	return append(dst, '"')
}

// StructJSON is JSON.stringify of s with its keys sorted: a decoded Struct has no wire order.
func StructJSON(s *structpb.Struct) string {
	return string(appendStruct(nil, s))
}

func appendStruct(dst []byte, s *structpb.Struct) []byte {
	dst = append(dst, '{')
	fields := s.GetFields()
	written := false
	for _, key := range PropertyOrder(slices.SortedFunc(maps.Keys(fields), CompareUTF16)) {
		if fields[key].GetKind() == nil {
			continue
		}
		if written {
			dst = append(dst, ',')
		}
		written = true
		dst = append(AppendString(dst, key), ':')
		dst = appendValue(dst, fields[key])
	}
	return append(dst, '}')
}

func appendValue(dst []byte, v *structpb.Value) []byte {
	switch kind := v.GetKind().(type) {
	case *structpb.Value_StringValue:
		return AppendString(dst, kind.StringValue)
	case *structpb.Value_NumberValue:
		return AppendNumber(dst, kind.NumberValue)
	case *structpb.Value_BoolValue:
		return strconv.AppendBool(dst, kind.BoolValue)
	case *structpb.Value_StructValue:
		return appendStruct(dst, kind.StructValue)
	case *structpb.Value_ListValue:
		dst = append(dst, '[')
		for i, element := range kind.ListValue.GetValues() {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = appendValue(dst, element)
		}
		return append(dst, ']')
	default:
		return append(dst, "null"...)
	}
}
