package notifier

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

var orders = Filter{StreamKey: "order:1"}

// reconnect drops c and returns the replacement once the reconnect has been broadcast.
func reconnect(t *testing.T, h *harness, c *fakeConn) *fakeConn {
	t.Helper()
	c.drop(errLost)
	h.timer(t).fire()
	return h.connected(t)
}

func assertDelivered(t *testing.T, s *streamRun, want []int64) {
	t.Helper()
	if got := sequences(s.got); !slices.Equal(got, want) {
		t.Errorf("delivered %d rows %v, want %d rows %v", len(got), tail(got), len(want), tail(want))
	}
}

// tail keeps a failure message readable for a replay of thousands of rows.
func tail(seqs []int64) []int64 {
	if len(seqs) > 8 {
		return seqs[len(seqs)-8:]
	}
	return seqs
}

func through(last int64) []int64 { return sequences(rowsThrough(last)) }

// AC-18 (debate O-1): the consumer resumes after the last row it received, so a row queued before
// a reconnect must not be delivered while the replay is incomplete.
func TestStream_ReconnectDuringReplayEndsWithoutLaterRows(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(2500)}
	s := newStreamRun()
	firstBatchSent := s.gateSend(event.ReplayBatchSize)
	s.run(t, h, r, orders, 1)

	firstBatchSent.await(t, "the 1000th replayed row")
	c.notify(fullBody(row(2501)))
	h.settle(t, c)
	reconnect(t, h, c)
	firstBatchSent.open()

	if err := s.result(t); err != nil {
		t.Fatalf("Stream = %v, want nil for a reconnect", err)
	}
	for _, got := range s.got {
		if got.Sequence == 2501 {
			t.Errorf("row 2501, queued before the reconnect, was delivered after row %d: rows 1001-2500 were never replayed", event.ReplayBatchSize)
		}
	}
	assertDelivered(t, s, through(event.ReplayBatchSize))
	if got := r.calls(); got != 1 {
		t.Errorf("%d replay reads, want 1: the stream must end before the next batch", got)
	}
	if n := h.subscribers(); n != 0 {
		t.Errorf("%d subscribers left after Stream returned", n)
	}
}

// Debate O-1: a gap before the replay is complete ends the stream at once and discards the FIFO.
func TestStream_GapDuringReplayEndsAtOnce(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(1500)}
	s := newStreamRun()
	firstBatchSent := s.gateSend(event.ReplayBatchSize)
	s.run(t, h, r, orders, 1)

	firstBatchSent.await(t, "the 1000th replayed row")
	c.notify(fullBody(row(1501)))
	c.notify(testdata.TrimmedStub(row(1502)))
	h.resolve(t).notFound()
	h.settle(t, c)
	firstBatchSent.open()

	var gap *GapError
	if err := s.result(t); !errors.As(err, &gap) || !gap.NotFound || err.Error() != gap.Message ||
		gap.Message != "ledger event e1502 not found while resolving trimmed notification" {
		t.Fatalf("Stream = %v, want the not-found GapError for e1502", err)
	}
	for _, got := range s.got {
		if got.Sequence == 1501 {
			t.Errorf("row 1501, queued before the gap, was delivered after row %d: rows 1001-1500 were never replayed", event.ReplayBatchSize)
		}
	}
	assertDelivered(t, s, through(event.ReplayBatchSize))
	if got := r.calls(); got != 1 {
		t.Errorf("%d replay reads, want 1: the stream must end before the next batch", got)
	}
}

// FR-10(e): an ending during the replay ends the stream at once, before the next row of the batch.
func TestStream_EndingMidBatchEndsBeforeTheNextRow(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(800)}
	s := newStreamRun()
	midBatch := s.gateSend(500)
	s.run(t, h, r, orders, 0)

	midBatch.await(t, "the 500th replayed row")
	c.notify(fullBody(row(801)))
	h.settle(t, c)
	reconnect(t, h, c)
	midBatch.open()

	if err := s.result(t); err != nil {
		t.Fatalf("Stream = %v, want nil for a reconnect", err)
	}
	assertDelivered(t, s, through(500))
}

