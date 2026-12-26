package delivery

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xstockstrat/notify/internal/config"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

const (
	hookOrigin = "webhooks.ts.example.net:8443"
	hookURL    = "https://" + hookOrigin + "/hooks"
	hookKey    = "backfill:job-1:PARTIAL"
)

func hookRow(change ...func(*repository.Delivery)) repository.Delivery {
	row := repository.Delivery{
		ID: "d-1", IdempotencyKey: hookKey, CallbackURL: hookURL, EventName: "ingest.backfill.completed",
		PayloadJSON: `{"job_id": "job-1", "status": "PARTIAL"}`, SourceService: "xstockstrat-ingest",
		CreatedAt: time.Date(2026, 11, 11, 20, 0, 0, 123_999_000, time.UTC),
	}
	for _, f := range change {
		f(&row)
	}
	return row
}

func hookAttempts(n int) func(*repository.Delivery) {
	return func(r *repository.Delivery) { r.Attempts = n }
}
func hookID(id string) func(*repository.Delivery) { return func(r *repository.Delivery) { r.ID = id } }

type hookRig struct {
	*WebhookWorker
	cfg    *config.Watcher
	store  *fakeWebhooks
	http   *stubHTTP
	alerts *raised
}

func newHookRig(t *testing.T, http *stubHTTP, cfg map[string]any, rows ...repository.Delivery) *hookRig {
	t.Helper()
	r := &hookRig{
		cfg:   testutil.Config(merged(map[string]any{"webhook.allowed_origins": hookOrigin}, cfg)),
		store: &fakeWebhooks{callLog: callLog{t: t}, rows: rows}, http: http,
	}
	r.alerts = &raised{log: &r.store.callLog}
	r.WebhookWorker = NewWebhookWorker(r.cfg, r.store, http, &urlrule.Checker{}, r.alerts.raise, "staging")
	return r
}

// tick runs one tick and everything it started that does not wait for time or a request.
func (r *hookRig) tick() {
	r.Tick(context.Background())
	synctest.Wait()
}

// bubble runs f with a fake clock and stops the worker it returns.
func bubble(t *testing.T, f func(t *testing.T) (stop func() <-chan struct{})) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		if stop := f(t); stop != nil {
			<-stop()
		}
	})
}

// AC-11.
func TestWebhookRequestIsTheOwnersWireFormat(t *testing.T) {
	metrics := testutil.CaptureMetrics(t)
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newHookRig(t, answers(201), nil, hookRow(func(d *repository.Delivery) {
			d.CallbackURL = "HTTPS://WEBHOOKS.TS.EXAMPLE.NET:8443/hooks"
			d.PayloadJSON = `{"b": 1.50, "10": 1, "9": [{"a": null}], "é": "<&>"}`
		}))
		r.tick()
		posts := r.http.seen()
		if len(posts) != 1 {
			t.Fatalf("%d requests, want 1", len(posts))
		}
		want := `{"event_name":"ingest.backfill.completed","payload":{"source_service":"xstockstrat-ingest","environment":"staging",` +
			`"occurred_at":"2026-11-11T20:00:00.123Z","data":{"9":[{"a":null}],"10":1,"b":1.5,"é":"<&>"}}}`
		if posts[0].body != want {
			t.Errorf("body:\n got %s\nwant %s", posts[0].body, want)
		}
		if posts[0].href != hookURL {
			t.Errorf("posted to %q, want the normalized %q", posts[0].href, hookURL)
		}
		if h := (map[string]string{"Content-Type": "application/json", "Idempotency-Key": hookKey}); !maps.Equal(posts[0].header, h) {
			t.Errorf("headers = %v, want %v", posts[0].header, h)
		}
		if posts[0].follow {
			t.Error("a webhook must not follow redirects")
		}
		wantCalls(t, &r.store.callLog, "Delivered d-1")
		return r.Stop
	})
	metrics.WantDeliveries(map[string]int64{"webhook/sent": 1})
}

