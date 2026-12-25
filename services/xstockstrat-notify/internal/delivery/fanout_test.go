package delivery

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/config"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/testutil"
)

type rig struct {
	cfg    *config.Watcher
	http   *stubHTTP
	queue  *fakeQueue
	fanout *Fanout
}

// newRig has Slack only unless the config names the SendGrid addresses.
func newRig(values map[string]any, http *stubHTTP, slack, key string) *rig {
	r := &rig{cfg: testutil.Config(values), http: http, queue: &fakeQueue{}}
	r.fanout = NewFanout(r.cfg, NewSlack(slack, http), NewSendGrid(r.cfg, key, http), r.queue)
	return r
}

// dispatch admits and, when admitted, sends in line.
func (r *rig) dispatch(t *testing.T, a *notifyv1.Alert) {
	t.Helper()
	if send := r.fanout.Admit(t.Context(), a); send != nil {
		send(t.Context())
	}
}

// AC-13.
func TestGates(t *testing.T) {
	for _, c := range []struct {
		name     string
		config   map[string]any
		severity notifyv1.AlertSeverity
		context  map[string]any
		want     string
	}{
		{"INFO is below the default floor", nil, 1, nil, "fanout/gated_severity"},
		{"WARNING passes", nil, 2, nil, "slack/sent"},
		{"an unknown severity is below every floor", map[string]any{"fanout.min_severity": 0}, -1, nil, "fanout/gated_severity"},
		{"a stored floor of 3 drops WARNING", map[string]any{"fanout.min_severity": 3}, 2, nil, "fanout/gated_severity"},
		{"a floor above 4 is read as 4", map[string]any{"fanout.min_severity": 9}, 4, nil, "slack/sent"},
		{"a floor below 0 is read as 0", map[string]any{"fanout.min_severity": -5}, 0, nil, "slack/sent"},
		{"conviction below the threshold", nil, 2, map[string]any{"conviction": 0.5}, "fanout/gated_conviction"},
		{"conviction as text", nil, 2, map[string]any{"conviction": " 0.5 "}, "fanout/gated_conviction"},
		{"conviction at the threshold", nil, 2, map[string]any{"conviction": 0.7}, "slack/sent"},
		{"a non-numeric conviction does not gate", nil, 2, map[string]any{"conviction": "high"}, "slack/sent"},
		{"null does not gate", nil, 2, map[string]any{"conviction": nil}, "slack/sent"},
		{"an empty conviction reads as 0", nil, 2, map[string]any{"conviction": ""}, "fanout/gated_conviction"},
		{"false reads as 0", nil, 2, map[string]any{"conviction": false}, "fanout/gated_conviction"},
		{"an int threshold widens", map[string]any{"fanout.min_confidence_threshold": 1}, 2, map[string]any{"conviction": 0.9}, "fanout/gated_conviction"},
		{"JavaScript throws on this conviction", nil, 2, map[string]any{"conviction": map[string]any{"toString": 1}}, "fanout/dispatch_error"},
		{"JavaScript throws on this symbol", nil, 2, map[string]any{"symbol": map[string]any{"toString": 1}}, "fanout/dispatch_error"},
	} {
		t.Run(c.name, func(t *testing.T) {
			testutil.CaptureLogs(t)
			metrics := testutil.CaptureMetrics(t)
			r := newRig(c.config, answers(200), slackURL, "")
			a := warningAlert(c.context)
			a.Severity = c.severity
			r.dispatch(t, a)
			metrics.WantDeliveries(map[string]int64{c.want: 1})
			if sent := len(r.http.seen()) == 1; sent != (c.want == "slack/sent") {
				t.Errorf("%d requests", len(r.http.seen()))
			}
		})
	}
}

func TestGatesReadLiveConfig(t *testing.T) {
	r := newRig(nil, answers(200), slackURL, "")
	a := warningAlert(nil)
	a.Severity = notifyv1.AlertSeverity_ALERT_SEVERITY_INFO
	r.dispatch(t, a)
	testutil.SetConfig(r.cfg, map[string]any{"fanout.min_severity": 1})
	r.dispatch(t, a)
	if n := len(r.http.seen()); n != 1 {
		t.Errorf("%d requests, want 1 after the floor was lowered", n)
	}
}

func TestSlackMessage(t *testing.T) {
	r := newRig(nil, answers(200), slackURL, "")
	r.dispatch(t, warningAlert(map[string]any{"symbol": "AAPL", "conviction": 0.9}))
	b := warningAlert(map[string]any{"symbol": 7})
	b.Title, b.Body = "<a>&\u2028", "x"
	r.dispatch(t, b)
	want := []string{
		`{"text":"[ALERT_SEVERITY_WARNING] T (AAPL)\nB\nconviction: 0.9\nsource: analysis · 2026-12-25T06:55:07.084Z"}`,
		`{"text":"[ALERT_SEVERITY_WARNING] <a>&` + "\u2028" + `\nx\nsource: analysis · 2026-12-25T06:55:07.084Z"}`,
	}
	for i, p := range r.http.seen() {
		if p.body != want[i] || p.href != slackURL || !p.follow || len(p.header) != 1 || p.header["Content-Type"] != "application/json" {
			t.Errorf("request %d = %+v\nwant body %s", i, p, want[i])
		}
	}
}

