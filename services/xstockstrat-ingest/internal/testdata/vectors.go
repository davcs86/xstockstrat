// Package testdata holds ingest's canonical test fixtures (C-13).
package testdata

import (
	"embed"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// The vectors are recorded by running the Python service's functions on Python 3.13: never edit an
// expected value by hand.
//
//go:embed vectors/*.json
var vectors embed.FS

// Vectors decodes vectors/<name>.json into out.
func Vectors(t *testing.T, name string, out any) {
	t.Helper()
	raw, err := vectors.ReadFile("vectors/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// Outcome is a recorded Python call: its return value, or the exception it raised.
type Outcome[T any] struct {
	OK    T
	Raise string
	Text  string
}

// Micros is a recorded time: microseconds since the epoch, or null.
type Micros struct{ *time.Time }

func (m *Micros) UnmarshalJSON(b []byte) error {
	var s *string
	if err := json.Unmarshal(b, &s); err != nil || s == nil {
		return err
	}
	us, err := strconv.ParseInt(*s, 10, 64)
	if err != nil {
		return err
	}
	t := time.UnixMicro(us).UTC()
	m.Time = &t
	return nil
}

// SameProto compares msg with a recorded MessageToDict(preserving_proto_field_name,
// always_print_fields_with_no_presence) object and reports a difference, or "".
func SameProto(t *testing.T, msg proto.Message, want json.RawMessage) string {
	t.Helper()
	raw, err := protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true}.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	return SameJSON(t, string(raw), string(want))
}

// SameJSON compares two documents by value, so key order and number spelling do not matter.
func SameJSON(t *testing.T, got, want string) string {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("%v: %s", err, want)
	}
	if reflect.DeepEqual(g, w) {
		return ""
	}
	return "got  " + got + "\nwant " + want
}
