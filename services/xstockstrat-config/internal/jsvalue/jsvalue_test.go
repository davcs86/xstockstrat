package jsvalue

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

// jsNumber reads a recorded result: a JSON number, or the name of a value JSON has no literal for.
type jsNumber float64

func (n *jsNumber) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case `"NaN"`:
		*n = jsNumber(math.NaN())
	case `"Infinity"`:
		*n = jsNumber(math.Inf(1))
	case `"-Infinity"`:
		*n = jsNumber(math.Inf(-1))
	case `"-0"`:
		*n = jsNumber(math.Copysign(0, -1))
	default:
		return json.Unmarshal(b, (*float64)(n))
	}
	return nil
}

func same(a, b float64) bool {
	return math.IsNaN(a) && math.IsNaN(b) || math.Float64bits(a) == math.Float64bits(b)
}

func short(s string) string {
	if len(s) > 60 {
		return s[:60] + "…"
	}
	return s
}

func table(t *testing.T, name string) [][]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("testdata/node-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]json.RawMessage
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(file[name], &rows); err != nil {
		t.Fatalf("table %s: %v", name, err)
	}
	if len(rows) == 0 {
		t.Fatalf("table %s is empty or missing", name)
	}
	return rows
}

func decode[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return v
}

func TestStringToNumber(t *testing.T) {
	for name, fn := range map[string]func(string) float64{
		"parseInt": ParseInt, "parseFloat": ParseFloat, "number": Number,
	} {
		t.Run(name, func(t *testing.T) {
			for _, row := range table(t, name) {
				in, want := decode[string](t, row[0]), float64(decode[jsNumber](t, row[1]))
				if got := fn(in); !same(got, want) {
					t.Errorf("%s(%q) = %v, want %v", name, short(in), got, want)
				}
			}
		})
	}
}

func TestToInt32(t *testing.T) {
	for _, row := range table(t, "toInt32") {
		in, want := float64(decode[jsNumber](t, row[0])), decode[int32](t, row[1])
		if got := ToInt32(in); got != want {
			t.Errorf("ToInt32(%v) = %d, want %d", in, got, want)
		}
	}
}

func TestFormatNumber(t *testing.T) {
	rows := table(t, "formatNumber")
	if len(rows) < 200 {
		t.Fatalf("%d doubles, want at least 200", len(rows))
	}
	for _, row := range rows {
		in := float64(decode[jsNumber](t, row[0]))
		if got, want := FormatNumber(in), decode[string](t, row[1]); got != want {
			t.Errorf("FormatNumber(%v) = %q, want %q", in, got, want)
		}
		if got, want := string(AppendNumber([]byte("x"), in)), "x"+decode[string](t, row[2]); got != want {
			t.Errorf("AppendNumber(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestAppendString(t *testing.T) {
	for _, row := range table(t, "jsonString") {
		in, want := decode[string](t, row[0]), "x"+decode[string](t, row[1])
		if got := string(AppendString([]byte("x"), in)); got != want {
			t.Errorf("AppendString(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompareUTF16(t *testing.T) {
	differs := false
	for _, row := range table(t, "compareUTF16") {
		a, b, want := decode[string](t, row[0]), decode[string](t, row[1]), decode[int](t, row[2])
		if got := CompareUTF16(a, b); got != want {
			t.Errorf("CompareUTF16(%q, %q) = %d, want %d", a, b, got, want)
		}
		differs = differs || strings.Compare(a, b) != want
	}
	if !differs {
		t.Error("no pair distinguishes UTF-16 order from byte order")
	}
}

func TestPropertyOrder(t *testing.T) {
	for _, row := range table(t, "propertyOrder") {
		in, want := decode[[]string](t, row[0]), decode[[]string](t, row[1])
		before := slices.Clone(in)
		if got := PropertyOrder(in); !slices.Equal(got, want) {
			t.Errorf("PropertyOrder(%q) = %q, want %q", in, got, want)
		}
		if !slices.Equal(in, before) {
			t.Errorf("PropertyOrder changed its argument: %q", in)
		}
	}
}

func TestStructJSON(t *testing.T) {
	for _, row := range table(t, "structJSON") {
		s := &structpb.Struct{}
		if err := protojson.Unmarshal(row[0], s); err != nil {
			t.Fatal(err)
		}
		if got, want := StructJSON(s), decode[string](t, row[1]); got != want {
			t.Errorf("StructJSON = %s, want %s", got, want)
		}
	}
	unset := &structpb.Struct{Fields: map[string]*structpb.Value{
		"a": {}, "b": structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{{}}}),
	}}
	if got, want := StructJSON(unset), `{"b":[null]}`; got != want {
		t.Errorf("a value without a kind: %s, want %s", got, want)
	}
}