// AC-11, AC-12: every answer ends in one statement, one metric and, for a dead row, one alert.
func TestWebhookOutcomes(t *testing.T) {
	refused := &errno{syscall.ECONNREFUSED}
	for _, c := range []struct {
		name     string
		http     *stubHTTP
		cfg      map[string]any
		attempts int
		want     []string
		counts   map[string]int64
	}{
		{"200", script(200), nil, 0, []string{"Delivered d-1"}, map[string]int64{"sent": 1}},
		{"299", script(299), nil, 5, []string{"Delivered d-1"}, map[string]int64{"sent": 1}},
		{"408", script(408), nil, 0, []string{"Retry d-1 30 http 408"}, map[string]int64{"http_error": 1}},
		{"429", script(429), nil, 1, []string{"Retry d-1 60 http 429"}, map[string]int64{"http_error": 1}},
		{"500", script(500), nil, 2, []string{"Retry d-1 120 http 500"}, map[string]int64{"http_error": 1}},
		{"599", script(599), nil, 0, []string{"Retry d-1 30 http 599"}, map[string]int64{"http_error": 1}},
		{"600", script(600), nil, 0, []string{"Dead d-1 1 http 600", "Alert"}, map[string]int64{"dead": 1}},
		{"400", script(400), nil, 0, []string{"Dead d-1 1 http 400", "Alert"}, map[string]int64{"dead": 1}},
		{"404", script(404), nil, 0, []string{"Dead d-1 1 http 404", "Alert"}, map[string]int64{"dead": 1}},
		{"413", script(413), nil, 0, []string{"Dead d-1 1 http 413", "Alert"}, map[string]int64{"dead": 1}},
		{"422", script(422), nil, 0, []string{"Dead d-1 1 http 422", "Alert"}, map[string]int64{"dead": 1}},
		{"301", script(301), nil, 0, []string{"Dead d-1 1 redirect not followed", "Alert"}, map[string]int64{"dead": 1}},
		{"302", script(302), nil, 0, []string{"Dead d-1 1 redirect not followed", "Alert"}, map[string]int64{"dead": 1}},
		{"307", script(307), nil, 0, []string{"Dead d-1 1 redirect not followed", "Alert"}, map[string]int64{"dead": 1}},
		{"308", script(308), nil, 0, []string{"Dead d-1 1 redirect not followed", "Alert"}, map[string]int64{"dead": 1}},
		{"refused", script(refused), nil, 0, []string{"Retry d-1 30 network: ECONNREFUSED"}, map[string]int64{"error": 1}},
		{"last attempt", script(503), map[string]any{"webhook.max_attempts": 3}, 2,
			[]string{"Dead d-1 1 http 503", "Alert"}, map[string]int64{"http_error": 1, "dead": 1}},
		{"one attempt left", script(503), map[string]any{"webhook.max_attempts": 3}, 1,
			[]string{"Retry d-1 60 http 503"}, map[string]int64{"http_error": 1}},
		{"origin no longer allowed", script(201), map[string]any{"webhook.allowed_origins": ""}, 2,
			[]string{"Dead d-1 0 url rejected: origin_not_allowed", "Alert"}, map[string]int64{"dead": 1}},
		{"max attempts 0", script(503), map[string]any{"webhook.max_attempts": 0}, 6, []string{"Retry d-1 1920 http 503"}, map[string]int64{"http_error": 1}},
		{"max attempts -3", script(503), map[string]any{"webhook.max_attempts": -3}, 7,
			[]string{"Dead d-1 1 http 503", "Alert"}, map[string]int64{"http_error": 1, "dead": 1}},
		{"backoff base 0", script(503), map[string]any{"webhook.backoff_base_seconds": 0}, 0, []string{"Retry d-1 30 http 503"}, map[string]int64{"http_error": 1}},
		{"backoff max -1", script(503), map[string]any{"webhook.backoff_max_seconds": -1, "webhook.max_attempts": 20}, 9,
			[]string{"Retry d-1 3600 http 503"}, map[string]int64{"http_error": 1}},
		{"stored backoff", script(503), map[string]any{"webhook.backoff_base_seconds": 7, "webhook.backoff_max_seconds": 11}, 1,
			[]string{"Retry d-1 11 http 503"}, map[string]int64{"http_error": 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			metrics := testutil.CaptureMetrics(t)
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newHookRig(t, c.http, c.cfg, hookRow(hookAttempts(c.attempts)))
				r.tick()
				wantCalls(t, &r.store.callLog, c.want...)
				return r.Stop
			})
			want := map[string]int64{}
			for outcome, n := range c.counts {
				want["webhook/"+outcome] = n
			}
			metrics.WantDeliveries(want)
		})
	}
}

