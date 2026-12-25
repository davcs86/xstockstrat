package feed

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

var quiet = Options{DisableTick: true}

func bubble(t *testing.T, run func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, run)
}

func TestAChangeReachesSubscribersAsAFullDelta(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, testdata.LimitRows()...)
		c := r.watch("")
		r.set(limit(7), testdata.Row("feature.on", "bool", "true"))
		r.changed()
		c.want("S:5 D:7")
		msgs := c.messages()
		if len(msgs[1].GetValues()) != 2 || msgs[0].GetVersion() == msgs[1].GetVersion() {
			t.Errorf("the DELTA must carry the full namespace and a new version: %v", msgs[1])
		}
		if lines := r.wantLogs("Broadcast config update", 1); lines[0]["subscribers"] != 1.0 || lines[0]["namespace"] != acme || lines[0]["env"] != "staging" {
			t.Errorf("broadcast log = %v", lines[0])
		}
	})
}

func TestAnUnchangedNamespaceIsNotSentAgain(t *testing.T) { // AC-8
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c, own := r.watch(""), r.watch("u-7")
		r.changed()
		r.changed()
		c.want("S:5")
		own.want("S:5")
		r.set(limit(6))
		r.changed()
		c.want("S:5 D:6")
		own.want("S:5 D:6")
	})
}

func TestOtherScopesAreLeftAlone(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c := r.watch("")
		r.set(testdata.Row("limits.max", "int", "9", func(row *value.Row) { row.Environment = value.Production }))
		r.notify(`{"namespace":"acme","environment":"production"}`)
		r.notify(`{"namespace":"other"}`)
		c.want("S:5")
	})
}

func TestAChangeDuringTheSnapshotReadIsCaughtUpOnce(t *testing.T) { // AC-6
	for name, changes := range map[string]int{"one change": 1, "three changes": 3} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T) {
				r := started(t, quiet, limit(5))
				release := r.hold("user")
				own := r.watch("u-7")
				other := r.watch("")
				for i := range changes {
					r.set(limit(6 + i))
					r.changed()
				}
				own.want("")
				release(nil)
				last := 5 + changes
				want := map[int]string{1: "S:5 D:6", 3: "S:5 D:8"}[changes]
				own.want(want)
				if got := other.messages(); int(got[len(got)-1].GetValues()["limits.max"].GetIntVal()) != last || len(got) != 1+changes {
					t.Errorf("the global subscriber got %s", other.trail())
				}
			})
		})
	}
}

// A global subscriber's snapshot needs no read, so a broadcast can never find it pending.
func TestAGlobalSubscriberNeverCatchesUp(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		for range 50 {
			r.open("", "", nil)
			go r.feed.critical(func(*after) { r.feed.changed(acmePair) })
		}
		synctest.Wait()
		c := r.watch("")
		c.want("S:5")
		for _, sub := range r.feed.subs {
			if sub.pending || sub.missed {
				t.Error("a global subscriber was left pending")
			}
		}
	})
}

func TestPerUserValues(t *testing.T) { // AC-5
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		r.setUser("u-7", limit(70))
		r.setUser("u-8", limit(80))
		seven, eight := r.watch("u-7"), r.watch("u-8")
		seven.want("S:70")
		eight.want("S:80")
		r.setUser("u-7", limit(71))
		r.changed()
		seven.want("S:70 D:71")
		eight.want("S:80")
	})
}

func TestTheLastPayloadIsSentAgainEveryTick(t *testing.T) { // AC-7
	bubble(t, func(t *testing.T) {
		r := started(t, Options{}, limit(5))
		c := r.watch("")
		logged := len(r.logs.lines(t, ""))
		r.after(10 * time.Second)
		c.want("S:5 D:5")
		if len(r.logs.lines(t, "")) != logged { // the OTLP log bridge exports every level
			t.Error("a re-send wrote a log line")
		}
		msgs := c.messages()
		if msgs[0].GetVersion() != msgs[1].GetVersion() || !slices.Equal(msgs[0].GetChangedKeys(), msgs[1].GetChangedKeys()) {
			t.Errorf("the re-sent message differs: %v", msgs[1])
		}
		again := proto.CloneOf(msgs[1])
		again.UpdateType = snapshot
		if !proto.Equal(msgs[0], again) {
			t.Errorf("only update_type may differ: %v", msgs[1])
		}
		r.after(20 * time.Second)
		c.want("S:5 D:5 D:5 D:5")
		if n := r.countEvents("namespace acme staging"); n != 0 {
			t.Errorf("a re-send read the database %d times", n)
		}
	})
}