// AC-5: replay from the requested sequence, then live, each row once.
func TestStream_ReplaysFromSequenceThenTailsWithoutDuplicates(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(6), maxGate: newGate()}
	s := newStreamRun()
	s.run(t, h, r, orders, 3)

	r.maxGate.await(t, "the replay bound read")
	c.notify(fullBody(row(6)))
	h.settle(t, c)
	r.maxGate.open()
	s.waitSent(t, 4)

	c.notify(fullBody(row(6)))
	c.notify(fullBody(row(7)))
	s.waitSent(t, 5)
	assertDelivered(t, s, []int64{3, 4, 5, 6, 7})
	if !s.running() {
		t.Error("the stream ended while live")
	}
	if got := r.calls(); got != 1 {
		t.Errorf("%d replay reads for 4 rows, want 1", got)
	}
}

// AC-5: from_sequence 0 replays every matching row, then tails.
func TestStream_FromZeroReplaysEverythingThenTails(t *testing.T) {
	h, c := startConnected(t)
	other := row(3, onStream("order:2"))
	r := &fakeReplayer{rows: []event.Row{row(1), row(2), other, row(4), row(5)}}
	s := newStreamRun()
	s.run(t, h, r, orders, 0)
	s.waitSent(t, 4)
	c.notify(fullBody(row(6, onStream("order:2"))))
	c.notify(fullBody(row(7)))
	s.waitSent(t, 5)
	assertDelivered(t, s, []int64{1, 2, 4, 5, 7})
}

// The last delivered sequence, not the replay bound, decides what is skipped: a row under the
// bound that commits after the replay passed it still arrives live.
func TestStream_LiveRowUnderTheReplayBoundIsDelivered(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(3), max: 10}
	s := newStreamRun()
	s.run(t, h, r, orders, 0)
	s.waitSent(t, 3)
	c.notify(fullBody(row(7)))
	c.notify(fullBody(row(5)))
	c.notify(fullBody(row(8)))
	s.waitSent(t, 5)
	assertDelivered(t, s, []int64{1, 2, 3, 7, 8})
}

// AC-8, FR-10(e): after the replay, rows queued before a reconnect are delivered, then OK.
func TestStream_ReconnectAfterReplayDeliversQueuedRowsThenEnds(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(2)}
	s := newStreamRun()
	stalled := s.gateSend(3)
	s.run(t, h, r, orders, 0)

	s.waitSent(t, 2)
	c.notify(fullBody(row(3)))
	stalled.await(t, "the first live row")
	c.notify(fullBody(row(4)))
	c.notify(fullBody(row(5)))
	h.settle(t, c)
	c1 := reconnect(t, h, c)
	c1.notify(fullBody(row(6)))
	h.settle(t, c1)
	stalled.open()

	if err := s.result(t); err != nil {
		t.Fatalf("Stream = %v, want nil for a reconnect", err)
	}
	assertDelivered(t, s, []int64{1, 2, 3, 4, 5})
}

// AC-8, FR-10(e): after the replay, rows queued before a gap are delivered, then the GapError.
func TestStream_GapAfterReplayDeliversRowsQueuedBeforeIt(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(2)}
	s := newStreamRun()
	stalled := s.gateSend(3)
	s.run(t, h, r, orders, 0)

	s.waitSent(t, 2)
	c.notify(fullBody(row(3)))
	stalled.await(t, "the first live row")
	c.notify(fullBody(row(4)))
	c.notify(testdata.TrimmedStub(row(5)))
	c.notify(fullBody(row(6)))
	h.resolve(t).fail(stateErr{state: "57014", text: "canceling statement due to statement timeout"})
	h.settle(t, c)
	stalled.open()

	var gap *GapError
	if err := s.result(t); !errors.As(err, &gap) || gap.NotFound ||
		gap.Message != "ledger event e5 could not be resolved: canceling statement due to statement timeout" {
		t.Fatalf("Stream = %v, want the unavailable GapError for e5", err)
	}
	assertDelivered(t, s, []int64{1, 2, 3, 4})
	if n := h.subscribers(); n != 0 {
		t.Errorf("%d subscribers left after Stream returned", n)
	}
}