type errno struct{ syscall.Errno }

func (e *errno) Error() string { return "connect " + hookURL + "/s3cret-path" }
func (e *errno) Unwrap() error { return e.Errno }

// AC-12: the stored timeout, clamped to 1-60 s, bounds the request and counts as an attempt.
func TestWebhookTimeout(t *testing.T) {
	metrics := testutil.CaptureMetrics(t)
	stored := map[int]time.Duration{0: 10, -5: 10, 1: 1, 45: 45, 60: 60, 61: 60, 86_400: 60}
	for value, seconds := range stored {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newHookRig(t, hangs(), map[string]any{"webhook.request_timeout_seconds": value}, hookRow())
			r.tick()
			time.Sleep(seconds*time.Second - time.Millisecond)
			synctest.Wait()
			wantCalls(t, &r.store.callLog)
			time.Sleep(time.Millisecond)
			synctest.Wait()
			wantCalls(t, &r.store.callLog, "Retry d-1 30 timeout")
			return r.Stop
		})
	}
	metrics.WantDeliveries(map[string]int64{"webhook/timeout": int64(len(stored))})
}

func TestWebhookClaims(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		rows := make([]repository.Delivery, 0, 6)
		for _, id := range []string{"d-1", "d-2", "d-3", "d-4", "d-5", "d-6"} {
			rows = append(rows, hookRow(hookID(id)))
		}
		r := newHookRig(t, script(nil, 201, nil), nil, rows...)
		r.tick()
		if n := len(r.http.seen()); n != 4 {
			t.Fatalf("%d requests in flight, want 4", n)
		}
		// One hanging target delays no other row, and its own row is not selected again.
		if n := r.store.count("Delivered"); n != 1 {
			t.Fatalf("%d rows delivered beside the hanging ones, want 1", n)
		}
		r.store.take()
		r.tick()
		r.store.mu.Lock()
		selects := slices.Clone(r.store.calls)
		r.store.mu.Unlock()
		if len(selects) != 1 || !strings.HasSuffix(selects[0], "] 1") || strings.Count(selects[0], "d-") != 3 {
			t.Errorf("second select = %q, want three claimed ids left out and one free slot", selects)
		}
		r.tick()
		if n := r.store.count("DueWebhooks"); n != 1 {
			t.Errorf("a full worker must not query: %d selects", n)
		}
		return r.Stop
	})
}

func TestOneTickAtATime(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newHookRig(t, answers(201), nil)
		release := make(chan struct{})
		r.store.before = func(string) { <-release }
		go r.Tick(context.Background())
		synctest.Wait()
		r.Tick(context.Background())
		close(release)
		synctest.Wait()
		if n := r.store.count("DueWebhooks"); n != 1 {
			t.Errorf("%d selects, want 1", n)
		}
		return r.Stop
	})
}

func TestStartTicksEveryFiveSecondsUntilStop(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newHookRig(t, answers(201), nil)
		logs := testutil.CaptureLogs(t)
		r.Start(context.Background())
		r.Start(context.Background())
		synctest.Wait()
		if n := r.store.count("DueWebhooks"); n != 0 {
			t.Errorf("%d selects before the first interval", n)
		}
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if n := r.store.count("DueWebhooks"); n != 2 {
			t.Errorf("%d selects after 10 s, want 2", n)
		}
		<-r.Stop()
		r.Start(context.Background())
		r.Tick(context.Background())
		time.Sleep(20 * time.Second)
		if n := r.store.count("DueWebhooks"); n != 2 {
			t.Errorf("a stopped worker ticked: %d selects", n)
		}
		if text := logs.Text(); text != "" {
			t.Errorf("an idle tick must log nothing:\n%s", text)
		}
		return r.Stop // a second stop is harmless
	})
}

