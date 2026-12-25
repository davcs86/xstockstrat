package delivery

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xstockstrat/notify/internal/config"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
)

const appKey = "k-0123456789abcdef"

var mail = email.Email{Subject: "[ALERT_SEVERITY_WARNING] AAPL breakout", Text: "Symbol: AAPL"}

func mailRow(id string, attempts int) repository.QueuedEmail {
	return repository.QueuedEmail{
		ID: id, AlertID: strings.Replace(id, "o", "a", 1), Recipient: "ops@example.com",
		Subject: mail.Subject, Text: mail.Text, Attempts: attempts,
	}
}

type outboxRig struct {
	*CommsgunWorker
	cfg      *config.Watcher
	values   map[string]any
	store    *fakeOutbox
	key      *fakeKey
	http     *stubHTTP // commsgun
	sendgrid *stubHTTP
	alerts   *raised
}

// newOutboxRig is in auto mode with commsgun and SendGrid both set up; cfg overrides that.
func newOutboxRig(t *testing.T, http *stubHTTP, cfg map[string]any, rows ...repository.QueuedEmail) *outboxRig {
	t.Helper()
	r := &outboxRig{
		values: merged(sendgridKeys, commsgunKeys, cfg),
		store:  &fakeOutbox{callLog: callLog{t: t}, rows: rows},
		key:    &fakeKey{kind: email.KeyPresent, value: appKey}, http: http,
	}
	r.sendgrid = &stubHTTP{reply: func(ctx context.Context, _ int, _ post) (outbound.Response, error) {
		_ = r.store.call(ctx, "SendGrid")
		return outbound.NewResponse(202), nil
	}}
	r.cfg = testutil.Config(r.values)
	r.alerts = &raised{log: &r.store.callLog}
	r.CommsgunWorker = NewCommsgunWorker(r.cfg, r.store, r.key, NewCommsgun(r.cfg, http), NewSendGrid(r.cfg, apiKey, r.sendgrid), r.alerts.raise)
	return r
}

func (r *outboxRig) tick() {
	r.Tick(context.Background())
	synctest.Wait()
}

func (r *outboxRig) set(key string, value any) {
	r.values[key] = value
	testutil.SetConfig(r.cfg, r.values)
}

func provider(mode string) map[string]any { return map[string]any{"fanout.email_provider": mode} }

func TestEnqueue(t *testing.T) {
	r := newOutboxRig(t, nil, nil)
	if err := r.Enqueue(context.Background(), "a-1", "ops@example.com", mail); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, &r.store.callLog, "Enqueue a-1 ops@example.com "+mail.Subject+" "+mail.Text)
	r.store.fail = map[string]error{"Enqueue": errPlain}
	if err := r.Enqueue(context.Background(), "a-1", "ops@example.com", mail); err != errPlain {
		t.Errorf("err = %v, want the caller to learn of the failure", err)
	}
}

func TestRouteFollowsTheLiveState(t *testing.T) {
	r := newOutboxRig(t, nil, nil)
	if r.Route() != email.RouteAttempt || r.KeyKind() != email.KeyPresent {
		t.Errorf("route %q, key %q", r.Route(), r.KeyKind())
	}
	r.key.set(email.KeyUnknown, "")
	if r.Route() != email.RouteHold {
		t.Errorf("route %q with an unresolved key, want hold", r.Route())
	}
	r.set("fanout.email_provider", "sendgrid")
	if r.Route() != email.RouteRerouteDeliberate {
		t.Errorf("route %q pinned to sendgrid", r.Route())
	}
}

