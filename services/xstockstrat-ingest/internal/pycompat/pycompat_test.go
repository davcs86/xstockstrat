package pycompat

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"math/big"
	"slices"
	"strconv"
	"testing"
	"time"
	"unicode"

	"google.golang.org/grpc/codes"

	"github.com/xstockstrat/ingest/internal/testdata"
)

func TestParseInt(t *testing.T) {
	var v struct {
		Cases []struct {
			In    string
			OK    bool
			Value string
			ASCII bool
		}
	}
	testdata.Vectors(t, "pyint", &v)
	for _, c := range v.Cases {
		got, ok := ParseInt(c.In)
		// FR-10(r): non-ASCII digits are not digits.
		want := c.OK && c.ASCII
		if ok != want || (ok && got.String() != c.Value) {
			t.Errorf("ParseInt(%.40q) = %v, %v; want %.40s, %v", c.In, got, ok, c.Value, want)
		}
	}
}

func TestStripUsesPythonWhitespace(t *testing.T) {
	var v struct {
		Codepoints []rune
		Strip      []struct{ In, Out string }
	}
	testdata.Vectors(t, "isspace", &v)
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if isSpace(r) != slices.Contains(v.Codepoints, r) {
			t.Errorf("isSpace(%U) = %v", r, isSpace(r))
		}
	}
	for _, c := range v.Strip {
		if got := Strip(c.In); got != c.Out {
			t.Errorf("Strip(%q) = %q, want %q", c.In, got, c.Out)
		}
	}
}

func TestUpper(t *testing.T) {
	var v struct {
		Mappings [][2]any
		Samples  []struct{ In, Out string }
	}
	testdata.Vectors(t, "upper", &v)
	mapped := map[rune]string{}
	for _, m := range v.Mappings {
		mapped[rune(m[0].(float64))] = m[1].(string)
	}
	// FR-10(r): lower-case letters the newer Unicode table of golang.org/x/text gained a pair for.
	disagree := []rune{0x19b, 0x264, 0x1c8a, 0xa7cd, 0xa7cf, 0xa7d3, 0xa7d5, 0xa7db}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if (r >= 0xd800 && r <= 0xdfff) || (r >= 0x10d70 && r <= 0x10d85) || (r >= 0x16ebb && r <= 0x16ed3) || slices.Contains(disagree, r) {
			continue
		}
		want, ok := mapped[r]
		if !ok {
			want = string(r)
		}
		if got := Upper(string(r)); got != want {
			t.Errorf("Upper(%U) = %q, want %q", r, got, want)
		}
	}
	for _, c := range v.Samples {
		if got := Upper(c.In); got != c.Out {
			t.Errorf("Upper(%q) = %q, want %q", c.In, got, c.Out)
		}
	}
}

