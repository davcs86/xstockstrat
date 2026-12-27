package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

const subject = "mailto:ops@example.com"

func newKeys(t *testing.T) Keys {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	return Keys{Subject: subject, Public: encode(key.PublicKey().Bytes()), Private: encode(key.Bytes())}
}

// fakeStore answers from its map and records every statement.
type fakeStore struct {
	byUser            map[string][]repository.Subscription
	listErr, pruneErr error
	queries, deleted  []string
}

func (f *fakeStore) SubscriptionsOf(_ context.Context, userIDs []string) ([]repository.Subscription, error) {
	f.queries = append(f.queries, strings.Join(userIDs, ","))
	var out []repository.Subscription
	for _, id := range userIDs {
		out = append(out, f.byUser[id]...)
	}
	return out, f.listErr
}

func (f *fakeStore) DeleteSubscription(_ context.Context, endpoint string) (bool, error) {
	f.deleted = append(f.deleted, endpoint)
	return true, f.pruneErr
}

// fakeAdmins gives one answer per call; an error answer fails that lookup.
type fakeAdmins struct {
	answers []any
	calls   int
}

func (f *fakeAdmins) List(context.Context) ([]string, error) {
	f.calls++
	switch v := f.answers[f.calls-1].(type) {
	case error:
		return nil, v
	default:
		return v.([]string), nil
	}
}

// fakePush gives one answer per request, a status or an error, and 201 once they run out.
type fakePush struct {
	answers []any
	mu      sync.Mutex
	sent    []string
}

func (f *fakePush) Post(_ context.Context, u urlrule.URL, _ map[string]string, _ []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, u.Href)
	if len(f.answers) == 0 {
		return 201, nil
	}
	next := f.answers[0]
	f.answers = f.answers[1:]
	switch v := next.(type) {
	case error:
		return 0, v
	case string:
		panic(v)
	}
	return next.(int), nil
}

type rig struct {
	*Dispatcher
	store  *fakeStore
	admins *fakeAdmins
	push   *fakePush
	logs   *testutil.Logs
	metric *testutil.Metrics
}

const (
	one, two, three = "https://push.example/one", "https://push.example/two", "https://push.example/three"
	adminDevice     = "https://push.example/admin"
)

func newRig(t *testing.T, cfg map[string]any, adminAnswers ...any) *rig {
	t.Helper()
	browser := testutil.NewBrowser(t)
	device := func(id, endpoint string) repository.Subscription {
		return repository.Subscription{ID: id, Endpoint: endpoint, P256dh: browser.P256dh, Auth: browser.Auth}
	}
	r := &rig{
		store: &fakeStore{byUser: map[string][]repository.Subscription{
			"user-42": {device("s1", one), device("s2", two)},
			"user-77": {device("s3", three)},
			"admin-1": {device("s9", adminDevice)},
		}},
		admins: &fakeAdmins{answers: adminAnswers}, push: &fakePush{},
		logs: testutil.CaptureLogs(t), metric: testutil.CaptureMetrics(t),
	}
	var err error
	if r.Dispatcher, err = NewDispatcher(testutil.Config(cfg), r.store, r.admins, r.push, newKeys(t)); err != nil {
		t.Fatal(err)
	}
	return r
}

func alertFor(user string, change ...func(*notifyv1.Alert)) *notifyv1.Alert {
	a := &notifyv1.Alert{
		AlertId: "a1", Severity: notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING, Category: "trading",
		Title: "Order filled", Body: "AAPL 10 @ 190.00", TargetUserId: user,
	}
	for _, f := range change {
		f(a)
	}
	return a
}

func severity(s notifyv1.AlertSeverity) func(*notifyv1.Alert) {
	return func(a *notifyv1.Alert) { a.Severity = s }
}

func (r *rig) wantSent(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(r.push.sent, want) {
		t.Errorf("sent to %v, want %v", r.push.sent, want)
	}
}

