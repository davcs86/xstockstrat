package feed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/xstockstrat/config/internal/value"
)

// job is one unit of ordered work. done runs after it, still in order.
type job struct {
	run  func(ctx context.Context) error
	done func(err error)
}

// enqueue appends work to the one ordered queue, so that an older reload can never overwrite a newer
// one. The caller holds mu.
func (f *Feed) enqueue(j job) {
	f.jobs = append(f.jobs, j)
	f.queued++
	select {
	case f.work <- struct{}{}:
	default:
	}
}

func (f *Feed) runJobs() {
	for {
		var next job
		var ok bool
		f.critical(func(*after) {
			if ok = len(f.jobs) > 0; ok {
				next, f.jobs = f.jobs[0], f.jobs[1:]
				f.headStartedAt = time.Now()
			}
		})
		if !ok {
			select {
			case <-f.work:
				continue
			case <-f.ctx.Done():
				return
			}
		}
		err := contain(func() error { return next.run(f.ctx) })
		f.critical(func(*after) {
			f.headStartedAt = time.Time{}
			// Only an empty queue ends a stall: the next head may be just as stuck.
			if f.queued--; f.queued == 0 {
				f.stalled = false
			}
		})
		next.done(err)
		if f.ctx.Err() != nil {
			return
		}
	}
}

func panicText(r any) string { return fmt.Sprint("panic: ", r) }

func contain(run func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(panicText(r))
		}
	}()
	return run()
}

// changed handles one config_changed notification; the caller holds mu.
func (f *Feed) changed(p pair) {
	f.enqueue(job{
		run: func(ctx context.Context) error {
			rows, err := f.source.Namespace(ctx, p.namespace, p.environment)
			if err != nil {
				return err
			}
			ns := value.Build(p.namespace, p.environment, rows)
			f.broadcast(ctx, true, func(later *after) []pair {
				f.snapshots[p] = ns
				later.add(markReloaded)
				return []pair{p}
			})
			return nil
		},
		done: func(err error) {
			if err != nil {
				slog.Error("config_changed handling failed", "namespace", p.namespace, "env", p.environment, "error", err.Error())
			}
		},
	})
}

// loadAll reads every global row and returns the step that installs them. A namespace that has no
// rows left keeps its last snapshot: installing merges.
func (f *Feed) loadAll(ctx context.Context) (install func(later *after), err error) {
	rows, err := f.source.Globals(ctx)
	if err != nil {
		return nil, err
	}
	grouped := map[pair][]value.Row{}
	for _, row := range rows {
		p := pair{row.Namespace, row.Environment}
		grouped[p] = append(grouped[p], row)
	}
	built := make([]*value.Namespace, 0, len(grouped))
	pairs := make([]pair, 0, len(grouped))
	for p, rows := range grouped {
		pairs = append(pairs, p)
		built = append(built, value.Build(p.namespace, p.environment, rows))
	}
	return func(later *after) {
		for i, p := range pairs {
			f.snapshots[p] = built[i]
		}
		later.add(markReloaded)
	}, nil
}

// load is the boot reload: there is nobody to tell yet, or they read their snapshot themselves.
func (f *Feed) load(ctx context.Context) error {
	install, err := f.loadAll(ctx)
	if err != nil {
		return err
	}
	f.critical(install)
	return nil
}

// resync reloads everything and sends it to everyone, changed or not: notifications may have been
// missed while there was no listener.
func (f *Feed) resync(ctx context.Context) error {
	install, err := f.loadAll(ctx)
	if err != nil {
		return err
	}
	f.broadcast(ctx, false, func(later *after) []pair {
		install(later)
		pairs, _ := f.subscribed()
		return pairs
	})
	return nil
}

// backstop reloads everything in case a notification was lost, and tells only who is affected. A
// per-user change shows in no global version, so a pair with per-user subscribers is always visited.
func (f *Feed) backstop() {
	f.critical(func(*after) {
		f.enqueue(job{
			run: func(ctx context.Context) error {
				install, err := f.loadAll(ctx)
				if err != nil {
					return err
				}
				f.broadcast(ctx, true, func(later *after) []pair {
					pairs, perUser := f.subscribed()
					before := make([]string, len(pairs))
					for i, p := range pairs {
						before[i] = f.versionOf(p)
					}
					install(later)
					var affected []pair
					for i, p := range pairs {
						if perUser[p] || before[i] != f.versionOf(p) {
							affected = append(affected, p)
						}
					}
					return affected
				})
				return nil
			},
			done: func(err error) {
				if err != nil {
					slog.Error("config backstop reload failed", "error", err.Error())
				}
			},
		})
	})
}

// versionOf is "" for a pair that was never loaded; the caller holds mu.
func (f *Feed) versionOf(p pair) string {
	if ns, ok := f.snapshots[p]; ok {
		return ns.Version()
	}
	return ""
}

// subscribed lists the pairs with subscribers, in subscription order; the caller holds mu.
func (f *Feed) subscribed() (pairs []pair, perUser map[pair]bool) {
	perUser = map[pair]bool{}
	for _, sub := range f.subs {
		if _, seen := perUser[sub.pair]; !seen {
			pairs = append(pairs, sub.pair)
		}
		perUser[sub.pair] = perUser[sub.pair] || sub.userID != ""
	}
	return pairs, perUser
}

// broadcast sends the current values of the pairs begin returns to their subscribers. begin runs in
// the same critical section as the first deliveries, and the lock is released only for a per-user
// read. The pairs are fixed by then; subscribers are visited live, one added meanwhile included.
func (f *Feed) broadcast(ctx context.Context, skipUnchanged bool, begin func(later *after) []pair) {
	var (
		pairs  []pair
		cursor uint64
		count  int
		resume = func(later *after) { pairs = begin(later) }
	)
	deliver := func(sub *subscriber, ns *value.Namespace) {
		if skipUnchanged && sub.last != nil && sub.last.Version() == ns.Version() {
			return
		}
		sub.push(ns, delta)
		count++
	}
	for {
		var reader *subscriber
		var base *value.Namespace
		f.critical(func(later *after) {
			resume(later)
			for ; len(pairs) > 0; pairs, cursor, count = pairs[1:], 0, 0 {
				p := pairs[0]
				for sub := f.nextAfter(cursor); sub != nil; sub = f.nextAfter(cursor) {
					cursor = sub.seq
					switch {
					case sub.pair != p:
					case sub.pending:
						sub.missed = true
					case sub.userID != "":
						reader, base = sub, f.current(p)
						return
					default:
						deliver(sub, f.current(p))
					}
				}
				sent := count
				later.add(func() {
					slog.InfoContext(ctx, "Broadcast config update", "namespace", p.namespace, "env", p.environment, "subscribers", sent)
				})
			}
		})
		if reader == nil {
			return
		}
		rows, err := f.source.User(ctx, reader.pair.namespace, reader.pair.environment, reader.userID)
		var ns *value.Namespace
		if err == nil {
			ns = base.Overlay(reader.userID, rows)
		}
		resume = func(later *after) {
			switch {
			case err != nil:
				f.fail(reader, err, later)
			case f.registered(reader):
				deliver(reader, ns)
			}
		}
	}
}
