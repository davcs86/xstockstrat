package hub

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/alert"
	"github.com/xstockstrat/notify/internal/testutil"
)

func alertFor(user, category string, severity notifyv1.AlertSeverity, title string) *notifyv1.Alert {
	return &notifyv1.Alert{TargetUserId: user, Category: category, Severity: severity, Title: title}
}

const warning = notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING

// AC-3.
func TestMatching(t *testing.T) {
	info, none := notifyv1.AlertSeverity_ALERT_SEVERITY_INFO, notifyv1.AlertSeverity_ALERT_SEVERITY_UNSPECIFIED
	for _, c := range []struct {
		name   string
		filter Filter
		alert  *notifyv1.Alert
		want   int
	}{
		{"targeted at the subscriber", Filter{UserID: "u-7"}, alertFor("u-7", "trade", warning, ""), 1},
		{"targeted at somebody else", Filter{UserID: "u-7"}, alertFor("u-8", "trade", warning, ""), 0},
		{"targeted, and the subscriber has no id", Filter{}, alertFor("u-7", "trade", warning, ""), 0},
		{"broadcast", Filter{UserID: "u-7"}, alertFor("", "trade", warning, ""), 1},
		{"category in the filter", Filter{UserID: "u-7", Categories: []string{"risk", "trade"}}, alertFor("", "trade", warning, ""), 1},
		{"category not in the filter", Filter{UserID: "u-7", Categories: []string{"trade"}}, alertFor("", "Trade", warning, ""), 0},
		{"severity in the filter", Filter{UserID: "u-7", Severities: []notifyv1.AlertSeverity{warning}}, alertFor("", "x", warning, ""), 1},
		{"severity not in the filter", Filter{UserID: "u-7", Severities: []notifyv1.AlertSeverity{warning}}, alertFor("", "x", info, ""), 0},
		{"the zero severity is a real filter value", Filter{UserID: "u-7", Severities: []notifyv1.AlertSeverity{none}}, alertFor("", "x", none, ""), 1},
		{"every unknown severity is the same one", Filter{UserID: "u-7", Severities: []notifyv1.AlertSeverity{77}}, alertFor("", "x", alert.NormalizeSeverity(99), ""), 1},
		{"both filters must match", Filter{UserID: "u-7", Categories: []string{"trade"}, Severities: []notifyv1.AlertSeverity{info}}, alertFor("u-7", "trade", warning, ""), 0},
	} {
		h := New()
		h.Add(t.Context(), c.filter)
		if got := h.Broadcast(t.Context(), c.alert); got != c.want {
			t.Errorf("%s: delivered to %d, want %d", c.name, got, c.want)
		}
	}
}

func title(i int) string { return fmt.Sprint(i) }

// AC-5: 1,024 alerts fit, the next matching one evicts, and nobody else notices.
func TestSlowSubscriberIsEvictedAfterItsBacklog(t *testing.T) {
	logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
	h := New()
	slow := h.Add(t.Context(), Filter{UserID: "u-7"})
	fast := h.Add(t.Context(), Filter{UserID: "u-7"})
	other := h.Add(t.Context(), Filter{UserID: "u-8"})

	var got []string
	fastDone := make(chan error, 1)
	fastCtx, stopFast := context.WithCancel(t.Context())
	all := make(chan struct{})
	go func() {
		fastDone <- h.Serve(fastCtx, fast, func(a *notifyv1.Alert) error {
			if got = append(got, a.GetTitle()); len(got) == maxQueued+1 {
				close(all)
			}
			return nil
		})
	}()
	want := []string{}
	for i := range maxQueued + 1 {
		want = append(want, title(i))
		// The fast reader is never more than a few alerts behind.
		for deadline := time.Now().Add(5 * time.Second); ; {
			h.mu.Lock()
			behind := fast.pending
			h.mu.Unlock()
			if behind < maxQueued/2 || time.Now().After(deadline) {
				break
			}
			time.Sleep(time.Millisecond)
		}
		delivered := h.Broadcast(t.Context(), alertFor("u-7", "x", warning, title(i)))
		if wantDelivered := 2; i < maxQueued && delivered != wantDelivered || i == maxQueued && delivered != 1 {
			t.Fatalf("alert %d delivered to %d", i, delivered)
		}
	}
	<-all
	stopFast()
	<-fastDone
	if !slices.Equal(got, want) {
		t.Errorf("the fast subscriber got %d alerts, want all %d in order", len(got), len(want))
	}

	var backlog []string
	err := h.Serve(t.Context(), slow, func(a *notifyv1.Alert) error { backlog = append(backlog, a.GetTitle()); return nil })
	if status.Code(err) != codes.ResourceExhausted || status.Convert(err).Message() != "slow consumer evicted" {
		t.Errorf("eviction status = %v", err)
	}
	if !slices.Equal(backlog, want[:maxQueued]) {
		t.Errorf("the evicted subscriber got %d queued alerts, want %d", len(backlog), maxQueued)
	}
	if h.Len() != 1 || h.remove(other) != true {
		t.Error("only the unrelated subscriber must be left")
	}
	if counts := metrics.Counts("notify.stream.evictions"); len(counts) != 1 || counts["backpressure"] != 1 {
		t.Errorf("evictions = %v", counts)
	}
	if recs := logs.Find("StreamAlerts subscriber evicted"); len(recs) != 1 || recs[0].Attrs["reason"] != "backpressure" {
		t.Errorf("eviction log = %+v", recs)
	}
}