// A tick that ran past its successor's time must not be followed by it at once.
func TestOverrunTickIsNotFollowedAtOnce(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newHookRig(t, answers(201), nil)
		var at []time.Duration
		begin := time.Now()
		r.store.before = func(string) {
			at = append(at, time.Since(begin))
			if len(at) == 1 {
				time.Sleep(7 * time.Second)
			}
		}
		r.Start(context.Background())
		time.Sleep(16 * time.Second)
		synctest.Wait()
		if want := []time.Duration{5 * time.Second, 15 * time.Second}; !slices.Equal(at, want) {
			t.Errorf("ticks at %v, want %v", at, want)
		}
		return r.Stop
	})
}

func TestWebhookStop(t *testing.T) {
	metrics := testutil.CaptureMetrics(t)
	t.Run("an open request is aborted and its row left alone", func(t *testing.T) {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newHookRig(t, hangs(), nil, hookRow())
			r.tick()
			begin := time.Now()
			<-r.Stop()
			if waited := time.Since(begin); waited != 0 {
				t.Errorf("Stop took %v: the request was not aborted", waited)
			}
			wantCalls(t, &r.store.callLog)
			return nil
		})
	})
	metrics.WantDeliveries(map[string]int64{})
	t.Run("an answer that arrived is still recorded", func(t *testing.T) {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newHookRig(t, nil, nil, hookRow())
			r.WebhookWorker.http = &stubHTTP{reply: func(ctx context.Context, _ int, _ post) (outbound.Response, error) {
				<-ctx.Done()
				return outbound.NewResponse(404), nil
			}}
			r.tick()
			<-r.Stop()
			wantCalls(t, &r.store.callLog, "Dead d-1 1 http 404", "Alert")
			return nil
		})
	})
	t.Run("a failed statement of a stopping worker is not retried", func(t *testing.T) {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newHookRig(t, answers(201), nil, hookRow())
			r.store.fail = map[string]error{"Delivered": errPlain}
			r.store.before = func(method string) {
				if method == "Delivered" {
					r.Stop()
				}
			}
			r.tick()
			wantCalls(t, &r.store.callLog, "Delivered d-1")
			return r.Stop
		})
	})
}

