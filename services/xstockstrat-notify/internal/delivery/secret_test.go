package delivery

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/testutil"
)

type secretAnswer struct {
	value string
	found bool
	err   error
}

// fakeSource answers resolves from a script; the last answer repeats.
type fakeSource struct {
	mu      sync.Mutex
	version string
	answers []secretAnswer
	calls   int
	hook    func(string, string)
	// gate, when set, holds every resolve until it receives.
	gate chan struct{}
}

func (f *fakeSource) Version() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.version
}

func (f *fakeSource) OnChange(fn func(string, string)) { f.hook = fn }

func (f *fakeSource) ResolveSecret(_ context.Context, key string) (string, bool, error) {
	if key != "commsgun.app_key" {
		panic(key)
	}
	f.mu.Lock()
	a := f.answers[min(f.calls, len(f.answers)-1)]
	f.calls++
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	return a.value, a.found, a.err
}

func (f *fakeSource) resolves() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// push delivers a config update and waits until the secret has settled.
func (f *fakeSource) push(version string) {
	f.mu.Lock()
	f.version = version
	f.mu.Unlock()
	f.hook("notify", version)
	if f.gate == nil {
		synctest.Wait()
	}
}

func wantState(t *testing.T, s *Secret, kind email.KeyKind, value string) {
	t.Helper()
	if k, v := s.State(); k != kind || v != value {
		t.Errorf("state = %s %q, want %s %q", k, v, kind, value)
	}
}

var unavailable = status.Error(codes.Unavailable, "SECRET endpoint text")

func inBubble(t *testing.T, version string, answers []secretAnswer, test func(t *testing.T, f *fakeSource, s *Secret, logs *testutil.Logs)) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	synctest.Test(t, func(t *testing.T) {
		f := &fakeSource{version: version, answers: answers}
		test(t, f, NewSecret(f), logs)
	})
	noSecrets(t, logs, "key-1", "key-2")
}

func TestSecretFirstResolve(t *testing.T) {
	for _, c := range []struct {
		answer secretAnswer
		kind   email.KeyKind
		value  string
	}{
		{secretAnswer{"key-1", true, nil}, email.KeyPresent, "key-1"},
		{secretAnswer{"", true, nil}, email.KeyAbsent, ""},
		{secretAnswer{"key-1", false, nil}, email.KeyAbsent, ""},
		{secretAnswer{err: unavailable}, email.KeyUnknown, ""},
	} {
		inBubble(t, "1", []secretAnswer{c.answer}, func(t *testing.T, _ *fakeSource, s *Secret, logs *testutil.Logs) {
			wantState(t, s, email.KeyUnknown, "")
			s.Start(t.Context())
			wantState(t, s, c.kind, c.value)
			if recs := logs.Find("commsgun app key resolved"); c.answer.err == nil && (len(recs) != 1 || recs[0].Attrs["found"] != (c.kind == email.KeyPresent)) {
				t.Errorf("logs = %v", recs)
			}
		})
	}
}

// AC-15: failures are counted and named the way the stored incident alert spells them.
func TestSecretFailures(t *testing.T) {
	denied := status.Error(codes.PermissionDenied, "x")
	script := []secretAnswer{{err: denied}, {err: denied}, {err: errors.New("plain")}, {"key-1", true, nil}, {err: status.Error(codes.DeadlineExceeded, "")}}
	inBubble(t, "1", script, func(t *testing.T, f *fakeSource, s *Secret, logs *testutil.Logs) {
		s.Start(t.Context())
		check := func(count int, class string) {
			t.Helper()
			if n, c := s.Failures(); n != count || c != class {
				t.Errorf("failures = %d %q, want %d %q", n, c, count, class)
			}
		}
		check(1, "PERMISSION_DENIED")
		f.push("1") // the same version, but the last resolve failed
		check(2, "PERMISSION_DENIED")
		f.push("1")
		check(3, "UNKNOWN")
		f.push("1")
		check(0, "")
		wantState(t, s, email.KeyPresent, "key-1")
		f.push("2")
		check(1, "DEADLINE_EXCEEDED")
		wantState(t, s, email.KeyPresent, "key-1") // a failed refresh keeps the last key
		recs := logs.Find("commsgun app key resolve failed")
		if len(recs) != 4 || recs[1].Attrs["status"] != "PERMISSION_DENIED" || recs[1].Attrs["failures"] != int64(2) {
			t.Errorf("logs = %v", recs)
		}
	})
}

