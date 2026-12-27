//go:build dbtest

package service

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/config"
	"github.com/xstockstrat/notify/internal/delivery"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/push"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

func newDatabaseRig(t *testing.T) (*rig, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.SinglePool(t, testutil.DatabaseURL(t))
	return newRig(t, repository.New(pool)), pool
}

func (r *rig) mustEmit(change ...func(*notifyv1.EmitAlertRequest)) string {
	r.t.Helper()
	resp, err := r.client.EmitAlert(r.t.Context(), emitRequest(change...))
	if err != nil {
		r.t.Fatal(err)
	}
	return resp.GetAlertId()
}

// AC-1, AC-2.
func TestDatabase_EmittedRows(t *testing.T) {
	r, pool := newDatabaseRig(t)
	number := structpb.NewNumberValue
	nested := structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{"__proto__": number(5), "k": structpb.NewStringValue("v")}})
	r.mustEmit(func(q *notifyv1.EmitAlertRequest) { q.Title, q.TargetUserId = "\u0085", "" })
	r.mustEmit(func(q *notifyv1.EmitAlertRequest) {
		q.Title, q.Severity, q.Tags, q.CorrelationId = "odd", 99, []string{`a"b`, ""}, "c-1"
		q.Context = &structpb.Struct{Fields: map[string]*structpb.Value{"a": number(1), "__proto__": nested, "nested": nested}}
	})
	_, err := r.client.EmitAlert(t.Context(), emitRequest(func(q *notifyv1.EmitAlertRequest) { q.Title = "\uFEFF\u00A0 " }))
	wantStatus(t, "blank title", err, codes.InvalidArgument, "title and body are required")
	got := testutil.QueryStrings(t, pool, `SELECT json_build_array(title, severity, target_user_id, correlation_id, context::text, tags)::text FROM notify.alerts ORDER BY severity DESC`)
	want := []string{
		"[\"\u0085\", 2, null, null, \"{}\", []]",
		`["odd", -1, "u-7", "c-1", "{\"a\": 1, \"nested\": {\"k\": \"v\"}}", ["a\"b", ""]]`,
	}
	if normalized := slices.Collect(func(yield func(string) bool) {
		for _, row := range got {
			if !yield(strings.ReplaceAll(row, `["a\"b",""]`, `["a\"b", ""]`)) {
				return
			}
		}
	}); !slices.Equal(normalized, want) {
		t.Errorf("rows\n%q, want\n%q", got, want)
	}
	list, err := r.client.ListAlerts(user(t.Context(), "u-7"), &notifyv1.ListAlertsRequest{})
	if err != nil || len(list.GetAlerts()) != 2 || list.GetAlerts()[0].GetSeverity() != -1 {
		t.Errorf("%v, %v", list, err)
	}
}