// AC-14: one row through each answer, in each mode.
func TestEmailOutcomes(t *testing.T) {
	const pinned, one = "commsgun", "commsgun.max_attempts"
	undelivered := func(fallback string, class string) []string {
		calls := []string{"Undelivered o-1 " + fallback + " 1 " + class, "Alert", "Escalated o-1"}
		if fallback == "sendgrid" {
			calls = append(calls, "SendGrid", "FallbackSent o-1")
		}
		return calls
	}
	for _, c := range []struct {
		name     string
		http     *stubHTTP
		cfg      map[string]any
		key      email.KeyKind
		attempts int
		want     []string
		counts   map[string]int64
	}{
		{"delivered", script(202), nil, "", 0, []string{"Delivered o-1"}, map[string]int64{"commsgun/sent": 1}},
		{"an unknown mode is auto", script(202), provider("mailgun"), "", 0, []string{"Delivered o-1"}, map[string]int64{"commsgun/sent": 1}},
		{"5xx", script(503), nil, "", 0, []string{"Retry o-1 30 5xx"}, map[string]int64{"commsgun/http_error": 1}},
		{"second attempt", script(503), nil, "", 1, []string{"Retry o-1 60 5xx"}, map[string]int64{"commsgun/http_error": 1}},
		{"reset", script(errRefused), nil, "", 0, []string{"Retry o-1 30 network: ECONNREFUSED"}, map[string]int64{"commsgun/error": 1}},
		{"Retry-After raises the wait", script(outbound.NewResponse(429, "120")), nil, "", 0, []string{"Retry o-1 120 429"}, map[string]int64{"commsgun/http_error": 1}},
		{"Retry-After is capped", script(outbound.NewResponse(429, "120")), map[string]any{"commsgun.backoff_max_seconds": 60}, "", 0,
			[]string{"Retry o-1 60 429"}, map[string]int64{"commsgun/http_error": 1}},
		{"Retry-After never shortens", script(outbound.NewResponse(429, "5")), nil, "", 0, []string{"Retry o-1 30 429"}, map[string]int64{"commsgun/http_error": 1}},
		{"permanent, auto", script(401), nil, "", 0, undelivered("sendgrid", "401"), map[string]int64{"commsgun/http_error": 1, "commsgun/dead": 1, "sendgrid/sent": 1}},
		{"permanent, SendGrid off", script(401), map[string]any{"fanout.sendgrid_to_email": ""}, "", 0, undelivered("none", "401"),
			map[string]int64{"commsgun/http_error": 1, "commsgun/dead": 1}},
		{"permanent, pinned", script(422), provider(pinned), "", 0, undelivered("none", "422"), map[string]int64{"commsgun/http_error": 1, "commsgun/dead": 1}},
		{"last attempt", script(503), map[string]any{one: 3}, "", 2, undelivered("sendgrid", "5xx"),
			map[string]int64{"commsgun/http_error": 1, "commsgun/dead": 1, "sendgrid/sent": 1}},
		{"one attempt left", script(503), map[string]any{one: 3}, "", 1, []string{"Retry o-1 60 5xx"}, map[string]int64{"commsgun/http_error": 1}},
		{"max attempts 0", script(503), map[string]any{one: 0}, "", 6, []string{"Retry o-1 1920 5xx"}, map[string]int64{"commsgun/http_error": 1}},
		{"max attempts -3", script(503), merged(provider(pinned), map[string]any{one: -3}), "", 7, undelivered("none", "5xx"),
			map[string]int64{"commsgun/http_error": 1, "commsgun/dead": 1}},
		{"backoff base -3", script(503), map[string]any{"commsgun.backoff_base_seconds": -3}, "", 0, []string{"Retry o-1 30 5xx"}, map[string]int64{"commsgun/http_error": 1}},
		{"backoff max 0", script(503), map[string]any{"commsgun.backoff_max_seconds": 0, one: 50}, "", 9, []string{"Retry o-1 3600 5xx"}, map[string]int64{"commsgun/http_error": 1}},
		{"stored backoff", script(503), map[string]any{"commsgun.backoff_base_seconds": 7, "commsgun.backoff_max_seconds": 11}, "", 1,
			[]string{"Retry o-1 11 5xx"}, map[string]int64{"commsgun/http_error": 1}},
		// The leading alert is the standing incident.
		{"pinned, no key", nil, provider(pinned), email.KeyAbsent, 0, []string{"Alert", "Retry o-1 30 no_app_key"}, map[string]int64{"commsgun/no_app_key": 1}},
		{"pinned, no key, last attempt", nil, merged(provider(pinned), map[string]any{one: 2}), email.KeyAbsent, 1,
			append([]string{"Alert"}, undelivered("none", "no_app_key")...), map[string]int64{"commsgun/no_app_key": 1, "commsgun/dead": 1}},
		{"pinned, key unresolved", nil, provider(pinned), email.KeyUnknown, 0, []string{"Retry o-1 30 secret_unresolved"}, map[string]int64{"commsgun/secret_unresolved": 1}},
		{"pinned, no app id", nil, merged(provider(pinned), map[string]any{"commsgun.app_id": ""}), "", 0,
			[]string{"Alert", "Retry o-1 30 no_endpoint"}, map[string]int64{"commsgun/no_endpoint": 1}},
		{"pinned, no URL", nil, merged(provider(pinned), map[string]any{"commsgun.enqueue_url": ""}), "", 0,
			[]string{"Alert", "Retry o-1 30 no_endpoint"}, map[string]int64{"commsgun/no_endpoint": 1}},
		{"pinned, http URL", nil, merged(provider(pinned), map[string]any{"commsgun.enqueue_url": "http://hub.example/v1"}), "", 0,
			[]string{"Alert", "Retry o-1 30 no_endpoint"}, map[string]int64{"commsgun/no_endpoint": 1}},
		{"hold", nil, nil, email.KeyUnknown, 0, nil, nil},
		{"switched to sendgrid", nil, provider("sendgrid"), "", 0, []string{"Rerouted o-1 deliberate sendgrid", "SendGrid", "FallbackSent o-1"},
			map[string]int64{"commsgun/rerouted": 1, "sendgrid/sent": 1}},
		{"switched, SendGrid off", nil, merged(provider("sendgrid"), map[string]any{"fanout.sendgrid_from_email": ""}), "", 0,
			[]string{"Rerouted o-1 deliberate none"}, map[string]int64{"commsgun/rerouted": 1}},
		{"lost configuration", nil, map[string]any{"commsgun.enqueue_url": ""}, "", 0, []string{"Rerouted o-1 lost_config sendgrid", "SendGrid", "FallbackSent o-1"},
			map[string]int64{"commsgun/rerouted": 1, "sendgrid/sent": 1}},
		{"lost configuration, key unresolved", nil, map[string]any{"commsgun.enqueue_url": ""}, email.KeyUnknown, 0,
			[]string{"Rerouted o-1 lost_config sendgrid", "SendGrid", "FallbackSent o-1"}, map[string]int64{"commsgun/rerouted": 1, "sendgrid/sent": 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newOutboxRig(t, c.http, c.cfg, mailRow("o-1", c.attempts))
				if c.key != "" {
					r.key.set(c.key, "")
				}
				r.tick()
				wantCalls(t, &r.store.callLog, c.want...)
				return r.Stop
			})
			metrics.WantDeliveries(merge64(c.counts))
			noSecrets(t, logs, "AAPL", appKey, "hub.example", "app-1")
		})
	}
}

