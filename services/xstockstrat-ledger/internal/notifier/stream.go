package notifier

import (
	"context"

	"github.com/xstockstrat/ledger/internal/event"
)

// Replayer is the part of the event repository a stream replays from.
type Replayer interface {
	MaxSequence(ctx context.Context) (int64, error)
	ReplayBatch(ctx context.Context, streamKey, eventType string, after, bound int64, limit int) ([]event.Row, error)
}

// GapError ends a stream whose trimmed row could not be read; the client replays from its last row.
type GapError struct {
	NotFound bool
	Message  string
}

func (e *GapError) Error() string { return e.Message }

// A nil *GapError must become a nil error, not a non-nil interface holding it.
func endingError(gap *GapError) error {
	if gap == nil {
		return nil
	}
	return gap
}

// Stream returns nil when the listener connected anew and a *GapError when a trimmed row could not be
// read: either way the client replays from its last row. send never runs during a replay read.
func Stream(ctx context.Context, n *Notifier, r Replayer, f Filter, from int64, send func(event.Row) error) error {
	// Subscribing must come before the bound is read: a row inserted in between is then queued.
	sub := n.Subscribe(f)
	defer n.unsubscribe(sub)

	// last is the last delivered sequence, never the replay bound: a row under the bound can
	// still arrive live and must be delivered.
	last := from - 1
	if from == 0 {
		last = 0
	}
	bound, err := r.MaxSequence(ctx)
	if err != nil {
		return err
	}
	// An ending seen before the replay is complete must discard the queued rows: the client resumes
	// after the last row it received and would never get the range not yet replayed.
	for cursor := last; ; cursor = last {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ended, gap := sub.ending(); ended {
			return endingError(gap)
		}
		rows, err := r.ReplayBatch(ctx, f.StreamKey, f.EventType, cursor, bound, event.ReplayBatchSize)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if ended, gap := sub.ending(); ended {
				return endingError(gap)
			}
			if err := send(row); err != nil {
				return err
			}
			last = row.Sequence
		}
		if len(rows) < event.ReplayBatchSize {
			break
		}
	}

	for {
		rows, ended, gap := sub.take()
		for _, row := range rows {
			if row.Sequence <= last {
				continue
			}
			if err := send(row); err != nil {
				return err
			}
			last = row.Sequence
		}
		if ended {
			return endingError(gap)
		}
		select {
		case <-sub.wake:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
