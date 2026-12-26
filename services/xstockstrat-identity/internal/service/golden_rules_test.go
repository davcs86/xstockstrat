package service

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/xstockstrat/identity/internal/credential"
)

const callStep = `{"id":"a","kind":"call","node":{"code":13,"message":"boom","response":null},"logs":[],"audits":[]}`

func transcriptOf(steps ...string) []byte {
	return []byte(`{"provenance":{},"env":{},"steps":[` + strings.Join(steps, ",") + `],"counters":{}}`)
}

func wantRefused(t *testing.T, raw []byte, reason string) {
	t.Helper()
	if _, err := parseTranscript(raw); err == nil || !strings.Contains(err.Error(), reason) {
		t.Errorf("error %v, want one with %q", err, reason)
	}
}

func TestGoldenCompare_ParseRefusesAnUnusableTranscript(t *testing.T) {
	if _, err := parseTranscript(transcriptOf(callStep)); err != nil {
		t.Fatalf("a complete transcript: %v", err)
	}
	for reason, raw := range map[string][]byte{
		"unknown field":            []byte(`{"stepz":[]}`),
		"steps and counters":       transcriptOf(),
		"appears twice":            transcriptOf(callStep, callStep),
		"unknown kind":             transcriptOf(`{"id":"a","kind":"cal"}`),
		"ORDER BY":                 transcriptOf(`{"id":"a","kind":"rows","sql":"SELECT 1"}`),
		"a call declares":          transcriptOf(strings.Replace(callStep, `"logs":[],`, "", 1)),
		"a config update declares": transcriptOf(`{"id":"a","kind":"config"}`),
		"want a symbol":            transcriptOf(strings.Replace(callStep, "boom", "7d444840-9dc0-41d1-b245-5ffdce74fad2", 1)),
	} {
		wantRefused(t, raw, reason)
	}
	seeded := strings.Replace(callStep, "boom", seededUUID+"000000000001", 1)
	if _, err := parseTranscript(transcriptOf(seeded)); err != nil {
		t.Errorf("a seeded id is stable: %v", err)
	}
}

func TestGoldenCompare_OverrideIsBoundToItsLetter(t *testing.T) {
	with := func(override, logs string) []byte {
		step := strings.Replace(callStep, `"logs":[]`, `"logs":[`+logs+`],"go":`+override, 1)
		return transcriptOf(step)
	}
	line := func(msg, err string) string {
		raw, _ := json.Marshal(map[string]any{"level": "ERROR", "msg": msg, "fields": map[string]any{"error": err}})
		return string(raw)
	}
	other, refused := line("other", "x"), line(auditFailure, unencodable)
	down := line(auditFailure, "14 UNAVAILABLE: a")

	for name, raw := range map[string][]byte{
		"b message":      with(`{"letter":"b","set":{"message":"bang"}}`, ""),
		"b audit error":  with(`{"letter":"b","set":{"logs.0.fields.error":"14 UNAVAILABLE: b"}}`, down),
		"p code":         with(`{"letter":"p","set":{"code":16}}`, ""),
		"402 event sent": with(`{"letter":"402","set":{"audits":[{}],"logs":[`+other+`]}}`, other+","+refused),
		"402 error":      with(`{"letter":"402","set":{"logs.0.fields.error":"14 UNAVAILABLE: b"}}`, refused),
	} {
		if _, err := parseTranscript(raw); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for reason, raws := range map[string][][]byte{
		"names no FR-12 letter": {with(`{"letter":"a","set":{"message":"bang"}}`, ""), with(`{"letter":"b","set":{}}`, "")},
		"does not cover": {
			with(`{"letter":"b","set":{"code":2}}`, ""),
			with(`{"letter":"q","set":{"message":"bang"}}`, ""),
			with(`{"letter":"402","set":{"message":"bang"}}`, refused),
			with(`{"letter":"402","set":{"logs.0.fields.error":"y"}}`, other+","+refused),
		},
		"equals the recording":       {with(`{"letter":"b","set":{"message":"boom"}}`, "")},
		"after the status":           {with(`{"letter":"b","set":{"logs.0.fields.error":"4 DEADLINE_EXCEEDED: a"}}`, down)},
		"in the recording":           {with(`{"letter":"q","set":{"response.user_id":"x"}}`, ""), with(`{"letter":"b","set":{"logs.3.fields.error":"x"}}`, down)},
		"a recorded encoder failure": {with(`{"letter":"402","set":{"audits":[{}]}}`, down)},
		"and nothing else":           {with(`{"letter":"402","set":{"logs":[]}}`, other+","+refused)},
	} {
		for _, raw := range raws {
			wantRefused(t, raw, reason)
		}
	}
	changed := strings.Replace(string(with(`{"letter":"402","set":{"audits":[{}]}}`, refused)), `"audits":[],`, `"audits":[{"x":1}],`, 1)
	if changed == string(with(`{"letter":"402","set":{"audits":[{}]}}`, refused)) {
		changed = strings.Replace(changed, `"audits":[]}`, `"audits":[{"x":1}]}`, 1)
	}
	wantRefused(t, []byte(changed), "it changes none")
}

func TestGoldenCompare_CounterOverrideOnlyDropsAuditFailures(t *testing.T) {
	const failures = "identity.audit.failures{event_type=x}"
	tr := &transcript{Counters: map[string]int64{failures: 2, "identity.login.failures{reason=y}": 1}}
	tr.Go = &counterOverride{Letter: "402", Absent: []string{failures}}
	got, err := tr.wantCounters()
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "counters", got, map[string]int64{"identity.login.failures{reason=y}": 1})
	wantEqual(t, "the recording", tr.Counters[failures], int64(2))
	for _, bad := range []counterOverride{
		{"b", []string{failures}},
		{"402", []string{"identity.login.failures{reason=y}"}},
		{"402", []string{"identity.audit.failures{event_type=z}"}},
	} {
		tr.Go = &bad
		if _, err := tr.wantCounters(); err == nil {
			t.Errorf("%+v is accepted", bad)
		}
	}
}

