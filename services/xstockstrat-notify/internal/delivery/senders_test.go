package delivery

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

func TestSendGridRequest(t *testing.T) {
	metrics := testutil.CaptureMetrics(t)
	http := answers(202)
	s := NewSendGrid(testutil.Config(map[string]any{"fanout.sendgrid_from_email": " from@example.com", "fanout.sendgrid_to_email": "to@example.com"}), apiKey, http)
	if !s.Send(t.Context(), email.Email{Subject: "S<&>", Text: "a\nb\u2028"}, "a-1") {
		t.Error("a 202 is a success")
	}
	p := http.seen()[0]
	want := `{"personalizations":[{"to":[{"email":"to@example.com"}]}],"from":{"email":" from@example.com"},"subject":"S<&>","content":[{"type":"text/plain","value":"a\nb` + "\u2028" + `"}]}`
	if p.body != want || p.href != "https://api.sendgrid.com/v3/mail/send" || !p.follow {
		t.Errorf("request = %+v", p)
	}
	if len(p.header) != 2 || p.header["Authorization"] != "Bearer "+apiKey || p.header["Content-Type"] != "application/json" {
		t.Errorf("header = %v", p.header)
	}
	if p.timeout > 3*time.Second || p.timeout < 2*time.Second {
		t.Errorf("timeout = %v, want 3s", p.timeout)
	}
	metrics.WantDeliveries(map[string]int64{"sendgrid/sent": 1})
}

func TestSendGridEnabled(t *testing.T) {
	cfg := testutil.Config(nil)
	if s := NewSendGrid(cfg, "", nil); s.Enabled() || s.HasCredential() {
		t.Error("no key")
	}
	s := NewSendGrid(cfg, apiKey, nil)
	if s.Enabled() || !s.HasCredential() {
		t.Error("a key without addresses is a credential only")
	}
	if s.Send(t.Context(), email.Email{}, "a") {
		t.Error("a disabled sender sent")
	}
	testutil.SetConfig(cfg, map[string]any{"fanout.sendgrid_from_email": "a"})
	if s.Enabled() {
		t.Error("one address is not enough")
	}
	testutil.SetConfig(cfg, sendgridKeys)
	if !s.Enabled() {
		t.Error("an address set later needs no restart")
	}
}

func TestCommsgunStatusClassesMatchNode(t *testing.T) {
	var file struct {
		Cases []struct {
			Status int
			Kind   string
			Class  string
		}
	}
	load(t, "commsgun_status.json", &file)
	kinds := map[sendKind]string{sendDelivered: "delivered", sendRetry: "retry", sendPermanent: "permanent"}
	for _, c := range file.Cases {
		got := classifyStatus(c.Status)
		if kinds[got.kind] != c.Kind || got.class != c.Class {
			t.Errorf("status %d: %s %q, want %s %q", c.Status, kinds[got.kind], got.class, c.Kind, c.Class)
		}
		if (got.outcome == telemetry.OutcomeHTTPError) != (got.kind == sendRetry) {
			t.Errorf("status %d: outcome %q", c.Status, got.outcome)
		}
	}
}

func TestRetryAfterMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct {
			Value   *string
			Seconds *int64
		}
	}
	load(t, "retry_after.json", &file)
	for _, c := range file.Cases {
		value, want := "", int64(0)
		if c.Value != nil {
			value = *c.Value
		}
		if c.Seconds != nil {
			want = *c.Seconds
		}
		if got := parseRetryAfter(value); got != want {
			t.Errorf("Retry-After %q = %d, want %d", value, got, want)
		}
	}
}

// AC-14: the bytes of a retry, and of a row the Node service queued, are the bytes Node sent.
func TestCommsgunBodyMatchesNode(t *testing.T) {
	var file struct {
		Cases []struct{ Recipient, Subject, Text, Body string }
	}
	load(t, "commsgun_body.json", &file)
	for _, c := range file.Cases {
		if got := string(commsgunBody(c.Recipient, c.Subject, c.Text)); got != c.Body {
			t.Errorf("body = %s, want %s", got, c.Body)
		}
	}
}

func commsgunCall(t *testing.T, http *stubHTTP, values map[string]any) sendResult {
	t.Helper()
	endpoint, _ := urlrule.Parse("https://hub.example/secret-path")
	return NewCommsgun(testutil.Config(values), http).Send(t.Context(), commsgunRequest{endpoint: endpoint, appID: "app-1", key: "k", alertID: "a-1", recipient: "r", subject: "s", text: "t"})
}

func TestCommsgunRequest(t *testing.T) {
	http := answers(202)
	if got := commsgunCall(t, http, nil); got.kind != sendDelivered {
		t.Errorf("result = %+v", got)
	}
	p := http.seen()[0]
	want := map[string]string{"Content-Type": "application/json", "X-Commsgun-App": "app-1", "Authorization": "Bearer k", "Idempotency-Key": "alert:a-1"}
	if p.follow || p.href != "https://hub.example/secret-path" || len(p.header) != len(want) {
		t.Errorf("request = %+v", p)
	}
	for name, value := range want {
		if p.header[name] != value {
			t.Errorf("%s = %q, want %q", name, p.header[name], value)
		}
	}
}

func TestCommsgunRetryAfterOnRetriesOnly(t *testing.T) {
	if got := commsgunCall(t, answers(429, "120"), nil); got.retryAfter != 120 || got.class != "429" {
		t.Errorf("429 = %+v", got)
	}
	if got := commsgunCall(t, answers(503), nil); got.retryAfter != 0 || got.class != "5xx" {
		t.Errorf("503 = %+v", got)
	}
	if got := commsgunCall(t, answers(422, "120"), nil); got.retryAfter != 0 || got.kind != sendPermanent {
		t.Errorf("422 = %+v", got)
	}
}

func TestCommsgunFailures(t *testing.T) {
	if got := commsgunCall(t, fails(errRefused), nil); got != (sendResult{kind: sendRetry, class: "network: ECONNREFUSED", outcome: telemetry.OutcomeError}) {
		t.Errorf("refused = %+v", got)
	}
	for stored, want := range map[int]time.Duration{0: 10 * time.Second, -3: 10 * time.Second, 1: time.Second, 25: 25 * time.Second, 86400: time.Minute} {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			got := commsgunCall(t, hangs(), map[string]any{"commsgun.request_timeout_seconds": stored})
			if got != (sendResult{kind: sendRetry, class: "timeout", outcome: telemetry.OutcomeTimeout}) || time.Since(start) != want {
				t.Errorf("stored %d: %+v after %v, want a timeout after %v", stored, got, time.Since(start), want)
			}
		})
	}
}
