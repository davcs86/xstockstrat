package audit

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/xstockstrat/identity/internal/testdata"
)

func trio(md metadata.MD) map[string][]string {
	got := map[string][]string{}
	for _, header := range []string{"x-user-id", "x-access-scope", "x-trace-id"} {
		if v, present := md[header]; present {
			got[header] = v
		}
	}
	return got
}

// AC-17
func TestAppend_RequestAndHeaders(t *testing.T) {
	ledger := testdata.NewFakeLedger(t)
	metrics := testdata.CaptureMetrics(t)
	logs := testdata.CaptureLogs(t)
	payload := map[string]any{"acting_admin_user_id": "a-1", "target_user_id": "u-1", "active": false}
	NewWithClient(ledger.Client()).Append(context.Background(), "identity.user.deactivated", "u-1",
		metadata.Pairs("x-user-id", "a-1", "x-access-scope", "4", "x-trace-id", "t-9", "authorization", "secret"), payload)

	appends := ledger.Appends()
	if len(appends) != 1 {
		t.Fatalf("%d appends, want 1", len(appends))
	}
	req := appends[0].Request
	if req.EventType != "identity.user.deactivated" || req.SourceService != "xstockstrat-identity" || req.StreamKey != "user:u-1" ||
		req.CorrelationId != "t-9" || req.IdempotencyKey != "identity.user.deactivated:u-1:t-9" {
		t.Errorf("request = %v", req)
	}
	if got := req.Payload.AsMap(); !reflect.DeepEqual(got, payload) {
		t.Errorf("payload = %v, want %v", got, payload)
	}
	if req.UserId != "" || req.OccurredAt != nil || len(req.Metadata) != 0 {
		t.Errorf("user_id, occurred_at and metadata must stay unset: %v", req)
	}
	if got, want := trio(appends[0].Headers), (map[string][]string{"x-user-id": {"a-1"}, "x-access-scope": {"4"}, "x-trace-id": {"t-9"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("headers = %v, want %v", got, want)
	}
	if _, leaked := appends[0].Headers["authorization"]; leaked {
		t.Error("a header outside the propagated three was forwarded")
	}
	if !appends[0].Deadline {
		t.Error("the append carries no deadline")
	}
	if got, want := metrics.Totals(), (map[string]int64{"identity.audit.append.duration": 1}); !maps.Equal(got, want) {
		t.Errorf("metrics = %v, want %v", got, want)
	}
	if lines := logs.Lines(); len(lines) != 0 {
		t.Errorf("a successful append logged %v", lines)
	}
}

func TestAppend_AbsentAndRepeatedHeaders(t *testing.T) {
	ledger := testdata.NewFakeLedger(t)
	client := NewWithClient(ledger.Client())
	client.Append(context.Background(), "identity.user.created", "u-1", metadata.Pairs("x-access-scope", "4"), nil)
	client.Append(context.Background(), "identity.user.created", "u-1", metadata.Pairs("x-trace-id", "a", "x-trace-id", "b", "x-user-id", " "), map[string]any{"updated_fields": []any{"phone", "displayName"}})

	appends := ledger.Appends()
	if len(appends) != 2 {
		t.Fatalf("%d appends, want 2", len(appends))
	}
	if req := appends[0].Request; req.CorrelationId != "" || req.IdempotencyKey != "" {
		t.Errorf("without a trace id: correlation %q, idempotency key %q, want both empty", req.CorrelationId, req.IdempotencyKey)
	}
	if got, want := trio(appends[0].Headers), (map[string][]string{"x-access-scope": {"4"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("absent headers must not be sent, even empty: %v", got)
	}
	if req := appends[1].Request; req.CorrelationId != "a, b" || req.IdempotencyKey != "identity.user.created:u-1:a, b" {
		t.Errorf("a repeated trace id: %v", req)
	}
	if got, want := trio(appends[1].Headers), (map[string][]string{"x-trace-id": {"a, b"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("headers = %v, want %v", got, want)
	}
	if got := appends[1].Request.Payload.AsMap()["updated_fields"]; !reflect.DeepEqual(got, []any{"phone", "displayName"}) {
		t.Errorf("updated_fields = %v", got)
	}
}

func TestAppend_FailuresAreCountedLoggedAndSwallowed(t *testing.T) {
	for name, tc := range map[string]struct {
		eventType string
		label     string
		payload   map[string]any
		answer    func(context.Context) error
		errorText string
	}{
		"status": {
			eventType: "identity.user.created", label: "identity.user.created", errorText: "14 UNAVAILABLE: down",
			answer: func(context.Context) error { return status.Error(codes.Unavailable, "down") },
		},
		"unlisted event type": {
			eventType: "identity.other", label: "other", errorText: "3 INVALID_ARGUMENT: no",
			answer: func(context.Context) error { return status.Error(codes.InvalidArgument, "no") },
		},
		"payload the wire cannot hold": {
			eventType: "identity.external.linked", label: "identity.external.linked", errorText: "proto: invalid type: []string",
			payload: map[string]any{"roles": []string{"admin"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ledger := testdata.NewFakeLedger(t)
			ledger.Answer(tc.answer)
			metrics, logs := testdata.CaptureMetrics(t), testdata.CaptureLogs(t)
			NewWithClient(ledger.Client()).Append(context.Background(), tc.eventType, "u-1", nil, tc.payload)

			want := map[string]int64{"identity.audit.failures{event_type=" + tc.label + "}": 1, "identity.audit.append.duration": 1}
			if got := metrics.Totals(); !maps.Equal(got, want) {
				t.Errorf("metrics = %v, want %v", got, want)
			}
			wantLog := []testdata.LogLine{{Level: "ERROR", Msg: "ledger audit append failed (best-effort)", Fields: map[string]any{"eventType": tc.eventType, "error": tc.errorText}}}
			got := logs.Lines()
			if len(got) == 1 {
				// protobuf randomizes the space after "proto:".
				got[0].Fields["error"] = normalizeSpace(got[0].Fields["error"].(string))
			}
			if !reflect.DeepEqual(got, wantLog) {
				t.Errorf("logs = %v, want %v", got, wantLog)
			}
		})
	}
}

func normalizeSpace(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r == '\u00a0' {
			out[i] = ' '
		}
	}
	return string(out)
}

// A caller that hangs up while the ledger is slow does not lose its audit event.
func TestAppend_OutlivesItsCaller(t *testing.T) {
	ledger := testdata.NewFakeLedger(t)
	received, release := make(chan struct{}), make(chan struct{})
	ledger.Answer(func(ctx context.Context) error {
		close(received)
		<-release
		return ctx.Err()
	})
	metrics := testdata.CaptureMetrics(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		NewWithClient(ledger.Client()).Append(ctx, "identity.user.created", "u-1", nil, nil)
		close(done)
	}()
	<-received
	cancel()
	select {
	case <-done:
		t.Fatal("the append ended with its caller")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-done
	if got := metrics.Totals(); got["identity.audit.failures{event_type=identity.user.created}"] != 0 {
		t.Errorf("metrics = %v, want no failure", got)
	}
}

// @AC-3 of feature 402: the log tells a stuck ledger from one that refuses or is down.
func TestAppend_GivesUpOnALedgerThatNeverAnswers(t *testing.T) {
	ledger := testdata.NewFakeLedger(t)
	ledger.Answer(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	metrics, logs := testdata.CaptureMetrics(t), testdata.CaptureLogs(t)
	client := NewWithClient(ledger.Client())
	client.timeout = 50 * time.Millisecond
	done := make(chan struct{})
	go func() {
		client.Append(context.Background(), "identity.user.created", "u-1", nil, nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the append still waits for the ledger")
	}
	want := map[string]int64{"identity.audit.failures{event_type=identity.user.created}": 1, "identity.audit.append.duration": 1}
	if got := metrics.Totals(); !maps.Equal(got, want) {
		t.Errorf("metrics = %v, want %v", got, want)
	}
	wantLog := []testdata.LogLine{{Level: "ERROR", Msg: "ledger did not answer the audit append in time (best-effort)", Fields: map[string]any{"eventType": "identity.user.created", "timeout": "50ms"}}}
	if got := logs.Lines(); !reflect.DeepEqual(got, wantLog) {
		t.Errorf("logs = %v, want %v", got, wantLog)
	}
}

// The ledger's own DEADLINE_EXCEEDED is an answer.
func TestAppend_ADeadlineReportedByTheLedgerIsAnOrdinaryFailure(t *testing.T) {
	ledger := testdata.NewFakeLedger(t)
	ledger.Answer(func(context.Context) error { return status.Error(codes.DeadlineExceeded, "database") })
	logs := testdata.CaptureLogs(t)
	NewWithClient(ledger.Client()).Append(context.Background(), "identity.user.created", "u-1", nil, nil)
	if got := logs.Lines(); len(got) != 1 || got[0].Msg != "ledger audit append failed (best-effort)" || got[0].Fields["error"] != "4 DEADLINE_EXCEEDED: database" {
		t.Errorf("logs = %v", got)
	}
}

func TestNew(t *testing.T) {
	if want := (keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}); clientKeepalive != want {
		t.Errorf("clientKeepalive = %+v, want %+v", clientKeepalive, want)
	}
	for _, name := range []string{"MTLS_CERT", "MTLS_KEY", "MTLS_CA_CERT"} {
		t.Setenv(name, "")
	}
	if got := NewWithClient(nil).timeout; got != 3*time.Second {
		t.Errorf("timeout = %v, want 3s", got)
	}
	if _, err := New("127.0.0.1:1"); err == nil {
		t.Error("New without mTLS material must fail closed")
	}
	if got := errorText(errors.New("plain")); got != "plain" {
		t.Errorf("errorText = %q", got)
	}
}
