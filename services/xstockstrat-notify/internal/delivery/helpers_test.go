package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

func load[T any](t *testing.T, name string, file *T) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, file); err != nil {
		t.Fatal(err)
	}
}

// post is one request a stubHTTP received.
type post struct {
	href    string
	header  map[string]string
	body    string
	timeout time.Duration
	follow  bool
}

// stubHTTP stands in for both transports; reply sees the request number, from 1.
type stubHTTP struct {
	reply func(ctx context.Context, n int, p post) (outbound.Response, error)

	mu    sync.Mutex
	posts []post
}

func (s *stubHTTP) handle(ctx context.Context, u urlrule.URL, header map[string]string, body []byte, follow bool) (outbound.Response, error) {
	p := post{href: u.Href, header: header, body: string(body), follow: follow}
	if deadline, ok := ctx.Deadline(); ok {
		p.timeout = time.Until(deadline)
	}
	s.mu.Lock()
	s.posts = append(s.posts, p)
	n := len(s.posts)
	s.mu.Unlock()
	return s.reply(ctx, n, p)
}

func (s *stubHTTP) Post(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (outbound.Response, error) {
	return s.handle(ctx, u, header, body, false)
}

func (s *stubHTTP) PostFollow(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (outbound.Response, error) {
	return s.handle(ctx, u, header, body, true)
}

func (s *stubHTTP) seen() []post {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]post(nil), s.posts...)
}

func answers(status int, retryAfter ...string) *stubHTTP {
	return &stubHTTP{reply: func(context.Context, int, post) (outbound.Response, error) {
		return outbound.NewResponse(status, retryAfter...), nil
	}}
}

func fails(err error) *stubHTTP {
	return &stubHTTP{reply: func(context.Context, int, post) (outbound.Response, error) { return outbound.Response{}, err }}
}

// hangs answers only when the request's context ends.
func hangs() *stubHTTP {
	return &stubHTTP{reply: func(ctx context.Context, _ int, _ post) (outbound.Response, error) {
		<-ctx.Done()
		return outbound.Response{}, ctx.Err()
	}}
}

var errRefused = &os.SyscallError{Syscall: "connect https://hub.example/secret", Err: syscall.ECONNREFUSED}

// fakeQueue records what dispatch hands to the commsgun worker.
type fakeQueue struct {
	key    email.KeyKind
	route  email.Route
	err    error
	mu     sync.Mutex
	queued []string // "alertID recipient subject"
}

func (q *fakeQueue) Enqueue(_ context.Context, alertID, recipient string, e email.Email) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.err != nil {
		return q.err
	}
	q.queued = append(q.queued, alertID+" "+recipient+" "+e.Subject)
	return nil
}

func (q *fakeQueue) KeyKind() email.KeyKind {
	if q.key == "" {
		return email.KeyAbsent
	}
	return q.key
}

func (q *fakeQueue) Route() email.Route { return q.route }

const (
	slackURL = "https://hooks.slack.example/services/T000/SECRET"
	apiKey   = "SG.test-key"
)

var at = time.Date(2026, 12, 25, 6, 55, 7, 84_000_000, time.UTC)

func warningAlert(context map[string]any) *notifyv1.Alert {
	a := &notifyv1.Alert{
		AlertId: "a-1", Severity: notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING, Category: "strategy",
		Title: "T", Body: "B", SourceService: "analysis", CreatedAt: timestamppb.New(at),
	}
	if context != nil {
		s, err := structpb.NewStruct(context)
		if err != nil {
			panic(err)
		}
		a.Context = s
	}
	return a
}

var (
	sendgridKeys = map[string]any{"fanout.sendgrid_from_email": "from@example.com", "fanout.sendgrid_to_email": "to@example.com"}
	commsgunKeys = map[string]any{"commsgun.enqueue_url": "https://hub.example/secret-path", "commsgun.app_id": "app-1", "commsgun.to_email": "ops@example.com"}
)

func merged(sets ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, set := range sets {
		for k, v := range set {
			out[k] = v
		}
	}
	return out
}

func noSecrets(t *testing.T, logs *testutil.Logs, secrets ...string) {
	t.Helper()
	text := logs.Text()
	for _, s := range append(secrets, "SECRET", "secret", apiKey, "@example.com") {
		if strings.Contains(text, s) {
			t.Errorf("%q reached the log:\n%s", s, text)
		}
	}
}

var errBoom = errors.New("boom: ops@example.com")