func TestAudience(t *testing.T) {
	t.Run("a targeted alert reaches its target only", func(t *testing.T) {
		r := newRig(t, nil)
		r.Dispatch(t.Context(), alertFor("user-42"))
		r.wantSent(t, one, two)
		if r.admins.calls != 0 || !slices.Equal(r.store.queries, []string{"user-42"}) {
			t.Errorf("%d lookups, queries %v", r.admins.calls, r.store.queries)
		}
		r.metric.WantDeliveries(map[string]int64{"push/sent": 2})
	})
	t.Run("an untargeted alert reaches the admins only, as of now", func(t *testing.T) {
		r := newRig(t, nil, []string{"admin-1"}, []string{})
		r.Dispatch(t.Context(), alertFor(""))
		r.wantSent(t, adminDevice)
		r.Dispatch(t.Context(), alertFor(""))
		r.wantSent(t, adminDevice)
		if !slices.Equal(r.store.queries, []string{"admin-1"}) {
			t.Errorf("queries %v", r.store.queries)
		}
		r.metric.WantDeliveries(map[string]int64{"push/sent": 1, "push/no_audience": 1})
	})
	t.Run("a user without a device", func(t *testing.T) {
		r := newRig(t, nil)
		r.Dispatch(t.Context(), alertFor("nobody"))
		r.wantSent(t)
		r.metric.WantDeliveries(map[string]int64{"push/no_audience": 1})
	})
}

func TestSeverityGateIsReadLive(t *testing.T) {
	r := newRig(t, nil)
	info := alertFor("user-42", severity(notifyv1.AlertSeverity_ALERT_SEVERITY_INFO))
	r.Dispatch(t.Context(), info)
	r.Dispatch(t.Context(), alertFor("", severity(notifyv1.AlertSeverity_ALERT_SEVERITY_INFO)))
	r.wantSent(t)
	if r.admins.calls != 0 || r.store.queries != nil {
		t.Error("a gated alert was looked up")
	}
	set := func(v int) {
		cfg := testutil.Config(map[string]any{"push.min_severity": v})
		r.cfg = cfg
	}
	set(1)
	r.Dispatch(t.Context(), info)
	r.wantSent(t, one, two)
	set(9) // clamped to 4
	r.Dispatch(t.Context(), alertFor("user-77", severity(notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL)))
	set(-5) // clamped to 0, which an unrecognized severity still does not reach
	r.Dispatch(t.Context(), alertFor("user-77", severity(-1)))
	r.wantSent(t, one, two, three)
	r.metric.WantDeliveries(map[string]int64{"push/gated_severity": 3, "push/sent": 3})
}

// AC-9: a failed lookup never widens the audience.
func TestLookupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		down := status.Error(codes.Unavailable, "no connection")
		r := newRig(t, nil, down, down, down, status.Error(codes.Internal, "broken"), errNoIdentity)
		const line = "push admin lookup failed — untargeted push skipped"
		for i, wait := range []time.Duration{0, 30 * time.Second, 29 * time.Second} {
			time.Sleep(wait)
			r.Dispatch(t.Context(), alertFor(""))
			if n := len(r.logs.Find(line)); n != 1 {
				t.Errorf("after failure %d: %d ERROR lines, want 1", i+1, n)
			}
		}
		time.Sleep(time.Second)
		r.Dispatch(t.Context(), alertFor(""))
		time.Sleep(time.Minute)
		r.Dispatch(t.Context(), alertFor(""))

		lines := r.logs.Find(line)
		if len(lines) != 3 {
			t.Fatalf("%d ERROR lines, want 3", len(lines))
		}
		for i, want := range []map[string]any{
			0: {"alertId": "a1", "channel": "push", "code": int64(14), "error": "14 UNAVAILABLE: no connection"},
			1: {"alertId": "a1", "channel": "push", "code": int64(13), "error": "13 INTERNAL: broken"},
			2: {"alertId": "a1", "channel": "push", "error": "IDENTITY_ENDPOINT unset"},
		} {
			if lines[i].Level != slog.LevelError || !reflect.DeepEqual(lines[i].Attrs, want) {
				t.Errorf("line %d: %v %v", i, lines[i].Level, lines[i].Attrs)
			}
		}
		if r.store.queries != nil || r.push.sent != nil {
			t.Errorf("queries %v, sent %v", r.store.queries, r.push.sent)
		}
		r.metric.WantDeliveries(map[string]int64{"push/admin_lookup_error": 5})
	})
}

