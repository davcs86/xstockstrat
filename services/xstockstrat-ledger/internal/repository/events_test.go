package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

const (
	wantInsertSQL = `INSERT INTO ledger.events
		(event_id, event_type, source_service, correlation_id, stream_key,
		 payload, metadata, occurred_at, recorded_at, user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING sequence, recorded_at`
	wantClaimSQL = `INSERT INTO ledger.idempotency_keys (idempotency_key, event_id)
		VALUES ($1, $2) ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING event_id`
	wantLookupSQL = `SELECT e.event_id, e.sequence, e.recorded_at
		FROM ledger.idempotency_keys k
		JOIN ledger.events e ON e.event_id = k.event_id
		WHERE k.idempotency_key = $1`
	wantSelect      = `SELECT event_id, event_type, source_service, correlation_id, stream_key, payload, metadata, occurred_at, recorded_at, sequence, user_id FROM ledger.events`
	wantGetSQL      = wantSelect + ` WHERE event_id = $1`
	wantMaxSQL      = `SELECT COALESCE(MAX(sequence), 0) FROM ledger.events`
	wantReplaySQL   = wantSelect + ` WHERE ($1::text IS NULL OR stream_key = $1) AND ($2::text IS NULL OR event_type = $2) AND sequence > $3::bigint AND sequence <= $4::bigint ORDER BY sequence ASC LIMIT $5`
	wantQueryTail   = ` ORDER BY sequence ASC LIMIT `
	idempotencyKey  = "key-1"
	storedSequence  = int64(9007199254740993)
	nestedPayload   = `{"order":{"id":"o-1","legs":[{"qty":1.5},{"qty":2}]},"note":"n","flags":[true,null]}`
	brokerMetadata  = `{"broker":"alpaca"}`
	correlationID   = "corr-42"
	ownerUserID     = "user-7"
	storedEventUUID = "7b0e6f0a-9d6c-4d0b-8f43-2f1f0c9a1e11"
	otherEventType  = "order.cancelled"
)

var (
	canonical   = testdata.MakeEventRow()
	rowColumns  = []string{"event_id", "event_type", "source_service", "correlation_id", "stream_key", "payload", "metadata", "occurred_at", "recorded_at", "sequence", "user_id"}
	subMilli    = time.Date(2026, 10, 21, 12, 0, 0, 123456789, time.UTC)
	subMilliEnd = time.Date(2026, 10, 22, 12, 0, 0, 987654321, time.UTC)
)

// stringArg matches only a Go string: a []byte bind of the same JSON reaches JSONB as bytea.
type stringArg string

func (a stringArg) Match(v any) bool {
	s, ok := v.(string)
	return ok && s == string(a)
}

// timeArg matches only the identical instant, sub-millisecond digits included.
type timeArg time.Time

func (a timeArg) Match(v any) bool {
	got, ok := v.(time.Time)
	return ok && got.Equal(time.Time(a)) && got.Nanosecond() == time.Time(a).Nanosecond()
}

func newMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	return mock
}

func metAll(t *testing.T, mock pgxmock.PgxPoolIface) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func appendInput(row event.Row) AppendInput {
	in := AppendInput{
		EventID:       row.EventID,
		EventType:     row.EventType,
		SourceService: row.SourceService,
		StreamKey:     row.StreamKey,
		PayloadJSON:   string(row.Payload),
		MetadataJSON:  string(row.Metadata),
		OccurredAt:    row.OccurredAt,
		RecordedAt:    row.RecordedAt,
	}
	if row.CorrelationID != nil {
		in.CorrelationID = *row.CorrelationID
	}
	if row.UserID != nil {
		in.UserID = *row.UserID
	}
	return in
}

func fullRow() event.Row {
	correlation, owner := correlationID, ownerUserID
	return testdata.MakeEventRow(func(r *event.Row) {
		r.CorrelationID = &correlation
		r.UserID = &owner
		r.Payload = json.RawMessage(nestedPayload)
		r.Metadata = json.RawMessage(brokerMetadata)
		r.OccurredAt = subMilli
		r.RecordedAt = subMilliEnd
		r.Sequence = storedSequence
	})
}

func rowValues(r event.Row) []any {
	return []any{r.EventID, r.EventType, r.SourceService, r.CorrelationID, r.StreamKey, r.Payload, r.Metadata, r.OccurredAt, r.RecordedAt, r.Sequence, r.UserID}
}

func insertArgs(in AppendInput, correlation, owner any) []any {
	return []any{in.EventID, in.EventType, in.SourceService, correlation, in.StreamKey,
		stringArg(in.PayloadJSON), stringArg(in.MetadataJSON), timeArg(in.OccurredAt), timeArg(in.RecordedAt), owner}
}