func TestEmailTimeout(t *testing.T) {
	metrics := testutil.CaptureMetrics(t)
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newOutboxRig(t, hangs(), nil, mailRow("o-1", 0))
		r.tick()
		time.Sleep(10*time.Second - time.Millisecond)
		synctest.Wait()
		wantCalls(t, &r.store.callLog)
		time.Sleep(time.Millisecond)
		synctest.Wait()
		wantCalls(t, &r.store.callLog, "Retry o-1 30 timeout")
		return r.Stop
	})
	metrics.WantDeliveries(map[string]int64{"commsgun/timeout": 1})
}

func TestEmailRequest(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newOutboxRig(t, script(503, 202), nil, mailRow("o-1", 0))
		r.tick()
		// The rotated key reaches the queued row; the body and the idempotency key do not change.
		r.key.set(email.KeyPresent, "rotated")
		r.store.rows = []repository.QueuedEmail{mailRow("o-1", 1)}
		r.tick()
		posts := r.http.seen()
		if len(posts) != 2 {
			t.Fatalf("%d requests, want 2", len(posts))
		}
		for i, key := range []string{appKey, "rotated"} {
			want := map[string]string{"Content-Type": "application/json", "X-Commsgun-App": "app-1", "Authorization": "Bearer " + key, "Idempotency-Key": "alert:a-1"}
			if !maps.Equal(posts[i].header, want) || posts[i].href != "https://hub.example/secret-path" || posts[i].body != posts[0].body {
				t.Errorf("request %d = %+v", i, posts[i])
			}
		}
		if want := string(commsgunBody("ops@example.com", mail.Subject, mail.Text)); posts[0].body != want {
			t.Errorf("body = %s, want %s", posts[0].body, want)
		}
		return r.Stop
	})
}

