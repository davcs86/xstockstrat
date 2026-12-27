package service

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/repository"
)

const knownID = "0f8fad5b-d9cb-469f-a165-70867728950e"

// ownerCalls are the unary RPCs that act for the x-user-id caller.
var ownerCalls = map[string]func(context.Context, notifyv1.NotifyServiceClient) error{
	"ListAlerts": func(ctx context.Context, c notifyv1.NotifyServiceClient) error {
		_, err := c.ListAlerts(ctx, &notifyv1.ListAlertsRequest{UserId: "body-user"}) //nolint:staticcheck // must be ignored
		return err
	},
	"GetAlert": func(ctx context.Context, c notifyv1.NotifyServiceClient) error {
		_, err := c.GetAlert(ctx, &notifyv1.GetAlertRequest{AlertId: knownID})
		return err
	},
	"AcknowledgeAlert": func(ctx context.Context, c notifyv1.NotifyServiceClient) error {
		_, err := c.AcknowledgeAlert(ctx, &notifyv1.AcknowledgeAlertRequest{AlertId: knownID, UserId: "body-user"}) //nolint:staticcheck // must be ignored
		return err
	},
	"MarkRead": func(ctx context.Context, c notifyv1.NotifyServiceClient) error {
		_, err := c.MarkAlertRead(ctx, &notifyv1.MarkAlertReadRequest{AlertIds: []string{knownID}})
		return err
	},
	"UpsertSubscription": func(ctx context.Context, c notifyv1.NotifyServiceClient) error {
		_, err := c.RegisterPushSubscription(ctx, &notifyv1.RegisterPushSubscriptionRequest{Endpoint: deviceURL, P256Dh: "p", Auth: "a"})
		return err
	},
}

// AC-6: the owner is the header, never the request body.
func TestOwnerComesFromTheHeaderOnly(t *testing.T) {
	for method, call := range ownerCalls {
		t.Run(method, func(t *testing.T) {
			store := &fakeStore{found: true, row: &repository.Alert{ID: knownID, ContextJSON: "{}"}}
			r := newRig(t, store)
			wantStatus(t, "no header", call(t.Context(), r.client), codes.InvalidArgument, "x-user-id header required")
			wantStatus(t, "empty header", call(user(t.Context(), ""), r.client), codes.InvalidArgument, "x-user-id header required")
			if store.calls != nil {
				t.Errorf("statements without an owner: %v", store.calls)
			}
			if err := call(user(t.Context(), "u-7"), r.client); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(store.calls, []string{method}) || !slices.Equal(store.owners, []string{"u-7"}) {
				t.Errorf("statements %v for owners %v", store.calls, store.owners)
			}
		})
	}
}

