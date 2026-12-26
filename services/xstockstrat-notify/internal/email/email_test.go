package email

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

type digest struct {
	Bytes  int
	SHA256 string
}

func digestOf(s string) digest {
	sum := sha256.Sum256([]byte(s))
	return digest{Bytes: len(s), SHA256: hex.EncodeToString(sum[:])}
}

// AC-14: subject and text are the bytes Node renders, at and around both limits.
func TestRenderMatchesNode(t *testing.T) {
	var file struct {
		TextBudget int `json:"text_budget"`
		Cases      []struct {
			Payload struct {
				Symbol, Source, Severity, Title, Body *string
				Conviction                            *float64
				NegZero                               bool `json:"conviction_negzero"`
			}
			SubjectText *string `json:"subject_text"`
			BodyText    *string `json:"body_text"`
			Repeat      *struct {
				Field, Unit string
				N           int
			}
			Subject, Text digest
		}
	}
	load(t, "render.json", &file)
	if file.TextBudget != textMaxJSONBytes {
		t.Fatalf("text budget = %d, Node's is %d", textMaxJSONBytes, file.TextBudget)
	}
	for i, c := range file.Cases {
		p := Payload{Source: "analysis", Severity: "ALERT_SEVERITY_WARNING", Title: "T", Body: "B", Timestamp: "2026-12-25T06:55:07.084Z", Conviction: c.Payload.Conviction}
		for _, f := range []struct {
			set *string
			dst *string
		}{{c.Payload.Symbol, &p.Symbol}, {c.Payload.Source, &p.Source}, {c.Payload.Severity, &p.Severity}, {c.Payload.Title, &p.Title}, {c.Payload.Body, &p.Body}} {
			if f.set != nil {
				*f.dst = *f.set
			}
		}
		if c.Payload.NegZero {
			p.Conviction = new(math.Copysign(0, -1))
		}
		if c.Payload.Symbol != nil && *c.Payload.Symbol == "" {
			continue // the dispatcher never passes an empty symbol on
		}
		if c.Repeat != nil {
			value := strings.Repeat(c.Repeat.Unit, c.Repeat.N)
			if c.Repeat.Field == "title" {
				p.Title = value
			} else {
				p.Body = value
			}
			got := Render(p)
			if digestOf(got.Subject) != c.Subject || digestOf(got.Text) != c.Text {
				t.Errorf("case %d (%q ×%d in %s): subject %v text %v, want %v %v", i, c.Repeat.Unit, c.Repeat.N, c.Repeat.Field, digestOf(got.Subject), digestOf(got.Text), c.Subject, c.Text)
			}
			continue
		}
		if got := Render(p); got.Subject != *c.SubjectText || got.Text != *c.BodyText {
			t.Errorf("case %d: got %q / %q, want %q / %q", i, got.Subject, got.Text, *c.SubjectText, *c.BodyText)
		}
	}
}

func TestRoutingTablesMatchNode(t *testing.T) {
	var file struct {
		Cases []struct {
			Mode     Mode
			BaseSet  bool `json:"base_set"`
			Key      KeyKind
			Dispatch Action
			Route    Route
		}
	}
	load(t, "tables.json", &file)
	if len(file.Cases) != 18 {
		t.Fatalf("%d combinations, want 18", len(file.Cases))
	}
	for _, c := range file.Cases {
		if got := DispatchAction(c.Mode, c.BaseSet, c.Key); got != c.Dispatch {
			t.Errorf("DispatchAction(%s, %v, %s) = %s, want %s", c.Mode, c.BaseSet, c.Key, got, c.Dispatch)
		}
		if got := WorkerRoute(c.Mode, c.BaseSet, c.Key); got != c.Route {
			t.Errorf("WorkerRoute(%s, %v, %s) = %s, want %s", c.Mode, c.BaseSet, c.Key, got, c.Route)
		}
	}
}

func TestSettingsMatchNode(t *testing.T) {
	var file struct {
		Cases []struct {
			Config  map[string]string
			Mode    Mode
			URL     string
			AppID   string `json:"app_id"`
			To      string
			BaseSet bool `json:"base_set"`
		}
	}
	load(t, "settings.json", &file)
	for _, c := range file.Cases {
		values := map[string]any{}
		for k, v := range c.Config {
			values[k] = v
		}
		cfg := testutil.Config(values)
		if got := ReadMode(cfg); got != c.Mode {
			t.Errorf("%v: mode %s, want %s", c.Config, got, c.Mode)
		}
		s := ReadSettings(cfg)
		if s.URL != c.URL || s.AppID != c.AppID || s.To != c.To || s.BaseSet() != c.BaseSet {
			t.Errorf("%v: settings %+v, want %+v", c.Config, s, c)
		}
		if s.URL != "" && s.Endpoint.Host == "" {
			t.Errorf("%v: an accepted URL has no parsed endpoint", c.Config)
		}
	}
}
