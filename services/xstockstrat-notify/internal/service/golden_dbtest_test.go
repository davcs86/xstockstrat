//go:build dbtest

package service

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
)

// goldenTables selects each table as one JSON text per row. Times are cut to the millisecond, which is what
// the RPCs return.
var goldenTables = map[string]string{
	"alerts": `SELECT json_build_object('alert_id', alert_id, 'severity', severity, 'category', category, 'title', title, 'body', body,
		'source_service', source_service, 'target_user_id', target_user_id, 'context', context::text, 'tags', tags, 'correlation_id', correlation_id,
		'acknowledged', acknowledged, 'acknowledged_by', acknowledged_by, 'acknowledged_at', ` + millis("acknowledged_at") + `,
		'created_at', ` + millis("created_at") + `, 'whole_millisecond', extract(microseconds FROM created_at)::int % 1000 = 0)::text
		FROM notify.alerts ORDER BY created_at`,
	"alert_reads": `SELECT json_build_object('alert_id', alert_id, 'user_id', user_id, 'read_at', ` + millis("read_at") + `)::text
		FROM notify.alert_reads r JOIN notify.alerts a USING (alert_id) ORDER BY read_at, a.created_at`,
	"push_subscriptions": `SELECT json_build_object('subscription_id', subscription_id, 'user_id', user_id, 'endpoint', endpoint, 'p256dh', p256dh,
		'auth', auth, 'user_agent', user_agent, 'created_at', ` + millis("created_at") + `)::text FROM notify.push_subscriptions ORDER BY created_at`,
	"webhook_deliveries": `SELECT json_build_object('delivery_id', delivery_id, 'idempotency_key', idempotency_key, 'callback_url', callback_url,
		'event_name', event_name, 'payload', payload::text, 'source_service', source_service, 'state', state, 'attempts', attempts,
		'last_error', last_error, 'created_at', ` + millis("created_at") + `, 'updated_at', ` + millis("updated_at") + `)::text
		FROM notify.webhook_deliveries ORDER BY created_at`,
	"email_outbox": `SELECT to_json(o)::text FROM notify.email_outbox o`,
}

func millis(column string) string {
	return `to_char(date_trunc('milliseconds', ` + column + ` AT TIME ZONE 'UTC'), 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')`
}

func dumpTables(t *testing.T, pool *pgxpool.Pool, s *symbols) map[string]any {
	t.Helper()
	out := map[string]any{}
	for _, table := range []string{"alerts", "alert_reads", "push_subscriptions", "webhook_deliveries", "email_outbox"} {
		rows := []any{}
		for _, text := range testutil.QueryStrings(t, pool, goldenTables[table]) {
			var row any
			if err := json.Unmarshal([]byte(text), &row); err != nil {
				t.Fatal(err)
			}
			rows = append(rows, s.abstract(row))
		}
		out[table] = rows
	}
	return out
}

// AC-18: the Go service answers every recorded call as Node did and leaves the same rows.
func TestGolden_Replay(t *testing.T) {
	data, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := parseTranscript(data)
	if err != nil {
		t.Fatal(err)
	}
	r, pool := newDatabaseRig(t)
	clients := map[string]notifyv1.NotifyServiceClient{}
	p := &player{symbols: newSymbols(), connect: func(peer string) notifyv1.NotifyServiceClient {
		if clients[peer] == nil {
			clients[peer] = r.as(peer)
		}
		return clients[peer]
	}}
	go func() { // the side channels are not under test, but their buffers must not fill up
		for {
			select {
			case <-r.side.sent:
			case <-r.side.pushed:
			case <-t.Context().Done():
				return
			}
		}
	}()
	for _, step := range tr.Steps {
		got, err := p.play(t.Context(), step)
		if err != nil {
			t.Fatalf("step %s: %v", step.ID, err)
		}
		// Refused since feature 408. The row Node stored goes in directly: later symbols and the dump count it.
		if step.ID == "sub-not-a-url" {
			if want := (map[string]any{"code": 3.0, "message": endpointRefusal}); !reflect.DeepEqual(got, want) {
				t.Errorf("step %s: got %v, want %v", step.ID, got, want)
			}
			id, err := repository.New(pool).UpsertSubscription(t.Context(), step.Metadata["x-user-id"], repository.Subscription{
				Endpoint: step.Request["endpoint"].(string), P256dh: step.Request["p256dh"].(string), Auth: step.Request["auth"].(string),
			}, step.Request["user_agent"].(string))
			if err != nil {
				t.Fatal(err)
			}
			got = p.symbols.abstract(map[string]any{"subscription_id": id})
		}
		if err := compareResult(step, got); err != nil {
			t.Error(err)
		}
	}
	if err := compareResult(goldenStep{ID: "dump", Node: any(tr.Dump)}, dumpTables(t, pool, p.symbols)); err != nil {
		t.Error(err)
	}
}