func TestUndeliveredAndReroutedLogLines(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newOutboxRig(t, script(401), nil, mailRow("o-1", 2))
		r.tick()
		r.set("fanout.email_provider", "sendgrid")
		r.store.rows = []repository.QueuedEmail{mailRow("o-2", 0)}
		r.tick()
		return r.Stop
	})
	for message, want := range map[string]map[string]any{
		"commsgun delivery undelivered": {"alertId": "a-1", "outboxId": "o-1", "attempts": int64(3), "errorClass": "401"},
		"commsgun email rerouted":       {"alertId": "a-2", "outboxId": "o-2", "reason": "deliberate", "fallback": "sendgrid"},
	} {
		if lines := logs.Find(message); len(lines) != 1 || lines[0].Level != slog.LevelWarn || !maps.Equal(lines[0].Attrs, want) {
			t.Errorf("%q = %v, want one WARN with %v", message, lines, want)
		}
	}
}

// D-35, D-44.
func TestEmailFailuresAreContained(t *testing.T) {
	type fail = map[string]error
	for _, c := range []struct {
		name   string
		status int
		cfg    map[string]any
		setup  func(r *outboxRig)
		want   []string
		logged map[string]string // ERROR message to its error field and, for rows, whether it names the alert
	}{
		{"sweep", 202, nil, func(r *outboxRig) { r.store.fail = fail{"Sweep": errDB} }, nil, map[string]string{"commsgun tick failed": "23514"}},
		{"due select", 202, nil, func(r *outboxRig) { r.store.fail = fail{"DueEmails": errPlain} }, nil, map[string]string{"commsgun tick failed": "error"}},
		{"due select panics", 202, nil, func(r *outboxRig) { r.store.panics = map[string]bool{"DueEmails": true} }, nil, map[string]string{"commsgun tick failed": "error"}},
		{"delivered", 202, nil, func(r *outboxRig) { r.store.fail = fail{"Delivered": errDB} },
			[]string{"Delivered o-1", "Retry o-1 30 internal"}, map[string]string{"commsgun attempt failed": "23514 a-1"}},
		{"delivered panics", 202, nil, func(r *outboxRig) { r.store.panics = map[string]bool{"Delivered": true} },
			[]string{"Delivered o-1", "Retry o-1 30 internal"}, map[string]string{"commsgun attempt failed": "error a-1"}},
		{"retry", 503, nil, func(r *outboxRig) { r.store.fail = fail{"Retry": errDB} }, []string{"Retry o-1 30 5xx", "Retry o-1 30 internal"},
			map[string]string{"commsgun attempt failed": "23514 a-1", "commsgun retry could not be recorded": "23514 a-1"}},
		{"alert", 422, nil, func(r *outboxRig) { r.alerts.err = errDB },
			[]string{"Undelivered o-1 sendgrid 1 422", "Alert", "SendGrid", "FallbackSent o-1"}, map[string]string{"commsgun escalation alert failed": "23514 a-1"}},
		{"alert panics", 422, nil, func(r *outboxRig) { r.alerts.panics = true },
			[]string{"Undelivered o-1 sendgrid 1 422", "Alert", "SendGrid", "FallbackSent o-1"}, map[string]string{"commsgun escalation alert failed": "error a-1"}},
		{"stamp", 422, nil, func(r *outboxRig) { r.store.fail = fail{"Escalated": errDB} },
			[]string{"Undelivered o-1 sendgrid 1 422", "Alert", "Escalated o-1", "SendGrid", "FallbackSent o-1"},
			map[string]string{"commsgun escalation alert failed": "23514 a-1"}},
		{"fallback stamp", 422, nil, func(r *outboxRig) { r.store.fail = fail{"FallbackSent": errDB} },
			[]string{"Undelivered o-1 sendgrid 1 422", "Alert", "Escalated o-1", "SendGrid", "FallbackSent o-1"},
			map[string]string{"commsgun fallback could not be recorded": "23514 a-1"}},
		{"SendGrid refuses", 422, nil, func(r *outboxRig) { r.sendgrid.reply = answers(500).reply },
			[]string{"Undelivered o-1 sendgrid 1 422", "Alert", "Escalated o-1"}, nil},
		{"row already ended", 422, nil, func(r *outboxRig) { r.store.unchanged = true }, []string{"Undelivered o-1 sendgrid 1 422"}, nil},
		{"rerouted row already ended", 0, provider("sendgrid"), func(r *outboxRig) { r.store.unchanged = true }, []string{"Rerouted o-1 deliberate sendgrid"}, nil},
		// A reroute claimed by the tick is only logged, and without the alert id.
		{"reroute", 0, provider("sendgrid"), func(r *outboxRig) { r.store.fail = fail{"Rerouted": errDB} },
			[]string{"Rerouted o-1 deliberate sendgrid"}, map[string]string{"commsgun attempt failed": "23514"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newOutboxRig(t, answers(c.status), c.cfg, mailRow("o-1", 0))
				c.setup(r)
				r.tick()
				wantCalls(t, &r.store.callLog, c.want...)
				if free, claimed := r.slots(); free != 4 {
					t.Errorf("claims %v were not freed", claimed)
				}
				return r.Stop
			})
			wantErrors(t, logs, c.logged)
			noSecrets(t, logs)
		})
	}
}