func TestSendOutcomes(t *testing.T) {
	const errorLine, pruneLine, pruneFailed = "push channel error", "pruned expired push subscription", "failed to prune push subscription"
	for name, c := range map[string]struct {
		answer   any
		pruneErr error
		outcome  string
		deleted  bool
		line     string
		attrs    map[string]any
	}{
		"accepted":         {answer: 200, outcome: "sent"},
		"gone":             {answer: 410, outcome: "pruned", deleted: true, line: pruneLine, attrs: map[string]any{"status": int64(410)}},
		"not found":        {answer: 404, outcome: "pruned", deleted: true, line: pruneLine, attrs: map[string]any{"status": int64(404)}},
		"failed prune":     {answer: 410, pruneErr: errors.New("dial db as user x"), outcome: "error", deleted: true, line: pruneFailed, attrs: map[string]any{"error": "database unavailable"}},
		"redirect":         {answer: 302, outcome: "error", line: errorLine, attrs: map[string]any{"channel": "push", "error": "HTTP 302"}},
		"server error":     {answer: 503, outcome: "error", line: errorLine, attrs: map[string]any{"channel": "push", "error": "HTTP 503"}},
		"too many":         {answer: 429, outcome: "error", line: errorLine, attrs: map[string]any{"channel": "push", "error": "HTTP 429"}},
		"network failure":  {answer: syscall.ECONNREFUSED, outcome: "error", line: errorLine, attrs: map[string]any{"channel": "push", "error": "network: ECONNREFUSED"}},
		"nameless failure": {answer: errors.New("post " + one), outcome: "error", line: errorLine, attrs: map[string]any{"channel": "push", "error": "network: error"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			r.push.answers = []any{c.answer}
			r.store.pruneErr = c.pruneErr
			r.Dispatch(t.Context(), alertFor("user-42"))
			// The first device's failure does not keep the message from the second.
			r.wantSent(t, one, two)
			want := map[string]int64{"push/sent": 1}
			want["push/"+c.outcome]++
			r.metric.WantDeliveries(want)
			if c.deleted != slices.Equal(r.store.deleted, []string{one}) || !c.deleted && r.store.deleted != nil {
				t.Errorf("deleted %v", r.store.deleted)
			}
			if c.line != "" {
				c.attrs["alertId"], c.attrs["subscriptionId"] = "a1", "s1"
				if lines := r.logs.Find(c.line); len(lines) != 1 || !reflect.DeepEqual(lines[0].Attrs, c.attrs) {
					t.Errorf("lines %+v, want %v", lines, c.attrs)
				}
			}
			if strings.Contains(r.logs.Text(), "push.example") {
				t.Errorf("an endpoint was logged:\n%s", r.logs.Text())
			}
		})
	}
}

// AC-20: an endpoint no push service issues is never connected to, and never pruned.
func TestInvalidSubscriptions(t *testing.T) {
	r := newRig(t, nil)
	good := r.store.byUser["user-77"][0]
	var rows []repository.Subscription
	for _, endpoint := range []string{"not a url", "http://push.example/x", "https://PUSH.example:443/x"} {
		bad := good
		bad.Endpoint = endpoint
		rows = append(rows, bad)
	}
	badKey := good
	badKey.P256dh = "k1"
	r.store.byUser["user-42"] = append(rows, badKey, good)
	r.Dispatch(t.Context(), alertFor("user-42"))
	r.wantSent(t, three)
	if r.store.deleted != nil {
		t.Errorf("deleted %v", r.store.deleted)
	}
	r.metric.WantDeliveries(map[string]int64{"push/error": 4, "push/sent": 1})
	var texts []any
	for _, l := range r.logs.Find("push channel error") {
		texts = append(texts, l.Attrs["error"])
	}
	if want := []any{"invalid endpoint", "invalid endpoint", "invalid endpoint", "invalid subscription keys"}; !reflect.DeepEqual(texts, want) {
		t.Errorf("errors %v", texts)
	}
}

