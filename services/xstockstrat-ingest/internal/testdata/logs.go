package testdata

import (
	"context"
	"log/slog"
	"sync"
	"testing"
)

// Logs records every slog record written while a test runs, DEBUG included.
type Logs struct {
	mu   sync.Mutex
	recs []slog.Record
}

// CaptureLogs replaces the default logger for the test's duration; the test must not be parallel.
func CaptureLogs(t *testing.T) *Logs {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	l := &Logs{}
	slog.SetDefault(slog.New(l))
	return l
}

// Records returns the records written so far.
func (l *Logs) Records() []slog.Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]slog.Record(nil), l.recs...)
}

// Count returns how many records have this level and message.
func (l *Logs) Count(level slog.Level, msg string) int {
	n := 0
	for _, r := range l.Records() {
		if r.Level == level && r.Message == msg {
			n++
		}
	}
	return n
}

func (l *Logs) Enabled(context.Context, slog.Level) bool { return true }
func (l *Logs) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l *Logs) WithGroup(string) slog.Handler            { return l }
func (l *Logs) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.recs = append(l.recs, r)
	return nil
}
