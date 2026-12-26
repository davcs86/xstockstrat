// Package wire converts between the protobuf messages, the stored rows and JSON exactly as the
// callers and the existing rows expect.
package wire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"google.golang.org/protobuf/types/known/structpb"
)

// StructJSON writes s as JSON.stringify would, except that keys are sorted.
func StructJSON(s *structpb.Struct) string {
	return string(appendStruct(nil, s))
}

func appendStruct(b []byte, s *structpb.Struct) []byte {
	b = append(b, '{')
	fields := s.GetFields()
	written := false
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if fields[key].GetKind() == nil {
			continue
		}
		if written {
			b = append(b, ',')
		}
		written = true
		b = append(AppendString(b, key), ':')
		b = appendValue(b, fields[key])
	}
	return append(b, '}')
}

func appendValue(b []byte, v *structpb.Value) []byte {
	switch kind := v.GetKind().(type) {
	case *structpb.Value_StringValue:
		return AppendString(b, kind.StringValue)
	case *structpb.Value_NumberValue:
		return appendNumber(b, kind.NumberValue)
	case *structpb.Value_BoolValue:
		return strconv.AppendBool(b, kind.BoolValue)
	case *structpb.Value_StructValue:
		return appendStruct(b, kind.StructValue)
	case *structpb.Value_ListValue:
		b = append(b, '[')
		for i, element := range kind.ListValue.GetValues() {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendValue(b, element)
		}
		return append(b, ']')
	default:
		return append(b, "null"...)
	}
}

func appendNumber(b []byte, f float64) []byte {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return append(b, "null"...)
	}
	if f == 0 {
		return append(b, '0')
	}
	number, _ := json.Marshal(f)
	return append(b, number...)
}

// AppendString quotes s as JSON.stringify does: encoding/json would also escape <, >, & and U+2028.
func AppendString(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\\':
			b = append(b, '\\', c)
		case '\b':
			b = append(b, '\\', 'b')
		case '\f':
			b = append(b, '\\', 'f')
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\t':
			b = append(b, '\\', 't')
		default:
			if c < 0x20 {
				b = fmt.Appendf(b, `\u%04x`, c)
			} else {
				b = append(b, c)
			}
		}
	}
	return append(b, '"')
}

// MetadataStruct never returns nil: a stored value that is not a JSON object, NULL included, is empty.
func MetadataStruct(raw []byte) *structpb.Struct {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil {
		object = nil
	}
	return structOf(object)
}

func structOf(object map[string]any) *structpb.Struct {
	s := &structpb.Struct{Fields: make(map[string]*structpb.Value, len(object))}
	for key, v := range object {
		s.Fields[key] = valueOf(v)
	}
	return s
}

func valueOf(v any) *structpb.Value {
	switch v := v.(type) {
	case string:
		return structpb.NewStringValue(v)
	case bool:
		return structpb.NewBoolValue(v)
	case json.Number:
		// jsonb stores numbers of any size; one beyond float64 reads as null.
		if f, err := v.Float64(); err == nil {
			return structpb.NewNumberValue(f)
		}
		return structpb.NewNullValue()
	case map[string]any:
		return structpb.NewStructValue(structOf(v))
	case []any:
		list := &structpb.ListValue{Values: make([]*structpb.Value, len(v))}
		for i, element := range v {
			list.Values[i] = valueOf(element)
		}
		return structpb.NewListValue(list)
	default:
		return structpb.NewNullValue()
	}
}