// The alert inside a blocked Send still counts against the bound.
func TestTheAlertBeingSentCounts(t *testing.T) {
	h := New()
	sub := h.Add(t.Context(), Filter{UserID: "u"})
	sending, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- h.Serve(t.Context(), sub, func(a *notifyv1.Alert) error {
			if a.GetTitle() == "0" {
				close(sending)
				<-release
			}
			return nil
		})
	}()
	h.Broadcast(t.Context(), alertFor("", "x", warning, "0"))
	<-sending
	for i := 1; i < maxQueued; i++ {
		if h.Broadcast(t.Context(), alertFor("", "x", warning, title(i))) != 1 {
			t.Fatalf("evicted at %d", i)
		}
	}
	if h.Broadcast(t.Context(), alertFor("", "x", warning, "last")) != 0 || h.Len() != 0 {
		t.Error("the 1,025th unsent alert must evict")
	}
	close(release)
	if err := <-done; status.Code(err) != codes.ResourceExhausted {
		t.Errorf("status = %v", err)
	}
}

func TestStreamEndings(t *testing.T) {
	t.Run("client leaves", func(t *testing.T) {
		logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
		h := New()
		ctx, cancel := context.WithCancel(t.Context())
		sub := h.Add(ctx, Filter{UserID: "u"})
		cancel()
		if err := h.Serve(ctx, sub, nil); status.Code(err) != codes.Canceled {
			t.Errorf("status = %v", err)
		}
		recs := logs.Find("StreamAlerts subscriber disconnected")
		if h.Len() != 0 || len(recs) != 1 || recs[0].Attrs["subId"] != sub.id || len(metrics.Counts("notify.stream.evictions")) != 0 {
			t.Errorf("open %d, logs %v, evictions %v", h.Len(), recs, metrics.Counts("notify.stream.evictions"))
		}
	})
	t.Run("client leaves during a send", func(t *testing.T) {
		metrics := testutil.CaptureMetrics(t)
		h := New()
		ctx, cancel := context.WithCancel(t.Context())
		sub := h.Add(ctx, Filter{UserID: "u"})
		h.Broadcast(ctx, alertFor("", "x", warning, "1"))
		_ = h.Serve(ctx, sub, func(*notifyv1.Alert) error { cancel(); return errors.New("transport is closing") })
		if h.Len() != 0 || len(metrics.Counts("notify.stream.evictions")) != 0 {
			t.Error("a disconnect was counted as an eviction")
		}
	})
	t.Run("write error", func(t *testing.T) {
		logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
		h := New()
		sub := h.Add(t.Context(), Filter{UserID: "u"})
		h.Broadcast(t.Context(), alertFor("", "x", warning, "1"))
		boom := errors.New("boom")
		if err := h.Serve(t.Context(), sub, func(*notifyv1.Alert) error { return boom }); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
		if counts := metrics.Counts("notify.stream.evictions"); h.Len() != 0 || len(counts) != 1 || counts["write_error"] != 1 {
			t.Errorf("open %d, evictions %v", h.Len(), counts)
		}
		if recs := logs.Find("StreamAlerts subscriber evicted"); len(recs) != 1 || recs[0].Attrs["reason"] != "write_error" {
			t.Errorf("logs = %v", recs)
		}
	})
}

// Subscribers join, read, stall, fail and leave while alerts are broadcast; run with -race. Every
// subscriber must end exactly once and see its alerts in order.
func TestConcurrentLifecycles(t *testing.T) {
	testutil.CaptureLogs(t)
	metrics := testutil.CaptureMetrics(t)
	h := New()
	stop := make(chan struct{})
	var emitters, readers sync.WaitGroup
	for range 4 {
		emitters.Go(func() {
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
					h.Broadcast(context.Background(), alertFor("", "x", warning, "a"))
				}
			}
		})
	}
	const perKind = 25
	for i := range 3 * perKind {
		readers.Go(func() {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			sub := h.Add(ctx, Filter{UserID: "u"})
			seen := 0
			err := h.Serve(ctx, sub, func(*notifyv1.Alert) error {
				seen++
				switch i % 3 {
				case 0: // leaves
					if seen == 50 {
						cancel()
					}
				case 1: // fails
					if seen == 50 {
						return errors.New("write failed")
					}
				case 2: // stalls until it is evicted
					for seen == 1 {
						h.mu.Lock()
						_, open := h.subs[sub]
						h.mu.Unlock()
						if !open {
							break
						}
						time.Sleep(100 * time.Microsecond)
					}
				}
				return nil
			})
			if err == nil {
				t.Error("a stream ended without an error")
			}
			if i%3 == 2 && (status.Code(err) != codes.ResourceExhausted || seen != maxQueued) {
				t.Errorf("stalled subscriber: %v after %d alerts, want an eviction after %d", err, seen, maxQueued)
			}
		})
	}
	readers.Wait()
	close(stop)
	emitters.Wait()
	counts := metrics.Counts("notify.stream.evictions")
	if h.Len() != 0 || counts["backpressure"] < perKind || counts["backpressure"]+counts["write_error"] > 3*perKind {
		t.Errorf("open %d, evictions %v", h.Len(), counts)
	}
}

func TestSeverityNames(t *testing.T) {
	for in, want := range map[notifyv1.AlertSeverity]string{0: "ALERT_SEVERITY_UNSPECIFIED", 4: "ALERT_SEVERITY_CRITICAL", 5: "UNRECOGNIZED", -1: "UNRECOGNIZED"} {
		if got := alert.SeverityName(in); got != want {
			t.Errorf("SeverityName(%d) = %q, want %q", in, got, want)
		}
	}
	if alert.NormalizeSeverity(3) != 3 || alert.NormalizeSeverity(99) != -1 || alert.NormalizeSeverity(-7) != -1 {
		t.Error("NormalizeSeverity")
	}
}
