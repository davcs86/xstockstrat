package service

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
)

// AC-4.
func TestStreamWithoutAnOwner(t *testing.T) {
	r := newRig(t, &fakeStore{})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	stream, err := r.client.StreamAlerts(ctx, &notifyv1.StreamAlertsRequest{UserId: "u-7"}) //nolint:staticcheck // must be ignored
	if err != nil {
		t.Fatal(err)
	}
	_, err = stream.Recv()
	wantStatus(t, "StreamAlerts", err, codes.InvalidArgument, "x-user-id header required")
	if v, ok := r.metrics.Gauge("notify.stream.subscribers"); !ok || v != 0 || r.logs.Find("New StreamAlerts subscriber") != nil {
		t.Errorf("gauge %v, %v", v, ok)
	}
}

// AC-3.
func TestStreamFilters(t *testing.T) {
	r := newRig(t, &fakeStore{})
	ctx := user(t.Context(), "u-7")
	filtered := r.subscribe(ctx, &notifyv1.StreamAlertsRequest{UserId: "u-8", Categories: []string{"trade"}, //nolint:staticcheck // must be ignored
		Severities: []notifyv1.AlertSeverity{notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING}})
	unknown := r.subscribe(ctx, &notifyv1.StreamAlertsRequest{Severities: []notifyv1.AlertSeverity{77}})
	if lines := r.logs.Find("New StreamAlerts subscriber"); len(lines) != 2 || !reflect.DeepEqual(lines[1].Attrs["categories"], []string{}) {
		t.Errorf("%+v", lines)
	}
	if v, _ := r.metrics.Gauge("notify.stream.subscribers"); v != 2 {
		t.Errorf("gauge = %v", v)
	}
	emit := func(title string, change func(*notifyv1.EmitAlertRequest)) {
		if _, err := r.client.EmitAlert(t.Context(), emitRequest(func(q *notifyv1.EmitAlertRequest) { q.Title = title }, change)); err != nil {
			t.Fatal(err)
		}
	}
	emit("other category", func(q *notifyv1.EmitAlertRequest) { q.Category = "risk" })
	emit("other user", func(q *notifyv1.EmitAlertRequest) { q.TargetUserId = "u-8" })
	emit("match", func(*notifyv1.EmitAlertRequest) {})
	emit("unknown severity", func(q *notifyv1.EmitAlertRequest) { q.Severity = 99 })
	emit("to everyone", func(q *notifyv1.EmitAlertRequest) { q.TargetUserId = "" })

	for _, want := range []string{"match", "to everyone"} {
		a, err := filtered.Recv()
		if err != nil || a.GetTitle() != want || a.GetRead() || a.GetReadAt() != nil || a.GetAcknowledged() {
			t.Errorf("%v, %v, want %q", a, err, want)
		}
	}
	if a, err := unknown.Recv(); err != nil || a.GetTitle() != "unknown severity" || a.GetSeverity() != -1 {
		t.Errorf("%v, %v", a, err)
	}
}

func TestStreamEndsWithItsClient(t *testing.T) {
	r := newRig(t, &fakeStore{})
	ctx, cancel := context.WithCancel(user(t.Context(), "u-7"))
	r.subscribe(ctx, &notifyv1.StreamAlertsRequest{})
	cancel()
	r.waitForStreams(0)
	if v, _ := r.metrics.Gauge("notify.stream.subscribers"); v != 0 {
		t.Errorf("gauge = %v", v)
	}
}

// AC-5, over real flow control: the stalled client's window fills, then its queue.
func TestStalledClientIsEvicted(t *testing.T) {
	r := newRig(t, &fakeStore{})
	ctx := user(t.Context(), "u-7")
	stalled := r.subscribe(ctx, &notifyv1.StreamAlertsRequest{})
	reading := r.subscribe(ctx, &notifyv1.StreamAlertsRequest{})
	const limit = 4000
	got := make(chan string, limit)
	go func() {
		for {
			a, err := reading.Recv()
			if err != nil {
				return
			}
			got <- a.GetAlertId()
		}
	}()
	body := strings.Repeat("x", 4096)
	emitted := 0
	for ; len(r.metrics.Counts("notify.stream.evictions")) == 0; emitted++ {
		if emitted == limit {
			t.Fatalf("no eviction after %d alerts", limit)
		}
		begin := time.Now()
		resp, err := r.client.EmitAlert(t.Context(), emitRequest(func(q *notifyv1.EmitAlertRequest) { q.Body = body }))
		if err != nil || time.Since(begin) > time.Second {
			t.Fatalf("emit %d: %v after %v", emitted, err, time.Since(begin))
		}
		if id := receive(t, "alert for the reading client", got); id != resp.GetAlertId() {
			t.Fatalf("alert %d arrived out of order", emitted)
		}
		// The side channels are not under test, but their buffers must not fill up.
		receive(t, "fanout", r.side.sent)
		receive(t, "push", r.side.pushed)
	}
	backlog := 0
	var err error
	for ; err == nil; backlog++ {
		_, err = stalled.Recv()
	}
	backlog--
	wantStatus(t, "stalled stream", err, codes.ResourceExhausted, "slow consumer evicted")
	// Everything but the alert that found the queue full was still delivered.
	if backlog != emitted-1 || backlog < 1024 {
		t.Errorf("the evicted client got %d of %d alerts", backlog, emitted)
	}
	if n := r.metrics.Counts("notify.stream.evictions"); n["backpressure"] != 1 || len(n) != 1 || r.hub.Len() != 1 {
		t.Errorf("evictions %v, %d streams left", n, r.hub.Len())
	}
}