func TestTruncateCountsCodePoints(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{{"abc", 2, "ab"}, {"é😀x", 2, "é😀"}, {"ab", 5, "ab"}, {"", 3, ""}, {"ab", 0, ""}} {
		if got := Truncate(c.in, c.n); got != c.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestRepr(t *testing.T) {
	var v struct {
		Strings []struct{ In, Out string }
		Lists   []struct {
			In          []string
			Out, Sorted string
		}
	}
	testdata.Vectors(t, "repr", &v)
	for _, c := range v.Strings {
		if got := Repr(c.In); got != c.Out {
			t.Errorf("Repr(%q) = %s, want %s", c.In, got, c.Out)
		}
	}
	for _, c := range v.Lists {
		if got := ReprList(c.In); got != c.Out {
			t.Errorf("ReprList(%q) = %s, want %s", c.In, got, c.Out)
		}
	}
}

func TestFloatText(t *testing.T) {
	var v struct {
		Cases []struct{ Bits, Repr, JSON string }
	}
	testdata.Vectors(t, "floatrepr", &v)
	for _, c := range v.Cases {
		bits, err := strconv.ParseUint(c.Bits, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		f := math.Float64frombits(bits)
		if got := FloatText(f); got != c.Repr {
			t.Errorf("FloatText(%g) = %s, want %s", f, got, c.Repr)
		}
		if got := EncodeJSON(f); got != c.JSON {
			t.Errorf("EncodeJSON(%g) = %s, want %s", f, got, c.JSON)
		}
	}
}

// Expected texts are asyncpg's: SELECT $1::numeric::text with a Python float (recorded 2026-12-25).
func TestDecimalTextIsTheExactExpansion(t *testing.T) {
	for f, want := range map[float64]string{
		0.0045: "0.004499999999999999659994198708545809495262801647186279296875",
		0.1:    "0.1000000000000000055511151231257827021181583404541015625",
		0.9995: "0.9995000000000000550670620214077644050121307373046875",
		1:      "1",
		0:      "0",
	} {
		if got := DecimalText(f); got != want {
			t.Errorf("DecimalText(%v) = %s, want %s", f, got, want)
		}
	}
	tiny, _ := new(big.Float).SetPrec(2000).SetString(DecimalText(math.SmallestNonzeroFloat64))
	if f, _ := tiny.Float64(); f != math.SmallestNonzeroFloat64 {
		t.Errorf("the smallest float loses digits: %v", f)
	}
}

func TestISOFormat(t *testing.T) {
	var v struct {
		Cases []struct {
			Seconds, Nanos int64
			ISO            string
		}
	}
	testdata.Vectors(t, "isoformat", &v)
	for _, c := range v.Cases {
		if got := ISOFormat(time.Unix(c.Seconds, c.Nanos)); got != c.ISO {
			t.Errorf("ISOFormat = %s, want %s", got, c.ISO)
		}
	}
}

func TestParseTimestamp(t *testing.T) {
	var v struct {
		Cases []struct {
			In, Kind       string
			Seconds, Nanos int64
		}
	}
	testdata.Vectors(t, "parsets", &v)
	for _, c := range v.Cases {
		got, ok, err := ParseTimestamp(c.In)
		kind := "none"
		if err != nil {
			kind = "raise"
		} else if ok {
			kind = "ts"
		}
		if kind != c.Kind || (ok && !got.Equal(time.Unix(c.Seconds, c.Nanos))) {
			t.Errorf("ParseTimestamp(%q) = %v (%s), want %s %v", c.In, got, kind, c.Kind, time.Unix(c.Seconds, c.Nanos).UTC())
		}
	}
}

func TestStatusName(t *testing.T) {
	var v struct{ Names map[string]string }
	testdata.Vectors(t, "statusnames", &v)
	if len(v.Names) != len(statusNames) {
		t.Errorf("%d names, want %d", len(statusNames), len(v.Names))
	}
	for code, want := range v.Names {
		n, err := strconv.Atoi(code)
		if err != nil {
			t.Fatal(err)
		}
		if got := StatusName(codes.Code(n)); got != want {
			t.Errorf("StatusName(%d) = %s, want %s", n, got, want)
		}
	}
	if got := StatusName(99); got != "99" {
		t.Errorf("StatusName(99) = %s", got)
	}
}

func TestTruthy(t *testing.T) {
	var v struct {
		Cases []struct {
			JSON   string
			Truthy bool
		}
	}
	testdata.Vectors(t, "truthy", &v)
	for _, c := range v.Cases {
		if got := Truthy(decoded(t, c.JSON)); got != c.Truthy {
			t.Errorf("Truthy(%s) = %v", c.JSON, got)
		}
	}
	var absent *Object
	if Truthy(absent) || absent.Get("x") != nil {
		t.Error("an absent object must be empty")
	}
}

func TestRowCounts(t *testing.T) {
	var v struct {
		Cases []struct {
			Format string
			Raw    string `json:"raw_b64"`
			OK     *int
		}
	}
	testdata.Vectors(t, "normalize", &v)
	for _, c := range v.Cases {
		raw, err := base64.StdEncoding.DecodeString(c.Raw)
		if err != nil {
			t.Fatal(err)
		}
		count := JSONRows
		if c.Format == "csv" {
			count = CSVRows
		}
		if string(raw) == "\xff\xfe[\x001\x00]\x00" {
			c.OK = nil // FR-10(r): UTF-16 JSON is not detected.
		}
		got, err := count(raw)
		if (err == nil) != (c.OK != nil) || (err == nil && got != *c.OK) {
			t.Errorf("%s %q = %d, %v; want %v", c.Format, raw, got, err, c.OK)
		}
	}
	if _, err := CSVRows([]byte("a\n" + string(make([]byte, csvFieldLimit+1)))); err == nil {
		t.Error("a field over the limit must fail")
	}
}

func decoded(t *testing.T, text string) any {
	t.Helper()
	v, err := DecodeJSON(text)
	if err != nil {
		t.Fatalf("DecodeJSON(%s): %v", text, err)
	}
	return v
}

func TestJSONRoundTripKeepsPythonText(t *testing.T) {
	for in, want := range map[string]string{
		`{"b":1,"a":[1.0,1e2,-0,null,true],"b":2}`: `{"b": 2, "a": [1.0, 100.0, 0, null, true]}`,
		`"é\n\u0007\ud83d\ude00\/"`:                `"\u00e9\n\u0007\ud83d\ude00/"`,
		`"\ud83d"`:                                 `"\ud83d"`,
		`"\ud83dx\u0041"`:                          `"\ud83dxA"`,
		`"\ud83d\u0041"`:                           `"\ud83dA"`,
		`123456789012345678901234567890`:           `123456789012345678901234567890`,
		`[NaN, Infinity, -Infinity, 1e400]`:        `[NaN, Infinity, -Infinity, Infinity]`,
		"\"\x7f\"":                                 `"\u007f"`,
	} {
		if got := EncodeJSON(decoded(t, in)); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
	for _, bad := range []string{"", " ", "[1,]", "{,}", `{"a"}`, `{"a":}`, `{a:1}`, "[1 2]", `"a`, `"\x"`, `"\u12"`, `"\u00g0"`, "\"\n\"", "tru", "+1", ".5", "1.", "1e", "-", "[", "{", "\ufeff1", "\"\xff\"", "nul", `"\`} {
		if v, err := DecodeJSON(bad); err == nil {
			t.Errorf("DecodeJSON(%q) = %v, want an error", bad, v)
		}
	}
}

func TestReprValue(t *testing.T) {
	in := `{"s": "it's", "n": null, "t": true, "f": false, "i": 5, "x": 1.0, "l": [1, "a"], "o": {}}`
	want := `{'s': "it's", 'n': None, 't': True, 'f': False, 'i': 5, 'x': 1.0, 'l': [1, 'a'], 'o': {}}`
	if got := ReprValue(decoded(t, in)); got != want {
		t.Errorf("ReprValue = %s, want %s", got, want)
	}
}

func TestStructConversions(t *testing.T) {
	o := decoded(t, `{"b": 3, "a": [1.5, "x", null, true, {"z": 1e20}], "n": -0.0}`).(*Object)
	s, err := ToStruct(o)
	if err != nil {
		t.Fatal(err)
	}
	back, err := FromStruct(s)
	if err != nil {
		t.Fatal(err)
	}
	// MessageToDict keeps every number a float: 3 comes back as 3.0.
	if got, want := EncodeJSON(back), `{"a": [1.5, "x", null, true, {"z": 1e+20}], "b": 3.0, "n": -0.0}`; got != want {
		t.Errorf("round trip = %s, want %s", got, want)
	}
	s.Fields["a"].GetListValue().Values[0], _ = toStructValue(math.NaN())
	if _, err := FromStruct(s); err == nil {
		t.Error("a NaN must fail, as MessageToDict does")
	}
	huge := NewObject()
	huge.Set("k", []any{Int("1" + string(make([]byte, 0)) + zeros(400))})
	if _, err := ToStruct(huge); err == nil {
		t.Error("an integer beyond the float range must fail")
	}
}

func zeros(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = '0'
	}
	return string(b)
}

func TestFromDecoded(t *testing.T) {
	v, err := FromDecoded(map[string]any{"b": json.Number("1"), "a": []any{json.Number("1.0"), nil, "x", json.Number("1e400")}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := EncodeJSON(v), `{"a": [1.0, null, "x", Infinity], "b": 1}`; got != want {
		t.Errorf("FromDecoded = %s, want %s", got, want)
	}
}

func TestNumberAcceptsBooleans(t *testing.T) {
	for _, c := range []struct {
		in   any
		want float64
		ok   bool
	}{{true, 1, true}, {false, 0, true}, {Int("3"), 3, true}, {0.5, 0.5, true}, {"1", 0, false}, {nil, 0, false}} {
		if got, ok := Number(c.in); got != c.want || ok != c.ok {
			t.Errorf("Number(%v) = %v, %v", c.in, got, ok)
		}
	}
}
