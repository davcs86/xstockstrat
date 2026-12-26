package feed

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

func TestAWedgedQueueStopsTheResends(t *testing.T) { // AC-26
	bubble(t, func(t *testing.T) {
		r := started(t, Options{}, limit(5))
		c := r.watch("")
		time.Sleep(5 * time.Second)
		release := r.hold("namespace")
		r.changed()
		hold2 := r.hold("globals") // the next job, queued behind the wedged one, gets stuck too
		r.feed.backstop()
		r.after(30 * time.Second) // 35 s: ticks at 10, 20, 30; the head is 30 s old at 35
		c.want("S:5 D:5 D:5 D:5")
		r.wantLogs("config serial chain stalled", 0)
		r.after(30 * time.Second)
		c.want("S:5 D:5 D:5 D:5")
		line := r.wantLogs("config serial chain stalled", 1)[0]
		if line["level"] != "ERROR" || line["queued"] != 2.0 || line["headAgeMs"] != 35000.0 {
			t.Errorf("stall log = %v", line)
		}

		release(nil)
		r.after(20 * time.Second)
		c.want("S:5 D:5 D:5 D:5") // the head finished, the queue has not
		hold2(nil)
		r.after(10 * time.Second)
		c.want("S:5 D:5 D:5 D:5 D:5")
		r.wantLogs("config serial chain stalled", 1)
	})
}

func TestAFailedReloadIsLoggedAndTheNextOneRuns(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c := r.watch("")
		r.set(limit(6))
		r.failing("namespace", errBoom)
		r.changed()
		c.want("S:5")
		if line := r.wantLogs("config_changed handling failed", 1)[0]; line["namespace"] != acme || line["env"] != "staging" || line["error"] != "boom" {
			t.Errorf("log = %v", line)
		}
		r.hook("namespace", nil)
		r.changed()
		c.want("S:5 D:6")
	})
}

func TestAPanicInAJobOrATickIsContained(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, Options{}, limit(5))
		r.hook("namespace", func() error { panic("kaboom") })
		r.changed()
		if line := r.wantLogs("config_changed handling failed", 1)[0]; line["error"] != "panic: kaboom" {
			t.Errorf("log = %v", line)
		}
		r.hook("namespace", nil)

		// A nil snapshot makes both the broadcast and the re-send panic while they hold the lock.
		c := r.watch("")
		r.feed.critical(func(*after) { r.feed.subs = append(r.feed.subs, nil) })
		r.set(limit(6))
		r.changed()
		r.wantLogs("config_changed handling failed", 2)
		r.after(10 * time.Second)
		r.wantLogs("config liveness tick failed", 1)
		r.feed.critical(func(*after) { r.feed.subs = r.feed.subs[:1] })

		r.set(limit(7))
		r.changed()
		late := r.watch("")
		late.want("S:7")
		if msgs := c.messages(); msgs[len(msgs)-1].GetValues()["limits.max"].GetIntVal() != 7 {
			t.Errorf("the first subscriber got %s", c.trail())
		}
	})
}

func TestAnEmptiedNamespace(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5), testdata.Row("k", "int", "1", func(row *value.Row) { row.Namespace = "other" }))
		c := r.watch("")
		r.clear(acmePair)
		r.feed.backstop()
		r.after(0)
		c.want("S:5")
		r.watch("").want("S:5") // a full reload keeps the last snapshot of a namespace without rows

		r.changed()
		c.want("S:5 D:0")
		if msgs := c.messages(); len(msgs[1].GetValues()) != 0 {
			t.Errorf("a notification empties the namespace: %v", msgs[1])
		}
	})
}

func TestBackstop(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c, own := r.watch(""), r.watch("u-7")
		r.setUser("u-7", limit(70)) // no notification for either change
		r.after(300 * time.Second)
		c.want("S:5")
		own.want("S:5 D:70")
		r.set(limit(6))
		r.after(300 * time.Second)
		c.want("S:5 D:6")
		own.want("S:5 D:70")

		r.failing("globals", errBoom)
		r.after(300 * time.Second)
		if line := r.wantLogs("config backstop reload failed", 1)[0]; line["error"] != "boom" {
			t.Errorf("log = %v", line)
		}
	})
}

// Reloads are ordered: the change notified last is what stays.
func TestReloadsRunInOrder(t *testing.T) {
	bubble(t, func(t *testing.T) {
		r := started(t, quiet, limit(5))
		c := r.watch("")
		release := r.hold("globals")
		r.feed.backstop()
		synctest.Wait()
		r.set(limit(6))
		r.changed()
		if n := r.countEvents("namespace acme staging"); n != 0 {
			t.Fatal("the notification's reload overtook the running one")
		}
		release(nil)
		c.want("S:5 D:6")
	})
}
