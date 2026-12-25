package service

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/sources"
	"github.com/xstockstrat/ingest/internal/testdata"
)

const (
	register   = ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_REGISTER
	update     = ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_UPDATE
	reactivate = ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_REACTIVATE
	deactivate = ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_DEACTIVATE

	create         = commonv1.TemplateOperation_TEMPLATE_OPERATION_CREATE
	updateTemplate = commonv1.TemplateOperation_TEMPLATE_OPERATION_UPDATE
	retire         = commonv1.TemplateOperation_TEMPLATE_OPERATION_RETIRE
)

var errDB = errors.New("db down")

func signal(edit ...func(*ingestv1.ExternalSignal)) *ingestv1.IngestSignalRequest {
	s := &ingestv1.ExternalSignal{Source: "news", Symbol: "aapl", Direction: "buy", Conviction: 0.8, ValidFrom: timestamppb.New(fixedTime)}
	for _, fn := range edit {
		fn(s)
	}
	return &ingestv1.IngestSignalRequest{Signal: s}
}

func manage(op ingestv1.SignalSourceOperation, slug string, edit ...func(*ingestv1.ManageSignalSourceRequest)) *ingestv1.ManageSignalSourceRequest {
	req := &ingestv1.ManageSignalSourceRequest{OperationEnum: op, Source: &ingestv1.SignalSource{Slug: slug, SourceType: "derived"}}
	for _, fn := range edit {
		fn(req)
	}
	return req
}

func template(op commonv1.TemplateOperation, id string) *ingestv1.ManageTemplateRequest {
	return &ingestv1.ManageTemplateRequest{Operation: op, Template: &ingestv1.SourceTemplate{
		Meta:    &commonv1.TemplateMeta{TemplateId: id, Name: "N", Description: "D"},
		Payload: &ingestv1.SignalSource{SourceType: "derived", DisplayName: "Feed"},
	}}
}

// seed fills the store with one row of everything the refusals below need.
func seed(s *store) {
	s.jobs = []backfill.JobRow{{JobID: job1, Symbols: []string{"AAPL"}, Status: backfill.StatusQueued}, {JobID: job2, Status: backfill.StatusPartial}}
	s.sources = []sources.Row{
		{UserID: "system", Slug: "fundamentals", SourceType: "derived", Active: true},
		{UserID: "u-7", Slug: "news", SourceType: "derived", Active: true},
		{UserID: "u-9", Slug: "theirs", SourceType: "derived", Active: true},
	}
	s.templates = []sources.TemplateRow{
		{TemplateID: "tpl-sys", CreatedBy: "system", Payload: `{"source_type": "derived", "slug": "from-tpl"}`, Version: 3},
		{TemplateID: "tpl-own", CreatedBy: "u-1", Payload: `{"source_type": "derived"}`, Version: 1},
		{TemplateID: "tpl-old", CreatedBy: "u-1", Payload: `{"source_type": "derived"}`, RetiredAt: &fixedTime},
	}
}

func days(n int) *commonv1.TimeRange {
	return &commonv1.TimeRange{Start: timestamppb.New(fixedTime.AddDate(0, 0, -n)), End: timestamppb.New(fixedTime)}
}

func selfServe(symbols ...string) *ingestv1.TriggerBackfillRequest {
	return &ingestv1.TriggerBackfillRequest{Symbols: symbols, Range: days(30), FillMode: ingestv1.FillMode_FILL_MODE_GAPS_ONLY}
}

