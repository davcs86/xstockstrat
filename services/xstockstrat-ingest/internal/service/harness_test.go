package service

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/sources"
	"github.com/xstockstrat/ingest/internal/testdata"
)

// No t.Parallel() in this package: the tests set the mTLS environment and slog's default.

const (
	job1 = "00000000-0000-4000-8000-000000000001"
	job2 = "00000000-0000-4000-8000-000000000002"
)

var fixedTime = time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)

// store is a scripted Store: it answers from its fields and logs every call. The SQL behind these
// methods is tested against PostgreSQL in internal/repository.
type store struct {
	*testdata.Calls
	mu        sync.Mutex
	jobs      []backfill.JobRow
	chunks    []backfill.Chunk
	sources   []sources.Row
	templates []sources.TemplateRow
	signals   []signals.Stored
	latest    map[string]int32
	claimed   *int64 // the claim a repeated signal hits
	duplicate bool
	query     signals.Query

	block   string // calls with this prefix wait for their context
	blocked chan struct{}
}

func (s *store) do(ctx context.Context, format string, args ...any) error {
	err := s.Do(ctx, format, args...)
	if err == nil && s.block != "" && strings.HasPrefix(format, s.block) {
		close(s.blocked)
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (s *store) InsertJob(ctx context.Context, j backfill.NewJob) error {
	if err := s.do(ctx, "InsertJob %v %q %s", j.Symbols, j.Timeframe, j.DataKind); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append(s.jobs, backfill.JobRow{
		JobID: j.JobID, Symbols: j.Symbols, Timeframe: j.Timeframe, RangeStart: j.RangeStart, RangeEnd: j.RangeEnd,
		DataKind: j.DataKind, CallbackURL: j.CallbackURL, Status: backfill.StatusQueued,
	})
	return nil
}

func (s *store) InsertSelfServeJob(ctx context.Context, symbol string, j backfill.NewJob) (bool, error) {
	if err := s.do(ctx, "InsertSelfServeJob %s", symbol); err != nil {
		return false, err
	}
	s.mu.Lock()
	active := slices.ContainsFunc(s.jobs, func(r backfill.JobRow) bool {
		return r.Status <= backfill.StatusRunning && slices.Contains(r.Symbols, symbol)
	})
	s.mu.Unlock()
	if active {
		return false, nil
	}
	return true, s.InsertJob(ctx, j)
}

func (s *store) UpdateJob(ctx context.Context, id string, u backfill.JobUpdate) error {
	if u.Status == nil {
		return s.do(ctx, "UpdateJob")
	}
	if err := s.do(ctx, "UpdateJob %s", ingestv1.BackfillStatus(*u.Status)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.jobs {
		if s.jobs[i].JobID == id {
			s.jobs[i].Status = *u.Status
		}
	}
	return nil
}

func (s *store) Job(ctx context.Context, id string) (*backfill.JobRow, error) {
	if err := s.do(ctx, "Job"); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range s.jobs {
		if row.JobID == id {
			return &row, nil
		}
	}
	return nil, nil
}

func (s *store) ListJobs(ctx context.Context, st backfill.Status, symbol string, limit int32, offset string) ([]backfill.JobRow, error) {
	if err := s.do(ctx, "ListJobs %d %q %d %s", st, symbol, limit, offset); err != nil {
		return nil, err
	}
	return s.jobs[:min(len(s.jobs), int(limit))], nil
}

func (s *store) InsertChunks(ctx context.Context, _ string, chunks []backfill.Chunk) error {
	s.mu.Lock()
	s.chunks = chunks
	s.mu.Unlock()
	return s.do(ctx, "InsertChunks %d", len(chunks))
}
func (s *store) IncompleteChunks(context.Context, string) ([]backfill.Chunk, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chunks, nil
}
func (s *store) MarkChunkRunning(ctx context.Context, _ string) error {
	return s.do(ctx, "MarkChunkRunning")
}
func (s *store) MarkChunkCompleted(ctx context.Context, _ string, _ int64) error {
	return s.do(ctx, "MarkChunkCompleted")
}
func (s *store) MarkChunkFailed(ctx context.Context, _, _ string) error {
	return s.do(ctx, "MarkChunkFailed")
}
func (s *store) JobsWithIncompleteChunks(context.Context) ([]string, error) { return nil, nil }
func (s *store) JobSymbols(context.Context, string) ([]string, error)       { return nil, nil }
func (s *store) SourceIsActive(ctx context.Context, owner, slug string) (bool, error) {
	if err := s.do(ctx, "SourceIsActive %s/%s", owner, slug); err != nil {
		return false, err
	}
	row := s.source(owner, slug)
	return row != nil && row.Active, nil
}

func (s *store) InsertSignal(ctx context.Context, r signals.Row, window int64) (int64, bool, error) {
	return 41, !s.duplicate, s.do(ctx, "InsertSignal %s/%s/%s/%s %d", r.Owner, r.Source, r.Symbol, r.Direction, window)
}

func (s *store) ClaimedSignal(ctx context.Context, _ signals.Row) (*int64, error) {
	return s.claimed, s.do(ctx, "ClaimedSignal")
}
func (s *store) MarkSourceFed(ctx context.Context, owner, slug string) error {
	return s.do(ctx, "MarkSourceFed %s/%s", owner, slug)
}
func (s *store) MarkSourceError(ctx context.Context, owner, slug, reason string) error {
	return s.do(ctx, "MarkSourceError %s/%s %s", owner, slug, reason)
}
func (s *store) TouchSource(ctx context.Context, owner, slug string) error {
	return s.do(ctx, "TouchSource %s/%s", owner, slug)
}

func (s *store) Signals(ctx context.Context, q signals.Query) ([]signals.Stored, error) {
	if err := s.do(ctx, "Signals"); err != nil {
		return nil, err
	}
	s.query = q
	return s.signals, nil
}

func (s *store) source(owner, slug string) *sources.Row {
	for i := range s.sources {
		if s.sources[i].UserID == owner && s.sources[i].Slug == slug {
			return &s.sources[i]
		}
	}
	return nil
}

func (s *store) Sources(ctx context.Context, owner string, scope signals.Scope, inactive bool) ([]sources.Row, error) {
	if err := s.do(ctx, "Sources %s %d %t", owner, scope, inactive); err != nil {
		return nil, err
	}
	var out []sources.Row
	for _, row := range s.sources {
		if row.UserID == owner || (scope == signals.ScopeOwnAndSystem && row.UserID == sources.SystemOwner) {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *store) Source(ctx context.Context, owner, slug string) (*sources.Row, error) {
	return s.source(owner, slug), s.do(ctx, "Source")
}

func (s *store) SlugHolders(ctx context.Context, slug string) ([]string, error) {
	return s.holders(slug), s.do(ctx, "SlugHolders")
}

func (s *store) holders(slug string) (out []string) {
	for _, row := range s.sources {
		if row.Slug == slug {
			out = append(out, row.UserID)
		}
	}
	return out
}

func (s *store) RegisterSource(ctx context.Context, owner string, w sources.Write, origin *sources.Origin, check func([]string) error) (*sources.Row, error) {
	if err := s.do(ctx, "RegisterSource"); err != nil {
		return nil, err
	}
	if err := check(s.holders(w.Slug)); err != nil {
		return nil, err
	}
	row := written(owner, w)
	row.Active = true
	if origin != nil {
		row.OriginTemplateID, row.OriginTemplateVersion = &origin.TemplateID, &origin.Version
	}
	s.sources = append(s.sources, row)
	return &row, nil
}

func written(owner string, w sources.Write) sources.Row {
	return sources.Row{
		UserID: owner, Slug: w.Slug, DisplayName: w.DisplayName, SourceType: w.SourceType, ExtractorModule: w.ExtractorModule,
		CredentialsRef: w.CredentialsRef, ConfigJSON: w.ConfigJSON, ReliabilityWeight: w.ReliabilityWeight,
		ExtractionInstructions: w.ExtractionInstructions,
	}
}

func (s *store) UpdateSource(ctx context.Context, owner string, w sources.Write) (*sources.Row, error) {
	if err := s.do(ctx, "UpdateSource"); err != nil {
		return nil, err
	}
	stored := s.source(owner, w.Slug)
	if stored == nil {
		return nil, nil
	}
	row := written(owner, w)
	row.Active = stored.Active
	*stored = row
	return &row, nil
}

func (s *store) SetSourceActive(ctx context.Context, owner, slug string, active bool) (*sources.Row, error) {
	row := s.source(owner, slug)
	if row != nil {
		row.Active = active
	}
	return row, s.do(ctx, "SetSourceActive %s/%s %t", owner, slug, active)
}

func (s *store) ActiveTemplates(ctx context.Context) ([]sources.TemplateRow, error) {
	return s.templates, s.do(ctx, "ActiveTemplates")
}

func (s *store) template(id string) *sources.TemplateRow {
	for i := range s.templates {
		if s.templates[i].TemplateID == id {
			return &s.templates[i]
		}
	}
	return nil
}

func (s *store) Template(ctx context.Context, id string) (*sources.TemplateRow, error) {
	return s.template(id), s.do(ctx, "Template")
}

func (s *store) CreateTemplate(ctx context.Context, id, name, description, payload, createdBy string) (*sources.TemplateRow, error) {
	if s.template(id) != nil {
		return nil, nil
	}
	return &sources.TemplateRow{TemplateID: id, Name: name, Description: description, Payload: payload, Version: 1, CreatedBy: createdBy},
		s.do(ctx, "CreateTemplate %s by %s: %s", id, createdBy, payload)
}

func (s *store) UpdateTemplate(ctx context.Context, id, name, description, payload string) (*sources.TemplateRow, error) {
	row := s.template(id)
	if row != nil {
		row.Name, row.Description, row.Payload, row.Version = name, description, payload, row.Version+1
	}
	return row, s.do(ctx, "UpdateTemplate %s: %s", id, payload)
}

func (s *store) RetireTemplate(ctx context.Context, id string) (*sources.TemplateRow, error) {
	row := s.template(id)
	if row != nil {
		row.RetiredAt = &fixedTime
	}
	return row, s.do(ctx, "RetireTemplate %s", id)
}

func (s *store) LatestTemplateVersions(ctx context.Context, ids []string) (map[string]int32, error) {
	return s.latest, s.do(ctx, "LatestTemplateVersions %v", ids)
}

// harness serves the handlers over mutual TLS with the production interceptor chain. The client is
// xstockstrat-analysis, the only peer that may act as the system owner.
type harness struct {
	ingestv1.IngestServiceClient
	store  *store
	peers  *testdata.Peers
	engine *backfill.Engine
	server *grpc.Server
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	calls := &testdata.Calls{}
	h := &harness{store: &store{Calls: calls, blocked: make(chan struct{})}, peers: &testdata.Peers{Calls: calls}}
	watcher := config.MustSnapshotWatcher("ingest", map[string]*configv1.ConfigValue{})
	life, stop := context.WithCancel(context.Background())
	h.engine = backfill.NewEngine(life, h.store, h.peers, h.peers, h.peers, watcher, func() {})
	svc := &Service{
		Store:        h.store,
		Engine:       h.engine,
		Ingester:     &signals.Ingester{Store: h.store, Ledger: h.peers, WindowHours: watcher.DedupWindowHours},
		Ledger:       h.peers,
		Notify:       h.peers,
		MaxRangeDays: watcher.SelfServeMaxRangeDays,
	}

	ca := testdata.NewCA(t)
	ca.UseLeaf(t, "xstockstrat-ingest")
	serverCreds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	ca.UseLeaf(t, "xstockstrat-analysis")
	clientCreds, err := mtls.ClientConfig("xstockstrat-ingest")
	if err != nil {
		t.Fatal(err)
	}
	lis := bufconn.Listen(1 << 20)
	server := grpc.NewServer(grpc.Creds(serverCreds), Interceptors, grpc.WaitForHandlers(true))
	h.server = server
	ingestv1.RegisterIngestServiceServer(server, svc)
	go func() { _ = server.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///ingest",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(clientCreds))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		server.Stop()
		stop()
		h.engine.Wait()
	})
	h.IngestServiceClient = ingestv1.NewIngestServiceClient(conn)
	return h
}

// caller is a request context with these identity headers; "" leaves one out.
func caller(t *testing.T, user, scope string, extra ...string) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	md := metadata.Pairs(extra...)
	if user != "" {
		md.Set("x-user-id", user)
	}
	if scope != "" {
		md.Set("x-access-scope", scope)
	}
	return metadata.NewOutgoingContext(ctx, md)
}

func asUser(t *testing.T) context.Context  { t.Helper(); return caller(t, "u-7", "1") }
func asAdmin(t *testing.T) context.Context { t.Helper(); return caller(t, "u-1", "7") }

func wantStatus(t *testing.T, err error, code codes.Code, message string) {
	t.Helper()
	if st := status.Convert(err); st.Code() != code || st.Message() != message {
		t.Errorf("status = %s %q, want %s %q", st.Code(), st.Message(), code, message)
	}
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}