func TestATickDuringAPerUserReadSendsTheOldPayloadFirst(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, Options{}, limit(5))
		own := r.watch("u-7")
		time.Sleep(9 * time.Second)
		r.set(limit(6))
		release := r.hold("user")
		r.changed()
		r.after(2 * time.Second)
		own.want("S:5 D:5")
		release(nil)
		own.want("S:5 D:5 D:6")
		r.after(9 * time.Second)
		own.want("S:5 D:5 D:6 D:6")
	})
}

func TestSubscribersOfOneInstantBothGetASnapshot(t *testing.T) { // AC-24
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		a, b := r.open("", "", nil), r.open("", "", nil)
		synctest.Wait()
		a.want("S:5")
		b.want("S:5")
	})
}

func TestAFailedReadEndsTheStreamOnce(t *testing.T) { // AC-24
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		r.failing("user", errBoom)
		c := r.watchAs("u-7", "trace-1")
		ended, err := c.result()
		var end *EndError
		if !ended || !errors.As(err, &end) || !errors.Is(err, errBoom) || err.Error() != "Internal error: boom" {
			t.Fatalf("Watch returned %v, %v", ended, err)
		}
		c.want("")

		terminated := r.wantLogs("WatchConfig subscriber terminated", 1)[0]
		if terminated["level"] != "ERROR" || terminated["error"] != "boom" || terminated["clientId"] != "c1" || terminated["traceId"] != "trace-1" ||
			terminated["subId"] != "acme:staging:u-7:c1:1" {
			t.Errorf("terminated log = %v", terminated)
		}
		if warn := r.wantLogs("WatchConfig subscriber error", 1)[0]; warn["level"] != "WARN" || warn["error"] != "Internal error: boom" {
			t.Errorf("error log = %v", warn)
		}
		r.wantLogs("Subscriber disconnected", 0)
		if m := r.metrics(); m["config.watch.terminated/server_error"] != 1 || m["config.watch.terminated/client_error"] != 1 {
			t.Errorf("metrics = %v", m)
		}
	})
}

func TestAFailedBroadcastEndsOnlyThatSubscriber(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		own, other := r.watch("u-7"), r.watch("")
		r.failing("user", errBoom)
		r.set(limit(6))
		r.changed()
		if ended, err := own.result(); !ended || err.Error() != "Internal error: boom" {
			t.Errorf("Watch returned %v, %v", ended, err)
		}
		own.want("S:5")
		other.want("S:5 D:6")
		r.changed()
		r.wantLogs("WatchConfig subscriber terminated", 1)
		r.wantLogs("config_changed handling failed", 0)
	})
}

func TestADisconnectIsNotAnError(t *testing.T) {
	for name, tc := range map[string]struct {
		userID string
		act    func(r *rig, c *client)
	}{
		"idle":     {"", func(_ *rig, c *client) { c.leave() }},
		"per user": {"u-7", func(_ *rig, c *client) { c.leave() }},
		"send fails while the client seems connected": {"", func(r *rig, c *client) {
			c.mu.Lock()
			c.sendErr = errors.New("transport is closing")
			c.mu.Unlock()
			r.set(limit(6))
			r.changed()
		}},
	} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T) {
				r := started(t, quiet, limit(5))
				c := r.watch(tc.userID)
				tc.act(r, c)
				if ended, err := c.result(); !ended || err == nil {
					t.Fatalf("Watch returned %v, %v", ended, err)
				}
				r.wantLogs("Subscriber disconnected", 1)
				r.wantLogs("WatchConfig subscriber terminated", 0)
				r.wantLogs("WatchConfig subscriber error", 0)
				for name := range r.metrics() {
					if strings.HasPrefix(name, "config.watch.terminated") {
						t.Errorf("%s was counted", name)
					}
				}
				if len(r.feed.subs) != 0 {
					t.Error("the subscriber is still registered")
				}
			})
		})
	}
}

func TestLeavingDuringTheSnapshotReadIsSilent(t *testing.T) {
	for name, outcome := range map[string]error{"the read succeeds": nil, "the read fails": errBoom} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T) {
				r := started(t, quiet, limit(5))
				release := r.hold("user")
				c := r.watch("u-7")
				c.leave()
				release(outcome)
				if ended, err := c.result(); !ended || !errors.Is(err, context.Canceled) {
					t.Errorf("Watch returned %v, %v", ended, err)
				}
				c.want("")
				r.wantLogs("Subscriber disconnected", 1)
				r.wantLogs("WatchConfig subscriber terminated", 0)
			})
		})
	}
}

