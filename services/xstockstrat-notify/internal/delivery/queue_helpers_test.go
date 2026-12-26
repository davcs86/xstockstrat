package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/repository"
)

// callLog scripts a queue table: every call is written down as "Method arg arg", a method can fail or
// panic, and unchanged makes the guarded updates report that the row had already ended.
type callLog struct {
	t         *testing.T
	mu        sync.Mutex
	calls     []string
	fail      map[string]error
	panics    map[string]bool
	unchanged bool
	before    func(method string)
}

func (l *callLog) call(ctx context.Context, method string, args ...any) error {
	if ctx.Err() != nil {
		l.t.Errorf("%s got a cancelled context: only the outbound request may be cut short", method)
	}
	if l.before != nil {
		l.before(method)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, strings.TrimSpace(method+" "+strings.TrimSuffix(fmt.Sprintln(args...), "\n")))
	if l.panics[method] {
		panic("boom ops@example.com")
	}
	return l.fail[method]
}

// take returns the calls made since the last take, without the plain reads.
func (l *callLog) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	calls := slices.DeleteFunc(l.calls, func(c string) bool { return strings.HasPrefix(c, "Due") || strings.HasPrefix(c, "Sweep") })
	l.calls = nil
	return calls
}

func (l *callLog) count(prefix string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, c := range l.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func wantCalls(t *testing.T, l *callLog, want ...string) {
	t.Helper()
	if got := l.take(); !slices.Equal(got, want) {
		t.Errorf("statements:\n got %q\nwant %q", got, want)
	}
}

// due hands each row out once, as a table does whose rows are finished or put off by the attempt.
func due[T any](l *callLog, rows *[]T, limit int) []T {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := min(limit, len(*rows))
	out := slices.Clone((*rows)[:n])
	*rows = (*rows)[n:]
	return out
}

type fakeWebhooks struct {
	callLog
	rows []repository.Delivery
}

func (f *fakeWebhooks) DueWebhooks(ctx context.Context, exclude []string, limit int) ([]repository.Delivery, error) {
	if err := f.call(ctx, "DueWebhooks", exclude, limit); err != nil {
		return nil, err
	}
	return due(&f.callLog, &f.rows, limit), nil
}

func (f *fakeWebhooks) WebhookDelivered(ctx context.Context, id string) error {
	return f.call(ctx, "Delivered", id)
}

func (f *fakeWebhooks) RetryWebhook(ctx context.Context, id string, wait float64, lastError string) error {
	return f.call(ctx, "Retry", id, wait, lastError)
}

func (f *fakeWebhooks) WebhookDead(ctx context.Context, id string, add int, lastError string) (bool, error) {
	return !f.unchanged, f.call(ctx, "Dead", id, add, lastError)
}

type fakeOutbox struct {
	callLog
	rows    []repository.QueuedEmail
	swept   []repository.SweptEmail
	pending int
}

func (f *fakeOutbox) EnqueueEmail(ctx context.Context, alertID, recipient, subject, text string) error {
	return f.call(ctx, "Enqueue", alertID, recipient, subject, text)
}

func (f *fakeOutbox) SweepEmails(ctx context.Context, exclude []string, limit int) ([]repository.SweptEmail, error) {
	if err := f.call(ctx, "Sweep", exclude, limit); err != nil {
		return nil, err
	}
	return due(&f.callLog, &f.swept, limit), nil
}

func (f *fakeOutbox) StampEscalated(ctx context.Context, ids []string) error {
	return f.call(ctx, "Escalated", strings.Join(ids, ","))
}

func (f *fakeOutbox) PendingEmails(ctx context.Context) (int, error) {
	return f.pending, f.call(ctx, "Pending")
}

func (f *fakeOutbox) DueEmails(ctx context.Context, exclude []string, limit int) ([]repository.QueuedEmail, error) {
	if err := f.call(ctx, "DueEmails", exclude, limit); err != nil {
		return nil, err
	}
	return due(&f.callLog, &f.rows, limit), nil
}

func (f *fakeOutbox) EmailDelivered(ctx context.Context, id string) error {
	return f.call(ctx, "Delivered", id)
}

func (f *fakeOutbox) RetryEmail(ctx context.Context, id string, wait float64, class string) error {
	return f.call(ctx, "Retry", id, wait, class)
}

func (f *fakeOutbox) EmailRerouted(ctx context.Context, id, reason, fallback string) (bool, error) {
	return !f.unchanged, f.call(ctx, "Rerouted", id, reason, fallback)
}

func (f *fakeOutbox) EmailUndelivered(ctx context.Context, id, fallback string, add int, class string) (bool, error) {
	return !f.unchanged, f.call(ctx, "Undelivered", id, fallback, add, class)
}

func (f *fakeOutbox) EmailFallbackSent(ctx context.Context, id string) error {
	return f.call(ctx, "FallbackSent", id)
}

// raised collects the alerts a worker raises, writing each into the call log so that its order shows.
type raised struct {
	log    *callLog
	err    error
	panics bool

	mu     sync.Mutex
	alerts []*notifyv1.EmitAlertRequest
}

func (r *raised) raise(ctx context.Context, req *notifyv1.EmitAlertRequest) error {
	_ = r.log.call(ctx, "Alert")
	r.mu.Lock()
	r.alerts = append(r.alerts, req)
	r.mu.Unlock()
	if r.panics {
		panic("boom ops@example.com")
	}
	return r.err
}

func (r *raised) take() []*notifyv1.EmitAlertRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.alerts
	r.alerts = nil
	return out
}

type fakeKey struct {
	mu       sync.Mutex
	kind     email.KeyKind
	value    string
	failures int
	class    string
}

func (k *fakeKey) set(kind email.KeyKind, value string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kind, k.value = kind, value
}

func (k *fakeKey) State() (email.KeyKind, string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.kind, k.value
}

func (k *fakeKey) Failures() (int, string) { return k.failures, k.class }

// script answers the n-th request with the n-th step, the last step repeating: a status, an error, or
// nil for a request that stays open until its context ends.
func script(steps ...any) *stubHTTP {
	return &stubHTTP{reply: func(ctx context.Context, n int, p post) (outbound.Response, error) {
		switch step := steps[min(n, len(steps))-1].(type) {
		case int:
			return outbound.NewResponse(step), nil
		case outbound.Response:
			return step, nil
		case error:
			return outbound.Response{}, step
		}
		return hangs().reply(ctx, n, p)
	}}
}

// errDB is a server error whose text quotes a row; only its code may be logged on the email paths.
var errDB = &pgconn.PgError{Code: "23514", Message: "check failed for ops@example.com"}

var errPlain = errors.New("connect to ops@example.com failed")