func TestDispatchFailuresAreContained(t *testing.T) {
	for name, c := range map[string]struct {
		breakIt func(*rig)
		text    string
	}{
		"server error": {func(r *rig) { r.store.listErr = &pgconn.PgError{Message: "relation is missing"} }, "relation is missing"},
		"driver error": {func(r *rig) { r.store.listErr = errors.New("user=x host=y") }, "database unavailable"},
		"panic":        {func(r *rig) { r.push.answers = []any{"boom"} }, "panic: boom"},
	} {
		r := newRig(t, nil)
		c.breakIt(r)
		r.Dispatch(t.Context(), alertFor("user-42"))
		r.metric.WantDeliveries(map[string]int64{"push/dispatch_error": 1})
		want := map[string]any{"alertId": "a1", "channel": "push", "error": c.text}
		if lines := r.logs.Find("push dispatch error"); len(lines) != 1 || lines[0].Level != slog.LevelWarn || !reflect.DeepEqual(lines[0].Attrs, want) {
			t.Errorf("%s: %+v", name, lines)
		}
	}
}

func TestBootRules(t *testing.T) {
	keys := newKeys(t)
	const subjectLine = "VAPID_SUBJECT must be a mailto: or https: URL — Web Push disabled until corrected"
	for name, c := range map[string]struct {
		change  func(*Keys)
		enabled bool
		fails   bool
		errors  int
	}{
		"configured":          {change: func(*Keys) {}, enabled: true},
		"surrounding space":   {change: func(k *Keys) { k.Subject, k.Public, k.Private = " "+subject, k.Public+"\n", "\t"+k.Private }, enabled: true},
		"no subject":          {change: func(k *Keys) { k.Subject = "" }},
		"blank public key":    {change: func(k *Keys) { k.Public = " " }},
		"no private key":      {change: func(k *Keys) { k.Private = "" }},
		"subject scheme":      {change: func(k *Keys) { k.Subject = "ops@example.com" }, errors: 1},
		"subject scheme only": {change: func(k *Keys) { k.Subject, k.Public = "ops@example.com", "" }},
		"public key":          {change: func(k *Keys) { k.Public = "abc" }, fails: true},
		"private key":         {change: func(k *Keys) { k.Private = "abc" }, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			logs, metric := testutil.CaptureLogs(t), testutil.CaptureMetrics(t)
			k := keys
			c.change(&k)
			store, push := &fakeStore{}, &fakePush{}
			p, err := NewDispatcher(testutil.Config(nil), store, &fakeAdmins{}, push, k)
			if (err != nil) != c.fails {
				t.Fatalf("error = %v", err)
			}
			if c.fails {
				return
			}
			if p.Enabled() != c.enabled || (len(logs.Find("Web Push channel enabled")) == 1) != c.enabled {
				t.Errorf("enabled = %v\n%s", p.Enabled(), logs.Text())
			}
			lines := logs.Find(subjectLine)
			if len(lines) != c.errors || c.errors == 1 && (lines[0].Level != slog.LevelError || lines[0].Attrs["subject"] != "ops@example.com") {
				t.Errorf("subject lines: %+v", lines)
			}
			if !c.enabled {
				p.Dispatch(t.Context(), alertFor("", severity(notifyv1.AlertSeverity_ALERT_SEVERITY_CRITICAL)))
				metric.WantDeliveries(map[string]int64{"push/disabled": 1})
				if store.queries != nil || push.sent != nil {
					t.Error("a disabled channel did some work")
				}
			}
		})
	}
}

type received struct {
	method, path string
	header       http.Header
	body         []byte
}

const receiver = "https://push.example"

// pushService is the TLS server behind receiver; it hands every request to answer.
func pushService(t *testing.T, answer http.HandlerFunc) (transport *outbound.Push, requests chan received) {
	t.Helper()
	ca := testutil.NewCA(t)
	requests = make(chan received, 4)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- received{r.Method, r.URL.RequestURI(), r.Header, body}
		answer(w, r)
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{ca.Leaf("push.example")}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return outbound.NewPushVia(func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}, ca.Pool()), requests
}