func insertedRows(mock pgxmock.PgxPoolIface, recordedAt time.Time) *pgxmock.Rows {
	return mock.NewRows([]string{"sequence", "recorded_at"}).AddRow(storedSequence, recordedAt)
}

func TestAppend_PlainInsertBindsTenColumnsWithoutSequence(t *testing.T) {
	mock := newMock(t)
	in := appendInput(fullRow())
	mock.ExpectQuery(wantInsertSQL).WithArgs(insertArgs(in, correlationID, ownerUserID)...).
		WillReturnRows(insertedRows(mock, in.RecordedAt))

	eventID, sequence, recordedAt, err := NewEventRepoWithDB(mock).Append(context.Background(), in)
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if eventID != in.EventID || sequence != storedSequence || !recordedAt.Equal(in.RecordedAt) {
		t.Fatalf("Append = (%q, %d, %v), want (%q, %d, %v)", eventID, sequence, recordedAt, in.EventID, storedSequence, in.RecordedAt)
	}
	metAll(t, mock)
}

func TestAppend_EmptyCorrelationAndOwnerBindNull(t *testing.T) {
	mock := newMock(t)
	in := appendInput(testdata.MakeEventRow())
	mock.ExpectQuery(wantInsertSQL).WithArgs(insertArgs(in, nil, nil)...).
		WillReturnRows(insertedRows(mock, in.RecordedAt))

	if _, _, _, err := NewEventRepoWithDB(mock).Append(context.Background(), in); err != nil {
		t.Fatalf("Append: %v", err)
	}
	metAll(t, mock)
}

func TestAppend_PlainInsertFailureReturnsTheDatabaseError(t *testing.T) {
	mock := newMock(t)
	in := appendInput(testdata.MakeEventRow())
	dbErr := &pgconn.PgError{Code: "23502", Message: "null value in column \"event_type\""}
	mock.ExpectQuery(wantInsertSQL).WithArgs(insertArgs(in, nil, nil)...).WillReturnError(dbErr)

	_, _, _, err := NewEventRepoWithDB(mock).Append(context.Background(), in)
	if !errors.Is(err, dbErr) {
		t.Fatalf("Append error = %v, want the database error", err)
	}
	metAll(t, mock)
}

func TestAppend_IdempotentFirstUseClaimsThenInsertsInOneTransaction(t *testing.T) {
	mock := newMock(t)
	in := appendInput(fullRow())
	in.IdempotencyKey = idempotencyKey
	mock.ExpectBegin()
	mock.ExpectQuery(wantClaimSQL).WithArgs(idempotencyKey, in.EventID).
		WillReturnRows(mock.NewRows([]string{"event_id"}).AddRow(in.EventID))
	mock.ExpectQuery(wantInsertSQL).WithArgs(insertArgs(in, correlationID, ownerUserID)...).
		WillReturnRows(insertedRows(mock, in.RecordedAt))
	mock.ExpectCommit()

	eventID, sequence, _, err := NewEventRepoWithDB(mock).Append(context.Background(), in)
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if eventID != in.EventID || sequence != storedSequence {
		t.Fatalf("Append = (%q, %d), want (%q, %d)", eventID, sequence, in.EventID, storedSequence)
	}
	metAll(t, mock)
}

func expectDuplicate(mock pgxmock.PgxPoolIface, in AppendInput, lookup *pgxmock.Rows) {
	mock.ExpectBegin()
	mock.ExpectQuery(wantClaimSQL).WithArgs(idempotencyKey, in.EventID).
		WillReturnRows(mock.NewRows([]string{"event_id"}))
	mock.ExpectRollback()
	mock.ExpectQuery(wantLookupSQL).WithArgs(idempotencyKey).WillReturnRows(lookup)
}

var lookupColumns = []string{"event_id", "sequence", "recorded_at"}

func TestAppend_IdempotentDuplicateRollsBackThenReturnsTheStoredEvent(t *testing.T) {
	mock := newMock(t)
	in := appendInput(testdata.MakeEventRow())
	in.IdempotencyKey = idempotencyKey
	expectDuplicate(mock, in, mock.NewRows(lookupColumns).AddRow(storedEventUUID, storedSequence, subMilli))

	eventID, sequence, recordedAt, err := NewEventRepoWithDB(mock).Append(context.Background(), in)
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if eventID != storedEventUUID || sequence != storedSequence || !recordedAt.Equal(subMilli) {
		t.Fatalf("Append = (%q, %d, %v), want the stored event (%q, %d, %v)", eventID, sequence, recordedAt, storedEventUUID, storedSequence, subMilli)
	}
	metAll(t, mock)
}