func TestDedup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		metrics := testutil.CaptureMetrics(t)
		r := newRig(map[string]any{"fanout.dedup_window_seconds": 10}, answers(200), slackURL, "")
		base := map[string]any{"symbol": "AAPL", "trigger_type": "entry", "strategy_id": "s"}
		r.dispatch(t, warningAlert(base))
		louder := warningAlert(base)
		louder.Severity, louder.AlertId = 4, "a-2"
		r.dispatch(t, louder) // the severity is not part of the content
		time.Sleep(10 * time.Second)
		r.dispatch(t, warningAlert(base)) // exactly at the edge it is still a repeat
		if n := len(r.http.seen()); n != 1 {
			t.Fatalf("%d requests within the window, want 1", n)
		}
		time.Sleep(time.Millisecond)
		r.dispatch(t, warningAlert(base)) // a repeat did not extend the window
		for _, change := range []map[string]any{{"symbol": "MSFT"}, {"trigger_type": "exit"}, {"strategy_id": "s2"}} {
			r.dispatch(t, warningAlert(merged(base, change)))
		}
		r.dispatch(t, warningAlert(merged(base, map[string]any{"conviction": 0.99}))) // not part of the content
		metrics.WantDeliveries(map[string]int64{"slack/sent": 5, "fanout/deduped": 3})
		time.Sleep(time.Minute)
		r.dispatch(t, warningAlert(nil))
		if len(r.fanout.dedup) != 1 {
			t.Errorf("%d hashes kept, want the expired ones dropped", len(r.fanout.dedup))
		}
	})
}

func TestNegativeWindowNeverDeduplicates(t *testing.T) {
	r := newRig(map[string]any{"fanout.dedup_window_seconds": -1}, answers(200), slackURL, "")
	r.dispatch(t, warningAlert(nil))
	r.dispatch(t, warningAlert(nil))
	if n := len(r.http.seen()); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
}

// Of many identical alerts emitted at once exactly one goes out.
func TestConcurrentDuplicates(t *testing.T) {
	r := newRig(nil, answers(200), slackURL, "")
	start, done := make(chan struct{}), make(chan bool, 50)
	for range 50 {
		go func() {
			<-start
			done <- r.fanout.Admit(context.Background(), warningAlert(nil)) != nil
		}()
	}
	close(start)
	admitted := 0
	for range 50 {
		if <-done {
			admitted++
		}
	}
	if admitted != 1 {
		t.Errorf("%d admitted, want 1", admitted)
	}
}

func TestNothingConfigured(t *testing.T) {
	metrics := testutil.CaptureMetrics(t)
	r := newRig(nil, answers(200), "", "")
	a := warningAlert(nil)
	a.Severity = notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL
	r.dispatch(t, a)
	if len(r.http.seen()) != 0 {
		t.Error("something was sent")
	}
	metrics.WantDeliveries(map[string]int64{})
}

