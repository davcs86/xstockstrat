// Package service implements the IngestService RPCs: one method per RPC, authorization already applied
// by authz.Gate for owner-scoped methods.
package service

import (
	"context"
	"math/big"

	"google.golang.org/grpc"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/ingest/internal/authz"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/sources"
)

// Store is what the handlers read and write themselves.
type Store interface {
	InsertJob(ctx context.Context, job backfill.NewJob) error
	InsertSelfServeJob(ctx context.Context, symbol string, job backfill.NewJob) (inserted bool, err error)
	Job(ctx context.Context, jobID string) (*backfill.JobRow, error)
	ListJobs(ctx context.Context, status backfill.Status, symbol string, limit int32, offset string) ([]backfill.JobRow, error)

	Signals(ctx context.Context, q signals.Query) ([]signals.Stored, error)

	Sources(ctx context.Context, owner string, scope signals.Scope, includeInactive bool) ([]sources.Row, error)
	Source(ctx context.Context, owner, slug string) (*sources.Row, error)
	SlugHolders(ctx context.Context, slug string) ([]string, error)
	RegisterSource(ctx context.Context, owner string, w sources.Write, origin *sources.Origin, check func(holders []string) error) (*sources.Row, error)
	UpdateSource(ctx context.Context, owner string, w sources.Write) (*sources.Row, error)
	SetSourceActive(ctx context.Context, owner, slug string, active bool) (*sources.Row, error)

	ActiveTemplates(ctx context.Context) ([]sources.TemplateRow, error)
	Template(ctx context.Context, id string) (*sources.TemplateRow, error)
	CreateTemplate(ctx context.Context, id, name, description, payload, createdBy string) (*sources.TemplateRow, error)
	UpdateTemplate(ctx context.Context, id, name, description, payload string) (*sources.TemplateRow, error)
	RetireTemplate(ctx context.Context, id string) (*sources.TemplateRow, error)
	LatestTemplateVersions(ctx context.Context, ids []string) (map[string]int32, error)
}

// Notify judges callback URLs.
type Notify interface {
	FanoutWebhook(ctx context.Context, in *notifyv1.FanoutWebhookRequest, opts ...grpc.CallOption) (*notifyv1.FanoutWebhookResponse, error)
}

// Service is the IngestService server.
type Service struct {
	ingestv1.UnimplementedIngestServiceServer
	Store        Store
	Engine       *backfill.Engine
	Ingester     *signals.Ingester
	Ledger       signals.Ledger
	Notify       Notify
	MaxRangeDays func() int // the self-serve backfill cap, read per call
}

// Interceptors is the chain the server must run: MapErrors sees every failure, Collapse runs before any
// header is read, and Gate before the handler.
var Interceptors = grpc.ChainUnaryInterceptor(
	middleware.MapErrors, middleware.Collapse, middleware.UnaryServerInterceptor, authz.Gate,
)

// page_token is a decimal offset (INGEST-3); anything else starts at 0.
type page struct {
	limit  int32
	offset *big.Int
}

func newPage(req *commonv1.PageRequest) page {
	p := page{limit: 100, offset: new(big.Int)}
	if req.GetPageSize() > 0 {
		p.limit = req.GetPageSize()
	}
	if n, ok := pycompat.ParseInt(req.GetPageToken()); ok {
		p.offset = n
	}
	return p
}

// response counts this page's rows, not every match; a full page always offers a next one.
func (p page) response(rows int) *commonv1.PageResponse {
	out := &commonv1.PageResponse{TotalCount: int32(rows)}
	if rows == int(p.limit) {
		out.NextPageToken = new(big.Int).Add(p.offset, big.NewInt(int64(rows))).String()
	}
	return out
}
