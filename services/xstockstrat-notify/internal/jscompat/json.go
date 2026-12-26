package jscompat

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

const protoKey = "__proto__"

// CleanStruct copies s the way ts-proto decodes it: a "__proto__" key is lost at every depth and a
// value without a kind is lost inside an object but kept inside a list.
func CleanStruct(s *structpb.Struct) *structpb.Struct {
	if s == nil {
		return nil
	}
	out := &structpb.Struct{Fields: make(map[string]*structpb.Value, len(s.GetFields()))}
	for key, v := range s.GetFields() {
		if key != protoKey && v.GetKind() != nil {
			out.Fields[key] = cleanValue(v)
		}
	}
	return out
}

func cleanValue(v *structpb.Value) *structpb.Value {
	switch kind := v.GetKind().(type) {
	case *structpb.Value_StructValue:
		return structpb.NewStructValue(CleanStruct(kind.StructValue))
	case *structpb.Value_ListValue:
		list := &structpb.ListValue{Values: make([]*structpb.Value, 0, len(kind.ListValue.GetValues()))}
		for _, element := range kind.ListValue.GetValues() {
			list.Values = append(list.Values, cleanValue(element))
		}
		return structpb.NewListValue(list)
	case nil:
		return &structpb.Value{}
	default:
		return v
	}
}

// StructJSON is JSON.stringify of a struct CleanStruct returned, with sorted keys: it is only bound to
// JSONB columns and measured, never sent.
func StructJSON(s *structpb.Struct) string { return string(appendStruct(nil, s)) }

func appendStruct(b []byte, s *structpb.Struct) []byte {
	b = append(b, '{')
	for i, key := range slices.Sorted(maps.Keys(s.GetFields())) {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(AppendString(b, key), ':')
		b = appendValue(b, s.GetFields()[key])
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
	return append(b, FormatNumber(f)...)
}

// AppendString writes s as JSON.stringify does: encoding/json would also escape <, >, &, U+2028 and
// U+2029, which changes bytes that receivers compare between retries.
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

// AppendJSON writes JSON.stringify(JSON.parse(raw)): keys keep their order except that array-index
// keys come first in ascending order, and numbers pass through float64.
func AppendJSON(b, raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return appendNext(b, dec)
}

func appendNext(b []byte, dec *json.Decoder) ([]byte, error) {
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := token.(type) {
	case json.Delim:
		if t == '{' {
			return appendObject(b, dec)
		}
		b = append(b, '[')
		for first := true; dec.More(); first = false {
			if !first {
				b = append(b, ',')
			}
			if b, err = appendNext(b, dec); err != nil {
				return nil, err
			}
		}
		_, err = dec.Token()
		return append(b, ']'), err
	case string:
		return AppendString(b, t), nil
	case json.Number:
		// Out of range is ±Infinity, which JSON.stringify writes as null.
		f, _ := strconv.ParseFloat(t.String(), 64)
		return appendNumber(b, f), nil
	case bool:
		return strconv.AppendBool(b, t), nil
	default:
		return append(b, "null"...), nil
	}
}

type member struct {
	key     string
	index   uint32
	isIndex bool
	value   []byte
}

func appendObject(b []byte, dec *json.Decoder) ([]byte, error) {
	var members []member
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		value, err := appendNext(nil, dec)
		if err != nil {
			return nil, err
		}
		index, isIndex := arrayIndex(key)
		members = append(members, member{key: key, index: index, isIndex: isIndex, value: value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	slices.SortStableFunc(members, func(x, y member) int {
		switch {
		case x.isIndex && y.isIndex:
			return int(int64(x.index) - int64(y.index))
		case x.isIndex:
			return -1
		case y.isIndex:
			return 1
		}
		return 0
	})
	b = append(b, '{')
	for i, m := range members {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(AppendString(b, m.key), ':')
		b = append(b, m.value...)
	}
	return append(b, '}'), nil
}

// arrayIndex accepts the canonical decimals 0 to 2^32-2.
func arrayIndex(key string) (uint32, bool) {
	n, err := strconv.ParseUint(key, 10, 32)
	if err != nil || n == math.MaxUint32 || strconv.FormatUint(n, 10) != key {
		return 0, false
	}
	return uint32(n), true
}