// Every refusal a handler makes, with its literal text (FR-1, FR-2, FR-3, FR-4).
func TestRefusals(t *testing.T) {
	call := func(fn func(*harness, *testing.T) error) func(*harness, *testing.T) error { return fn }
	callback := func(peerErr error) func(*harness, *testing.T) error {
		return func(h *harness, t *testing.T) error {
			h.store.Fail("fanout", peerErr)
			_, err := h.TriggerBackfill(asAdmin(t), &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}, CallbackUrl: "https://h.example/s3cret"})
			return err
		}
	}
	source := func(user string, req *ingestv1.ManageSignalSourceRequest) func(*harness, *testing.T) error {
		return func(h *harness, t *testing.T) error {
			_, err := h.ManageSignalSource(caller(t, user, "7", "x-internal-caller", "analysis-fundsignal"), req)
			return err
		}
	}
	tpl := func(req *ingestv1.ManageTemplateRequest) func(*harness, *testing.T) error {
		return func(h *harness, t *testing.T) error { _, err := h.ManageTemplate(asAdmin(t), req); return err }
	}
	instantiate := func(req *ingestv1.InstantiateTemplateRequest) func(*harness, *testing.T) error {
		return func(h *harness, t *testing.T) error { _, err := h.InstantiateTemplate(asUser(t), req); return err }
	}
	ingest := func(req *ingestv1.IngestSignalRequest) func(*harness, *testing.T) error {
		return func(h *harness, t *testing.T) error { _, err := h.IngestSignal(asUser(t), req); return err }
	}
	for name, tc := range map[string]struct {
		call    func(*harness, *testing.T) error
		code    codes.Code
		message string
	}{
		"self-serve outside the envelope": {call(func(h *harness, t *testing.T) error {
			_, err := h.TriggerBackfill(asUser(t), selfServe("AAPL", "MSFT"))
			return err
		}), codes.PermissionDenied, "self-serve backfill denied: multi_symbol"},
		"self-serve range": {call(func(h *harness, t *testing.T) error {
			req := selfServe("AAPL")
			req.Range = days(731)
			_, err := h.TriggerBackfill(asUser(t), req)
			return err
		}), codes.PermissionDenied, "self-serve backfill denied: range_too_long (max 730 days)"},
		"self-serve without a user": {call(func(h *harness, t *testing.T) error {
			_, err := h.TriggerBackfill(caller(t, "", ""), selfServe("NVDA"))
			return err
		}), codes.PermissionDenied, "self-serve backfill denied: no_user"},
		"self-serve duplicate": {call(func(h *harness, t *testing.T) error {
			_, err := h.TriggerBackfill(asUser(t), selfServe("AAPL"))
			return err
		}), codes.AlreadyExists, "a backfill for AAPL is already queued or running"},
		"timeframe": {call(func(h *harness, t *testing.T) error {
			_, err := h.TriggerBackfill(asAdmin(t), &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}, Timeframe: "1h"}) //nolint:staticcheck // legacy field
			return err
		}), codes.InvalidArgument, "timeframe '1h' not supported; only '1d' is servable"},
		"callback refused":                  {callback(status.Error(codes.InvalidArgument, "host not allowed 100%")), codes.InvalidArgument, "host not allowed 100%"},
		"callback refused without a reason": {callback(status.Error(codes.InvalidArgument, "")), codes.InvalidArgument, "callback_url rejected"},
		"callback caller gate": {callback(status.Error(codes.PermissionDenied, "who?")), codes.FailedPrecondition,
			"callback_url could not be validated: notify refused ingest as a FanoutWebhook caller (caller-gate misconfiguration); no job was created"},
		"callback unreachable": {callback(status.Error(codes.Unavailable, "down")), codes.Unavailable, "callback_url could not be validated; no job was created"},
		"unknown job": {call(func(h *harness, t *testing.T) error {
			_, err := h.GetBackfillStatus(caller(t, "", ""), &ingestv1.GetBackfillStatusRequest{JobId: "nope"})
			return err
		}), codes.NotFound, "job nope not found"},
		"cancel without admin": {call(func(h *harness, t *testing.T) error {
			_, err := h.CancelBackfill(caller(t, "u-7", "3"), &ingestv1.CancelBackfillRequest{JobId: job1})
			return err
		}), codes.PermissionDenied, "admin scope required"},
		"cancel unknown job": {call(func(h *harness, t *testing.T) error {
			_, err := h.CancelBackfill(asAdmin(t), &ingestv1.CancelBackfillRequest{JobId: "nope"})
			return err
		}), codes.NotFound, "job nope not found"},
		"cancel finished job": {call(func(h *harness, t *testing.T) error {
			_, err := h.CancelBackfill(asAdmin(t), &ingestv1.CancelBackfillRequest{JobId: job2})
			return err
		}), codes.FailedPrecondition, "job not cancelable in state BACKFILL_STATUS_PARTIAL"},

		"no user": {call(func(h *harness, t *testing.T) error {
			_, err := h.IngestSignal(caller(t, "", "7"), signal())
			return err
		}), codes.Unauthenticated, "x-user-id required"},
		"system without the grant": {call(func(h *harness, t *testing.T) error {
			_, err := h.QuerySignals(caller(t, "system", "", "x-internal-caller", "analysis-fundsignal"), &ingestv1.QuerySignalsRequest{})
			return err
		}), codes.PermissionDenied, "x-user-id 'system' is not granted QuerySignals"},
		"signal without a symbol": {ingest(signal(func(s *ingestv1.ExternalSignal) { s.Symbol = "" })), codes.InvalidArgument, "source, symbol, and direction are required"},
		"absent signal":           {ingest(&ingestv1.IngestSignalRequest{}), codes.InvalidArgument, "source, symbol, and direction are required"},
		"direction":               {ingest(signal(func(s *ingestv1.ExternalSignal) { s.Direction = "long" })), codes.InvalidArgument, "direction must be one of {'buy', 'sell', 'hold', 'watchlist'}"},
		"conviction":              {ingest(signal(func(s *ingestv1.ExternalSignal) { s.Conviction = math.NaN() })), codes.InvalidArgument, "conviction must be between 0.0 and 1.0"},
		"foreign source":          {ingest(signal(func(s *ingestv1.ExternalSignal) { s.Source = "theirs" })), codes.NotFound, "source 'theirs' not found"},
		"signal not stored": {call(func(h *harness, t *testing.T) error {
			h.store.Fail("InsertSignal", errDB)
			_, err := h.IngestSignal(asUser(t), signal())
			return err
		}), codes.Internal, "database error: db down"},
		"dedup claim lost": {call(func(h *harness, t *testing.T) error {
			h.store.duplicate = true
			_, err := h.IngestSignal(asUser(t), signal())
			return err
		}), codes.Internal, "dedup claim lost"},
		"signals not read": {call(func(h *harness, t *testing.T) error {
			h.store.Fail("Signals", errDB)
			_, err := h.QuerySignals(asUser(t), &ingestv1.QuerySignalsRequest{})
			return err
		}), codes.Internal, "database error: db down"},

		"source operation":       {source("u-7", manage(0, "news")), codes.InvalidArgument, "unknown operation: must be register, update, reactivate, or deactivate"},
		"register own slug":      {source("u-7", manage(register, "news")), codes.AlreadyExists, "source 'news' already exists"},
		"register reserved slug": {source("u-7", manage(register, "fundamentals")), codes.AlreadyExists, "source 'fundamentals' already exists"},
		"system register":        {source("system", manage(register, "news")), codes.FailedPrecondition, "slug 'news' is already held by a user"},
		"register invalid": {source("u-7", manage(register, "mcp", func(r *ingestv1.ManageSignalSourceRequest) {
			r.Source.SourceType = "mcp_client"
			r.Source.ConfigJson = must(structpb.NewStruct(map[string]any{"mcp_endpoint": "https://m.example/mcp", "mcp_tool": "t"}))(t)
		})), codes.InvalidArgument, "mcp_client source requires credentials_ref"},
		"conflict before validity": {source("u-7", manage(register, "news", func(r *ingestv1.ManageSignalSourceRequest) { r.Source.ReliabilityWeight = new(2.0) })), codes.AlreadyExists, "source 'news' already exists"},
		"update missing":           {source("u-7", manage(update, "gone")), codes.NotFound, "source 'gone' not found"},
		"update foreign":           {source("u-7", manage(update, "theirs")), codes.NotFound, "source 'theirs' not found"},
		"update system":            {source("u-7", manage(update, "fundamentals")), codes.PermissionDenied, "system source 'fundamentals' is read-only"},
		"reactivate system":        {source("u-7", manage(reactivate, "fundamentals")), codes.PermissionDenied, "system source 'fundamentals' is read-only"},
		"deactivate system":        {source("u-7", manage(deactivate, "fundamentals")), codes.PermissionDenied, "system source 'fundamentals' is read-only"},
		"deactivate foreign":       {source("u-7", manage(deactivate, "theirs")), codes.NotFound, "source 'theirs' not found"},
		"system deactivates user":  {source("system", manage(deactivate, "news")), codes.NotFound, "source 'news' not found"},
		"update active": {source("u-7", manage(update, "news", func(r *ingestv1.ManageSignalSourceRequest) {
			r.UpdateMask = &fieldmaskpb.FieldMask{Paths: []string{"active"}}
		})), codes.InvalidArgument, "cannot update column-authoritative field(s) ['active'] via update_mask; use reactivate/deactivate for `active`"},
		"update raced by a delete": {call(func(h *harness, t *testing.T) error {
			h.store.OnCall(func(c string) error {
				if c == "UpdateSource" {
					h.store.sources = nil
				}
				return nil
			})
			_, err := h.ManageSignalSource(asUser(t), manage(update, "news"))
			return err
		}), codes.NotFound, "source 'news' not found"},

		"template without admin": {call(func(h *harness, t *testing.T) error {
			_, err := h.ManageTemplate(asUser(t), template(create, "t"))
			return err
		}), codes.PermissionDenied, "admin scope required"},
		"template without id":     {tpl(template(create, "")), codes.InvalidArgument, "template_id required"},
		"template operation":      {tpl(template(0, "tpl-sys")), codes.InvalidArgument, "unknown operation: must be create, update, or retire"},
		"update system template":  {tpl(template(updateTemplate, "tpl-sys")), codes.PermissionDenied, "system template 'tpl-sys' is read-only"},
		"retire system template":  {tpl(template(retire, "tpl-sys")), codes.PermissionDenied, "system template 'tpl-sys' is read-only"},
		"template taken":          {tpl(template(create, "tpl-own")), codes.AlreadyExists, "template 'tpl-own' already exists"},
		"update missing template": {tpl(template(updateTemplate, "gone")), codes.NotFound, "template 'gone' not found"},
		"retire unnamed template": {tpl(template(retire, "")), codes.NotFound, "template '' not found"},
		"invalid template payload": {tpl(func() *ingestv1.ManageTemplateRequest {
			req := template(updateTemplate, "tpl-own")
			req.Template.Payload.ReliabilityWeight = new(1.5)
			return req
		}()), codes.InvalidArgument, "reliability_weight must be between 0.0 and 1.0"},
		"instantiate missing":      {instantiate(&ingestv1.InstantiateTemplateRequest{TemplateId: "gone"}), codes.NotFound, "template 'gone' not found"},
		"instantiate retired":      {instantiate(&ingestv1.InstantiateTemplateRequest{TemplateId: "tpl-old"}), codes.NotFound, "template 'tpl-old' not found"},
		"instantiate without slug": {instantiate(&ingestv1.InstantiateTemplateRequest{TemplateId: "tpl-own"}), codes.InvalidArgument, "slug is required"},
		"instantiate taken slug":   {instantiate(&ingestv1.InstantiateTemplateRequest{TemplateId: "tpl-own", Slug: "news"}), codes.AlreadyExists, "source 'news' already exists"},

		"unaudited admin read": {call(func(h *harness, t *testing.T) error {
			h.store.Fail("event audit.admin_read", status.Error(codes.DeadlineExceeded, "slow"))
			_, err := h.ListSignalSources(asAdmin(t), &ingestv1.ListSignalSourcesRequest{OwnerUserId: "u-7"})
			return err
		}), codes.Unavailable, "audit.admin_read append failed: rpc error: code = DeadlineExceeded desc = slow"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			seed(h.store)
			wantStatus(t, tc.call(h, t), tc.code, tc.message)
			for _, write := range []string{"InsertJob", "UpdateJob", "event ingest", "MarkSourceFed", "CreateTemplate"} {
				if calls := h.store.Matching(write); len(calls) > 0 {
					t.Errorf("a refused call still made %v", calls)
				}
			}
		})
	}
}

