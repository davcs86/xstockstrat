package jscompat

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// load reads a vector file; every expected value in it was printed by Node.
func load[T any](t *testing.T, name string, file *T) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, file); err != nil {
		t.Fatal(err)
	}
}

func unb64(t *testing.T, s string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTrimSpaceMatchesNode(t *testing.T) {
	var file struct {
		Whitespace []rune `json:"whitespace_code_units"`
		Cases      []struct {
			In, Out string
			UTF16   int
		}
	}
	load(t, "trim.json", &file)
	space := map[rune]bool{}
	for _, r := range file.Whitespace {
		space[r] = true
	}
	for r := rune(0); r < 0x10000; r++ {
		if r >= 0xd800 && r < 0xe000 {
			continue
		}
		if got := TrimSpace(string(r)) == ""; got != space[r] {
			t.Errorf("U+%04X trimmed = %v, want %v", r, got, space[r])
		}
	}
	for _, c := range file.Cases {
		if got := TrimSpace(c.In); got != c.Out {
			t.Errorf("TrimSpace(%q) = %q, want %q", c.In, got, c.Out)
		}
		if got := UTF16Len(c.In); got != c.UTF16 {
			t.Errorf("UTF16Len(%q) = %d, want %d", c.In, got, c.UTF16)
		}
	}
	if got := UTF16Len("a💩"); got != 3 {
		t.Errorf("UTF16Len counts an astral character as %d units, want 2", got-1)
	}
}

func TestCoercionMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct {
			Wire, Show     string
			Number, String *string
		}
	}
	load(t, "coerce.json", &file)
	for _, c := range file.Cases {
		var v structpb.Value
		if err := proto.Unmarshal([]byte(unb64(t, c.Wire)), &v); err != nil {
			t.Fatal(err)
		}
		f, err := ToNumber(&v)
		if (err != nil) != (c.Number == nil) || err == nil && FormatNumber(f) != *c.Number {
			t.Errorf("ToNumber(%s) = %v, %v; Node: %v", c.Show, f, err, show(c.Number))
		}
		s, err := ToString(&v)
		if (err != nil) != (c.String == nil) || err == nil && s != *c.String {
			t.Errorf("ToString(%s) = %q, %v; Node: %v", c.Show, s, err, show(c.String))
		}
	}
}

func show(s *string) string {
	if s == nil {
		return "throws"
	}
	return strconv.Quote(*s)
}

func TestFormatNumberMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct{ Bits, JSON, String string }
	}
	load(t, "number.json", &file)
	for _, c := range file.Cases {
		bits, err := strconv.ParseUint(c.Bits, 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		f := math.Float64frombits(bits)
		if got := FormatNumber(f); got != c.String {
			t.Errorf("FormatNumber(%s) = %s, want %s", c.Bits, got, c.String)
		}
		if got := string(appendNumber(nil, f)); got != c.JSON {
			t.Errorf("appendNumber(%s) = %s, want %s", c.Bits, got, c.JSON)
		}
	}
}

func TestAppendStringMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct{ In, JSON string }
	}
	load(t, "string.json", &file)
	for _, c := range file.Cases {
		in, want := unb64(t, c.In), unb64(t, c.JSON)
		if got := string(AppendString(nil, in)); got != want {
			t.Errorf("AppendString(%q) = %s, want %s", in, got, want)
		}
	}
}

// AC-12: the webhook "data" member is the stored JSONB as Node re-serialized it.
func TestAppendJSONMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct{ In, Out string }
	}
	load(t, "reserialize.json", &file)
	for _, c := range file.Cases {
		got, err := AppendJSON([]byte("x"), []byte(c.In))
		if err != nil || string(got) != "x"+c.Out {
			t.Errorf("AppendJSON(%s) = %s, %v; want %s", c.In, got, err, c.Out)
		}
	}
	for _, bad := range []string{"", "{", `{"a"`, `{"a":}`, "[1", `[1,`, `{"a":1`} {
		if got, err := AppendJSON(nil, []byte(bad)); err == nil {
			t.Errorf("AppendJSON(%q) = %s, want an error", bad, got)
		}
	}
}

func TestHTTPHeaderValueMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct {
			In    string
			Bytes *string
			Class string
		}
	}
	load(t, "headers.json", &file)
	for _, c := range file.Cases {
		in := unb64(t, c.In)
		got, err := HTTPHeaderValue(in)
		switch {
		case c.Bytes != nil:
			if err != nil || hex.EncodeToString([]byte(got)) != *c.Bytes {
				t.Errorf("HTTPHeaderValue(%q) = %x, %v; Node sent %s", in, got, err, *c.Bytes)
			}
		case c.Class == "network: UND_ERR_INVALID_ARG":
			if !errors.Is(err, ErrHeaderControl) {
				t.Errorf("HTTPHeaderValue(%q) error = %v, want ErrHeaderControl", in, err)
			}
		case !errors.Is(err, ErrHeaderValue):
			t.Errorf("HTTPHeaderValue(%q) error = %v, want ErrHeaderValue (%s)", in, err, c.Class)
		}
	}
}