func TestGoldenCompare_WantGoLeavesTheRecordingAlone(t *testing.T) {
	var s goldenStep
	if err := json.Unmarshal([]byte(strings.Replace(callStep, `"logs"`, `"go":{"letter":"p","set":{"message":"bang","code":16}},"logs"`, 1)), &s); err != nil {
		t.Fatal(err)
	}
	got, err := s.wantGo()
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "want", got, map[string]any{"code": 16.0, "message": "bang", "response": nil, "logs": []any{}, "audits": []any{}})
	wantEqual(t, "recorded message", s.Node["message"], any("boom"))
}

func TestGoldenCompare_DifferenceNamesTheFirstPath(t *testing.T) {
	want := map[string]any{"a": []any{1.0, map[string]any{"b": "x"}}, "n": nil}
	for name, c := range map[string]struct {
		got  any
		want string
	}{
		"equal":         {map[string]any{"a": []any{1.0, map[string]any{"b": "x"}}, "n": nil}, ""},
		"value":         {map[string]any{"a": []any{1.0, map[string]any{"b": "y"}}, "n": nil}, `.a.1.b: "y", want "x"`},
		"missing null":  {map[string]any{"a": want["a"]}, `.n: present false, want true`},
		"added field":   {map[string]any{"a": want["a"], "n": nil, "z": 1.0}, `.z: present true, want false`},
		"length":        {map[string]any{"a": []any{1.0}, "n": nil}, `.a: []interface {}{1}, want`},
		"another shape": {"text", `: "text", want map`},
	} {
		if got := difference("", c.got, want); (c.want == "") != (got == "") || !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func symbolsAt(seconds int64) *symbols {
	y := newSymbols()
	y.now = func() time.Time { return time.Unix(seconds, 500_000_000) }
	return y
}

func normalized(t *testing.T, y *symbols, node any) any {
	t.Helper()
	got, err := y.normalize("", node)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestGoldenCompare_TokensKeepTheirTextAndTimes(t *testing.T) {
	y := symbolsAt(1_798_000_000)
	forge := func(payload string) string {
		token, err := y.forge(map[string]any{"header": `{"alg":"HS256"}`, "payload": payload, "key": "k"})
		if err != nil {
			t.Fatal(err)
		}
		return token.(string)
	}
	token := forge(`{"b":"<é>","a":1,"iat":$now,"exp":$now+900}`)
	want := func(name string) any {
		return map[string]any{"access_token": map[string]any{
			"token": name, "header": `{"alg":"HS256"}`, "payload": `{"b":"<é>","a":1,"iat":$iat,"exp":$iat+900}`,
		}}
	}
	wantEqual(t, "token", normalized(t, y, map[string]any{"access_token": token}), want("$access.1"))
	wantEqual(t, "the same bytes again", normalized(t, y, map[string]any{"access_token": token}), want("$access.2"))
	wantEqual(t, "a reply time", normalized(t, y, "2026-12-23T04:41:40Z"), any("$iat+900"))
	for name, stale := range map[string]string{"old": forge(`{"iat":$now-61}`), "future": forge(`{"iat":$now+1}`), "none": forge(`{}`)} {
		if _, err := y.normalize("access_token", stale); err == nil {
			t.Errorf("%s iat is accepted", name)
		}
	}
	if _, err := y.normalize("access_token", "opaque"); err == nil {
		t.Error("an opaque access token is accepted")
	}
}

func TestGoldenCompare_SymbolsFollowTheValue(t *testing.T) {
	const refresh, id = "7d444840-9dc0-41d1-b245-5ffdce74fad2", "0b5e1f6e-3f0c-1f3a-9a55-0c8d2f1d3b11"
	y := symbolsAt(1_798_000_000)
	got := normalized(t, y, []any{
		map[string]any{"refresh_token": refresh},
		map[string]any{"token_hash": credential.SHA256Hex(refresh), "owner": "user:" + id},
		id, seededUUID + "000000000001",
		"$2b$10$" + strings.Repeat("a", 53), "oauthc_" + strings.Repeat("0", 32),
		strings.Repeat("x", 257), strings.Repeat("x", 256),
	})
	wantEqual(t, "values", got, any([]any{
		map[string]any{"refresh_token": "$refresh.1"},
		map[string]any{"token_hash": "sha256($refresh.1)", "owner": "user:$uuid.1"},
		"$uuid.1", seededUUID + "000000000001", "$bcrypt.1", "$client.1",
		map[string]any{"$repeat": []any{"x", 257.0}}, strings.Repeat("x", 256),
	}))
	for name, bad := range map[string]any{
		"a refresh token twice":     map[string]any{"refresh_token": refresh},
		"a refresh token, not v4":   map[string]any{"refresh_token": id},
		"a short code":              map[string]any{"code": "ab"},
		"a hash of nothing known":   credential.SHA256Hex("other"),
		"a bcrypt cost that is off": "$2b$12$" + strings.Repeat("a", 53),
		"an upper-case UUID":        strings.ToUpper(id),
		"microseconds":              "2026-01-01T00:00:00.123456Z",
	} {
		if got, err := y.normalize("", bad); err == nil {
			t.Errorf("%s becomes %v", name, got)
		}
	}
}

func TestGoldenCompare_TimesFarFromNowAreLiteral(t *testing.T) {
	y := symbolsAt(1_798_000_000)
	wantEqual(t, "times", normalized(t, y, []any{"2026-12-23T04:26:39.123Z", "2026-01-01T00:00:00.123Z"}), any([]any{"$time", "2026-01-01T00:00:00.123Z"}))
}

func TestGoldenCompare_ExpandBindsRequests(t *testing.T) {
	y := symbolsAt(1_798_000_000)
	y.name("refresh", "secret")
	got, err := y.expand(map[string]any{"a": []any{"$refresh.1", "x$refresh.1y"}, "b": map[string]any{"$repeat": []any{"ab", 2.0}}, "c": true})
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "request", got, any(map[string]any{"a": []any{"secret", "xsecrety"}, "b": "abab", "c": true}))
	if _, err := y.expand("$refresh.2"); err == nil {
		t.Error("an unbound symbol is sent as text")
	}
}

// Every status the contract names is recorded at least once.
func TestGoldenCompare_RecordingsAreUsable(t *testing.T) {
	paths, err := filepath.Glob("../testdata/golden/*.json")
	if err != nil || len(paths) != 10 {
		t.Fatalf("%d transcripts (%v), want 10", len(paths), err)
	}
	seen, rpcs := map[float64]bool{}, map[string]bool{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := parseTranscript(raw)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(path), err)
			continue
		}
		if sha, _ := tr.Provenance["base_sha"].(string); !strings.HasPrefix(sha, "0db7a791") {
			t.Errorf("%s: recorded at %q", filepath.Base(path), sha)
		}
		for _, s := range tr.Steps {
			if s.Kind == "call" {
				seen[s.Node["code"].(float64)] = true
				if s.Node["code"] == 0.0 {
					rpcs[s.RPC] = true
				}
			}
		}
	}
	for _, code := range []codes.Code{0, 3, 5, 6, 7, 9, 13, 16} {
		if !seen[float64(code)] {
			t.Errorf("no recorded %s", code)
		}
	}
	if len(rpcs) != 26 {
		t.Errorf("%d RPCs with a recorded success, want 26: %v", len(rpcs), slices.Sorted(maps.Keys(rpcs)))
	}
}