// Which provider carries the email, over every mode.
func TestEmailRouting(t *testing.T) {
	const slackOK = "slack/sent"
	for _, c := range []struct {
		name     string
		config   map[string]any
		key      email.KeyKind
		category string
		queueErr error
		sendgrid int
		queued   int
		want     map[string]int64
	}{
		{"sendgrid mode ignores a ready commsgun", merged(sendgridKeys, commsgunKeys, map[string]any{"fanout.email_provider": "sendgrid"}), email.KeyPresent, "x", nil, 1, 0, map[string]int64{slackOK: 1, "sendgrid/sent": 1}},
		{"auto without the base", sendgridKeys, email.KeyPresent, "x", nil, 1, 0, map[string]int64{slackOK: 1, "sendgrid/sent": 1}},
		{"auto without a key", merged(sendgridKeys, commsgunKeys), email.KeyAbsent, "x", nil, 1, 0, map[string]int64{slackOK: 1, "sendgrid/sent": 1}},
		{"auto with an unknown key", merged(sendgridKeys, commsgunKeys), email.KeyUnknown, "x", nil, 1, 0, map[string]int64{slackOK: 1, "sendgrid/sent": 1}},
		{"auto when ready", merged(sendgridKeys, commsgunKeys), email.KeyPresent, "x", nil, 0, 1, map[string]int64{slackOK: 1, "commsgun/queued": 1}},
		{"an unknown mode is auto", merged(sendgridKeys, commsgunKeys, map[string]any{"fanout.email_provider": "Commsgun"}), email.KeyPresent, "x", nil, 0, 1, map[string]int64{slackOK: 1, "commsgun/queued": 1}},
		{"commsgun mode needs no key to queue", merged(sendgridKeys, commsgunKeys, map[string]any{"fanout.email_provider": "commsgun"}), email.KeyAbsent, "x", nil, 0, 1, map[string]int64{slackOK: 1, "commsgun/queued": 1}},
		{"commsgun mode without the base", merged(sendgridKeys, map[string]any{"fanout.email_provider": "commsgun"}), email.KeyPresent, "x", nil, 0, 0, map[string]int64{slackOK: 1, "commsgun/unconfigured": 1}},
		{"a commsgun alert is never emailed", merged(sendgridKeys, commsgunKeys), email.KeyPresent, "commsgun", nil, 0, 0, map[string]int64{slackOK: 1}},
		{"a commsgun alert is never emailed, pinned to sendgrid", merged(sendgridKeys, commsgunKeys, map[string]any{"fanout.email_provider": "sendgrid"}), email.KeyPresent, "commsgun", nil, 0, 0, map[string]int64{slackOK: 1}},
		{"a commsgun alert is never emailed, pinned to commsgun", merged(sendgridKeys, commsgunKeys, map[string]any{"fanout.email_provider": "commsgun"}), email.KeyPresent, "commsgun", nil, 0, 0, map[string]int64{slackOK: 1}},
		{"a failed enqueue in auto falls back", merged(sendgridKeys, commsgunKeys), email.KeyPresent, "x", errBoom, 1, 0, map[string]int64{slackOK: 1, "commsgun/enqueue_error": 1, "sendgrid/sent": 1}},
		{"a failed enqueue when pinned does not", merged(sendgridKeys, commsgunKeys, map[string]any{"fanout.email_provider": "commsgun"}), email.KeyPresent, "x", errBoom, 0, 0, map[string]int64{slackOK: 1, "commsgun/enqueue_error": 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
			r := newRig(c.config, answers(202), slackURL, apiKey)
			r.queue.key, r.queue.err = c.key, c.queueErr
			a := warningAlert(nil)
			a.Category = c.category
			r.dispatch(t, a)
			sendgrid := 0
			for _, p := range r.http.seen() {
				if strings.Contains(p.href, "sendgrid") {
					sendgrid++
				}
			}
			if sendgrid != c.sendgrid || len(r.queue.queued) != c.queued {
				t.Errorf("SendGrid %d, queued %d; want %d, %d", sendgrid, len(r.queue.queued), c.sendgrid, c.queued)
			}
			if c.queued == 1 && r.queue.queued[0] != "a-1 ops@example.com [ALERT_SEVERITY_WARNING] T" {
				t.Errorf("queued %q", r.queue.queued)
			}
			metrics.WantDeliveries(c.want)
			recs := logs.Find("fanout channel error")
			if (c.queueErr != nil) != (len(recs) == 1) || len(recs) == 1 && (recs[0].Attrs["channel"] != "commsgun" || recs[0].Attrs["error"] != "enqueue failed") {
				t.Errorf("logs = %v", recs)
			}
			noSecrets(t, logs)
		})
	}
}

// A failing channel stops neither the other one nor the caller.
func TestChannelFailures(t *testing.T) {
	for name, c := range map[string]struct {
		http    *stubHTTP
		outcome string
		text    string
	}{
		"HTTP 500":      {answers(500), "http_error", "HTTP 500"},
		"refused":       {fails(errRefused), "error", "network: ECONNREFUSED"},
		"never answers": {hangs(), "timeout", "timeout"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
				r := newRig(sendgridKeys, c.http, slackURL, apiKey)
				start := time.Now()
				r.dispatch(t, warningAlert(nil))
				metrics.WantDeliveries(map[string]int64{"slack/" + c.outcome: 1, "sendgrid/" + c.outcome: 1})
				recs := logs.Find("fanout channel error")
				channels := []string{}
				for _, rec := range recs {
					channels = append(channels, rec.Attrs["channel"].(string))
					if rec.Attrs["alertId"] != "a-1" || rec.Attrs["error"] != c.text {
						t.Errorf("log = %+v", rec)
					}
				}
				if !slices.Equal(channels, []string{"slack", "sendgrid"}) {
					t.Errorf("channels = %v", channels)
				}
				if c.outcome == "timeout" && time.Since(start) != 6*time.Second {
					t.Errorf("two hanging channels took %v, want 3 s each in turn", time.Since(start))
				}
				noSecrets(t, logs)
			})
		})
	}
}

func TestUnparseableSlackURLFailsTheSendOnly(t *testing.T) {
	logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
	r := newRig(nil, answers(200), "not a url SECRET", "")
	r.dispatch(t, warningAlert(nil))
	metrics.WantDeliveries(map[string]int64{"slack/error": 1})
	noSecrets(t, logs)
}

func TestPanicsAreContained(t *testing.T) {
	logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
	r := newRig(nil, &stubHTTP{}, slackURL, "") // the nil reply panics inside the send
	r.dispatch(t, warningAlert(nil))
	r.fanout.cfg = nil // panics inside admission
	if r.fanout.Admit(t.Context(), warningAlert(nil)) != nil {
		t.Error("admitted after a panic")
	}
	metrics.WantDeliveries(map[string]int64{"fanout/dispatch_error": 2})
	if recs := logs.Find("fanout dispatch error"); len(recs) != 2 || recs[0].Attrs["alertId"] != "a-1" {
		t.Errorf("logs = %v", recs)
	}
}
