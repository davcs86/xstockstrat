// Package testdata holds ingest's canonical test fixtures (C-13).
package testdata

import (
	"embed"
	"encoding/json"
	"testing"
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