// A database error without a rule of its own is UNKNOWN on every RPC that reads or writes.
func TestDatabaseErrorsAreUnhandled(t *testing.T) {
	for name, tc := range map[string]struct {
		fails string
		call  func(h *harness, user, admin context.Context) error
	}{
		"insert": {"InsertJob", func(h *harness, _, a context.Context) error {
			_, err := h.TriggerBackfill(a, selfServe("X"))
			return err
		}},
		"self-serve": {"InsertSelfServeJob", func(h *harness, u, _ context.Context) error {
			_, err := h.TriggerBackfill(u, selfServe("X"))
			return err
		}},
		"status": {"Job", func(h *harness, u, _ context.Context) error {
			_, err := h.GetBackfillStatus(u, &ingestv1.GetBackfillStatusRequest{JobId: job1})
			return err
		}},
		"list": {"ListJobs", func(h *harness, u, _ context.Context) error {
			_, err := h.ListBackfillJobs(u, &ingestv1.ListBackfillJobsRequest{})
			return err
		}},
		"cancel": {"UpdateJob", func(h *harness, _, a context.Context) error {
			_, err := h.CancelBackfill(a, &ingestv1.CancelBackfillRequest{JobId: job1})
			return err
		}},
		"source lookup": {"SourceIsActive", func(h *harness, u, _ context.Context) error { _, err := h.IngestSignal(u, signal()); return err }},
		"sources": {"Sources", func(h *harness, u, _ context.Context) error {
			_, err := h.ListSignalSources(u, &ingestv1.ListSignalSourcesRequest{})
			return err
		}},
		"register": {"RegisterSource", func(h *harness, u, _ context.Context) error {
			_, err := h.ManageSignalSource(u, manage(register, "x"))
			return err
		}},
		"stored source": {"Source", func(h *harness, u, _ context.Context) error {
			_, err := h.ManageSignalSource(u, manage(update, "news"))
			return err
		}},
		"update source": {"UpdateSource", func(h *harness, u, _ context.Context) error {
			_, err := h.ManageSignalSource(u, manage(update, "news"))
			return err
		}},
		"deactivate": {"SetSourceActive", func(h *harness, u, _ context.Context) error {
			_, err := h.ManageSignalSource(u, manage(deactivate, "news"))
			return err
		}},
		"slug holders": {"SlugHolders", func(h *harness, u, _ context.Context) error {
			_, err := h.ManageSignalSource(u, manage(deactivate, "gone"))
			return err
		}},
		"templates": {"ActiveTemplates", func(h *harness, u, _ context.Context) error {
			_, err := h.ListTemplates(u, &ingestv1.ListTemplatesRequest{})
			return err
		}},
		"stored template": {"Template", func(h *harness, _, a context.Context) error {
			_, err := h.ManageTemplate(a, template(retire, "tpl-own"))
			return err
		}},
		"create template": {"CreateTemplate", func(h *harness, _, a context.Context) error {
			_, err := h.ManageTemplate(a, template(create, "t"))
			return err
		}},
		"instantiate": {"Template", func(h *harness, u, _ context.Context) error {
			_, err := h.InstantiateTemplate(u, &ingestv1.InstantiateTemplateRequest{TemplateId: "tpl-own"})
			return err
		}},
		"instantiate slug": {"RegisterSource", func(h *harness, u, _ context.Context) error {
			_, err := h.InstantiateTemplate(u, &ingestv1.InstantiateTemplateRequest{TemplateId: "tpl-sys"})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			seed(h.store)
			h.store.Fail(tc.fails, errDB)
			logs := testdata.CaptureLogs(t)
			wantStatus(t, tc.call(h, asUser(t), asAdmin(t)), codes.Unknown, "db down")
			errorLines := 0
			for _, r := range logs.Records() {
				if r.Level == slog.LevelError {
					errorLines++
				}
			}
			if errorLines != 1 {
				t.Errorf("records = %v, want one unhandled-error line", logs.Records())
			}
		})
	}
}
