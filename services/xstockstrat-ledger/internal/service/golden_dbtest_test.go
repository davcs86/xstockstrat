//go:build dbtest

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/config"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/repository"
)

// replayGolden plays a recorded transcript against the Go server under a fresh run prefix.
func replayGolden(t *testing.T, name string, client ledgerv1.LedgerServiceClient) {
	t.Helper()
	tr := loadTranscript(t, name)
	run := newGoldenRun()
	differences := 0
	for _, step := range tr.Steps {
		got, err := run.play(context.Background(), client, step)
		if err != nil {
			t.Fatalf("step %s: %v", step.ID, err)
		}
		if err := compareResult(step, got); err != nil {
			differences++
			t.Errorf("%v", err)
		}
	}
	t.Logf("%s: %d steps replayed under %s, %d differ", name, len(tr.Steps), run.prefix, differences)
}

func TestGoldenReplay_Main(t *testing.T) {
	// The recorded config (export.enabled true, max_window_days 365) is startDB's: the code defaults.
	replayGolden(t, "main", startDB(t).client)
}

func TestGoldenReplay_ExportDisabled(t *testing.T) {
	h := startDB(t)
	exportRan := func(context.Context, repository.ExportQuery, func([]event.Row) error) error {
		return errors.New("the export read ran with export.enabled = false")
	}
	srv := New(repository.NewEventRepo(h.pool), exportRan, config.MustSnapshotWatcher("ledger", exportConfig(false, 365)), nil, time.Now)
	replayGolden(t, "export_disabled", serve(t, srv).client(t))
}
