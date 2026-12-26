// Package testdata holds the fixtures shared by this service's tests. It must not import another
// package of the service: their own tests import this one.
package testdata

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Path locates a file of this directory whatever package the test runs in.
func Path(elem ...string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(append([]string{filepath.Dir(file)}, elem...)...)
}

// Load reads the cases of vectors/<name>.json: recorded results of the Node.js libraries, never
// written by hand. The provenance block of the file says how they were produced.
func Load[T any](t *testing.T, name string) []T {
	t.Helper()
	raw, err := os.ReadFile(Path("vectors", name+".json"))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var file struct {
		Cases []T `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("parse vectors %s: %v", name, err)
	}
	if len(file.Cases) == 0 {
		t.Fatalf("vectors %s hold no case", name)
	}
	return file.Cases
}

// Shared reads a vector file other services' tests read too (scripts/testdata, PLAT-23).
func Shared(t *testing.T, name string, into any) {
	t.Helper()
	raw, err := os.ReadFile(Path("..", "..", "..", "..", "scripts", "testdata", name))
	if err != nil {
		t.Fatalf("read shared vectors: %v", err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("parse shared vectors %s: %v", name, err)
	}
}
