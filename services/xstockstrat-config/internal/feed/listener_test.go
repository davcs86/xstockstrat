package feed

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

const lostLine = "config LISTEN connection lost"

func TestBootListensBeforeItLoads(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		if want := []string{"acquire", "LISTEN config_changed", "LISTEN config_heartbeat", "globals"}; !slices.Equal(r.eventLog(), want) {
			t.Errorf("boot did %q, want %q", r.eventLog(), want)
		}
		if line := r.wantLogs("Config service initialised, listening for config_changed notifications", 1)[0]; line["reconnected"] != false {
			t.Errorf("log = %v", line)
		}
		m := r.metrics()
		if m["config.listener_up"] != 1 || m["config.listener_reconnects"] != 0 || m["config.last_reload_timestamp"] != float64(time.Now().Unix()) {
			t.Errorf("metrics = %v", m)
		}
	})
}

func TestStartFails(t *testing.T) {
	for _, step := range []string{"acquire", "listen", "globals"} {
		t.Run(step, func(t *testing.T) {
			bubble(t, func(t *testing.T) {
				r := newRig(t, quiet, limit(5))
				r.failing(step, errBoom)
				if err := r.feed.Start(t.Context()); !errors.Is(err, errBoom) {
					t.Errorf("Start returned %v", err)
				}
				r.hook(step, nil)
				r.after(time.Minute)
				if r.countEvents("acquire") != 1 {
					t.Error("a failed boot must not retry in the background")
				}
			})
		})
	}
}

// The boot load runs on another connection, so it can succeed after its listener is gone.
func TestAListenerLostDuringTheBootLoadIsReplaced(t *testing.T) { // feature 410 AC-1
	lose := func(t *testing.T) (r *rig, release func(error), done chan error) {
		r = newRig(t, quiet, limit(5))
		release, done = r.hold("globals"), make(chan error, 1)
		go func() { done <- r.feed.Start(t.Context()) }()
		synctest.Wait()
		r.conn(0).lose(errTerminated)
		return r, release, done
	}
	replaced := func(r *rig, c *client, trail string) {
		r.t.Helper()
		c.want(trail + " D:5")
		r.set(limit(6))
		r.changed()
		c.want(trail + " D:5 D:6")
		r.wantLogs(lostLine, 1)
		if m := r.metrics(); r.acquired() != 2 || m["config.listener_up"] != 1 || m["config.listener_reconnects"] != 1 {
			r.t.Errorf("%d connections, metrics %v", r.acquired(), m)
		}
	}
	t.Run("the load ends before the backoff", func(t *testing.T) {
		bubble(t, func(t *testing.T) {
			r, release, done := lose(t)
			release(nil)
			if err := <-done; err != nil {
				t.Fatalf("Start returned %v", err)
			}
			c := r.watch("")
			c.want("S:5")
			r.after(time.Second)
			replaced(r, c, "S:5")
		})
	})
	t.Run("the load outlasts the backoff", func(t *testing.T) {
		bubble(t, func(t *testing.T) {
			r, release, done := lose(t)
			r.after(5 * time.Second)
			if r.acquired() != 2 {
				t.Errorf("%d connections while the boot load runs, want 2", r.acquired())
			}
			release(nil)
			if err := <-done; err != nil {
				t.Fatalf("Start returned %v", err)
			}
			c := r.watch("")
			c.want("S:5")
			r.set(limit(6))
			r.changed()
			c.want("S:5 D:6")
			if m := r.metrics(); m["config.listener_up"] != 1 || m["config.listener_reconnects"] != 1 {
				t.Errorf("metrics = %v", m)
			}
		})
	})
	t.Run("a retry that fails does not fail the boot", func(t *testing.T) {
		bubble(t, func(t *testing.T) {
			r, release, done := lose(t)
			r.failing("acquire", errBoom)
			r.after(5 * time.Second) // retries after 1 s and 2 s more
			if n := r.countEvents("acquire"); n != 3 {
				t.Errorf("%d attempts, want 3", n)
			}
			r.hook("acquire", nil)
			release(nil)
			if err := <-done; err != nil {
				t.Fatalf("Start returned %v", err)
			}
			c := r.watch("")
			r.after(4 * time.Second)
			replaced(r, c, "S:5")
		})
	})
	t.Run("a load that fails still fails the boot", func(t *testing.T) {
		bubble(t, func(t *testing.T) {
			r, release, done := lose(t)
			release(errBoom)
			if err := <-done; !errors.Is(err, errBoom) {
				t.Errorf("Start returned %v", err)
			}
			r.after(time.Minute)
			if r.countEvents("acquire") != 1 {
				t.Error("a failed boot must not retry in the background")
			}
		})
	})
}

