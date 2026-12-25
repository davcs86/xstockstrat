package pycompat

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"google.golang.org/protobuf/types/known/structpb"
)

// A decoded JSON value is one of: nil, bool, string, Int, float64, []any, *Object.

// Int is a JSON integer kept as its canonical decimal text: json.loads never turns it into a float.
type Int string

// Object keeps insertion order; a repeated key keeps its first position and its last value.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object { return &Object{values: map[string]any{}} }

func (o *Object) Set(key string, v any) {
	if _, seen := o.values[key]; !seen {
		o.keys = append(o.keys, key)
	}
	o.values[key] = v
}

// Get returns nil for an absent key, like dict.get.
func (o *Object) Get(key string) any {
	if o == nil {
		return nil
	}
	return o.values[key]
}

// Delete is dict.pop(key, None): a key set again later moves to the end.
func (o *Object) Delete(key string) {
	if _, ok := o.values[key]; ok {
		delete(o.values, key)
		o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
	}
}

func (o *Object) Has(key string) bool {
	_, ok := o.values[key]
	return ok
}

func (o *Object) Keys() []string { return o.keys }

func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Truthy is bool(v).
func Truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case Int:
		return v != "0"
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case *Object:
		return v.Len() > 0
	}
	return true
}

// Number is float(v) for the values isinstance(v, (int, float)) accepts, booleans included.
func Number(v any) (float64, bool) {
	switch v := v.(type) {
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case float64:
		return v, true
	case Int:
		f, _ := strconv.ParseFloat(string(v), 64)
		return f, true
	}
	return 0, false
}

const maxJSONDepth = 1000

type decoder struct {
	s   string
	pos int
}

// DecodeJSON is json.loads(text): NaN, Infinity and -Infinity are values, control characters inside
// strings and a leading BOM are errors.
func DecodeJSON(text string) (any, error) {
	d := &decoder{s: text}
	d.space()
	v, err := d.value(0)
	if err != nil {
		return nil, err
	}
	d.space()
	if d.pos != len(d.s) {
		return nil, d.fail("extra data")
	}
	return v, nil
}

func (d *decoder) fail(msg string) error {
	return fmt.Errorf("invalid JSON: %s at byte %d", msg, d.pos)
}

func (d *decoder) space() {
	for d.pos < len(d.s) && strings.IndexByte(" \t\n\r", d.s[d.pos]) >= 0 {
		d.pos++
	}
}

func (d *decoder) literal(word string) bool {
	if !strings.HasPrefix(d.s[d.pos:], word) {
		return false
	}
	d.pos += len(word)
	return true
}

func (d *decoder) value(depth int) (any, error) {
	if depth > maxJSONDepth {
		return nil, d.fail("nesting too deep")
	}
	switch {
	case d.pos == len(d.s):
		return nil, d.fail("a value is missing")
	case d.s[d.pos] == '"':
		return d.str()
	case d.s[d.pos] == '{':
		return d.object(depth)
	case d.s[d.pos] == '[':
		return d.array(depth)
	case d.literal("null"):
		return nil, nil
	case d.literal("true"):
		return true, nil
	case d.literal("false"):
		return false, nil
	case d.literal("NaN"):
		return math.NaN(), nil
	case d.literal("Infinity"):
		return math.Inf(1), nil
	case d.literal("-Infinity"):
		return math.Inf(-1), nil
	}
	return d.number()
}

func (d *decoder) digits() int {
	start := d.pos
	for d.pos < len(d.s) && isDigit(d.s[d.pos]) {
		d.pos++
	}
	return d.pos - start
}

func (d *decoder) number() (any, error) {
	start := d.pos
	d.literal("-")
	if !d.literal("0") && d.digits() == 0 {
		return nil, d.fail("a value is missing")
	}
	isFloat := false
	if mark := d.pos; d.literal(".") {
		if isFloat = d.digits() > 0; !isFloat {
			d.pos = mark
		}
	}
	if mark := d.pos; d.literal("e") || d.literal("E") {
		if !d.literal("+") {
			d.literal("-")
		}
		if d.digits() > 0 {
			isFloat = true
		} else {
			d.pos = mark
		}
	}
	text := d.s[start:d.pos]
	if isFloat {
		// An out-of-range exponent is ±Inf in Python, which is what ParseFloat returns beside its error.
		f, _ := strconv.ParseFloat(text, 64)
		return f, nil
	}
	return newInt(text)
}

func newInt(text string) (any, error) {
	if len(strings.TrimPrefix(text, "-")) > maxIntDigits {
		return nil, errors.New("invalid JSON: integer has too many digits")
	}
	if text == "-0" {
		text = "0"
	}
	return Int(text), nil
}