// wantErrors compares every ERROR line; the text is its error field, then its alert id if it has one.
func wantErrors(t *testing.T, logs *testutil.Logs, want map[string]string) {
	t.Helper()
	for message, text := range want {
		lines := logs.Find(message)
		if len(lines) != 1 || lines[0].Level != slog.LevelError {
			t.Errorf("%q logged %d times, want one ERROR", message, len(lines))
			continue
		}
		got := fmt.Sprint(lines[0].Attrs["error"])
		if alertID, ok := lines[0].Attrs["alertId"]; ok {
			got += fmt.Sprint(" ", alertID)
		}
		if got != text {
			t.Errorf("%q = %q, want %q", message, got, text)
		}
	}
	if n := strings.Count(logs.Text(), "ERROR"); n != len(want) {
		t.Errorf("%d ERROR lines, want %d:\n%s", n, len(want), logs.Text())
	}
}

// D-35: a row that reaches its end while the mode is sendgrid is rerouted, and a failure of that reroute
// is an attempt failure.
func TestLastAttemptAfterTheSwitchToSendGrid(t *testing.T) {
	for _, fail := range []error{nil, errDB} {
		logs := testutil.CaptureLogs(t)
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newOutboxRig(t, hangs(), merged(provider("commsgun"), map[string]any{"commsgun.max_attempts": 1}), mailRow("o-1", 0))
			r.store.fail = map[string]error{"Rerouted": fail}
			r.tick()
			r.set("fanout.email_provider", "sendgrid")
			time.Sleep(10 * time.Second)
			synctest.Wait()
			if fail == nil {
				wantCalls(t, &r.store.callLog, "Rerouted o-1 deliberate sendgrid", "SendGrid", "FallbackSent o-1")
			} else {
				wantCalls(t, &r.store.callLog, "Rerouted o-1 deliberate sendgrid", "Rerouted o-1 deliberate sendgrid")
				wantErrors(t, logs, map[string]string{"commsgun attempt failed": "23514 a-1", "commsgun retry could not be recorded": "23514 a-1"})
			}
			return r.Stop
		})
	}
}

