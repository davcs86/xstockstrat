package urlrule

import (
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xstockstrat/notify/internal/testutil"
)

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

// AC-10: every verdict was produced by the Node rule on Node 24.
func TestCheckMatchesNode(t *testing.T) {
	var file struct {
		Lists []string
		Cases []struct {
			URL    string
			List   int
			Href   string
			Origin string
			Reason Reason
		}
	}
	load(t, "callback.json", &file)
	accepted := 0
	for _, c := range file.Cases {
		raw := unb64(t, c.URL)
		u, reason := Check(raw, file.Lists[c.List])
		if reason != c.Reason {
			t.Errorf("Check(%q, list %d) = %q, want %q", raw, c.List, reason, c.Reason)
			continue
		}
		if c.Reason != "" {
			continue
		}
		accepted++
		if href := unb64(t, c.Href); u.Authority() != c.Origin || u.Href != href {
			t.Errorf("Check(%q) = %q %q, want %q %q", raw, u.Authority(), u.Href, c.Origin, href)
		}
	}
	if len(file.Cases) < 3000 || accepted < 500 {
		t.Errorf("%d cases, %d accepted: the vector file lost its coverage", len(file.Cases), accepted)
	}
}

func TestCheckExamples(t *testing.T) {
	const allowed = "hooks.example.com, https://other.example:8443"
	for _, c := range []struct {
		raw, allowed string
		origin, href string
		reason       Reason
	}{
		{`https://HOOKS.example.com:443/a\b?x=1`, allowed, "hooks.example.com:443", "https://hooks.example.com/a/b?x=1", ""},
		{"https://other.example:8443/x", allowed, "other.example:8443", "https://other.example:8443/x", ""},
		{"https://0x7f.1/a", "127.0.0.1", "127.0.0.1:443", "https://127.0.0.1/a", ""},
		{"https://hooks.example.com./a", allowed, "", "", TrailingDot},
		{"https://user@hooks.example.com/a", allowed, "", "", Userinfo},
		{"http://hooks.example.com/a", allowed, "", "", Scheme},
		{"https://hooks.example.com.evil.test/a", allowed, "", "", OriginNotAllowed},
		{"https://hooks.example.com:8443/a", allowed, "", "", OriginNotAllowed},
		{"https://evilhooks.example.com/a", allowed, "", "", OriginNotAllowed},
		{"https://evil.hooks.example.com/a", allowed, "", "", OriginNotAllowed},
		{"https://example.com/a", allowed, "", "", OriginNotAllowed},
		{"https://hooks.example.com:4430/a", allowed, "", "", OriginNotAllowed},
		{"https://hooks.example.com:44/a", allowed, "", "", OriginNotAllowed},
		{"https://other.example:844/a", allowed, "", "", OriginNotAllowed},
		{"https://other.example:18443/a", allowed, "", "", OriginNotAllowed},
		{"https://other.example/a", allowed, "", "", OriginNotAllowed},
		{"https://other.example:8443/a", "other.example:844", "", "", OriginNotAllowed},
		{"https://evil.test/https://hooks.example.com/?u=hooks.example.com#hooks.example.com", allowed, "", "", OriginNotAllowed},
		{"https://hooks.example.com/a b", allowed, "", "", BadCharacters},
		{"https://", allowed, "", "", Unparseable},
		{"https://hooks.example.com/" + strings.Repeat("a", 2023), allowed, "", "", TooLong},
		{"https://hooks.example.com/a", "", "", "", OriginNotAllowed},
	} {
		u, reason := Check(c.raw, c.allowed)
		if reason != c.reason {
			t.Errorf("Check(%q) = %q, want %q", c.raw, reason, c.reason)
		} else if reason == "" && (u.Authority() != c.origin || u.Href != c.href) {
			t.Errorf("Check(%q) = %q %q", c.raw, u.Authority(), u.Href)
		}
	}
}

func TestParseAllowedOriginsMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct {
			Raw       string
			Origins   []string
			Malformed int
		}
	}
	load(t, "origins.json", &file)
	for _, c := range file.Cases {
		origins, malformed := ParseAllowedOrigins(c.Raw)
		if got := slices.Sorted(maps.Keys(origins)); !slices.Equal(got, c.Origins) || malformed != c.Malformed {
			t.Errorf("ParseAllowedOrigins(%q) = %v, %d; want %v, %d", c.Raw, got, malformed, c.Origins, c.Malformed)
		}
	}
}

func TestTargetMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct{ Raw, Host, Target string }
	}
	load(t, "target.json", &file)
	for _, c := range file.Cases {
		if u, ok := Parse(c.Raw); !ok || u.Target != c.Target || u.Host != c.Host {
			t.Errorf("Parse(%q) = %q %q %v, want %q %q", c.Raw, u.Host, u.Target, ok, c.Host, c.Target)
		}
	}
}

func TestDisplayOriginMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct{ Raw, Display string }
	}
	load(t, "display.json", &file)
	for _, c := range file.Cases {
		if got := DisplayOrigin(c.Raw); got != c.Display {
			t.Errorf("DisplayOrigin(%q) = %q, want %q", c.Raw, got, c.Display)
		}
	}
}

func TestResolve(t *testing.T) {
	base, _ := Parse("https://a.example/dir/x?q")
	for ref, want := range map[string]string{
		"/t": "https://a.example/t", "y": "https://a.example/dir/y", "//b.example": "https://b.example/",
		"http://c.example/z": "http://c.example/z", `\\d.example`: "https://d.example/",
	} {
		if u, ok := base.Resolve(ref); !ok || u.Href != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", ref, u.Href, ok, want)
		}
	}
	for _, ref := range []string{"https://", "ftp://a.example/", "javascript:x"} {
		if u, ok := base.Resolve(ref); ok {
			t.Errorf("Resolve(%q) = %q, want a refusal", ref, u.Href)
		}
	}
	if u, _ := Parse("http://a.example"); u.Authority() != "a.example:80" {
		t.Errorf("http default port: %q", u.Authority())
	}
	if u, _ := Parse("https://u:p@a.example"); !u.Credentials {
		t.Error("credentials not reported")
	}
}

func TestCheckConfiguredReadsLiveAndLimitsTheWarning(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	synctest.Test(t, func(t *testing.T) {
		cfg := testutil.Config(map[string]any{"webhook.allowed_origins": "a.example,b.example/path"})
		var c Checker
		const raw = "https://a.example/secret-path"
		const message = "webhook.allowed_origins has malformed entries — they match nothing"
		warns := func() int { return len(logs.Find(message)) }

		if _, reason := c.CheckConfigured(t.Context(), cfg, raw); reason != "" || warns() != 1 {
			t.Fatalf("first check: reason %q, %d warnings; want none and 1", reason, warns())
		}
		time.Sleep(time.Minute - time.Nanosecond)
		c.CheckConfigured(t.Context(), cfg, raw)
		if warns() != 1 {
			t.Errorf("%d warnings within 60s, want 1", warns())
		}
		time.Sleep(time.Nanosecond)
		c.CheckConfigured(t.Context(), cfg, raw)
		if warns() != 2 {
			t.Errorf("%d warnings after 60s, want 2", warns())
		}
		if rec := logs.Find(message)[0]; rec.Level != slog.LevelWarn || rec.Attrs["malformed"] != int64(1) {
			t.Errorf("warning = %+v", rec)
		}
		testutil.SetConfig(cfg, map[string]any{"webhook.allowed_origins": "b.example"})
		if _, reason := c.CheckConfigured(t.Context(), cfg, raw); reason != OriginNotAllowed {
			t.Errorf("after the origin was removed: %q", reason)
		}
		if strings.Contains(logs.Text(), "secret-path") {
			t.Error("a callback URL reached the log")
		}
	})
}
