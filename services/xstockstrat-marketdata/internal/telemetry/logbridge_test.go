package telemetry

import (
	"bytes"
	"log/slog"
	"net/http"
	"testing"
)

// TestDebugRecordsAreNotExported is @AC-1 @399, through a plain, a WithAttrs and a WithGroup logger:
// each derived handler must keep the level floor.
func TestDebugRecordsAreNotExported(t *testing.T) {
	rc := newOTLPReceiver(t, http.StatusOK)
	_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)
	logger := slog.New(WrapLogHandler(slog.DiscardHandler))
	for _, l := range []*slog.Logger{logger, logger.With("namespace", "x"), logger.WithGroup("g")} {
		l.Debug("debug-line")
		l.Info("info-line")
	}
	flush(t, forceFlush)

	var debug, info int
	for _, r := range rc.find("/otlp/v1/logs") {
		debug += bytes.Count(r.body, []byte("debug-line"))
		info += bytes.Count(r.body, []byte("info-line"))
	}
	if debug != 0 || info != 3 {
		t.Errorf("exported %d DEBUG and %d INFO records, want 0 and 3", debug, info)
	}
}