func TestHoldThenDeliver(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newOutboxRig(t, answers(202), nil, mailRow("o-1", 0))
		r.key.set(email.KeyUnknown, "")
		for range 3 {
			r.tick()
		}
		if n := r.store.count("DueEmails"); n != 0 {
			t.Errorf("%d selects while holding", n)
		}
		r.key.set(email.KeyPresent, appKey)
		r.tick()
		wantCalls(t, &r.store.callLog, "Delivered o-1")
		return r.Stop
	})
}

func TestAppIDChangeWarnsOnce(t *testing.T) {
	const message = "commsgun app id changed while emails are queued"
	logs := testutil.CaptureLogs(t)
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newOutboxRig(t, answers(503), nil, mailRow("o-1", 0))
		r.tick() // never remembered before: no warning
		if err := r.Enqueue(context.Background(), "a-1", "ops@example.com", mail); err != nil {
			t.Fatal(err)
		}
		r.set("commsgun.app_id", "app-2")
		r.store.fail = map[string]error{"Enqueue": errPlain}
		_ = r.Enqueue(context.Background(), "a-2", "ops@example.com", mail) // a failed insert remembers nothing
		r.tick()                                                            // nothing is queued: no warning yet
		if n := len(logs.Find(message)); n != 0 {
			t.Errorf("%d warnings before a row is due", n)
		}
		for range 2 {
			r.store.rows = []repository.QueuedEmail{mailRow("o-1", 1), mailRow("o-2", 0)}
			r.tick()
		}
		if posts := r.http.seen(); posts[len(posts)-1].header["X-Commsgun-App"] != "app-2" {
			t.Error("the queued row was not sent as the new app")
		}
		return r.Stop
	})
	if lines := logs.Find(message); len(lines) != 1 || lines[0].Level != slog.LevelWarn || !maps.Equal(lines[0].Attrs, map[string]any{"pending": int64(2)}) {
		t.Errorf("lines = %v, want one WARN with the row count only", lines)
	}
}