func TestSecretFollowsTheVersion(t *testing.T) {
	inBubble(t, "1", []secretAnswer{{"key-1", true, nil}, {"key-2", true, nil}}, func(t *testing.T, f *fakeSource, s *Secret, _ *testutil.Logs) {
		s.Start(t.Context())
		f.push("1")
		f.push("1")
		if n := f.resolves(); n != 1 {
			t.Errorf("%d resolves for one version, want 1", n)
		}
		f.push("2")
		wantState(t, s, email.KeyPresent, "key-2")
		s.Stop()
		f.push("3")
		if n := f.resolves(); n != 2 {
			t.Errorf("%d resolves after Stop, want 2", n)
		}
	})
}

// Updates during a resolve cause exactly one more, whose answer is final.
func TestSecretUpdateDuringAResolve(t *testing.T) {
	inBubble(t, "1", []secretAnswer{{"key-1", true, nil}, {"key-2", true, nil}, {"wrong", true, nil}}, func(t *testing.T, f *fakeSource, s *Secret, _ *testutil.Logs) {
		f.gate = make(chan struct{})
		go s.Start(t.Context())
		synctest.Wait()
		f.push("2")
		f.push("2")
		f.gate <- struct{}{}
		synctest.Wait()
		f.gate <- struct{}{}
		synctest.Wait()
		if n := f.resolves(); n != 2 {
			t.Errorf("%d resolves, want 2", n)
		}
		wantState(t, s, email.KeyPresent, "key-2")
	})
}

// The follow-up resolve can fail at the version that already resolved: the next update must still retry.
func TestSecretRetriesAFailureAtAResolvedVersion(t *testing.T) {
	inBubble(t, "1", []secretAnswer{{"key-1", true, nil}, {err: unavailable}, {"key-2", true, nil}}, func(t *testing.T, f *fakeSource, s *Secret, _ *testutil.Logs) {
		f.gate = make(chan struct{})
		go s.Start(t.Context())
		synctest.Wait()
		f.push("1")
		f.gate <- struct{}{}
		synctest.Wait()
		f.gate <- struct{}{}
		synctest.Wait()
		wantState(t, s, email.KeyPresent, "key-1")
		f.push("1")
		synctest.Wait()
		if n := f.resolves(); n != 3 {
			t.Fatalf("%d resolves, want a third after the failure", n)
		}
		f.gate <- struct{}{}
		synctest.Wait()
		wantState(t, s, email.KeyPresent, "key-2")
	})
}

// Whatever the interleaving, the last pushed version is always resolved: an update that lands while a
// resolve is ending must not be lost. Run with -race.
func TestSecretNeverLosesAnUpdate(t *testing.T) {
	testutil.CaptureLogs(t)
	for range 300 {
		synctest.Test(t, func(t *testing.T) {
			f := &fakeSource{version: "0", answers: []secretAnswer{{"k", true, nil}}}
			s := NewSecret(f)
			s.Start(t.Context())
			var wg sync.WaitGroup
			for i := range 8 {
				wg.Go(func() {
					v := strings.Repeat("x", i+1)
					f.mu.Lock()
					if len(v) > len(f.version) || f.version == "0" {
						f.version = v
					}
					f.mu.Unlock()
					f.hook("notify", f.Version())
				})
			}
			wg.Wait()
			synctest.Wait()
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.running || s.dirty || s.resolvedVersion != f.Version() {
				t.Errorf("settled at version %q with running=%v dirty=%v, want %q", s.resolvedVersion, s.running, s.dirty, f.Version())
			}
		})
	}
}