func TestALostListenerReconnectsAndResyncsEveryone(t *testing.T) { // AC-9
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c, own := r.watch(""), r.watch("u-7")
		r.conn(0).lose(errTerminated)
		if line := r.wantLogs(lostLine, 1)[0]; line["level"] != "ERROR" || line["error"] != errTerminated.Error() {
			t.Errorf("log = %v", line)
		}
		if m := r.metrics(); m["config.listener_up"] != 0 {
			t.Errorf("listener_up = %v while disconnected", m["config.listener_up"])
		}
		if !r.conn(0).isClosed() {
			t.Error("the lost connection was not closed")
		}
		r.after(999 * time.Millisecond)
		if r.acquired() != 1 {
			t.Error("reconnected before the backoff ended")
		}
		r.after(time.Millisecond)
		c.want("S:5 D:5")
		own.want("S:5 D:5")
		if msgs := c.messages(); msgs[0].GetVersion() != msgs[1].GetVersion() {
			t.Error("nothing changed, yet the version did")
		}
		if m := r.metrics(); m["config.listener_up"] != 1 || m["config.listener_reconnects"] != 1 || m["config.last_reload_timestamp"] != float64(time.Now().Unix()) {
			t.Errorf("metrics = %v", m)
		}
		r.set(limit(6))
		r.changed()
		c.want("S:5 D:5 D:6")
	})
}

func TestAChangeMadeWhileNobodyListenedIsResynced(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c := r.watch("")
		r.conn(0).lose(errTerminated)
		r.set(limit(6))
		r.after(time.Second)
		c.want("S:5 D:6")
	})
}

// acquireTimes runs until n acquires happened and returns the gaps between them.
func acquireTimes(r *rig, n int, limit time.Duration) (gaps []time.Duration) {
	seen, last := r.countEvents("acquire"), time.Now()
	for range int(limit / (500 * time.Millisecond)) {
		r.after(500 * time.Millisecond)
		if now := r.countEvents("acquire"); now > seen {
			gaps, seen, last = append(gaps, time.Since(last)), now, time.Now()
		}
		if len(gaps) == n {
			break
		}
	}
	return gaps
}

func TestBackoffDoublesToItsCapAndResetsAfterAResync(t *testing.T) {
	for name, step := range map[string]string{"no connection": "acquire", "LISTEN fails": "listen", "the reload fails": "globals"} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T) {
				r := started(t, quiet, limit(5))
				c := r.watch("")
				r.failing(step, errBoom)
				r.conn(0).lose(errTerminated)
				const s = time.Second
				if got, want := acquireTimes(r, 7, 200*s), []time.Duration{s, 2 * s, 4 * s, 8 * s, 16 * s, 30 * s, 30 * s}; !slices.Equal(got, want) {
					t.Errorf("reconnect delays %v, want %v", got, want)
				}
				// A missing connection is not a lost one: only the first loss was logged then.
				lost := 1
				if step != "acquire" {
					lost = 8
				}
				r.wantLogs(lostLine, lost)

				r.hook(step, nil)
				r.after(30 * s)
				c.want("S:5 D:5")
				for i := range r.acquired() - 1 {
					if !r.conn(i).isClosed() {
						t.Errorf("connection %d of a failed attempt is still held", i)
					}
				}
				r.conn(r.acquired() - 1).lose(errTerminated)
				if got := acquireTimes(r, 1, 5*s); !slices.Equal(got, []time.Duration{s}) {
					t.Errorf("after a successful resync the delay is %v, want 1s", got)
				}
			})
		})
	}
}

func TestNotificationsAroundAResync(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		r.conn(0).lose(errTerminated)
		// Arrives between the two LISTENs of the new connection.
		var once bool
		r.hook("listen", func() error {
			if !once {
				once = true
				r.conn(1).notes <- &Notification{channelChanged, `{"namespace":"during-listen"}`}
			}
			return nil
		})
		release := r.hold("globals")
		r.after(time.Second)
		r.notify(`{"namespace":"during-resync"}`)
		release(nil)
		log := r.eventLog()
		want := []string{"LISTEN config_heartbeat", "namespace during-listen staging", "globals", "namespace during-resync staging"}
		if got := log[len(log)-4:]; !slices.Equal(got, want) {
			t.Errorf("order %q, want %q", got, want)
		}
	})
}

func TestAListenerLostDuringAResync(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c := r.watch("")
		r.conn(0).lose(errTerminated)
		release := r.hold("globals")
		r.after(time.Second)
		r.conn(1).lose(errTerminated)
		release(nil)
		c.want("S:5 D:5") // the resync itself succeeded
		if m := r.metrics(); m["config.listener_up"] != 0 || m["config.listener_reconnects"] != 0 {
			t.Errorf("metrics = %v", m)
		}
		r.after(2 * time.Second) // the reconnect armed at the loss keeps its 2 s delay
		if m := r.metrics(); r.acquired() != 3 || m["config.listener_up"] != 1 || m["config.listener_reconnects"] != 1 {
			t.Errorf("%d connections, metrics %v", r.acquired(), m)
		}
	})
}