// AC-21.
func TestOutboxStop(t *testing.T) {
	t.Run("the row stays pending whatever the answer was", func(t *testing.T) {
		metrics := testutil.CaptureMetrics(t)
		for _, status := range []int{0, 202, 401} {
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newOutboxRig(t, &stubHTTP{reply: func(ctx context.Context, _ int, _ post) (outbound.Response, error) {
					<-ctx.Done()
					if status == 0 {
						return outbound.Response{}, ctx.Err()
					}
					return outbound.NewResponse(status), nil
				}}, nil, mailRow("o-1", 0))
				r.tick()
				<-r.Stop()
				wantCalls(t, &r.store.callLog)
				return nil
			})
		}
		metrics.WantDeliveries(map[string]int64{})
	})
	// Stopping inside the terminal step cuts neither its alert nor its send, and Stop waits for both.
	for _, at := range []string{"Undelivered", "Alert", "Escalated", "SendGrid"} {
		t.Run("during "+at, func(t *testing.T) {
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newOutboxRig(t, answers(401), nil, mailRow("o-1", 0))
				r.store.before = func(method string) {
					if method == at {
						time.Sleep(3 * time.Second)
					}
				}
				r.tick()
				done := r.Stop()
				synctest.Wait()
				select {
				case <-done:
					t.Error("Stop did not wait for the terminal step")
				default:
				}
				<-done
				wantCalls(t, &r.store.callLog, "Undelivered o-1 sendgrid 1 401", "Alert", "Escalated o-1", "SendGrid", "FallbackSent o-1")
				return nil
			})
		})
	}
	t.Run("a failed statement of a stopping worker is not retried", func(t *testing.T) {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newOutboxRig(t, answers(202), nil, mailRow("o-1", 0))
			r.store.fail = map[string]error{"Delivered": errDB}
			r.store.before = func(method string) {
				if method == "Delivered" {
					r.Stop()
				}
			}
			r.tick()
			wantCalls(t, &r.store.callLog, "Delivered o-1")
			return r.Stop
		})
	})
	t.Run("a stopped worker neither ticks nor claims", func(t *testing.T) {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newOutboxRig(t, answers(202), nil, mailRow("o-1", 0))
			r.store.before = func(method string) {
				if method == "DueEmails" {
					r.Stop()
				}
			}
			r.tick()
			r.tick()
			if n := len(r.http.seen()); n != 0 || r.store.count("Sweep") != 1 {
				t.Errorf("%d requests and %d sweeps, want 0 and 1", n, r.store.count("Sweep"))
			}
			return r.Stop
		})
	})
}

func TestOutboxClaims(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		var rows []repository.QueuedEmail
		for i := range 6 {
			rows = append(rows, mailRow(fmt.Sprintf("o-%d", i), 0))
		}
		r := newOutboxRig(t, hangs(), nil, rows...)
		r.tick()
		r.tick()
		if n := len(r.http.seen()); n != 4 || r.store.count("DueEmails") != 1 {
			t.Errorf("%d requests after %d selects, want 4 after 1", n, r.store.count("DueEmails"))
		}
		// The second sweep still runs and leaves out the rows in flight.
		if r.store.count("Sweep [] 100") != 1 || r.store.count("Sweep [o-") != 1 {
			t.Errorf("calls = %q", r.store.calls)
		}
		return r.Stop
	})
}

func dropped(id string) repository.SweptEmail {
	return repository.SweptEmail{ID: id, AlertID: "a-9", State: "rerouted", Fallback: "none", RerouteReason: "deliberate", LastError: "unknown"}
}

// AC-15: one alert per drain; leaving and entering the route again starts a new one.
func TestDrainAlertsOncePerDrain(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newOutboxRig(t, nil, provider("sendgrid"))
		sweep := func(ids ...string) {
			for _, id := range ids {
				r.store.swept = append(r.store.swept, dropped(id))
			}
			r.tick()
		}
		r.alerts.err = errDB
		sweep("o-1")
		wantCalls(t, &r.store.callLog, "Pending", "Alert")
		r.alerts.err = nil
		sweep("o-1", "o-2")
		wantCalls(t, &r.store.callLog, "Pending", "Alert", "Escalated o-1,o-2")
		sweep("o-3")
		wantCalls(t, &r.store.callLog, "Escalated o-3")
		r.set("fanout.email_provider", "commsgun")
		r.tick()
		r.set("fanout.email_provider", "sendgrid")
		sweep("o-4")
		wantCalls(t, &r.store.callLog, "Pending", "Alert", "Escalated o-4")
		return r.Stop
	})
}

// The alert counts as raised even when its rows could not be stamped (D-36).
func TestDrainStampFailureDoesNotRepeatTheAlert(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newOutboxRig(t, nil, provider("sendgrid"))
		r.store.fail = map[string]error{"Escalated": errDB}
		r.store.swept = []repository.SweptEmail{dropped("o-1")}
		r.tick()
		r.store.fail = nil
		r.store.swept = []repository.SweptEmail{dropped("o-1")}
		r.tick()
		wantCalls(t, &r.store.callLog, "Pending", "Alert", "Escalated o-1", "Escalated o-1")
		return r.Stop
	})
	lines := logs.Find("commsgun reroute alert failed")
	if len(lines) != 1 || !maps.Equal(lines[0].Attrs, map[string]any{"reason": "deliberate", "rows": int64(1), "error": "23514"}) {
		t.Errorf("lines = %v", lines)
	}
}