func TestAppend_IdempotentLookupMissReturnsErrIdempotentEventMissing(t *testing.T) {
	mock := newMock(t)
	in := appendInput(testdata.MakeEventRow())
	in.IdempotencyKey = idempotencyKey
	expectDuplicate(mock, in, mock.NewRows(lookupColumns))

	_, _, _, err := NewEventRepoWithDB(mock).Append(context.Background(), in)
	if !errors.Is(err, ErrIdempotentEventMissing) {
		t.Fatalf("Append error = %v, want ErrIdempotentEventMissing", err)
	}
	if got, want := err.Error(), "idempotency key present but its event was not found"; got != want {
		t.Fatalf("error text = %q, want %q", got, want)
	}
	metAll(t, mock)
}

func TestAppend_IdempotentInsertFailureRollsBack(t *testing.T) {
	mock := newMock(t)
	in := appendInput(testdata.MakeEventRow())
	in.IdempotencyKey = idempotencyKey
	dbErr := errors.New("insert failed")
	mock.ExpectBegin()
	mock.ExpectQuery(wantClaimSQL).WithArgs(idempotencyKey, in.EventID).
		WillReturnRows(mock.NewRows([]string{"event_id"}).AddRow(in.EventID))
	mock.ExpectQuery(wantInsertSQL).WithArgs(insertArgs(in, nil, nil)...).WillReturnError(dbErr)
	mock.ExpectRollback()

	_, _, _, err := NewEventRepoWithDB(mock).Append(context.Background(), in)
	if !errors.Is(err, dbErr) {
		t.Fatalf("Append error = %v, want the insert error", err)
	}
	metAll(t, mock)
}

func TestAppend_IdempotentBeginFailureReturnsTheError(t *testing.T) {
	mock := newMock(t)
	in := appendInput(testdata.MakeEventRow())
	in.IdempotencyKey = idempotencyKey
	dbErr := errors.New("begin failed")
	mock.ExpectBegin().WillReturnError(dbErr)

	_, _, _, err := NewEventRepoWithDB(mock).Append(context.Background(), in)
	if !errors.Is(err, dbErr) {
		t.Fatalf("Append error = %v, want the begin error", err)
	}
	metAll(t, mock)
}

func TestQuery_ConditionsInOrderAndLimitPlusOne(t *testing.T) {
	token, zero := int64(11), int64(0)
	cases := []struct {
		name   string
		filter QueryFilter
		where  string
		args   []any
	}{
		{name: "no filter", filter: QueryFilter{Limit: 100}, args: []any{101}},
		{name: "stream key", filter: QueryFilter{StreamKey: canonical.StreamKey, Limit: 100},
			where: ` WHERE stream_key = $1`, args: []any{canonical.StreamKey, 101}},
		{name: "every filter", filter: QueryFilter{
			StreamKey: canonical.StreamKey, EventType: canonical.EventType, SourceService: canonical.SourceService,
			OccurredFrom: &subMilli, OccurredTo: &subMilliEnd, FromSequence: 5,
			OwnerOnly: true, CallerUserID: ownerUserID, AfterSequence: &token, Limit: 2,
		},
			where: ` WHERE stream_key = $1 AND event_type = $2 AND source_service = $3 AND occurred_at >= $4 AND occurred_at <= $5 AND sequence >= $6 AND user_id = $7 AND sequence > $8::bigint`,
			args:  []any{canonical.StreamKey, canonical.EventType, canonical.SourceService, timeArg(subMilli), timeArg(subMilliEnd), int64(5), ownerUserID, token, 3}},
		{name: "owner_only with an empty caller", filter: QueryFilter{OwnerOnly: true, Limit: 100},
			where: ` WHERE user_id = $1`, args: []any{"", 101}},
		{name: "owner_only with event_type", filter: QueryFilter{EventType: canonical.EventType, OwnerOnly: true, CallerUserID: ownerUserID, Limit: 100},
			where: ` WHERE event_type = $1 AND user_id = $2`, args: []any{canonical.EventType, ownerUserID, 101}},
		{name: "owner_only with a token", filter: QueryFilter{OwnerOnly: true, CallerUserID: ownerUserID, AfterSequence: &token, Limit: 100},
			where: ` WHERE user_id = $1 AND sequence > $2::bigint`, args: []any{ownerUserID, token, 101}},
		{name: "token zero still binds", filter: QueryFilter{AfterSequence: &zero, Limit: 100},
			where: ` WHERE sequence > $1::bigint`, args: []any{zero, 101}},
		{name: "end bound only", filter: QueryFilter{OccurredTo: &subMilliEnd, Limit: 100},
			where: ` WHERE occurred_at <= $1`, args: []any{timeArg(subMilliEnd), 101}},
		{name: "negative from_sequence binds", filter: QueryFilter{FromSequence: -1, Limit: 1000},
			where: ` WHERE sequence >= $1`, args: []any{int64(-1), 1001}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			want := fullRow()
			sql := wantSelect + tc.where + wantQueryTail + fmt.Sprintf("$%d", len(tc.args))
			mock.ExpectQuery(sql).WithArgs(tc.args...).
				WillReturnRows(mock.NewRows(rowColumns).AddRow(rowValues(want)...))

			got, err := NewEventRepoWithDB(mock).Query(context.Background(), tc.filter)
			if err != nil {
				t.Fatalf("Query: %v", err)
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
				t.Fatalf("Query rows = %+v, want [%+v]", got, want)
			}
			metAll(t, mock)
		})
	}
}