func str(s string) *structpb.Value { return structpb.NewStringValue(s) }

// AC-2: "__proto__" is lost at every depth; a kind-less value is lost in an object, kept in a list.
func TestCleanStruct(t *testing.T) {
	in := &structpb.Struct{Fields: map[string]*structpb.Value{
		"a":         structpb.NewNumberValue(1),
		"__proto__": structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{"x": str("1")}}),
		"nokind":    {},
		"nested":    structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{"__proto__": str("5"), "k": str("v")}}),
		"list": structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{
			{},
			structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{"__proto__": str("1"), "z": structpb.NewNullValue()}}),
		}}),
	}}
	before := proto.Clone(in)
	out := CleanStruct(in)
	if got, want := StructJSON(out), `{"a":1,"list":[null,{"z":null}],"nested":{"k":"v"}}`; got != want {
		t.Errorf("StructJSON = %s, want %s", got, want)
	}
	if elem := out.Fields["list"].GetListValue().Values[0]; elem.GetKind() != nil {
		t.Errorf("a kind-less list element became %v on the stream", elem)
	}
	if !proto.Equal(in, before) {
		t.Error("CleanStruct changed its input")
	}
	if CleanStruct(nil) != nil {
		t.Error("an absent struct must stay absent")
	}
	if empty := CleanStruct(&structpb.Struct{}); empty == nil || StructJSON(empty) != "{}" {
		t.Errorf("an empty struct must stay present, got %v", empty)
	}
	if got := StructJSON(nil); got != "{}" {
		t.Errorf("StructJSON(nil) = %s, want {}", got)
	}
	nonFinite := &structpb.Struct{Fields: map[string]*structpb.Value{"n": structpb.NewNumberValue(math.NaN()), "i": structpb.NewNumberValue(math.Inf(-1)), "t": structpb.NewBoolValue(true)}}
	if got := StructJSON(CleanStruct(nonFinite)); got != `{"i":null,"n":null,"t":true}` {
		t.Errorf("non-finite numbers = %s", got)
	}
}

func TestJoinMetadata(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, ""}, {[]string{"u-7"}, "u-7"}, {[]string{"a", "b"}, "a, b"}, {[]string{" u-7"}, ""}, {[]string{"u-7 "}, ""},
		{[]string{"é"}, ""}, {[]string{"a\x7f"}, ""}, {[]string{""}, ""}, {[]string{" x", "b"}, "b"}, {[]string{"a b"}, "a b"},
		// Generated by grpc-js 1.14.7: values are joined first, and the joined text is validated.
		{[]string{"alice", "bé"}, ""}, {[]string{"alice", ""}, "alice, "}, {[]string{"", "alice"}, ", alice"}, {[]string{"", ""}, ", "},
		{[]string{"a", "b\tc"}, ""}, {[]string{"a", "\tb"}, "a"}, {[]string{"a", "b\x01"}, "a"}, {[]string{"a", "b\x7f"}, "a"}, {[]string{"a", " "}, "a"},
	} {
		if got := JoinMetadata(c.in); got != c.want {
			t.Errorf("JoinMetadata(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestGRPCStatusName(t *testing.T) {
	want := strings.Fields("OK CANCELLED UNKNOWN INVALID_ARGUMENT DEADLINE_EXCEEDED NOT_FOUND ALREADY_EXISTS PERMISSION_DENIED RESOURCE_EXHAUSTED FAILED_PRECONDITION ABORTED OUT_OF_RANGE UNIMPLEMENTED INTERNAL UNAVAILABLE DATA_LOSS UNAUTHENTICATED")
	for code, name := range want {
		if code == 0 {
			continue
		}
		if got := GRPCStatusName(fmt.Errorf("wrapped: %w", status.Error(codes.Code(code), "x"))); got != name {
			t.Errorf("code %d = %q, want %q", code, got, name)
		}
	}
	for _, err := range []error{errors.New("x"), context.Canceled, status.Error(codes.Code(99), "x")} {
		if got := GRPCStatusName(err); got != "UNKNOWN" {
			t.Errorf("GRPCStatusName(%v) = %q, want UNKNOWN", err, got)
		}
	}
}

func TestMillisecondTime(t *testing.T) {
	at := time.Date(2026, 12, 25, 8, 55, 7, 148_999_999, time.FixedZone("x", 2*3600))
	if got := ISOMillis(at); got != "2026-12-25T06:55:07.148Z" {
		t.Errorf("ISOMillis = %s", got)
	}
	if got := TruncateMillis(at); got.Nanosecond() != 148_000_000 || got.Location() != time.UTC {
		t.Errorf("TruncateMillis = %v", got)
	}
}