// AC-15: an incident is alerted when it starts, then once per 24 h, and again when it returns.
func TestStandingIncidents(t *testing.T) {
	for _, c := range []struct {
		name       string
		mode       string
		begin, end func(r *outboxRig)
	}{
		{"pinned", "commsgun", func(r *outboxRig) { r.set("commsgun.enqueue_url", "") },
			func(r *outboxRig) { r.set("commsgun.enqueue_url", "https://hub.example/v1") }},
		{"stalled key", "auto", func(r *outboxRig) { r.key.set(email.KeyAbsent, "") },
			func(r *outboxRig) { r.key.set(email.KeyPresent, appKey) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newOutboxRig(t, nil, provider(c.mode))
				want := func(when string, n int) {
					t.Helper()
					r.tick()
					if got := len(r.alerts.take()); got != n {
						t.Errorf("%s: %d alerts, want %d", when, got, n)
					}
				}
				c.begin(r)
				r.alerts.err = errDB
				want("start, alert fails", 1)
				r.alerts.err = nil
				want("next tick", 1)
				want("same day", 0)
				time.Sleep(24*time.Hour - time.Millisecond)
				want("just under 24 h", 0)
				time.Sleep(time.Millisecond)
				r.alerts.err = errDB
				want("24 h, alert fails", 1)
				r.alerts.err = nil
				want("tick after", 1)
				c.end(r)
				want("over", 0)
				c.begin(r)
				want("back", 1)
				return r.Stop
			})
			if n := len(logs.Find("commsgun incident alert failed")); n != 2 {
				t.Errorf("%d failure lines, want 2", n)
			}
			noSecrets(t, logs, "hub.example")
		})
	}
}

type commsgunVector struct {
	Config      map[string]string
	Key         email.KeyKind
	Failures    int
	StatusClass string `json:"status_class"`
	NoSendGrid  bool   `json:"no_sendgrid"`
	Pending     int
	Due         *struct {
		Attempts int
		Answer   string
	}
	Sweep []struct {
		ID, Alert, State, Fallback, Reason string
		Attempts                           int
		LastError                          string `json:"last_error"`
		Sent                               bool
	}
	Alerts []vectorAlert
}

// Every alert the Node worker raised for the same table, config and key state, in the same order.
func TestCommsgunAlertsMatchNode(t *testing.T) {
	var vectors alertVectors
	load(t, "alerts.json", &vectors)
	if len(vectors.Commsgun) < 100 {
		t.Fatalf("only %d vectors", len(vectors.Commsgun))
	}
	for i, c := range vectors.Commsgun {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newOutboxRig(t, answers(401), nil)
				for k, v := range c.Config {
					r.set(k, v)
				}
				if c.NoSendGrid {
					r.set("fanout.sendgrid_to_email", "")
				}
				if c.Key != "" {
					r.key.kind = c.Key
				}
				r.key.failures, r.key.class = c.Failures, c.StatusClass
				r.store.pending = c.Pending
				if c.Due != nil {
					r.store.rows = []repository.QueuedEmail{mailRow("o-1", c.Due.Attempts)}
				}
				for _, s := range c.Sweep {
					lastError := s.LastError
					if lastError == "" {
						lastError = "unknown"
					}
					r.store.swept = append(r.store.swept, repository.SweptEmail{
						ID: s.ID, AlertID: s.Alert, State: s.State, Fallback: s.Fallback, RerouteReason: s.Reason,
						Attempts: s.Attempts, LastError: lastError, FallbackSent: s.Sent,
					})
				}
				r.tick()
				wantAlerts(t, r.alerts, c.Alerts)
				return r.Stop
			})
		})
	}
}
