package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/sources"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

const sourceType = "mcp_client"

// Store lists the sources and records their failures.
type Store interface {
	ActiveSources(ctx context.Context) ([]sources.Row, error)
	MarkSourceError(ctx context.Context, owner, slug, reason string) error
}

// Settings are the live config values and secrets a cycle reads.
type Settings interface {
	MCPPollInterval() time.Duration
	MCPRequestTimeout() time.Duration
	ResolveSecret(ctx context.Context, key, userID string, timeout time.Duration) (value string, found bool, err error)
}

// Fetcher calls a source's MCP tool; MCPClient is the real one.
type Fetcher interface {
	Fetch(ctx context.Context, endpoint, tool string, arguments *pycompat.Object, bearer string, timeout time.Duration) (Result, error)
}

// Ingester stores one signal; signals.Ingester is the real one.
type Ingester interface {
	Ingest(ctx context.Context, sig *ingestv1.ExternalSignal, owner, traceID string) (id int64, deduplicated bool, err error)
}

// Loop polls every active mcp_client source on a schedule.
type Loop struct {
	Store    Store
	Settings Settings
	Fetcher  Fetcher
	Ingester Ingester
}

// Run sleeps for the poll interval, then runs a cycle, until ctx is done.
func (l *Loop) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(l.Settings.MCPPollInterval()):
		}
		err := lifecycle.Guard(ctx, func() error { return l.RunCycle(ctx) })
		if errors.Is(err, lifecycle.ErrStopped) {
			return
		}
		if err != nil {
			slog.WarnContext(ctx, "mcp_client loop cycle failed: "+err.Error())
		}
	}
}

// RunCycle polls each source once. A source's failure is recorded on the source and does not end the
// cycle; a cycle in which every source failed is no healthy tick.
func (l *Loop) RunCycle(ctx context.Context) error {
	started := time.Now()
	rows, err := l.Store.ActiveSources(ctx)
	if err != nil {
		return err
	}
	timeout := l.Settings.MCPRequestTimeout()
	attempted, failed := 0, 0
	for _, src := range rows {
		if src.SourceType != sourceType {
			continue
		}
		attempted++
		pollStarted := time.Now()
		outcome := "error"
		err := lifecycle.Guard(ctx, func() (err error) {
			outcome, err = l.poll(ctx, &src, timeout)
			return err
		})
		if errors.Is(err, lifecycle.ErrStopped) {
			return err
		}
		telemetry.RecordSourcePoll(ctx, outcome)
		telemetry.RecordSourcePollDuration(ctx, time.Since(pollStarted))
		if err == nil {
			continue
		}
		failed++
		slog.WarnContext(ctx, fmt.Sprintf("mcp_client loop: source %s failed: %s", src.Slug, err))
		if err := lifecycle.BestEffort(ctx, "mcp_client loop: failed to record error for "+src.Slug, func() error {
			return l.Store.MarkSourceError(ctx, src.UserID, src.Slug, err.Error())
		}); err != nil {
			return err
		}
	}
	if attempted > 0 && failed == attempted {
		return nil
	}
	state := ""
	if attempted == 0 {
		state = "idle"
	}
	telemetry.LogTickOK(ctx, telemetry.LoopMCPClient, time.Since(started), state)
	return nil
}

// poll runs one source and returns its ingest.source.poll outcome. A missing bearer is recorded on the
// source and is not an error.
func (l *Loop) poll(ctx context.Context, src *sources.Row, timeout time.Duration) (outcome string, err error) {
	cfg, err := sources.Config(src.ConfigJSON)
	if err != nil {
		return "error", err
	}
	if !pycompat.Truthy(cfg.Get("mcp_endpoint")) || !pycompat.Truthy(cfg.Get("mcp_tool")) {
		return "config_error", errors.New("mcp_endpoint/mcp_tool missing from config_json")
	}

	bearer := ""
	if src.CredentialsRef != nil && *src.CredentialsRef != "" {
		_, key := config.SplitCredentialsRef(*src.CredentialsRef)
		value, found, err := l.Settings.ResolveSecret(ctx, key, src.UserID, timeout)
		if err != nil {
			return "error", err
		}
		if found {
			bearer = value
		}
	}
	if bearer == "" {
		const reason = "bearer not configured"
		if err := l.Store.MarkSourceError(ctx, src.UserID, src.Slug, reason); err != nil {
			return "error", err
		}
		slog.WarnContext(ctx, fmt.Sprintf("mcp_client loop: source %s %s", src.Slug, reason))
		return "no_bearer", nil
	}

	endpoint, endpointOK := cfg.Get("mcp_endpoint").(string)
	tool, toolOK := cfg.Get("mcp_tool").(string)
	if !endpointOK || !toolOK {
		return "error", errors.New("mcp_endpoint/mcp_tool must be text")
	}
	arguments := pycompat.NewObject()
	if v := cfg.Get("mcp_arguments"); pycompat.Truthy(v) {
		var ok bool
		if arguments, ok = v.(*pycompat.Object); !ok {
			return "error", errors.New("mcp_arguments must be an object")
		}
	}
	result, err := l.Fetcher.Fetch(ctx, endpoint, tool, arguments, bearer, timeout)
	if err != nil {
		return "error", err
	}
	entries, err := result.items()
	if err != nil {
		return "error", err
	}
	parsed, err := extract(ctx, entries, src.Slug)
	if err != nil {
		return "error", err
	}
	return l.ingest(ctx, src, parsed)
}

func (l *Loop) ingest(ctx context.Context, src *sources.Row, parsed []item) (outcome string, err error) {
	ingested, skipped := 0, 0
	var firstErr error
	traceID := uuid.NewString()
	for _, it := range parsed {
		result := "ingested"
		err := lifecycle.Guard(ctx, func() error {
			sig, err := it.signal(src.Slug, time.Now())
			if err != nil {
				return err
			}
			_, deduplicated, err := l.Ingester.Ingest(ctx, sig, src.UserID, traceID)
			if deduplicated {
				result = "deduplicated"
			}
			return err
		})
		if errors.Is(err, lifecycle.ErrStopped) {
			return "", err
		}
		if err != nil {
			telemetry.RecordSignalOutcome(ctx, "mcp_poll", signals.Outcome(err))
			slog.WarnContext(ctx, fmt.Sprintf("mcp_client loop: source %s item skipped: %s", src.Slug, err))
			skipped++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		telemetry.RecordSignalOutcome(ctx, "mcp_poll", result)
		ingested++
	}
	slog.InfoContext(ctx, fmt.Sprintf("mcp_client loop: source %s polled ingested=%d skipped=%d", src.Slug, ingested, skipped))
	if len(parsed) > 0 && skipped == len(parsed) {
		return "all_items_failed", fmt.Errorf("all %d items failed: %w", len(parsed), firstErr)
	}
	return "ok", nil
}