// D-35, D-44: whatever fails, the attempt is contained, recorded once more as a retry, and its claim freed.
func TestWebhookFailuresAreContained(t *testing.T) {
	for _, c := range []struct {
		name   string
		setup  func(r *hookRig)
		status int
		want   []string
		errors map[string]string // log message to its error field
		counts map[string]int64
	}{
		{"due select", func(r *hookRig) { r.store.fail = map[string]error{"DueWebhooks": errPlain} }, 201,
			nil, map[string]string{"webhook tick failed": "database unavailable"}, nil},
		{"due select panics", func(r *hookRig) { r.store.panics = map[string]bool{"DueWebhooks": true} }, 201,
			nil, map[string]string{"webhook tick failed": "panic"}, nil},
		{"delivered", func(r *hookRig) { r.store.fail = map[string]error{"Delivered": errPlain} }, 201,
			[]string{"Delivered d-1", "Retry d-1 30 internal error"}, map[string]string{"webhook attempt failed": "database unavailable"},
			map[string]int64{"webhook/error": 1}},
		{"delivered panics", func(r *hookRig) { r.store.panics = map[string]bool{"Delivered": true} }, 201,
			[]string{"Delivered d-1", "Retry d-1 30 internal error"}, map[string]string{"webhook attempt failed": "panic"},
			map[string]int64{"webhook/error": 1}},
		{"retry", func(r *hookRig) { r.store.fail = map[string]error{"Retry": errPlain} }, 503,
			[]string{"Retry d-1 30 http 503", "Retry d-1 30 internal error"},
			map[string]string{"webhook attempt failed": "database unavailable", "webhook retry could not be recorded": "database unavailable"},
			map[string]int64{"webhook/http_error": 1, "webhook/error": 1}},
		{"dead", func(r *hookRig) { r.store.fail = map[string]error{"Dead": errPlain} }, 404,
			[]string{"Dead d-1 1 http 404", "Retry d-1 30 internal error"}, map[string]string{"webhook attempt failed": "database unavailable"},
			map[string]int64{"webhook/error": 1}},
		{"alert", func(r *hookRig) { r.alerts.err = errPlain }, 404,
			[]string{"Dead d-1 1 http 404", "Alert"},
			map[string]string{"webhook delivery dead": "", "webhook dead-letter alert failed": "database unavailable"}, map[string]int64{"webhook/dead": 1}},
		{"alert panics", func(r *hookRig) { r.alerts.panics = true }, 404,
			[]string{"Dead d-1 1 http 404", "Alert"},
			map[string]string{"webhook delivery dead": "", "webhook dead-letter alert failed": "panic"}, map[string]int64{"webhook/dead": 1}},
		{"row already ended", func(r *hookRig) { r.store.unchanged = true }, 404, []string{"Dead d-1 1 http 404"}, nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
			bubble(t, func(t *testing.T) func() <-chan struct{} {
				r := newHookRig(t, answers(c.status), nil, hookRow())
				c.setup(r)
				r.tick()
				wantCalls(t, &r.store.callLog, c.want...)
				if free, claimed := r.slots(); free != 4 {
					t.Errorf("claims %v were not freed", claimed)
				}
				return r.Stop
			})
			for message, text := range c.errors {
				lines := logs.Find(message)
				if len(lines) != 1 || lines[0].Level != slog.LevelError {
					t.Errorf("%q logged %d times, want one ERROR", message, len(lines))
				} else if text != "" && lines[0].Attrs["error"] != text {
					t.Errorf("%q error = %v, want %q", message, lines[0].Attrs["error"], text)
				}
			}
			if n := strings.Count(logs.Text(), "ERROR"); n != len(c.errors) {
				t.Errorf("%d ERROR lines, want %d:\n%s", n, len(c.errors), logs.Text())
			}
			metrics.WantDeliveries(merge64(c.counts))
			noSecrets(t, logs)
		})
	}
}

func merge64(m map[string]int64) map[string]int64 {
	if m == nil {
		return map[string]int64{}
	}
	return m
}

// AC-15: the record exists before the alert is attempted.
func TestDeadWebhookIsLoggedBeforeItsAlert(t *testing.T) {
	logs, metrics := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newHookRig(t, answers(404), nil, hookRow())
		r.store.before = func(method string) {
			if method != "Alert" {
				return
			}
			metrics.WantDeliveries(map[string]int64{"webhook/dead": 1})
			lines := logs.Find("webhook delivery dead")
			want := map[string]any{"eventName": "ingest.backfill.completed", "origin": hookOrigin, "idempotencyKey": hookKey, "attempts": int64(1), "lastError": "http 404"}
			if len(lines) != 1 || !maps.Equal(lines[0].Attrs, want) {
				t.Errorf("before the alert the log held %v, want %v", lines, want)
			}
		}
		r.tick()
		wantCalls(t, &r.store.callLog, "Dead d-1 1 http 404", "Alert")
		return r.Stop
	})
}