// AC-6.
func TestDatabase_ReadSide(t *testing.T) {
	r, _ := newDatabaseRig(t)
	target := func(id string) func(*notifyv1.EmitAlertRequest) {
		return func(q *notifyv1.EmitAlertRequest) { q.TargetUserId = id }
	}
	a := r.mustEmit(target("u-7"), func(q *notifyv1.EmitAlertRequest) {
		q.Context = &structpb.Struct{Fields: map[string]*structpb.Value{"k": structpb.NewStringValue("v")}}
	})
	b := r.mustEmit(target(""))
	c := r.mustEmit(target("u-8"))
	ctx := user(t.Context(), "u-7")
	list, err := r.client.ListAlerts(ctx, &notifyv1.ListAlertsRequest{Categories: []string{"none"}, PageToken: "x"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range list.GetAlerts() {
		ids = append(ids, item.GetAlertId())
		if item.GetContext() != nil {
			t.Error("ListAlerts returned a context")
		}
	}
	// Alerts of the same millisecond have no order of their own.
	if len(ids) != 2 || !slices.Contains(ids, a) || !slices.Contains(ids, b) || list.GetUnreadCount() != 2 || list.GetNextPageToken() != "" {
		t.Errorf("%v", list)
	}
	for _, id := range []string{c, "00000000-0000-4000-8000-000000000000", "not-a-uuid"} {
		_, err := r.client.GetAlert(ctx, &notifyv1.GetAlertRequest{AlertId: id})
		wantStatus(t, "GetAlert", err, codes.NotFound, "alert not found")
		_, err = r.client.AcknowledgeAlert(ctx, &notifyv1.AcknowledgeAlertRequest{AlertId: id})
		wantStatus(t, "AcknowledgeAlert", err, codes.NotFound, "alert not found")
	}
	if _, err := r.client.AcknowledgeAlert(ctx, &notifyv1.AcknowledgeAlertRequest{AlertId: strings.ToUpper(a)}); err != nil {
		t.Error(err)
	}
	got, err := r.client.GetAlert(ctx, &notifyv1.GetAlertRequest{AlertId: a})
	if err != nil || !got.GetAcknowledged() || got.GetRead() || got.GetContext().GetFields()["k"].GetStringValue() != "v" {
		t.Errorf("%v, %v", got, err)
	}
}

// AC-7.
func TestDatabase_MarkRead(t *testing.T) {
	r, pool := newDatabaseRig(t)
	id := r.mustEmit()
	ctx := user(t.Context(), "u-7")
	const at = "2026-12-25T06:55:07.148293Z"
	if _, err := pool.Exec(t.Context(), "INSERT INTO notify.alert_reads (alert_id, user_id, read_at) VALUES ($1, 'u-7', $2::text::timestamptz)", id, at); err != nil {
		t.Fatal(err)
	}
	if _, err := r.client.MarkAlertRead(ctx, &notifyv1.MarkAlertReadRequest{AlertIds: []string{id}}); err != nil {
		t.Fatal(err)
	}
	kept := testutil.QueryStrings(t, pool, `SELECT to_char(read_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM notify.alert_reads`)
	if !slices.Equal(kept, []string{at}) {
		t.Errorf("read_at %v", kept)
	}
	got, err := r.client.GetAlert(ctx, &notifyv1.GetAlertRequest{AlertId: id})
	if err != nil || !got.GetRead() || got.GetReadAt().AsTime().Format("15:04:05.999999999") != "06:55:07.148" {
		t.Errorf("%v, %v", got, err)
	}
	_, err = r.client.MarkAlertRead(ctx, &notifyv1.MarkAlertReadRequest{AlertIds: []string{"nope"}})
	wantStatus(t, "malformed id", err, codes.Internal, `invalid input syntax for type uuid: "nope"`)
}

// AC-9 and AC-11: one device is one row, one idempotency key is one delivery.
func TestDatabase_RepeatedRequests(t *testing.T) {
	r, pool := newDatabaseRig(t)
	var ids []string
	for _, owner := range []string{"u-7", "u-8"} {
		resp, err := r.client.RegisterPushSubscription(user(t.Context(), owner), &notifyv1.RegisterPushSubscriptionRequest{Endpoint: deviceURL, P256Dh: "p", Auth: "a"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, resp.GetSubscriptionId())
	}
	if owners := testutil.QueryStrings(t, pool, "SELECT user_id FROM notify.push_subscriptions"); ids[0] != ids[1] || !slices.Equal(owners, []string{"u-8"}) {
		t.Errorf("ids %v, owners %v", ids, owners)
	}
	for _, deleted := range []bool{true, false} {
		resp, err := r.client.UnregisterPushSubscription(t.Context(), &notifyv1.UnregisterPushSubscriptionRequest{Endpoint: deviceURL})
		if err != nil || resp.GetDeleted() != deleted {
			t.Errorf("%v, %v", resp, err)
		}
	}
	ingest := r.as("xstockstrat-ingest")
	for range 2 {
		if _, err := ingest.FanoutWebhook(t.Context(), hookRequest()); err != nil {
			t.Fatal(err)
		}
	}
	rows := testutil.QueryStrings(t, pool, "SELECT concat_ws(' ', state, attempts, source_service, callback_url, payload) FROM notify.webhook_deliveries")
	if !slices.Equal(rows, []string{"pending 0 xstockstrat-ingest " + callback + " {}"}) {
		t.Errorf("%v", rows)
	}
}

// refusing answers every request with 500.
type refusing struct{}

func (refusing) Post(context.Context, urlrule.URL, map[string]string, []byte) (outbound.Response, error) {
	return outbound.Response{Status: 500}, nil
}

func (refusing) PostFollow(context.Context, urlrule.URL, map[string]string, []byte) (outbound.Response, error) {
	return outbound.Response{Status: 500}, nil
}

func TestDatabase_DeadLetterAlertGoesThroughTheService(t *testing.T) {
	r, pool := newDatabaseRig(t)
	store := repository.New(pool)
	if _, err := r.as("xstockstrat-ingest").FanoutWebhook(t.Context(), hookRequest()); err != nil {
		t.Fatal(err)
	}
	stream := r.subscribe(user(t.Context(), "u-7"), &notifyv1.StreamAlertsRequest{})
	cfg := testutil.Config(map[string]any{"webhook.allowed_origins": allowlist, "webhook.max_attempts": 1})
	worker := delivery.NewWebhookWorker(cfg, store, refusing{}, r.urls, r.EmitInternal, "staging")
	worker.Tick(t.Context())
	a, err := stream.Recv()
	if err != nil || a.GetCategory() != "webhook" || a.GetTargetUserId() != "" || a.GetSourceService() != "xstockstrat-notify" {
		t.Fatalf("%v, %v", a, err)
	}
	<-worker.Stop()
	receive(t, "fanout", r.side.sent)
	receive(t, "push", r.side.pushed)
	if got := testutil.QueryStrings(t, pool, "SELECT alert_id::text FROM notify.alerts"); !slices.Equal(got, []string{a.GetAlertId()}) {
		t.Errorf("%v", got)
	}
	if strings.Contains(a.String(), "s3cret") || strings.Contains(r.logs.Text(), "s3cret") {
		t.Error("the callback URL leaked")
	}
}

// readings is a real watcher that notes what every read returned.
type readings struct {
	*config.Watcher
	mu   sync.Mutex
	seen map[string]string // key -> "type value"
}

func (r *readings) note(key, typ string, value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen[key] = fmt.Sprintf("%s %v", typ, value)
}

func (r *readings) GetString(key, def string) string {
	v := r.Watcher.GetString(key, def)
	r.note(key, "string", v)
	return v
}

func (r *readings) GetInt(key string, def int64) int64 {
	v := r.Watcher.GetInt(key, def)
	r.note(key, "int", v)
	return v
}

func (r *readings) GetFloat(key string, def float64) float64 {
	v := r.Watcher.GetFloat(key, def)
	r.note(key, "float", v)
	return v
}

type appKey struct{ asked []string }

func (*appKey) Version() string               { return "1" }
func (*appKey) OnChange(func(string, string)) {}
func (a *appKey) ResolveSecret(_ context.Context, key string) (string, bool, error) {
	a.asked = append(a.asked, key)
	return "k", true, nil
}

type nobody struct{}

func (nobody) List(context.Context) ([]string, error) { return nil, nil }

// C-05: every key the config migrations seed is read, by its seeded type, and the stored value arrives.
func TestDatabase_SeededConfigKeysAreRead(t *testing.T) {
	seeded := map[string]string{} // key -> type
	row := regexp.MustCompile(`\('notify', '(?:notify\.)?([a-z_.]+)', '(\w+)', '[^']*'`)
	for _, number := range []string{"018", "021", "048", "049"} {
		files, _ := filepath.Glob("../../../xstockstrat-config/migrations/" + number + "_*.up.sql")
		if len(files) != 1 {
			t.Fatalf("migration %s: %v", number, files)
		}
		sql, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range row.FindAllStringSubmatch(string(sql), -1) {
			seeded[m[1]] = m[2]
		}
	}
	if seeded["commsgun.app_key"] == "" || len(seeded) != 20 {
		t.Fatalf("%d seeded keys: %v", len(seeded), slices.Sorted(maps.Keys(seeded)))
	}
	delete(seeded, "commsgun.app_key")

	// No value here is its key's default.
	values := map[string]any{"webhook.allowed_origins": allowlist, "commsgun.enqueue_url": "https://hub.example/enqueue",
		"fanout.email_provider": "commsgun", "fanout.min_severity": 1, "push.min_severity": 1, "fanout.min_confidence_threshold": 0.25}
	want := map[string]string{}
	for i, key := range slices.Sorted(maps.Keys(seeded)) {
		if _, set := values[key]; !set {
			if seeded[key] == "string" {
				values[key] = "v-" + key
			} else {
				values[key] = 100 + i
			}
		}
		want[key] = fmt.Sprintf("%s %v", seeded[key], values[key])
	}

	testutil.CaptureLogs(t)
	pool := testutil.SinglePool(t, testutil.DatabaseURL(t))
	store := repository.New(pool)
	if _, err := pool.Exec(t.Context(), `INSERT INTO notify.webhook_deliveries (idempotency_key, callback_url, event_name, payload, source_service)
		VALUES ('k', '`+callback+`', 'e', '{}', 'xstockstrat-ingest')`); err != nil {
		t.Fatal(err)
	}
	cfg := &readings{Watcher: testutil.Config(values), seen: map[string]string{}}
	source := &appKey{}
	secret := delivery.NewSecret(source)
	secret.Start(t.Context())
	if kind, value := secret.State(); kind != email.KeyPresent || value != "k" || !slices.Equal(source.asked, []string{"commsgun.app_key"}) {
		t.Errorf("app key: %v %q, asked %v", kind, value, source.asked)
	}
	var n *Notify
	raise := func(ctx context.Context, req *notifyv1.EmitAlertRequest) error { return n.EmitInternal(ctx, req) }
	urls := &urlrule.Checker{}
	sendgrid := delivery.NewSendGrid(cfg, "key", refusing{})
	emails := delivery.NewCommsgunWorker(cfg, store, secret, delivery.NewCommsgun(cfg, refusing{}), sendgrid, raise)
	hooks := delivery.NewWebhookWorker(cfg, store, refusing{}, urls, raise, "staging")
	fanout := delivery.NewFanout(cfg, delivery.NewSlack("", refusing{}), sendgrid, emails)
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	pusher, err := push.NewDispatcher(cfg, store, nobody{}, nil, push.Keys{
		Subject: "mailto:a@example.com", Public: encode(private.PublicKey().Bytes()), Private: encode(private.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	n = New(store, cfg, urls, fanout, pusher)
	alert := &notifyv1.Alert{AlertId: knownID, Severity: 4, Title: "T", Body: "B",
		Context: &structpb.Struct{Fields: map[string]*structpb.Value{"conviction": structpb.NewNumberValue(0.5)}}}
	fanout.Admit(t.Context(), alert)(t.Context())
	pusher.Dispatch(t.Context(), alert)
	sendgrid.Enabled()
	hooks.Tick(t.Context())
	emails.Tick(t.Context())
	// An attempt that Stop cuts short reads no retry setting.
	const attempted = "SELECT (SELECT sum(attempts) FROM notify.webhook_deliveries) || ' ' || (SELECT sum(attempts) FROM notify.email_outbox)"
	for deadline := time.Now().Add(10 * time.Second); testutil.QueryStrings(t, pool, attempted)[0] != "1 1"; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the attempts were not recorded")
		}
	}
	<-hooks.Stop()
	<-emails.Stop()
	cfg.mu.Lock()
	defer cfg.mu.Unlock()
	if !reflect.DeepEqual(cfg.seen, want) {
		for key := range want {
			if cfg.seen[key] != want[key] {
				t.Errorf("%s: read %q, want %q", key, cfg.seen[key], want[key])
			}
		}
		if len(cfg.seen) != len(want) {
			t.Errorf("keys read: %v", slices.Sorted(maps.Keys(cfg.seen)))
		}
	}
}