func (d *decoder) array(depth int) (any, error) {
	d.pos++
	out := []any{}
	d.space()
	if d.literal("]") {
		return out, nil
	}
	for {
		d.space()
		v, err := d.value(depth + 1)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		d.space()
		if d.literal("]") {
			return out, nil
		}
		if !d.literal(",") {
			return nil, d.fail("expected , or ]")
		}
	}
}

func (d *decoder) object(depth int) (any, error) {
	d.pos++
	out := NewObject()
	d.space()
	if d.literal("}") {
		return out, nil
	}
	for {
		d.space()
		if d.pos == len(d.s) || d.s[d.pos] != '"' {
			return nil, d.fail("expected a property name")
		}
		key, err := d.str()
		if err != nil {
			return nil, err
		}
		d.space()
		if !d.literal(":") {
			return nil, d.fail("expected :")
		}
		d.space()
		v, err := d.value(depth + 1)
		if err != nil {
			return nil, err
		}
		out.Set(key, v)
		d.space()
		if d.literal("}") {
			return out, nil
		}
		if !d.literal(",") {
			return nil, d.fail("expected , or }")
		}
	}
}

func (d *decoder) str() (string, error) {
	d.pos++
	var b []byte
	for d.pos < len(d.s) {
		c := d.s[d.pos]
		switch {
		case c == '"':
			d.pos++
			return string(b), nil
		case c < 0x20:
			return "", d.fail("control character in a string")
		case c == '\\':
			var err error
			if b, err = d.escape(b); err != nil {
				return "", err
			}
		case c < utf8.RuneSelf:
			b = append(b, c)
			d.pos++
		default:
			r, size := utf8.DecodeRuneInString(d.s[d.pos:])
			if _, ok := surrogateAt(d.s[d.pos:]); ok {
				size = 3
			} else if r == utf8.RuneError && size == 1 {
				return "", d.fail("invalid UTF-8")
			}
			b = append(b, d.s[d.pos:d.pos+size]...)
			d.pos += size
		}
	}
	return "", d.fail("unterminated string")
}

func (d *decoder) escape(b []byte) ([]byte, error) {
	d.pos++
	if d.pos == len(d.s) {
		return nil, d.fail("unterminated string")
	}
	c := d.s[d.pos]
	d.pos++
	if i := strings.IndexByte(`"\/bfnrt`, c); i >= 0 {
		return append(b, "\"\\/\b\f\n\r\t"[i]), nil
	}
	if c != 'u' {
		return nil, d.fail("invalid escape")
	}
	r, ok := d.hex4()
	if !ok {
		return nil, d.fail(`invalid \u escape`)
	}
	if utf16.IsSurrogate(r) {
		mark := d.pos
		if d.literal(`\u`) {
			low, ok := d.hex4()
			if !ok {
				return nil, d.fail(`invalid \u escape`)
			}
			if pair := utf16.DecodeRune(r, low); pair != utf8.RuneError {
				return utf8.AppendRune(b, pair), nil
			}
		}
		d.pos = mark
		return appendSurrogate(b, r), nil
	}
	return utf8.AppendRune(b, r), nil
}

func (d *decoder) hex4() (rune, bool) {
	if d.pos+4 > len(d.s) {
		return 0, false
	}
	v := rune(0)
	for _, c := range []byte(d.s[d.pos : d.pos+4]) {
		n := strings.IndexByte("0123456789abcdef", c|0x20)
		if n < 0 || (c < '0' || c > '9' && c < 'A') {
			return 0, false
		}
		v = v<<4 | rune(n)
	}
	d.pos += 4
	return v, true
}

// EncodeJSON is json.dumps(v).
func EncodeJSON(v any) string { return string(appendJSON(nil, v)) }

func appendJSON(b []byte, v any) []byte {
	switch v := v.(type) {
	case nil:
		return append(b, "null"...)
	case bool:
		return strconv.AppendBool(b, v)
	case string:
		return appendJSONString(b, v)
	case Int:
		return append(b, v...)
	case int:
		return strconv.AppendInt(b, int64(v), 10)
	case float64:
		switch {
		case math.IsNaN(v):
			return append(b, "NaN"...)
		case math.IsInf(v, 1):
			return append(b, "Infinity"...)
		case math.IsInf(v, -1):
			return append(b, "-Infinity"...)
		}
		return append(b, FloatText(v)...)
	case []any:
		b = append(b, '[')
		for i, item := range v {
			if i > 0 {
				b = append(b, ", "...)
			}
			b = appendJSON(b, item)
		}
		return append(b, ']')
	case *Object:
		b = append(b, '{')
		for i, k := range v.keys {
			if i > 0 {
				b = append(b, ", "...)
			}
			b = append(appendJSONString(b, k), ": "...)
			b = appendJSON(b, v.values[k])
		}
		return append(b, '}')
	}
	panic(fmt.Sprintf("pycompat: %T is not a JSON value", v))
}

