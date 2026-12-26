package jscompat

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"
)

// ErrNotPrimitive marks a value on which JavaScript throws: an object whose own "toString" key hides
// the inherited method.
var ErrNotPrimitive = errors.New("cannot convert object to primitive value")

// ToNumber is Number(v).
func ToNumber(v *structpb.Value) (float64, error) {
	switch kind := v.GetKind().(type) {
	case *structpb.Value_NullValue:
		return 0, nil
	case *structpb.Value_NumberValue:
		return kind.NumberValue, nil
	case *structpb.Value_BoolValue:
		if kind.BoolValue {
			return 1, nil
		}
		return 0, nil
	case nil:
		return math.NaN(), nil
	}
	s, err := ToString(v)
	if err != nil {
		return 0, err
	}
	return parseNumber(s), nil
}

// ToString is String(v).
func ToString(v *structpb.Value) (string, error) {
	switch kind := v.GetKind().(type) {
	case *structpb.Value_NullValue:
		return "null", nil
	case *structpb.Value_NumberValue:
		return FormatNumber(kind.NumberValue), nil
	case *structpb.Value_BoolValue:
		return strconv.FormatBool(kind.BoolValue), nil
	case *structpb.Value_StringValue:
		return kind.StringValue, nil
	case *structpb.Value_StructValue:
		if _, hidden := kind.StructValue.GetFields()["toString"]; hidden {
			return "", ErrNotPrimitive
		}
		return "[object Object]", nil
	case *structpb.Value_ListValue:
		parts := make([]string, 0, len(kind.ListValue.GetValues()))
		for _, element := range kind.ListValue.GetValues() {
			if IsNullish(element) {
				parts = append(parts, "")
				continue
			}
			s, err := ToString(element)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, ","), nil
	}
	return "undefined", nil
}

// IsNullish reports null or undefined (an absent value or one without a kind).
func IsNullish(v *structpb.Value) bool {
	switch v.GetKind().(type) {
	case nil, *structpb.Value_NullValue:
		return true
	}
	return false
}