// The path and query are the capability: they reach no statement, alert or log line.
func TestWebhookURLNeverLeaks(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	leaky := &errno{syscall.ECONNREFUSED}
	secretRow := func(d *repository.Delivery) { d.CallbackURL = hookURL + "/s3cret-path?token=abc123" }
	var dump strings.Builder
	for _, c := range []struct {
		http *stubHTTP
		cfg  map[string]any
		fail map[string]error
	}{
		{answers(201), nil, nil}, {answers(503), nil, nil}, {answers(404), nil, nil}, {answers(302), nil, nil},
		{fails(leaky), nil, nil}, {fails(errPlain), nil, nil}, {hangs(), nil, nil},
		{answers(503), map[string]any{"webhook.max_attempts": 1}, nil},
		{answers(201), map[string]any{"webhook.allowed_origins": ""}, nil},
		{answers(201), map[string]any{"webhook.allowed_origins": "bad entry/with/path," + hookOrigin + "/x"}, nil},
		{answers(201), nil, map[string]error{"Delivered": errPlain, "Retry": errPlain}},
		{answers(404), nil, map[string]error{"Dead": errPlain}},
	} {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newHookRig(t, c.http, c.cfg, hookRow(secretRow))
			r.store.fail = c.fail
			r.tick()
			time.Sleep(time.Minute)
			synctest.Wait()
			if len(r.store.calls) < 2 {
				t.Errorf("the scenario recorded nothing: %q", r.store.calls)
			}
			dump.WriteString(strings.Join(r.store.calls, "\n"))
			alerts, _ := json.Marshal(r.alerts.take())
			dump.Write(alerts)
			return r.Stop
		})
	}
	dump.WriteString(logs.Text())
	for _, secret := range []string{"s3cret-path", "abc123", "token"} {
		if strings.Contains(dump.String(), secret) {
			t.Errorf("%q leaked", secret)
		}
	}
}

// A config push reaches the next attempt without a restart.
func TestWebhookConfigIsReadPerAttempt(t *testing.T) {
	bubble(t, func(t *testing.T) func() <-chan struct{} {
		r := newHookRig(t, answers(503), nil, hookRow())
		r.tick()
		wantCalls(t, &r.store.callLog, "Retry d-1 30 http 503")
		testutil.SetConfig(r.cfg, map[string]any{"webhook.allowed_origins": "other.example.net"})
		r.store.rows = []repository.Delivery{hookRow(hookAttempts(1))}
		r.tick()
		wantCalls(t, &r.store.callLog, "Dead d-1 0 url rejected: origin_not_allowed", "Alert")
		if n := len(r.http.seen()); n != 1 {
			t.Errorf("%d requests, want 1", n)
		}
		return r.Stop
	})
}

type vectorAlert struct{ Severity, Category, Title, Body, Source string }

type alertVectors struct {
	Webhook []struct {
		Attempts, Answer int
		URL, Allowed     string
		Event            string
		IdempotencyKey   string `json:"idempotency_key"`
		Alerts           []vectorAlert
	}
	Commsgun []commsgunVector
}

func wantAlerts(t *testing.T, got *raised, want []vectorAlert) {
	t.Helper()
	have := []vectorAlert{}
	for _, a := range got.take() {
		if a.GetTargetUserId() != "" || a.GetCorrelationId() != "" || a.GetContext() != nil {
			t.Errorf("an internal alert carries a target, a correlation or a context: %v", a)
		}
		have = append(have, vectorAlert{a.GetSeverity().String(), a.GetCategory(), a.GetTitle(), a.GetBody(), a.GetSourceService()})
	}
	if !slices.Equal(have, want) {
		t.Errorf("alerts:\n got %+v\nwant %+v", have, want)
	}
}

func TestWebhookAlertTextsMatchNode(t *testing.T) {
	var vectors alertVectors
	load(t, "alerts.json", &vectors)
	for _, c := range vectors.Webhook {
		bubble(t, func(t *testing.T) func() <-chan struct{} {
			r := newHookRig(t, answers(c.Answer), map[string]any{"webhook.allowed_origins": c.Allowed}, hookRow(hookAttempts(c.Attempts), func(d *repository.Delivery) {
				d.CallbackURL, d.EventName, d.IdempotencyKey = c.URL, c.Event, c.IdempotencyKey
			}))
			r.tick()
			wantAlerts(t, r.alerts, c.Alerts)
			return r.Stop
		})
	}
}
