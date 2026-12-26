package testdata

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
)

// Calls is one ordered log of store writes and peer calls, so tests can assert what precedes what.
type Calls struct {
	mu   sync.Mutex
	list []string
	hook func(call string) error
}

// OnCall installs fn, consulted for every later call: it may fail the call, panic, or act in between.
func (c *Calls) OnCall(fn func(call string) error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hook = fn
}

// Fail makes every call that starts with prefix return err.
func (c *Calls) Fail(prefix string, err error) {
	c.OnCall(func(call string) error {
		if strings.HasPrefix(call, prefix) {
			return err
		}
		return nil
	})
}

// Do logs one call and returns the hook's verdict. A call on a done context is refused unlogged, as a
// pool or a connection does.
func (c *Calls) Do(ctx context.Context, format string, args ...any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	call := fmt.Sprintf(format, args...)
	c.mu.Lock()
	c.list = append(c.list, call)
	hook := c.hook
	c.mu.Unlock()
	if hook == nil {
		return nil
	}
	return hook(call)
}

// All returns the calls so far.
func (c *Calls) All() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.list...)
}

// Matching returns the calls that start with prefix.
func (c *Calls) Matching(prefix string) []string {
	out := []string{}
	for _, call := range c.All() {
		if strings.HasPrefix(call, prefix) {
			out = append(out, call)
		}
	}
	return out
}

// Peers fakes marketdata, ledger and notify. A nil function answers with an empty success.
type Peers struct {
	*Calls
	Bars         func(n int, in *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error)
	Fundamentals func(in *marketdatav1.BackfillFundamentalsRequest) (*marketdatav1.BackfillFundamentalsResponse, error)
	Coverage     func(n int, in *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error)

	mu       sync.Mutex
	bars     int
	coverage int
	contexts []context.Context
	events   []*ledgerv1.AppendEventRequest
	alerts   []*notifyv1.EmitAlertRequest
	fanouts  []*notifyv1.FanoutWebhookRequest
}

// Contexts returns the context of every peer call, in call order.
func (p *Peers) Contexts() []context.Context {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]context.Context(nil), p.contexts...)
}

// Events returns the ledger appends so far.
func (p *Peers) Events() []*ledgerv1.AppendEventRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*ledgerv1.AppendEventRequest(nil), p.events...)
}

// Alerts returns the emitted alerts so far.
func (p *Peers) Alerts() []*notifyv1.EmitAlertRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*notifyv1.EmitAlertRequest(nil), p.alerts...)
}

// Fanouts returns the webhook requests so far.
func (p *Peers) Fanouts() []*notifyv1.FanoutWebhookRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*notifyv1.FanoutWebhookRequest(nil), p.fanouts...)
}

func (p *Peers) note(ctx context.Context, fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.contexts = append(p.contexts, ctx)
	fn()
}

// Window renders a range as "<start>..<end>".
func Window(r *commonv1.TimeRange) string {
	text := func(sec int64, set bool, at func() string) string {
		if !set || sec == 0 {
			return "-"
		}
		return at()
	}
	const layout = "2006-01-02"
	return text(r.GetStart().GetSeconds(), r.GetStart() != nil, func() string { return r.GetStart().AsTime().Format(layout) }) + ".." +
		text(r.GetEnd().GetSeconds(), r.GetEnd() != nil, func() string { return r.GetEnd().AsTime().Format(layout) })
}

// JSON renders a Struct with sorted keys.
func JSON(s *structpb.Struct) string {
	b, err := json.Marshal(s.AsMap())
	if err != nil {
		return err.Error()
	}
	return string(b)
}

func (p *Peers) BackfillBars(ctx context.Context, in *marketdatav1.BackfillBarsRequest, _ ...grpc.CallOption) (*marketdatav1.BackfillBarsResponse, error) {
	n := 0
	p.note(ctx, func() { n = p.bars; p.bars++ })
	if err := p.Do(ctx, "bars %v %s", in.GetSymbols(), Window(in.GetRange())); err != nil {
		return nil, err
	}
	if p.Bars == nil {
		return &marketdatav1.BackfillBarsResponse{}, nil
	}
	return p.Bars(n, in)
}

func (p *Peers) BackfillFundamentals(ctx context.Context, in *marketdatav1.BackfillFundamentalsRequest, _ ...grpc.CallOption) (*marketdatav1.BackfillFundamentalsResponse, error) {
	p.note(ctx, func() {})
	if err := p.Do(ctx, "fundamentals %v %s", in.GetSymbols(), Window(in.GetRange())); err != nil {
		return nil, err
	}
	if p.Fundamentals == nil {
		return &marketdatav1.BackfillFundamentalsResponse{}, nil
	}
	return p.Fundamentals(in)
}

func (p *Peers) GetDataCoverage(ctx context.Context, in *marketdatav1.GetDataCoverageRequest, _ ...grpc.CallOption) (*marketdatav1.GetDataCoverageResponse, error) {
	n := 0
	p.note(ctx, func() { n = p.coverage; p.coverage++ })
	if err := p.Do(ctx, "coverage %s %s", in.GetSymbol(), Window(in.GetRange())); err != nil {
		return nil, err
	}
	if p.Coverage == nil {
		return &marketdatav1.GetDataCoverageResponse{}, nil
	}
	return p.Coverage(n, in)
}

func (p *Peers) AppendEvent(ctx context.Context, in *ledgerv1.AppendEventRequest, _ ...grpc.CallOption) (*ledgerv1.AppendEventResponse, error) {
	p.note(ctx, func() { p.events = append(p.events, in) })
	return &ledgerv1.AppendEventResponse{}, p.Do(ctx, "event %s %s", in.GetEventType(), JSON(in.GetPayload()))
}

func (p *Peers) EmitAlert(ctx context.Context, in *notifyv1.EmitAlertRequest, _ ...grpc.CallOption) (*notifyv1.EmitAlertResponse, error) {
	p.note(ctx, func() { p.alerts = append(p.alerts, in) })
	return &notifyv1.EmitAlertResponse{}, p.Do(ctx, "alert %s", in.GetBody())
}

func (p *Peers) FanoutWebhook(ctx context.Context, in *notifyv1.FanoutWebhookRequest, _ ...grpc.CallOption) (*notifyv1.FanoutWebhookResponse, error) {
	p.note(ctx, func() { p.fanouts = append(p.fanouts, in) })
	return &notifyv1.FanoutWebhookResponse{}, p.Do(ctx, "fanout %s", in.GetIdempotencyKey())
}

// Outgoing returns the metadata a call was made with.
func Outgoing(ctx context.Context) metadata.MD {
	md, _ := metadata.FromOutgoingContext(ctx)
	return md
}

// Same fails the test when got and want differ, listing both.
func Same(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}