// The Go client refuses to send these values, so the handler gets them directly.
func TestMalformedOwnerCountsAsAbsent(t *testing.T) {
	for _, value := range []string{" u-7", "u-7 ", "ü-7", "a\tb"} {
		_, err := ownerOf(metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-user-id", value)))
		wantStatus(t, value, err, codes.InvalidArgument, "x-user-id header required")
	}
	got, err := ownerOf(metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-user-id", "a", "x-user-id", "b")))
	if got != "a, b" || err != nil {
		t.Errorf("repeated header = %q, %v", got, err)
	}
}

func TestStatementFailures(t *testing.T) {
	calls := map[string]func(context.Context, notifyv1.NotifyServiceClient) error{
		"InsertAlert": func(ctx context.Context, c notifyv1.NotifyServiceClient) error {
			_, err := c.EmitAlert(ctx, emitRequest())
			return err
		},
		"DeleteSubscription": func(ctx context.Context, c notifyv1.NotifyServiceClient) error {
			_, err := c.UnregisterPushSubscription(ctx, &notifyv1.UnregisterPushSubscriptionRequest{Endpoint: "e"})
			return err
		},
	}
	for name, call := range ownerCalls {
		calls[name] = call
	}
	lines := map[string]string{"InsertAlert": "emitAlert failed", "UpsertSubscription": "registerPushSubscription failed"}
	for method, call := range calls {
		store := &fakeStore{err: &pgconn.PgError{Message: "boom"}}
		r := newRig(t, store)
		wantStatus(t, method, call(user(t.Context(), "u-7"), r.client), codes.Internal, "boom")
		store.err = errors.New("user=x host=y")
		wantStatus(t, method, call(user(t.Context(), "u-7"), r.client), codes.Internal, "database unavailable")
		if line := lines[method]; line != "" {
			found := r.logs.Find(line)
			if len(found) != 2 || found[0].Attrs["error"] != "boom" || found[1].Attrs["error"] != "database unavailable" {
				t.Errorf("%s: %+v", line, found)
			}
		}
		if len(r.side.pushed)+len(r.side.sent) != 0 {
			t.Errorf("%s: a side channel ran after a failed insert", method)
		}
	}
}

func TestPanicAnswersInternal(t *testing.T) {
	r := newRig(t, &fakeStore{insertFn: func() { panic("secret title") }})
	_, err := r.client.EmitAlert(t.Context(), emitRequest())
	wantStatus(t, "panic", err, codes.Internal, "internal error")
	if len(r.logs.Find("handler panicked")) != 1 {
		t.Error("the panic was not logged")
	}
	if _, err := r.client.UnregisterPushSubscription(t.Context(), &notifyv1.UnregisterPushSubscriptionRequest{Endpoint: "e"}); err != nil {
		t.Errorf("the next call: %v", err)
	}
}

// AC-1.
func TestEmitValidation(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	for name, c := range map[string]struct {
		title, body string
		accepted    bool
	}{
		"empty title":                 {"", "b", false},
		"empty body":                  {"t", "", false},
		"blank in ECMAScript's sense": {"\uFEFF\u00A0 ", "b", false},
		"blank body":                  {"t", " \n\t\u3000", false},
		"U+0085 is not blank there":   {"\u0085", "b", true},
		"kept as sent":                {" t ", " b ", true},
	} {
		store.alerts = nil
		_, err := r.client.EmitAlert(t.Context(), emitRequest(func(q *notifyv1.EmitAlertRequest) { q.Title, q.Body = c.title, c.body }))
		if !c.accepted {
			wantStatus(t, name, err, codes.InvalidArgument, "title and body are required")
			if store.alerts != nil {
				t.Errorf("%s: a row was stored", name)
			}
			continue
		}
		if err != nil || len(store.alerts) != 1 || store.alerts[0].Title != c.title || store.alerts[0].Body != c.body {
			t.Errorf("%s: %v, %+v", name, err, store.alerts)
		}
	}
}

func TestEmitStoresAndAnswers(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	begin := time.Now().Truncate(time.Millisecond)
	// No metadata at all: internal callers are not authenticated here.
	resp, err := r.client.EmitAlert(t.Context(), emitRequest(func(q *notifyv1.EmitAlertRequest) {
		q.Tags, q.CorrelationId = []string{"x", "y"}, "c-1"
	}))
	if err != nil {
		t.Fatal(err)
	}
	at := resp.GetCreatedAt().AsTime()
	if id, err := uuid.Parse(resp.GetAlertId()); err != nil || id.Version() != 4 {
		t.Errorf("alert_id %q", resp.GetAlertId())
	}
	if at.Nanosecond()%1_000_000 != 0 || at.Before(begin) || at.After(time.Now()) {
		t.Errorf("created_at %v", at)
	}
	want := repository.NewAlert{ID: resp.GetAlertId(), Severity: 2, Category: "trade", Title: "T", Body: "B",
		SourceService: "xstockstrat-trading", TargetUserID: "u-7", ContextJSON: "{}", Tags: []string{"x", "y"}, CorrelationID: "c-1", CreatedAt: at}
	if !reflect.DeepEqual(store.alerts, []repository.NewAlert{want}) {
		t.Errorf("stored %+v, want %+v", store.alerts, want)
	}
}

// The cleaned context is one value: the row, the stream and the side channels all get it.
func TestEmitNormalizesOnce(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	stream := r.subscribe(user(t.Context(), "u-7"), &notifyv1.StreamAlertsRequest{})
	object := func(fields map[string]*structpb.Value) *structpb.Value {
		return structpb.NewStructValue(&structpb.Struct{Fields: fields})
	}
	number := structpb.NewNumberValue
	raw := object(map[string]*structpb.Value{
		"a": number(1), "__proto__": object(map[string]*structpb.Value{"x": number(1)}),
		"nested": object(map[string]*structpb.Value{"__proto__": number(5), "k": structpb.NewStringValue("v")}),
		"inf":    number(math.Inf(1)), "none": {},
	}).GetStructValue()
	if _, err := r.client.EmitAlert(t.Context(), emitRequest(func(q *notifyv1.EmitAlertRequest) { q.Severity, q.Context = 99, raw })); err != nil {
		t.Fatal(err)
	}
	if got, want := store.alerts[0].ContextJSON, `{"a":1,"inf":null,"nested":{"k":"v"}}`; got != want || store.alerts[0].Severity != -1 {
		t.Errorf("stored severity %d, context %s", store.alerts[0].Severity, got)
	}
	want := object(map[string]*structpb.Value{"a": number(1), "inf": number(math.Inf(1)),
		"nested": object(map[string]*structpb.Value{"k": structpb.NewStringValue("v")})}).GetStructValue()
	streamed, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	sent, pushed := receive(t, "fanout", r.side.sent).alert, receive(t, "push", r.side.pushed).alert
	for name, a := range map[string]*notifyv1.Alert{"stream": streamed, "fanout": sent, "push": pushed} {
		if a.GetSeverity() != -1 || !proto.Equal(a.GetContext(), want) {
			t.Errorf("%s: severity %d, context %v", name, a.GetSeverity(), a.GetContext())
		}
	}
	if line := r.logs.Find("Alert emitted"); len(line) != 1 || line[0].Attrs["severity"] != "UNRECOGNIZED" {
		t.Errorf("%+v", line)
	}
}

// AC-3: an alert is queued on the stream before the emit returns; the log line counts what was queued.
func TestEmitQueuesBeforeItReturns(t *testing.T) {
	r := newRig(t, &fakeStore{})
	r.subscribe(user(t.Context(), "u-7"), &notifyv1.StreamAlertsRequest{})
	r.subscribe(user(t.Context(), "u-8"), &notifyv1.StreamAlertsRequest{})
	resp, err := r.EmitAlert(t.Context(), emitRequest())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"alertId": resp.GetAlertId(), "category": "trade", "severity": "ALERT_SEVERITY_WARNING", "delivered": int64(1)}
	if line := r.logs.Find("Alert emitted"); len(line) != 1 || !reflect.DeepEqual(line[0].Attrs, want) {
		t.Errorf("%+v, want %v", line, want)
	}
}

func TestSideChannelsNeverHoldTheAnswer(t *testing.T) {
	r := newRig(t, &fakeStore{})
	r.side.block = make(chan struct{})
	t.Cleanup(func() { close(r.side.block) })
	stream := r.subscribe(user(t.Context(), "u-7"), &notifyv1.StreamAlertsRequest{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for range 3 {
		resp, err := r.client.EmitAlert(ctx, emitRequest())
		if err != nil {
			t.Fatal(err)
		}
		if a, err := stream.Recv(); err != nil || a.GetAlertId() != resp.GetAlertId() {
			t.Errorf("%v, %v", a, err)
		}
		receive(t, "fanout", r.side.sent)
		receive(t, "push", r.side.pushed)
	}
}

func TestSideChannelContext(t *testing.T) {
	r := newRig(t, &fakeStore{})
	r.side.block = make(chan struct{})
	defer close(r.side.block)
	span := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}})
	ctx, cancel := context.WithCancel(trace.ContextWithSpanContext(t.Context(), span))
	ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("x-trace-id", "t-1"))
	if _, err := r.EmitAlert(ctx, emitRequest(func(q *notifyv1.EmitAlertRequest) { q.TargetUserId = "" })); err != nil {
		t.Fatal(err)
	}
	cancel()
	for name, call := range map[string]sideCall{"fanout": receive(t, "fanout", r.side.sent), "push": receive(t, "push", r.side.pushed)} {
		md, _ := metadata.FromIncomingContext(call.ctx)
		if call.ctx.Err() != nil || !slices.Equal(md.Get("x-trace-id"), []string{"t-1"}) || !trace.SpanContextFromContext(call.ctx).Equal(span) {
			t.Errorf("%s: error %v, metadata %v", name, call.ctx.Err(), md)
		}
	}
}