func TestLeavingDuringABroadcastReadIsSilent(t *testing.T) {
	for name, outcome := range map[string]error{"the read succeeds": nil, "the read fails": errBoom} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T) {
				r := started(t, quiet, limit(5))
				c, other := r.watch("u-7"), r.watch("")
				r.set(limit(6))
				release := r.hold("user")
				r.changed()
				c.leave()
				release(outcome)
				c.want("S:5")
				other.want("S:5 D:6")
				r.wantLogs("Subscriber disconnected", 1)
				r.wantLogs("WatchConfig subscriber terminated", 0)
				if line := r.wantLogs("Broadcast config update", 1)[0]; line["subscribers"] != 1.0 {
					t.Errorf("broadcast log = %v, want only the remaining subscriber counted", line)
				}
			})
		})
	}
}

func TestAnUnserializableRowEndsTheStreamAfterWhatWasQueued(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c := r.watch("")
		stuck := make(chan struct{})
		c.mu.Lock()
		c.stuck = stuck
		c.mu.Unlock()
		r.set(limit(6))
		r.changed()
		r.set(testdata.Row("limits.max", "int", "abc"))
		r.changed()
		c.unstick()
		synctest.Wait()
		c.want("S:5 D:6")
		if ended, err := c.result(); !ended || !errors.Is(err, value.ErrUnserializable) {
			t.Errorf("Watch returned %v, %v", ended, err)
		}
		r.wantLogs("Subscriber disconnected", 1)
		r.wantLogs("WatchConfig subscriber terminated", 0)
	})
}

func TestAStuckReaderDelaysNobodyAndMissesNothing(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(0))
		slow := r.open("", "", make(chan struct{}))
		fast := r.watch("")
		for i := range 30 {
			r.set(limit(i + 1))
			r.changed()
		}
		if got := len(fast.messages()); got != 31 {
			t.Errorf("the reading subscriber got %d messages, want 31", got)
		}
		slow.want("")
		slow.unstick()
		synctest.Wait()
		if slow.trail() != fast.trail() {
			t.Errorf("the slow reader got %s", slow.trail())
		}
	})
}

func TestResendsPauseForABackloggedSubscriber(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, Options{}, limit(0))
		slow := r.open("", "", make(chan struct{}))
		synctest.Wait()
		queued := func() (n int) {
			r.feed.critical(func(*after) { n = len(r.feed.subs[0].out) })
			return n
		}
		r.after(150*time.Second + time.Millisecond)
		if n := queued(); n != 15 {
			t.Fatalf("%d re-sends are queued after 15 ticks, want 15", n)
		}
		r.after(60 * time.Second)
		if n := queued(); n != pauseAt {
			t.Errorf("%d messages are queued, want the re-sends to stop at %d", n, pauseAt)
		}
		r.set(limit(1))
		r.changed()
		if n := queued(); n != pauseAt+1 {
			t.Errorf("a change must still be queued: %d messages", n)
		}
		slow.unstick()
		synctest.Wait()
		before := len(slow.messages())
		r.after(10 * time.Second)
		if n := len(slow.messages()); n != before+1 {
			t.Errorf("re-sends did not resume: %d new messages", n-before)
		}
	})
}

func TestASubscriberAddedDuringABroadcastIsVisited(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		r.watch("u-7")
		r.set(limit(6))
		release := r.hold("user")
		r.changed()
		late := r.watch("") // registers while the broadcast reads u-7's rows, already at version 6
		late.want("S:6")
		r.set(limit(7))
		release(nil)
		late.want("S:6")
		r.changed()
		late.want("S:6 D:7")
	})
}

func TestResolve(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		r.setUser("u-7", limit(70))
		get := func(namespace, userID string) int64 {
			ns, err := r.feed.Resolve(t.Context(), namespace, value.Staging, userID)
			if err != nil {
				t.Fatal(err)
			}
			msg, err := ns.Current()
			if err != nil {
				t.Fatal(err)
			}
			if msg.GetNamespace() != namespace {
				t.Errorf("namespace %q", msg.GetNamespace())
			}
			return msg.GetValues()["limits.max"].GetIntVal()
		}
		if got := []int64{get(acme, ""), get(acme, "u-7"), get(acme, "u-9"), get("unknown", "")}; !slices.Equal(got, []int64{5, 70, 5, 0}) {
			t.Errorf("limits.max = %v", got)
		}
		r.failing("user", errBoom)
		if _, err := r.feed.Resolve(t.Context(), acme, value.Staging, "u-7"); !errors.Is(err, errBoom) {
			t.Errorf("err = %v", err)
		}
	})
}