func TestQuery_NullableColumnsStayNil(t *testing.T) {
	mock := newMock(t)
	want := testdata.MakeEventRow()
	mock.ExpectQuery(wantSelect + wantQueryTail + "$1").WithArgs(101).
		WillReturnRows(mock.NewRows(rowColumns).AddRow(rowValues(want)...))

	got, err := NewEventRepoWithDB(mock).Query(context.Background(), QueryFilter{Limit: 100})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(got) != 1 || got[0].CorrelationID != nil || got[0].UserID != nil {
		t.Fatalf("Query rows = %+v, want one row with nil correlation_id and user_id", got)
	}
	metAll(t, mock)
}

func TestQuery_FailureReturnsTheDatabaseError(t *testing.T) {
	mock := newMock(t)
	dbErr := errors.New("connection refused")
	mock.ExpectQuery(wantSelect + wantQueryTail + "$1").WithArgs(101).WillReturnError(dbErr)

	if _, err := NewEventRepoWithDB(mock).Query(context.Background(), QueryFilter{Limit: 100}); !errors.Is(err, dbErr) {
		t.Fatalf("Query error = %v, want the database error", err)
	}
	metAll(t, mock)
}

func TestGet_ReturnsTheRowOrNil(t *testing.T) {
	want := fullRow()
	t.Run("found", func(t *testing.T) {
		mock := newMock(t)
		mock.ExpectQuery(wantGetSQL).WithArgs(want.EventID).
			WillReturnRows(mock.NewRows(rowColumns).AddRow(rowValues(want)...))
		got, err := NewEventRepoWithDB(mock).Get(context.Background(), want.EventID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if got == nil || !reflect.DeepEqual(*got, want) {
			t.Fatalf("Get = %+v, want %+v", got, want)
		}
		metAll(t, mock)
	})
	t.Run("not found", func(t *testing.T) {
		mock := newMock(t)
		mock.ExpectQuery(wantGetSQL).WithArgs(want.EventID).WillReturnRows(mock.NewRows(rowColumns))
		got, err := NewEventRepoWithDB(mock).Get(context.Background(), want.EventID)
		if err != nil || got != nil {
			t.Fatalf("Get = (%+v, %v), want (nil, nil)", got, err)
		}
		metAll(t, mock)
	})
}

func TestMaxSequence_ReadsTheCoalescedMaximum(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(wantMaxSQL).WillReturnRows(mock.NewRows([]string{"coalesce"}).AddRow(storedSequence))

	got, err := NewEventRepoWithDB(mock).MaxSequence(context.Background())
	if err != nil {
		t.Fatalf("MaxSequence: %v", err)
	}
	if got != storedSequence {
		t.Fatalf("MaxSequence = %d, want %d", got, storedSequence)
	}
	metAll(t, mock)
}

func TestReplayBatch_EmptyFilterBindsNull(t *testing.T) {
	cases := []struct {
		name                 string
		streamKey, eventType string
		args                 []any
	}{
		{name: "any stream, any type", args: []any{nil, nil, int64(10), storedSequence, 1000}},
		{name: "one stream, one type", streamKey: canonical.StreamKey, eventType: canonical.EventType,
			args: []any{canonical.StreamKey, canonical.EventType, int64(10), storedSequence, 1000}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			want := fullRow()
			mock.ExpectQuery(wantReplaySQL).WithArgs(tc.args...).
				WillReturnRows(mock.NewRows(rowColumns).AddRow(rowValues(want)...))

			got, err := NewEventRepoWithDB(mock).ReplayBatch(context.Background(), tc.streamKey, tc.eventType, 10, storedSequence, event.ReplayBatchSize)
			if err != nil {
				t.Fatalf("ReplayBatch: %v", err)
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
				t.Fatalf("ReplayBatch rows = %+v, want [%+v]", got, want)
			}
			metAll(t, mock)
		})
	}
}