func TestGatedAlertIsStillPushed(t *testing.T) {
	r := newRig(t, &fakeStore{})
	r.side.refuse = true
	if _, err := r.client.EmitAlert(t.Context(), emitRequest()); err != nil {
		t.Fatal(err)
	}
	receive(t, "push", r.side.pushed)
	if len(r.side.sent) != 0 {
		t.Error("the refused alert was sent")
	}
}

func TestInternalAlert(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	stream := r.subscribe(user(t.Context(), "anyone"), &notifyv1.StreamAlertsRequest{})
	req := &notifyv1.EmitAlertRequest{Severity: 2, Category: "webhook", Title: "T", Body: "B", SourceService: "xstockstrat-notify"}
	if err := r.EmitInternal(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	row := store.alerts[0]
	if row.TargetUserID != "" || row.CorrelationID != "" || row.ContextJSON != "{}" || len(row.Tags) != 0 {
		t.Errorf("%+v", row)
	}
	if a, err := stream.Recv(); err != nil || a.GetContext() != nil || a.GetCategory() != "webhook" {
		t.Errorf("%v, %v", a, err)
	}
	receive(t, "fanout", r.side.sent)
	if md, ok := metadata.FromIncomingContext(receive(t, "push", r.side.pushed).ctx); ok {
		t.Errorf("metadata %v", md)
	}
	store.err = errors.New("down")
	if err := r.EmitInternal(t.Context(), req); !errors.Is(err, store.err) || r.logs.Find("emitAlert failed") != nil {
		t.Errorf("a failed insert: %v", err)
	}
}

func TestListAlertsRequest(t *testing.T) {
	store := &fakeStore{rows: []repository.Alert{{ID: "a", Severity: 77, ContextJSON: `{"k":1}`}, {ID: "b"}}}
	r := newRig(t, store)
	for _, req := range []*notifyv1.ListAlertsRequest{{}, {Limit: -3, UnreadOnly: true}, {Limit: 200}, {Limit: 201}, {Limit: math.MaxInt32}} { // feature 412 AC-1, AC-2
		resp, err := r.client.ListAlerts(user(t.Context(), "u-7"), req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.GetUnreadCount() != 7 || resp.GetNextPageToken() != "" || len(resp.GetAlerts()) != 2 ||
			resp.GetAlerts()[0].GetSeverity() != -1 || resp.GetAlerts()[0].GetContext() != nil {
			t.Errorf("%v", resp)
		}
	}
	if !slices.Equal(store.limits, []int64{50, 50, 200, 200, 200}) || !slices.Equal(store.unread, []bool{false, true, false, false, false}) {
		t.Errorf("limits %v, unread only %v", store.limits, store.unread)
	}
}

// AC-6: the three cases cannot be told apart.
func TestUnknownAlerts(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	ctx := user(t.Context(), "u-7")
	for _, id := range []string{"", "not-a-uuid", knownID + "\n", "{" + knownID + "}", knownID, strings.ToUpper(knownID)} {
		_, getErr := r.client.GetAlert(ctx, &notifyv1.GetAlertRequest{AlertId: id})
		_, ackErr := r.client.AcknowledgeAlert(ctx, &notifyv1.AcknowledgeAlertRequest{AlertId: id})
		wantStatus(t, "GetAlert "+id, getErr, codes.NotFound, "alert not found")
		wantStatus(t, "AcknowledgeAlert "+id, ackErr, codes.NotFound, "alert not found")
	}
	// Only the two well-formed spellings reach the database.
	if want := []string{"GetAlert", "AcknowledgeAlert", "GetAlert", "AcknowledgeAlert"}; !slices.Equal(store.calls, want) {
		t.Errorf("statements %v", store.calls)
	}
	store.found = true
	if resp, err := r.client.AcknowledgeAlert(ctx, &notifyv1.AcknowledgeAlertRequest{AlertId: knownID}); err != nil || !resp.GetSuccess() {
		t.Errorf("%v, %v", resp, err)
	}
}

func TestMarkNothingRead(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	if _, err := r.client.MarkAlertRead(user(t.Context(), "u-7"), &notifyv1.MarkAlertReadRequest{}); err != nil || store.calls != nil {
		t.Errorf("%v, statements %v", err, store.calls)
	}
}

const (
	deviceURL       = "https://push.example/send/abc"
	endpointRefusal = "endpoint is not a push service URL"
)

// Feature 408 AC-1: the endpoint is a URL notify will POST to, so no other shape is stored.
func TestRegisterRefusesAnEndpointNoPushServiceIssues(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	for _, endpoint := range []string{"https://10.0.0.5:8443/x", "https://10.0.0.5/x", "https://[::1]/x", "https://push.example:8443/x", "http://push.example/x", "not a url"} {
		_, err := r.client.RegisterPushSubscription(user(t.Context(), "u-7"), &notifyv1.RegisterPushSubscriptionRequest{Endpoint: endpoint, P256Dh: "p", Auth: "a"})
		wantStatus(t, endpoint, err, codes.InvalidArgument, endpointRefusal)
	}
	if store.calls != nil {
		t.Errorf("statements %v", store.calls)
	}
}

func TestSubscriptions(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	ctx := user(t.Context(), "u-7")
	for _, req := range []*notifyv1.RegisterPushSubscriptionRequest{{P256Dh: "p", Auth: "a"}, {Endpoint: "e", Auth: "a"}, {Endpoint: "e", P256Dh: "p"}} {
		_, err := r.client.RegisterPushSubscription(ctx, req)
		wantStatus(t, req.String(), err, codes.InvalidArgument, "endpoint, p256dh and auth are required")
	}
	if store.calls != nil {
		t.Errorf("statements %v", store.calls)
	}
	resp, err := r.client.RegisterPushSubscription(ctx, &notifyv1.RegisterPushSubscriptionRequest{Endpoint: deviceURL, P256Dh: "p", Auth: "a", UserAgent: "ua"})
	if err != nil || resp.GetSubscriptionId() != "sub-1" {
		t.Errorf("%v, %v", resp, err)
	}
	// No header: an endpoint alone proves possession.
	for _, found := range []bool{false, true} {
		store.found = found
		resp, err := r.client.UnregisterPushSubscription(t.Context(), &notifyv1.UnregisterPushSubscriptionRequest{Endpoint: "gone"})
		if err != nil || resp.GetDeleted() != found {
			t.Errorf("%v, %v", resp, err)
		}
	}
	want := []repository.Subscription{{Endpoint: deviceURL, P256dh: "p", Auth: "a"}, {Endpoint: "gone"}, {Endpoint: "gone"}}
	if !reflect.DeepEqual(store.devices, want) || !slices.Equal(store.agents, []string{"ua"}) {
		t.Errorf("%+v %v", store.devices, store.agents)
	}
}

func TestStoredContext(t *testing.T) {
	number := structpb.NewNumberValue
	for text, want := range map[string]map[string]*structpb.Value{
		`null`: {},
		`{}`:   {},
		`{"a":1e400,"b":-1e400,"c":0.1,"d":null,"__proto__":1}`: {
			"a": number(math.Inf(1)), "b": number(math.Inf(-1)), "c": number(0.1), "d": structpb.NewNullValue()},
		`{"l":[true,"s",{"__proto__":2,"k":[]}]}`: {"l": structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{
			structpb.NewBoolValue(true), structpb.NewStringValue("s"),
			structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{"k": structpb.NewListValue(&structpb.ListValue{})}}),
		}})},
	} {
		got, err := contextOf(text)
		if err != nil || got == nil || !proto.Equal(got, &structpb.Struct{Fields: want}) {
			t.Errorf("%s = %v, %v", text, got, err)
		}
	}
	if _, err := contextOf("{"); err == nil {
		t.Error("broken JSON was accepted")
	}
}