// AC-8.
func TestRequestAtTheReceiver(t *testing.T) {
	transport, requests := pushService(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(201) })
	browser, keys, metric := testutil.NewBrowser(t), newKeys(t), testutil.CaptureMetrics(t)
	store := &fakeStore{byUser: map[string][]repository.Subscription{
		"u-7": {{ID: "s1", Endpoint: receiver + "/send/abc", P256dh: browser.P256dh, Auth: browser.Auth}},
	}}
	p, err := NewDispatcher(testutil.Config(nil), store, &fakeAdmins{}, transport, keys)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct{ category, title, tag string }{{"trade", "T", "trade"}, {"", "\"é\u2028\n<&>", "xstockstrat"}} {
		p.Dispatch(t.Context(), alertFor("u-7", func(a *notifyv1.Alert) { a.Category, a.Title, a.Body = c.category, c.title, "B" }))
		r := <-requests
		if r.method != "POST" || r.path != "/send/abc" {
			t.Errorf("%s %s", r.method, r.path)
		}
		for name, want := range map[string]string{"TTL": "3600", "Urgency": "normal", "Content-Encoding": "aes128gcm", "Content-Type": "application/octet-stream"} {
			if got := r.header.Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
		// JSON.stringify leaves every one of these characters but the quote and the newline as it is.
		title := strings.NewReplacer(`"`, `\"`, "\n", `\n`).Replace(c.title)
		want := `{"title":"` + title + `","body":"B","icon":"/icon-192.png","tag":"` + c.tag + `","url":"/accounts/notifications/a1"}`
		if got := browser.Decrypt(r.body); got != want {
			t.Errorf("message %d = %s, want %s", i, got, want)
		}
		checkAuthorization(t, r.header.Get("Authorization"), receiver, keys.Public)
	}
	metric.WantDeliveries(map[string]int64{"push/sent": 2})
}

func checkAuthorization(t *testing.T, header, audience, publicKey string) {
	t.Helper()
	token, found := strings.CutPrefix(header, "vapid t=")
	token, key, _ := strings.Cut(token, ", k=")
	parts := strings.Split(token, ".")
	if !found || key != publicKey || len(parts) != 3 {
		t.Fatalf("Authorization = %q", header)
	}
	decode := func(s string) []byte {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	verifier, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), decode(publicKey))
	if err != nil {
		t.Fatal(err)
	}
	digest, signature := sha256.Sum256([]byte(parts[0]+"."+parts[1])), decode(parts[2])
	if len(signature) != 64 || !ecdsa.Verify(verifier, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Error("the signature does not verify with the configured public key")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	if err := json.Unmarshal(decode(parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	ahead := time.Until(time.Unix(claims.Exp, 0))
	if claims.Aud != audience || claims.Sub != subject || ahead < 12*time.Hour-time.Minute || ahead > 12*time.Hour {
		t.Errorf("claims %+v, expiry %v ahead", claims, ahead)
	}
}

// AC-20, FR-10(v): the answer to the first device breaks off in the middle of its body.
func TestTruncatedAnswerDoesNotStopTheNextSend(t *testing.T) {
	transport, requests := pushService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/one" {
			w.WriteHeader(201)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 201 Created\r\nContent-Length: 100\r\n\r\npartial")
		_ = conn.Close()
	})
	browser, metric := testutil.NewBrowser(t), testutil.CaptureMetrics(t)
	store := &fakeStore{byUser: map[string][]repository.Subscription{"u-7": {
		{ID: "s1", Endpoint: receiver + "/one", P256dh: browser.P256dh, Auth: browser.Auth},
		{ID: "s2", Endpoint: receiver + "/two", P256dh: browser.P256dh, Auth: browser.Auth},
	}}}
	p, err := NewDispatcher(testutil.Config(nil), store, &fakeAdmins{}, transport, newKeys(t))
	if err != nil {
		t.Fatal(err)
	}
	p.Dispatch(t.Context(), alertFor("u-7"))
	if first, second := <-requests, <-requests; first.path != "/one" || second.path != "/two" {
		t.Errorf("requests to %s, %s", first.path, second.path)
	}
	metric.WantDeliveries(map[string]int64{"push/error": 1, "push/sent": 1})
	if store.deleted != nil {
		t.Errorf("deleted %v", store.deleted)
	}
}
