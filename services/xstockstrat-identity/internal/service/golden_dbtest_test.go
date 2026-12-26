//go:build dbtest

package service

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/testdata"
)

const goldenDir = "../testdata/golden/"

func TestGoldenReplay_Session(t *testing.T)     { replay(t, "session") }
func TestGoldenReplay_OAuth(t *testing.T)       { replay(t, "oauth") }
func TestGoldenReplay_Metadata(t *testing.T)    { replay(t, "metadata") }
func TestGoldenReplay_Admin(t *testing.T)       { replay(t, "admin") }
func TestGoldenReplay_External(t *testing.T)    { replay(t, "external") }
func TestGoldenReplay_Errors(t *testing.T)      { replay(t, "errors") }
func TestGoldenReplay_SecretUnset(t *testing.T) { replay(t, "secret_unset") }
func TestGoldenReplay_Production(t *testing.T)  { replay(t, "production") }
func TestGoldenReplay_LedgerDown(t *testing.T)  { replay(t, "ledger_down") }
func TestGoldenReplay_LiveConfig(t *testing.T)  { replay(t, "live_config") }

// The scenarios' own statements run on a pool of their own: the service has two connections.
func onDatabase(t *testing.T, pool *pgxpool.Pool) (exec func(string), rows func(string) string) {
	exec = func(sql string) {
		t.Helper()
		conn, err := pool.Acquire(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		// The simple protocol takes several statements at once.
		if _, err := conn.Conn().PgConn().Exec(context.Background(), sql).ReadAll(); err != nil {
			t.Fatalf("%.80s: %v", sql, err)
		}
	}
	rows = func(sql string) (list string) {
		t.Helper()
		if err := pool.QueryRow(context.Background(), `SELECT coalesce(json_agg(r), '[]')::text FROM (`+sql+`) r`).Scan(&list); err != nil {
			t.Fatalf("%.80s: %v", sql, err)
		}
		return list
	}
	return exec, rows
}

func replay(t *testing.T, name string) {
	raw, err := os.ReadFile(goldenDir + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := parseTranscript(raw)
	if err != nil {
		t.Fatal(err)
	}
	url := testdata.NewDatabase(t, true)
	pool := openPool(t, url)
	h := newHarness(t, repository.New(pool), integers(tr.Env.Config))
	h.server.now = time.Now
	h.cfg.WatchAuthMode(t.Context())
	if tr.Env.Production {
		t.Setenv("APPLICATION_ENV", "production")
	}
	if tr.Env.NoSecret {
		t.Setenv("JWT_SECRET", "")
	}
	if tr.Env.NoLedger {
		h.ledger.Stop()
	}
	exec, rows := onDatabase(t, openPool(t, url))
	p := &player{syms: newSymbols(), target: target{
		conn: h.conn, exec: exec, rows: rows, configure: h.configure, logs: h.serviceLogs, audits: h.ledger.Appends,
	}}
	p.settle = func(logs, audits int) {
		deadline := time.Now().Add(5 * time.Second)
		for len(h.serviceLogs()) < logs || len(h.ledger.Appends()) < audits {
			if time.Now().After(deadline) {
				return // the comparison says what is missing
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	for _, s := range tr.Steps {
		want, err := s.wantGo()
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		got, err := p.play(s, want)
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		if d := difference("", got, want); d != "" {
			t.Errorf("%s: %s", s.ID, strings.TrimPrefix(d, "."))
		}
	}
	// A line or event that came late belongs to no step.
	time.Sleep(50 * time.Millisecond)
	if extra := h.serviceLogs()[p.logs:]; len(extra) > 0 || len(h.ledger.Appends()) != p.audits {
		t.Errorf("after the last step: logs %v, %d audit events of %d compared", extra, len(h.ledger.Appends()), p.audits)
	}
	counters, err := tr.wantCounters()
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "counters", h.goldenCounters(), counters)
}

// goldenCounters are totals with the audit duration, by count.
func (h *harness) goldenCounters() map[string]int64 {
	all := h.metrics.Totals()
	for name := range all {
		if !strings.HasPrefix(name, "identity.") {
			delete(all, name)
		}
	}
	return all
}
