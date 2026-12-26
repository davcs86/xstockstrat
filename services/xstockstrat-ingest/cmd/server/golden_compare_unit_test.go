package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
)

func readScenarios(t *testing.T) map[string]*scenario {
	t.Helper()
	files, err := filepath.Glob(goldenDir + "*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no transcripts in %s: %v", goldenDir, err)
	}
	out := map[string]*scenario{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if out[filepath.Base(file)], err = parseScenario(data); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	return out
}

func TestTranscriptsCoverEveryRPC(t *testing.T) {
	succeeded := map[string]bool{}
	for name, sc := range readScenarios(t) {
		if sc.Provenance["base_sha"] == "" {
			t.Errorf("%s does not say what it was recorded from", name)
		}
		for _, step := range sc.Steps {
			if step.Python == nil {
				t.Errorf("%s step %s has no recording", name, step.ID)
			}
			if _, err := step.want(); err != nil {
				t.Errorf("%s step %s: %v", name, step.ID, err)
			}
			succeeded[step.RPC] = succeeded[step.RPC] || step.Python["code"] == "OK"
		}
	}
	methods := ingestv1.File_ingest_v1_ingest_proto.Services().ByName("IngestService").Methods()
	for i := range methods.Len() {
		if name := string(methods.Get(i).Name()); !succeeded[name] {
			t.Errorf("no transcript holds a successful %s", name)
		}
	}
}

func TestDifferencesFindEveryChange(t *testing.T) {
	const recorded = `{"code":"OK","message":"a","calls":[{"method":"A","headers":{"x-user-id":"u"}},{"method":"B"}],"rows":[{"conviction":0.70}]}`
	parse := func(text string) (v any) {
		if err := decode([]byte(text), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if d := differences("s", parse(recorded), parse(recorded)); d != nil {
		t.Errorf("equal results differ: %v", d)
	}
	for change, at := range map[string]string{
		`"a"=>"b"`:                     "s.message",
		`"x-user-id":"u"=>`:            "s.calls.0.headers.x-user-id",
		`,{"method":"B"}=>`:            "s.calls.1",
		`"method":"A"=>"method":"B"`:   "s.calls.0.method",
		`0.70=>0.7`:                    "s.rows.0.conviction",
		`"rows":[=>"rows":[{"new":1},`: "s.rows.0",
		`"code":"OK",=>`:               "s.code",
		`{"conviction":0.70}=>`:        "s.rows.0",
	} {
		from, to, _ := strings.Cut(change, "=>")
		text := strings.Replace(recorded, from, to, 1)
		if d := differences("s", parse(text), parse(recorded)); len(d) == 0 || !strings.HasPrefix(d[0], at) {
			t.Errorf("%s: differences = %v, want one at %s", change, d, at)
		}
	}
}

func TestOverridesAreLimitedToTheirLetter(t *testing.T) {
	recorded := map[string]any{"code": "UNKNOWN", "message": "Unexpected <class 'X'>: x", "rows": []any{map[string]any{
		"error": "verify failed: <AioRpcError of RPC>", "status": json.Number("3"), "bars_processed": json.Number("6"), "last_error": "direction must be one of {'sell'}"}}}
	for name, tc := range map[string]struct {
		override
		refusal string
	}{
		"b":                      {override{"b", "rows.0.error", "verify failed: rpc error"}, ""},
		"c":                      {override{"c", "message", "x"}, ""},
		"i":                      {override{"i", "rows.0.last_error", "direction must be one of {'buy'}"}, ""},
		"b drops ingest's words": {override{"b", "rows.0.error", "rpc error"}, "fixed prefix"},
		"b on a value":           {override{"b", "rows.0.status", json.Number("4")}, "not exception text"},
		"c on a code":            {override{"c", "code", "INTERNAL"}, "only the message"},
		"i on another text":      {override{"i", "message", "x"}, "only the direction message"},
		"401":                    {override{"401", "rows.0.bars_processed", json.Number("12")}, ""},
		"401 on a status":        {override{"401", "rows.0.status", json.Number("4")}, "only the work"},
		"an invisible letter":    {override{"a", "message", "x"}, "changes nothing"},
		"no such field":          {override{"b", "rows.1.error", "x"}, "no such field"},
		"no change":              {override{"c", "message", "Unexpected <class 'X'>: x"}, "equals the recording"},
	} {
		step := &goldenStep{Python: recorded, Go: []override{tc.override}}
		got, err := step.want()
		if tc.refusal != "" {
			if err == nil || !strings.Contains(err.Error(), tc.refusal) {
				t.Errorf("%s: err = %v, want %q", name, err, tc.refusal)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if d := differences("s", got, recorded); len(d) != 1 || !strings.HasPrefix(d[0], "s."+tc.Path+":") {
			t.Errorf("%s changed %v, want only %s", name, d, tc.Path)
		}
	}
}

func TestSymbols(t *testing.T) {
	const literal, first, second = "00000000-0000-4000-8000-00000000000a", "11111111-0000-4000-8000-000000000001", "22222222-0000-4000-8000-000000000002"
	s := &symbols{source: "seed " + literal, started: time.Now().Add(-time.Minute), mcp: "http://127.0.0.1:1"}
	now := time.Now().UTC()
	got := s.tree(map[string]any{
		"a": []any{"job " + second, literal, second},
		"b": map[string]any{first: "http://127.0.0.1:1/mcp"},
		"c": now.Format(time.RFC3339Nano) + " 2024-01-02T03:04:05Z " + now.Add(-time.Hour).Format(time.RFC3339),
		"d": strings.Repeat("x", textMax),
	})
	want := map[string]any{
		"a": []any{"job {{id:1}}", literal, "{{id:1}}"},
		"b": map[string]any{"{{id:2}}": "{{mcp}}/mcp"},
		"c": "{{now}} 2024-01-02T03:04:05Z " + now.Add(-time.Hour).Format(time.RFC3339),
		"d": strings.Repeat("x", textMax),
	}
	if d := differences("", got, want); d != nil {
		t.Error(d)
	}
	if long, other := s.text(strings.Repeat("x", 500)+"y"), s.text(strings.Repeat("x", 500)+"z"); long == other || len(long) > textMax {
		t.Errorf("digests of two long texts: %q, %q", long, other)
	}
	if got := s.expand("{{id:2}} {{mcp}}/x"); got != first+" http://127.0.0.1:1/x" {
		t.Errorf("expand = %q", got)
	}
}

func TestScenarioFileErrors(t *testing.T) {
	for text, want := range map[string]string{
		`{"steps":[{"id":"a","do":"idle"},{"id":"a","do":"idle"}]}`: "repeated",
		`{"steps":[{"id":"a"}]}`:                                    "either an rpc or an action",
		`{"steps":[{"id":"a","do":"idle","async":true}]}`:           "async step a",
		`{"steps":[],"sceed":[]}`:                                   "unknown field",
	} {
		if _, err := parseScenario([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", text, err, want)
		}
	}
}