func appendJSONString(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if sr, ok := surrogateAt(s[i:]); ok {
			r, size = sr, 3
		}
		i += size
		switch {
		case r == '"' || r == '\\':
			b = append(b, '\\', byte(r))
		case r >= 0x20 && r < 0x7f:
			b = append(b, byte(r))
		case strings.ContainsRune("\b\f\n\r\t", r):
			b = append(b, '\\', "bfnrt"[strings.IndexRune("\b\f\n\r\t", r)])
		case r >= 0x10000:
			hi, lo := utf16.EncodeRune(r)
			b = fmt.Appendf(b, `\u%04x\u%04x`, hi, lo)
		default:
			b = fmt.Appendf(b, `\u%04x`, r)
		}
	}
	return append(b, '"')
}

// ReprValue is repr(v) of a decoded value.
func ReprValue(v any) string {
	switch v := v.(type) {
	case nil:
		return "None"
	case bool:
		if v {
			return "True"
		}
		return "False"
	case string:
		return Repr(v)
	case Int:
		return string(v)
	case float64:
		return FloatText(v)
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = ReprValue(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Object:
		parts := make([]string, len(v.keys))
		for i, k := range v.keys {
			parts[i] = Repr(k) + ": " + ReprValue(v.values[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	panic(fmt.Sprintf("pycompat: %T is not a JSON value", v))
}

// FromStruct is MessageToDict(s): every number is a float. Keys are sorted: a protobuf map has no order.
func FromStruct(s *structpb.Struct) (*Object, error) {
	out := NewObject()
	for _, k := range slices.Sorted(maps.Keys(s.GetFields())) {
		v, err := fromStructValue(s.GetFields()[k])
		if err != nil {
			return nil, err
		}
		out.Set(k, v)
	}
	return out, nil
}

func fromStructValue(v *structpb.Value) (any, error) {
	switch k := v.GetKind().(type) {
	case *structpb.Value_BoolValue:
		return k.BoolValue, nil
	case *structpb.Value_StringValue:
		return k.StringValue, nil
	case *structpb.Value_NumberValue:
		if math.IsNaN(k.NumberValue) || math.IsInf(k.NumberValue, 0) {
			return nil, fmt.Errorf("cannot serialize %s as a JSON number", FloatText(k.NumberValue))
		}
		return k.NumberValue, nil
	case *structpb.Value_ListValue:
		out := make([]any, len(k.ListValue.GetValues()))
		for i, item := range k.ListValue.GetValues() {
			var err error
			if out[i], err = fromStructValue(item); err != nil {
				return nil, err
			}
		}
		return out, nil
	case *structpb.Value_StructValue:
		return FromStruct(k.StructValue)
	}
	return nil, nil
}

// ToStruct is Struct.update(o); an integer beyond the float range is an error, as in Python.
func ToStruct(o *Object) (*structpb.Struct, error) {
	out := &structpb.Struct{Fields: make(map[string]*structpb.Value, o.Len())}
	if o == nil {
		return out, nil
	}
	for _, k := range o.keys {
		v, err := toStructValue(o.values[k])
		if err != nil {
			return nil, err
		}
		out.Fields[k] = v
	}
	return out, nil
}

func toStructValue(v any) (*structpb.Value, error) {
	switch v := v.(type) {
	case nil:
		return structpb.NewNullValue(), nil
	case bool:
		return structpb.NewBoolValue(v), nil
	case string:
		return structpb.NewStringValue(v), nil
	case float64:
		return structpb.NewNumberValue(v), nil
	case Int:
		f, err := strconv.ParseFloat(string(v), 64)
		if err != nil {
			return nil, errors.New("int too large to convert to float")
		}
		return structpb.NewNumberValue(f), nil
	case []any:
		list := &structpb.ListValue{Values: make([]*structpb.Value, len(v))}
		for i, item := range v {
			var err error
			if list.Values[i], err = toStructValue(item); err != nil {
				return nil, err
			}
		}
		return structpb.NewListValue(list), nil
	case *Object:
		s, err := ToStruct(v)
		if err != nil {
			return nil, err
		}
		return structpb.NewStructValue(s), nil
	}
	return nil, fmt.Errorf("pycompat: %T is not a JSON value", v)
}

// FromDecoded converts an encoding/json value decoded with UseNumber. Keys are sorted: the map that
// carried them kept no order.
func FromDecoded(v any) (any, error) {
	switch v := v.(type) {
	case json.Number:
		return DecodeJSON(v.String())
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			var err error
			if out[i], err = FromDecoded(item); err != nil {
				return nil, err
			}
		}
		return out, nil
	case map[string]any:
		out := NewObject()
		for _, k := range slices.Sorted(maps.Keys(v)) {
			item, err := FromDecoded(v[k])
			if err != nil {
				return nil, err
			}
			out.Set(k, item)
		}
		return out, nil
	}
	return v, nil
}
