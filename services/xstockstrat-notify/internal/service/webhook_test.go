package service

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
)

const callback = "https://HOOKS.example.com/s3cret/path"

func hookRequest(change ...func(*notifyv1.FanoutWebhookRequest)) *notifyv1.FanoutWebhookRequest {
	req := &notifyv1.FanoutWebhookRequest{CallbackUrl: callback, EventName: "backfill.done", IdempotencyKey: "backfill:j1:done"}
	for _, f := range change {
		f(req)
	}
	return req
}

// AC-11: only the certificate authorizes, and it is judged before anything else.
func TestWebhookCaller(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	spoofed := metadata.AppendToOutgoingContext(t.Context(), "x-internal-caller", "ingest", "x-user-id", "xstockstrat-ingest")
	for _, names := range [][]string{{"xstockstrat-ui"}, {"xstockstrat-agent"}, {"xstockstrat-ingest.evil"}, {"not-xstockstrat-ingest"}} {
		_, err := r.as(names...).FanoutWebhook(spoofed, hookRequest(func(q *notifyv1.FanoutWebhookRequest) { q.CallbackUrl = "bad" }))
		wantStatus(t, names[0], err, codes.PermissionDenied, "peer not authorized for FanoutWebhook")
	}
	_, err := r.FanoutWebhook(t.Context(), hookRequest())
	wantStatus(t, "no peer", err, codes.PermissionDenied, "peer not authorized for FanoutWebhook")
	if store.calls != nil {
		t.Errorf("statements %v", store.calls)
	}
	if _, err := r.as("other", "xstockstrat-ingest").FanoutWebhook(t.Context(), hookRequest()); err != nil {
		t.Error(err)
	}
	if len(store.hooks) != 1 || store.hooks[0].SourceService != "xstockstrat-ingest" {
		t.Errorf("%+v", store.hooks)
	}
}

// AC-11: each request breaks its own rule and every later one.
func TestWebhookValidationOrder(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	ingest := r.as("xstockstrat-ingest")
	text := func(n int) *structpb.Struct { // JSON text of exactly n bytes
		return &structpb.Struct{Fields: map[string]*structpb.Value{"k": structpb.NewStringValue(strings.Repeat("x", n-len(`{"k":""}`)))}}
	}
	const names = "event_name and idempotency_key are required (max 256 characters)"
	for name, c := range map[string]struct {
		change  func(*notifyv1.FanoutWebhookRequest)
		message string // "" when accepted
		stored  bool
	}{
		"URL rule": {func(q *notifyv1.FanoutWebhookRequest) {
			q.CallbackUrl, q.ValidateOnly, q.EventName = "http://hooks.example.com/s3cret", true, ""
		}, "callback_url rejected: scheme", false},
		"origin": {func(q *notifyv1.FanoutWebhookRequest) { q.CallbackUrl = "https://other.example/s3cret" }, "callback_url rejected: origin_not_allowed", false},
		"validate_only": {func(q *notifyv1.FanoutWebhookRequest) {
			q.ValidateOnly, q.EventName, q.IdempotencyKey, q.Payload = true, "", "", text(70_000)
		}, "", false},
		"no event name":       {func(q *notifyv1.FanoutWebhookRequest) { q.EventName, q.Payload = "", text(65_537) }, names, false},
		"no idempotency key":  {func(q *notifyv1.FanoutWebhookRequest) { q.IdempotencyKey = "" }, names, false},
		"257 characters":      {func(q *notifyv1.FanoutWebhookRequest) { q.EventName = strings.Repeat("é", 257) }, names, false},
		"129 surrogate pairs": {func(q *notifyv1.FanoutWebhookRequest) { q.IdempotencyKey = strings.Repeat("😀", 129) }, names, false},
		"65537 bytes":         {func(q *notifyv1.FanoutWebhookRequest) { q.Payload = text(65_537) }, "payload exceeds 65536 bytes", false},
		"the limits": {func(q *notifyv1.FanoutWebhookRequest) {
			q.EventName, q.IdempotencyKey, q.Payload = strings.Repeat("é", 256), strings.Repeat("😀", 128), text(65_536)
		}, "", true},
	} {
		store.hooks = nil
		_, err := ingest.FanoutWebhook(t.Context(), hookRequest(c.change))
		if c.message != "" {
			wantStatus(t, name, err, codes.InvalidArgument, c.message)
		} else if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if (len(store.hooks) == 1) != c.stored {
			t.Errorf("%s: stored %d rows", name, len(store.hooks))
		}
	}
	if strings.Contains(r.logs.Text(), "s3cret") {
		t.Error("a callback URL was logged")
	}
}

func TestWebhookIsStoredAsReceived(t *testing.T) {
	store := &fakeStore{}
	r := newRig(t, store)
	ingest := r.as("xstockstrat-ingest")
	payload := &structpb.Struct{Fields: map[string]*structpb.Value{"n": structpb.NewNumberValue(1), "__proto__": structpb.NewNumberValue(2)}}
	for _, p := range []*structpb.Struct{payload, nil} {
		if _, err := ingest.FanoutWebhook(t.Context(), hookRequest(func(q *notifyv1.FanoutWebhookRequest) { q.Payload = p })); err != nil {
			t.Fatal(err)
		}
	}
	want := repository.NewDelivery{IdempotencyKey: "backfill:j1:done", CallbackURL: callback, EventName: "backfill.done",
		PayloadJSON: `{"n":1}`, SourceService: "xstockstrat-ingest"}
	second := want
	second.PayloadJSON = "{}"
	if !reflect.DeepEqual(store.hooks, []repository.NewDelivery{want, second}) {
		t.Errorf("%+v", store.hooks)
	}
}

func TestWebhookInsertFailure(t *testing.T) {
	r := newRig(t, &fakeStore{err: errors.New("user=x host=y")})
	_, err := r.as("xstockstrat-ingest").FanoutWebhook(t.Context(), hookRequest())
	wantStatus(t, "insert", err, codes.Internal, "webhook delivery could not be stored")
	want := map[string]any{"error": "database unavailable", "origin": "hooks.example.com:443"}
	if lines := r.logs.Find("fanoutWebhook failed"); len(lines) != 1 || !reflect.DeepEqual(lines[0].Attrs, want) {
		t.Errorf("%+v", lines)
	}
}

func TestAllowlistIsReadPerCall(t *testing.T) {
	r := newRig(t, &fakeStore{})
	ingest := r.as("xstockstrat-ingest")
	r.cfg = testutil.Config(nil)
	_, err := ingest.FanoutWebhook(t.Context(), hookRequest())
	wantStatus(t, "empty allowlist", err, codes.InvalidArgument, "callback_url rejected: origin_not_allowed")
}