// liveCtxConn fails any statement that runs under an already-ended context.
type liveCtxConn struct{ pgxmock.PgxPoolIface }

var errEndedContext = errors.New("statement ran under an ended context")

func (c liveCtxConn) Begin(ctx context.Context) (pgx.Tx, error) {
	if ctx.Err() != nil {
		return nil, errEndedContext
	}
	return c.PgxPoolIface.Begin(ctx)
}

func (c liveCtxConn) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if ctx.Err() != nil {
		return nil, errEndedContext
	}
	return c.PgxPoolIface.Query(ctx, sql, args...)
}

func (c liveCtxConn) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if ctx.Err() != nil {
		return errRow{errEndedContext}
	}
	return c.PgxPoolIface.QueryRow(ctx, sql, args...)
}

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

func TestStatements_RunDetachedFromTheCallersCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	row := fullRow()
	in := appendInput(testdata.MakeEventRow())
	keyed := in
	keyed.IdempotencyKey = idempotencyKey

	cases := []struct {
		name   string
		expect func(mock pgxmock.PgxPoolIface)
		call   func(r *EventRepo) error
	}{
		{name: "Append", expect: func(mock pgxmock.PgxPoolIface) {
			mock.ExpectQuery(wantInsertSQL).WithArgs(insertArgs(in, nil, nil)...).WillReturnRows(insertedRows(mock, in.RecordedAt))
		}, call: func(r *EventRepo) error { _, _, _, err := r.Append(ctx, in); return err }},
		{name: "Append with a key", expect: func(mock pgxmock.PgxPoolIface) {
			expectDuplicate(mock, keyed, mock.NewRows(lookupColumns).AddRow(storedEventUUID, storedSequence, subMilli))
		}, call: func(r *EventRepo) error { _, _, _, err := r.Append(ctx, keyed); return err }},
		{name: "Query", expect: func(mock pgxmock.PgxPoolIface) {
			mock.ExpectQuery(wantSelect + wantQueryTail + "$1").WithArgs(101).WillReturnRows(mock.NewRows(rowColumns).AddRow(rowValues(row)...))
		}, call: func(r *EventRepo) error { _, err := r.Query(ctx, QueryFilter{Limit: 100}); return err }},
		{name: "Get", expect: func(mock pgxmock.PgxPoolIface) {
			mock.ExpectQuery(wantGetSQL).WithArgs(row.EventID).WillReturnRows(mock.NewRows(rowColumns).AddRow(rowValues(row)...))
		}, call: func(r *EventRepo) error { _, err := r.Get(ctx, row.EventID); return err }},
		{name: "MaxSequence", expect: func(mock pgxmock.PgxPoolIface) {
			mock.ExpectQuery(wantMaxSQL).WillReturnRows(mock.NewRows([]string{"coalesce"}).AddRow(storedSequence))
		}, call: func(r *EventRepo) error { _, err := r.MaxSequence(ctx); return err }},
		{name: "ReplayBatch", expect: func(mock pgxmock.PgxPoolIface) {
			mock.ExpectQuery(wantReplaySQL).WithArgs(nil, nil, int64(0), storedSequence, 1000).WillReturnRows(mock.NewRows(rowColumns))
		}, call: func(r *EventRepo) error {
			_, err := r.ReplayBatch(ctx, "", "", 0, storedSequence, event.ReplayBatchSize)
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			if err := tc.call(NewEventRepoWithDB(liveCtxConn{mock})); err != nil {
				t.Fatalf("%s under a cancelled caller context: %v", tc.name, err)
			}
			metAll(t, mock)
		})
	}
}

func TestErrorText_ServerMessageElseTheErrorText(t *testing.T) {
	server := fmt.Errorf("query: %w", &pgconn.PgError{Severity: "ERROR", Code: "22P02", Message: `invalid input syntax for type uuid: "x"`})
	if got, want := ErrorText(server), `invalid input syntax for type uuid: "x"`; got != want {
		t.Fatalf("ErrorText(server error) = %q, want %q", got, want)
	}
	if got, want := ErrorText(errors.New("connection refused")), "connection refused"; got != want {
		t.Fatalf("ErrorText(client error) = %q, want %q", got, want)
	}
}