func TestASilentListenerIsDropped(t *testing.T) { // AC-10
	bubble(t, func(t *testing.T) {
		r := newRig(t, Options{}, limit(5))
		r.mute = true
		if err := r.feed.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		conn := r.conn(0)
		// Another instance's beats, junk and foreign payloads prove nothing.
		for _, n := range []*Notification{
			{channelHeartbeat, "00000000-0000-4000-8000-000000000000:1"}, {channelHeartbeat, ""}, {channelHeartbeat, r.feed.instanceID},
			{channelChanged, "not json"}, {channelChanged, `{"key":"x"}`}, {channelChanged, ""}, {channelChanged, `{"marker":"relative_keys_v1"}`},
		} {
			r.after(4 * time.Second)
			conn.notes <- n
		}
		r.after(2*time.Second + time.Millisecond) // 30 s: not yet over the deadline
		r.wantLogs(lostLine, 0)
		r.mu.Lock()
		r.mute = false
		r.mu.Unlock()
		r.after(10 * time.Second)
		if line := r.wantLogs(lostLine, 1)[0]; line["error"] != "change feed heartbeat missed" {
			t.Errorf("log = %v", line)
		}
		if got := conn.beatCount(); got < 3 || got > 4 {
			t.Errorf("%d beats were sent on the silent connection", got)
		}
		for _, e := range r.eventLog() {
			if strings.HasPrefix(e, "namespace") {
				t.Errorf("junk caused a reload: %s", e)
			}
		}
		r.after(time.Second)
		if r.acquired() != 2 {
			t.Errorf("%d connections", r.acquired())
		}
	})
}

func TestAnEchoingListenerIsKept(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, Options{}, limit(5))
		r.after(10 * time.Minute)
		if r.acquired() != 1 {
			t.Errorf("%d connections", r.acquired())
		}
		r.wantLogs(lostLine, 0)
		if n := r.conn(0).beatCount(); n != 60 {
			t.Errorf("%d beats in 10 minutes, want 60", n)
		}
	})
}

func TestAHeartbeatThatCannotBeSent(t *testing.T) {
	t.Run("refused by the server", func(t *testing.T) {
		bubble(t, func(t *testing.T) {
			r := started(t, Options{}, limit(5))
			conn := r.conn(0)
			conn.mu.Lock()
			conn.notifyErr = errBoom
			conn.mu.Unlock()
			r.after(10 * time.Second)
			if line := r.wantLogs("config heartbeat send failed", 1)[0]; line["level"] != "WARN" || line["error"] != "boom" {
				t.Errorf("log = %v", line)
			}
			r.set(limit(6))
			r.changed() // the connection is still served
			if n := r.countEvents("namespace acme staging"); n != 1 {
				t.Errorf("%d reloads", n)
			}
		})
	})
	t.Run("never answered", func(t *testing.T) {
		bubble(t, func(t *testing.T) {
			r := started(t, Options{}, limit(5))
			conn := r.conn(0)
			conn.mu.Lock()
			conn.notifyHold = true
			conn.mu.Unlock()
			r.after(24 * time.Second)
			r.wantLogs("config heartbeat send failed", 0)
			r.after(time.Second)
			r.wantLogs("config heartbeat send failed", 1)
			r.wantLogs(lostLine, 0)
			r.after(15 * time.Second)
			if line := r.wantLogs(lostLine, 1)[0]; line["error"] != "change feed heartbeat missed" {
				t.Errorf("log = %v", line)
			}
			r.after(time.Second)
			if r.acquired() != 2 || !conn.isClosed() {
				t.Errorf("%d connections, the stuck one closed: %v", r.acquired(), conn.isClosed())
			}
		})
	})
}

// A new subscriber between the reload and its broadcast would get its values twice.
func TestAResyncTellsANewSubscriberOnce(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		r.conn(0).lose(errTerminated)
		release := r.hold("globals")
		r.after(time.Second)
		early := r.watch("") // registered before the resync's snapshot is installed
		early.want("S:5")
		r.set(limit(6))
		release(nil)
		early.want("S:5 D:6")
		r.watch("").want("S:6")
	})
}

// The pairs of a resync are fixed once it has loaded: a scope first subscribed to while it still
// broadcasts already has the new values.
func TestAResyncDoesNotReachScopesSubscribedMeanwhile(t *testing.T) {
	bubble(t, func(t *testing.T) {
		production := func(row *value.Row) { row.Environment = value.Production }
		r := started(t, quiet, limit(5), testdata.Row("limits.max", "int", "50", production))
		r.watch("u-7")
		r.conn(0).lose(errTerminated)
		release := r.hold("user")
		r.after(time.Second)
		late := &client{t: t, cancel: func() {}}
		go func() {
			_ = r.feed.Watch(t.Context(), Request{Namespace: acme, Environment: value.Production}, late.send)
		}()
		synctest.Wait()
		release(nil)
		late.want("S:50")
	})
}

func TestStopIsQuiet(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, Options{}, limit(5))
		r.feed.Stop()
		r.wantLogs(lostLine, 0)
		if !r.conn(0).isClosed() || r.acquired() != 1 {
			t.Error("Stop must close the connection and not reconnect")
		}
	})
}