func TestStream_SendErrorEndsTheStreamAndUnsubscribes(t *testing.T) {
	boom := errors.New("transport is closing")
	for name, failAt := range map[string]int{"during replay": 2, "while live": 4} {
		t.Run(name, func(t *testing.T) {
			h, c := startConnected(t)
			r := &fakeReplayer{rows: rowsThrough(3)}
			s := newStreamRun()
			s.sendErrs[failAt] = boom
			s.run(t, h, r, orders, 0)
			c.notify(fullBody(row(4)))
			if err := s.result(t); !errors.Is(err, boom) {
				t.Fatalf("Stream = %v, want the send error", err)
			}
			assertDelivered(t, s, through(int64(failAt-1)))
			if n := h.subscribers(); n != 0 {
				t.Errorf("%d subscribers left after Stream returned", n)
			}
		})
	}
}

func TestStream_CancelledContextEndsTheStreamAndUnsubscribes(t *testing.T) {
	t.Run("between replay batches", func(t *testing.T) {
		h, _ := startConnected(t)
		r := &fakeReplayer{rows: rowsThrough(2500)}
		s := newStreamRun()
		firstBatchSent := s.gateSend(event.ReplayBatchSize)
		s.run(t, h, r, orders, 0)
		firstBatchSent.await(t, "the 1000th replayed row")
		s.cancel()
		firstBatchSent.open()
		if err := s.result(t); !errors.Is(err, context.Canceled) {
			t.Fatalf("Stream = %v, want context.Canceled", err)
		}
		assertDelivered(t, s, through(event.ReplayBatchSize))
		if got := r.calls(); got != 1 {
			t.Errorf("%d replay reads, want 1: the context is checked between batches", got)
		}
		if n := h.subscribers(); n != 0 {
			t.Errorf("%d subscribers left after Stream returned", n)
		}
	})
	t.Run("while live", func(t *testing.T) {
		h, c := startConnected(t)
		r := &fakeReplayer{rows: rowsThrough(2)}
		s := newStreamRun()
		s.run(t, h, r, orders, 0)
		c.notify(fullBody(row(3)))
		s.waitSent(t, 3)
		s.cancel()
		if err := s.result(t); !errors.Is(err, context.Canceled) {
			t.Fatalf("Stream = %v, want context.Canceled", err)
		}
		if n := h.subscribers(); n != 0 {
			t.Errorf("%d subscribers left after Stream returned", n)
		}
	})
}

func TestStream_ReplayErrorsEndTheStreamAndUnsubscribe(t *testing.T) {
	failed := errors.New("relation does not exist")
	for name, r := range map[string]*fakeReplayer{
		"bound read": {rows: rowsThrough(2), maxErr: failed},
		"batch read": {rows: rowsThrough(2), batchErr: failed},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := startConnected(t)
			s := newStreamRun()
			s.run(t, h, r, orders, 0)
			if err := s.result(t); !errors.Is(err, failed) {
				t.Fatalf("Stream = %v, want the replay error", err)
			}
			if len(s.got) != 0 {
				t.Errorf("delivered %v after a failed read", sequences(s.got))
			}
			if n := h.subscribers(); n != 0 {
				t.Errorf("%d subscribers left after Stream returned", n)
			}
		})
	}
}

// D-6: each batch is fully returned before any send, and no read starts while a send is running.
func TestStream_ReplayReadsNeverOverlapSends(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(2500)}
	s := newStreamRun()
	s.run(t, h, r, Filter{}, 1)
	s.waitSent(t, 2500)
	c.notify(fullBody(row(2501)))
	s.waitSent(t, 2501)
	s.cancel()
	if err := s.result(t); !errors.Is(err, context.Canceled) {
		t.Fatalf("Stream = %v, want context.Canceled", err)
	}
	assertDelivered(t, s, through(2501))
	if got := r.calls(); got != 3 {
		t.Errorf("%d replay reads for 2500 rows, want 3 batches of at most %d", got, event.ReplayBatchSize)
	}
	if n := r.overlaps.Load(); n != 0 {
		t.Errorf("%d replay reads overlapped a send", n)
	}
}

