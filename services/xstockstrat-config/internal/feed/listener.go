package feed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/xstockstrat/config/internal/telemetry"
)

const (
	channelChanged   = "config_changed"
	channelHeartbeat = "config_heartbeat"
)

var errHeartbeatMissed = errors.New("change feed heartbeat missed")

type Notification struct{ Channel, Payload string }

// Conn is the listening connection, used by one goroutine.
type Conn interface {
	Listen(ctx context.Context, channel string) error
	// Wait returns the next notification, or expired once until has passed. Notifications already
	// received come first, also when until has passed.
	Wait(ctx context.Context, until time.Time) (n *Notification, expired bool, err error)
	// Notify must use this connection: its echo is what proves the change feed alive.
	Notify(ctx context.Context, channel, payload string) error
	// Broken reports whether an error ended the connection.
	Broken() bool
	Close()
}

// Acquire takes a connection to listen on and holds it until Close.
type Acquire func(ctx context.Context) (Conn, error)

// session is one listening connection's life; only the current one counts. Guarded by Feed.mu.
type session struct {
	ctx        context.Context
	cancel     context.CancelFunc
	lastBeatAt time.Time
}

// runListener owns every connection. It reports the outcome of the first session's load on boot, and
// ends when no reconnect was scheduled.
func (f *Feed) runListener(boot chan<- error) {
	for {
		f.listen(boot)
		var at time.Time
		f.critical(func(*after) { at = f.reconnectAt })
		if at.IsZero() {
			return
		}
		select {
		case <-time.After(time.Until(at)):
			f.critical(func(*after) { f.reconnectAt = time.Time{} })
		case <-f.ctx.Done():
			return
		}
	}
}

// listen serves one session until it is dropped.
func (f *Feed) listen(boot chan<- error) {
	refuse := func(err error) { // a no-op after the first load has reported
		select {
		case boot <- err:
		default:
		}
	}
	conn, err := f.acquire(f.ctx)
	if err != nil {
		refuse(err)
		f.critical(func(*after) { f.schedule() })
		return
	}
	defer conn.Close()

	s := &session{lastBeatAt: time.Now()}
	s.ctx, s.cancel = context.WithCancel(f.ctx)
	defer s.cancel()
	f.critical(func(*after) { f.session = s })
	fail := func(err error) {
		f.critical(func(later *after) { f.drop(s, err, later) })
	}

	for _, channel := range []string{channelChanged, channelHeartbeat} {
		if err := f.listenTo(s, conn, channel); err != nil {
			refuse(err)
			fail(err)
			return
		}
	}
	// What arrived during LISTEN runs before the reload, what arrives from now on after it.
	for expired := false; !expired; {
		var n *Notification
		if n, expired, err = conn.Wait(s.ctx, time.Now()); err != nil {
			refuse(err)
			fail(err)
			return
		}
		f.receive(s, n)
	}
	f.critical(func(*after) { f.enqueue(f.reload(s, boot)) })

	nextBeat := time.Now().Add(tickInterval)
	for {
		n, expired, err := conn.Wait(s.ctx, nextBeat)
		if err != nil {
			fail(err)
			return
		}
		f.receive(s, n)
		if !expired {
			continue
		}
		nextBeat = time.Now().Add(tickInterval)
		if err := f.beat(s, conn); err != nil {
			if conn.Broken() {
				fail(err)
				return
			}
			slog.Warn("config heartbeat send failed", "error", err.Error())
		}
	}
}

func (f *Feed) listenTo(s *session, conn Conn, channel string) error {
	ctx, cancel := context.WithTimeout(s.ctx, statementLimit)
	defer cancel()
	return conn.Listen(ctx, channel)
}

// beat sends a heartbeat. An unanswered one is only reported after a while: the tick decides when the
// connection is dead.
func (f *Feed) beat(s *session, conn Conn) error {
	f.beats++
	overdue := time.AfterFunc(statementLimit, func() {
		slog.Warn("config heartbeat send failed", "error", "Query read timeout")
	})
	defer overdue.Stop()
	return conn.Notify(s.ctx, channelHeartbeat, fmt.Sprintf("%s:%d", f.instanceID, f.beats))
}

// receive takes a notification of s. Beats of other config instances share the channel and never count.
func (f *Feed) receive(s *session, n *Notification) {
	if n == nil {
		return
	}
	f.critical(func(*after) {
		if f.session != s {
			return
		}
		if n.Channel == channelHeartbeat {
			if strings.HasPrefix(n.Payload, f.instanceID+":") {
				s.lastBeatAt = time.Now()
			}
			return
		}
		if namespace, environment, ok := decodeNotification(n.Payload); ok {
			f.changed(pair{namespace, environment})
		}
	})
}

// reload is the load that follows every LISTEN. The first one only fills the cache; after that it is a
// resync. Its success counts even when the session was lost meanwhile.
func (f *Feed) reload(s *session, boot chan<- error) job {
	reconnected := false
	return job{
		run: func(ctx context.Context) error {
			f.critical(func(*after) { reconnected = f.connectedOnce })
			if reconnected {
				return f.resync(ctx)
			}
			return f.load(ctx)
		},
		done: func(err error) {
			f.critical(func(later *after) {
				if err != nil {
					f.drop(s, err, later)
					return
				}
				f.connectedOnce = true
				f.backoff = backoffInitial
				if f.session == s {
					later.add(func() {
						telemetry.SetListenerUp(true)
						if reconnected {
							telemetry.RecordListenerReconnect(context.Background())
						}
					})
				}
				later.add(func() {
					slog.Info("Config service initialised, listening for config_changed notifications", "reconnected", reconnected)
				})
			})
			if !reconnected {
				boot <- err
			}
		},
	}
}

// drop ends s if it is still the current session; the caller holds mu.
func (f *Feed) drop(s *session, err error, later *after) {
	if f.session != s {
		return
	}
	f.session = nil
	s.cancel()
	later.add(func() { telemetry.SetListenerUp(false) })
	if f.ctx.Err() != nil {
		return
	}
	later.add(func() { slog.Error("config LISTEN connection lost", "error", err.Error()) })
	f.schedule()
}

// schedule arms one reconnect; the caller holds mu. Before the first successful load it arms nothing:
// a connection lost during that load is never replaced, and only the backstop keeps the values fresh.
func (f *Feed) schedule() {
	if !f.connectedOnce || !f.reconnectAt.IsZero() {
		return
	}
	f.reconnectAt = time.Now().Add(f.backoff)
	f.backoff = min(f.backoff*2, backoffMax)
}
