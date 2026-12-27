package value

import (
	"math"
	"strconv"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/jsvalue"
)

const maxSafeInteger = 1<<53 - 1

// InferType is the value_type a created row gets; a value without a member is a string.
func InferType(v *configv1.ConfigValue) string {
	switch v.GetValue().(type) {
	case *configv1.ConfigValue_IntVal:
		return "int"
	case *configv1.ConfigValue_FloatVal:
		return "float"
	case *configv1.ConfigValue_BoolVal:
		return "bool"
	case *configv1.ConfigValue_JsonVal:
		return "json"
	default:
		return "string"
	}
}

// Text is the value_data text of v.
func Text(v *configv1.ConfigValue) string {
	switch member := v.GetValue().(type) {
	case *configv1.ConfigValue_StringVal:
		return member.StringVal
	case *configv1.ConfigValue_IntVal:
		return strconv.FormatInt(member.IntVal, 10)
	case *configv1.ConfigValue_FloatVal:
		return jsvalue.FormatNumber(member.FloatVal)
	case *configv1.ConfigValue_BoolVal:
		return strconv.FormatBool(member.BoolVal)
	case *configv1.ConfigValue_JsonVal:
		return jsvalue.StructJSON(member.JsonVal)
	default:
		return ""
	}
}

// Fits reports whether a row of valueType serves text as the value it spells. A row keeps its type, so a
// write of anything else would be skipped, cut short or turned into another value by every reader.
func Fits(valueType, text string) bool {
	switch valueType {
	case "int":
		n := jsvalue.ParseInt(text)
		return n == jsvalue.Number(text) && isInt64(n)
	case "float":
		n := jsvalue.ParseFloat(text)
		return n == jsvalue.Number(text) && !math.IsInf(n, 0)
	case "bool":
		return text == "true" || text == "false"
	default:
		return true
	}
}

// IntInRange reports whether v's int_val, if it has one, is a JavaScript safe integer; readers of the
// stored text parse it as a double.
func IntInRange(v *configv1.ConfigValue) bool {
	i := v.GetIntVal()
	return i >= -maxSafeInteger && i <= maxSafeInteger
}