// @AC-1 @248 (wired): a live trimmed row reaches the stream as its full row.
func TestStream_LiveTrimmedRowIsDeliveredFull(t *testing.T) {
	h, c := startConnected(t)
	corr, user := "corr-42", "user-7"
	full := row(7, large, func(r *event.Row) {
		r.EventID = "evt-big"
		r.CorrelationID, r.UserID = &corr, &user
		r.Metadata = []byte(`{"broker":"alpaca"}`)
		r.OccurredAt = time.Date(2026, 10, 21, 11, 59, 59, 0, time.UTC)
	})
	s := newStreamRun()
	s.run(t, h, &fakeReplayer{}, Filter{}, 0)
	c.notify(testdata.TrimmedStub(full))
	call := h.resolve(t)
	if call.eventID != "evt-big" || call.recordedAt != testdata.TrimmedRecordedAt {
		t.Errorf("resolve(%q, %q), want the stub's id and recorded_at text", call.eventID, call.recordedAt)
	}
	call.found(full)
	s.waitSent(t, 1)

	got := s.got[0]
	if len(got.Payload) != 8000 || !bytes.Equal(got.Payload, testdata.LargePayload) {
		t.Errorf("payload is %d bytes, want the appended 8000", len(got.Payload))
	}
	if got.EventID != "evt-big" || got.SourceService != "xstockstrat-trading" || got.CorrelationID == nil || *got.CorrelationID != corr ||
		got.UserID == nil || *got.UserID != user || string(got.Metadata) != `{"broker":"alpaca"}` || !got.OccurredAt.Equal(full.OccurredAt) {
		t.Errorf("delivered %+v, want every column of the resolved row", got)
	}
	want, err := event.ToProto(full)
	if err != nil {
		t.Fatal(err)
	}
	if msg, err := event.ToProto(got); err != nil || !proto.Equal(msg, want) {
		t.Errorf("the delivered row maps to %v (%v), want the mapping of the stored row", msg, err)
	}
}

// @AC-4 @248 (wired): the resolve runs on the listener, never through the replay reader, while the
// stream's own send is stalled.
func TestStream_ResolveRunsWhileTheReaderIsStalled(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{}
	s := newStreamRun()
	stalled := s.gateSend(1)
	s.run(t, h, r, Filter{}, 0)
	c.notify(fullBody(row(7)))
	stalled.await(t, "the first live row")
	readsAfterReplay := r.calls()

	c.notify(testdata.TrimmedStub(row(8)))
	c.notify(fullBody(row(9)))
	h.resolve(t).found(row(8, large))
	h.settle(t, c)
	if got := r.calls(); got != readsAfterReplay {
		t.Errorf("%d replay reads during the resolve, want none: the resolve must not use the query pool", got-readsAfterReplay)
	}
	stalled.open()
	s.waitSent(t, 3)
	assertDelivered(t, s, []int64{7, 8, 9})
	if !bytes.Equal(s.got[1].Payload, testdata.LargePayload) {
		t.Error("the trimmed row was not delivered with its full payload")
	}
}

// @AC-5 @248 (wired): a trimmed row appended during the replay is flushed full, in order, once.
func TestStream_TrimmedRowDuringReplayIsFlushedOnce(t *testing.T) {
	h, c := startConnected(t)
	r := &fakeReplayer{rows: rowsThrough(50), batchGates: map[int]*gate{1: newGate()}}
	s := newStreamRun()
	s.run(t, h, r, Filter{}, 0)

	r.batchGates[1].await(t, "the replay read")
	occurred := time.Date(2026, 10, 21, 11, 59, 58, 0, time.UTC)
	c.notify(testdata.TrimmedStub(row(51)))
	h.resolve(t).found(row(51, large, func(r *event.Row) { r.OccurredAt = occurred }))
	h.settle(t, c)
	r.batchGates[1].open()

	s.waitSent(t, 51)
	assertDelivered(t, s, through(51))
	if !bytes.Equal(s.got[50].Payload, testdata.LargePayload) || !s.got[50].OccurredAt.Equal(occurred) {
		t.Error("row 51 was not delivered with its full payload and occurred_at")
	}
	c.notify(fullBody(row(52)))
	s.waitSent(t, 52)
	assertDelivered(t, s, through(52))
}
