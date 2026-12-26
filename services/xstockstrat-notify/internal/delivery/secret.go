package delivery

import (
	"context"
	"log/slog"
	"sync"

	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/jscompat"
)

// SecretSource is the part of the config watcher the key is resolved through.
type SecretSource interface {
	Version() string
	OnChange(fn func(namespace, version string))
	ResolveSecret(ctx context.Context, key string) (value string, found bool, err error)
}

// Secret tracks the commsgun app key. It re-resolves when the config version changes, and on any update
// after a failure: the config service re-sends its snapshot periodically, so an update alone is no change.
type Secret struct {
	source SecretSource

	mu              sync.Mutex
	kind            email.KeyKind
	value           string
	resolved        bool
	resolvedVersion string
	lastFailed      bool
	failures        int
	statusClass     string
	running         bool
	dirty           bool
	stopped         bool
}

func NewSecret(source SecretSource) *Secret {
	return &Secret{source: source, kind: email.KeyUnknown}
}

// Start resolves once before it returns. A failure is only recorded.
func (s *Secret) Start(ctx context.Context) {
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	s.source.OnChange(func(_, version string) { s.onUpdate(ctx, version) })
	s.run(ctx)
}

func (s *Secret) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
}

// State keeps the last resolved key through failures; KeyUnknown means no resolve has succeeded yet.
func (s *Secret) State() (kind email.KeyKind, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kind, s.value
}

// Failures counts the resolves that failed since the last success.
func (s *Secret) Failures() (count int, statusClass string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failures, s.statusClass
}

// onUpdate runs on the config stream's goroutine and must not wait.
func (s *Secret) onUpdate(ctx context.Context, version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.stopped:
	case s.running:
		// It may be a rotation that the resolve under way does not see.
		s.dirty = true
	case s.lastFailed || !s.resolved || version != s.resolvedVersion:
		s.running = true
		go s.run(ctx)
	}
}

func (s *Secret) run(ctx context.Context) {
	for {
		s.resolveOnce(ctx)
		s.mu.Lock()
		again := s.dirty && !s.stopped
		s.dirty = false
		s.running = again
		s.mu.Unlock()
		if !again {
			return
		}
	}
}

func (s *Secret) resolveOnce(ctx context.Context) {
	// Read before the call: a rotation that lands later still differs from it.
	version := s.source.Version()
	value, found, err := s.source.ResolveSecret(ctx, "commsgun.app_key")
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.lastFailed = true
		s.failures++
		s.statusClass = jscompat.GRPCStatusName(err)
		slog.WarnContext(ctx, "commsgun app key resolve failed", "status", s.statusClass, "failures", s.failures)
		return
	}
	usable := found && value != ""
	s.kind, s.value = email.KeyAbsent, ""
	if usable {
		s.kind, s.value = email.KeyPresent, value
	}
	s.resolved, s.resolvedVersion = true, version
	s.lastFailed, s.failures, s.statusClass = false, 0, ""
	slog.InfoContext(ctx, "commsgun app key resolved", "found", usable)
}
