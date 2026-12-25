package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/stats"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	rawHeaders     = "Authorization=Basic dGVzdDprZXk="
	encodedHeaders = "Authorization=Basic%20dGVzdDprZXk%3D"
	wantAuth       = "Basic dGVzdDprZXk="
)

func TestServiceNameDefaultsToIngest(t *testing.T) {
	t.Setenv("SERVICE_NAME", "")
	if got := serviceName(); got != "ingest" {
		t.Errorf("serviceName() = %q, want ingest", got)
	}
}

// TestNewResourceOmitsTradingMode is the feature-171 regression: the built OTel Resource must not
// carry the removed trading_mode attribute (redundant with deployment.environment) while keeping the
// service.name / deployment.environment / platform trio. Feature 332 adds the host.provider
// normalisation table (exact lowercase match, anything else → unknown).
func TestNewResourceOmitsTradingMode(t *testing.T) {
	t.Setenv("APPLICATION_ENV", "staging")
	t.Setenv("TRADING_MODE", "paper")
	for _, tc := range []struct {
		name, env, want string
		unset           bool
	}{
		{"unset", "", "unknown", true},
		{"empty", "", "unknown", false},
		{"unrecognised", "aws", "unknown", false},
		{"wrong case", "Homelab", "unknown", false},
		{"homelab", "homelab", "homelab", false},
		{"digitalocean", "digitalocean", "digitalocean", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOST_PROVIDER", tc.env)
			if tc.unset {
				if err := os.Unsetenv("HOST_PROVIDER"); err != nil {
					t.Fatal(err)
				}
			}
			res, err := newResource(context.Background(), hostProvider())
			if err != nil {
				t.Fatalf("newResource: %v", err)
			}
			got := map[string]string{}
			for _, kv := range res.Attributes() {
				got[string(kv.Key)] = kv.Value.String()
			}
			if _, ok := got["trading_mode"]; ok {
				t.Error("trading_mode attribute must be removed")
			}
			for _, want := range []string{"service.name", "deployment.environment", "platform"} {
				if _, ok := got[want]; !ok {
					t.Errorf("missing attribute %q", want)
				}
			}
			if got["service.instance.id"] != tc.want+"-ingest" {
				t.Errorf("service.instance.id = %q, want %q", got["service.instance.id"], tc.want+"-ingest")
			}
			if got["host.provider"] != tc.want {
				t.Errorf("host.provider = %q, want %q", got["host.provider"], tc.want)
			}
		})
	}
}

type otlpRequest struct {
	method, path, auth string
	body               []byte
}

// otlpReceiver records every request it receives, with its body, and answers with a fixed status.
type otlpReceiver struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []otlpRequest
}

func newOTLPReceiver(t *testing.T, status int) *otlpReceiver {
	t.Helper()
	rc := &otlpReceiver{}
	rc.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rc.mu.Lock()
		rc.reqs = append(rc.reqs, otlpRequest{r.Method, r.URL.Path, r.Header.Get("Authorization"), body})
		rc.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(rc.srv.Close)
	return rc
}

func (rc *otlpReceiver) url() string { return rc.srv.URL + "/otlp" }

func (rc *otlpReceiver) find(path string) []otlpRequest {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	var out []otlpRequest
	for _, r := range rc.reqs {
		if r.path == path {
			out = append(out, r)
		}
	}
	return out
}

func (rc *otlpReceiver) count() int {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return len(rc.reqs)
}

// startTelemetry enables OTel against endpoint and returns Init's functions; shutdown is also
// registered as cleanup (a second shutdown is harmless).
func startTelemetry(t *testing.T, endpoint, headers string) (shutdown, forceFlush func(context.Context) error) {
	t.Helper()
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("APPLICATION_ENV", "staging")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", headers)
	shutdown, forceFlush, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(ctx)
	})
	return shutdown, forceFlush
}

func flush(t *testing.T, forceFlush func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = forceFlush(ctx)
}

func exportOneSpan(t *testing.T, endpoint, headers string) {
	t.Helper()
	shutdown, _ := startTelemetry(t, endpoint, headers)
	_, span := otel.Tracer("t").Start(context.Background(), "s")
	span.End()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = shutdown(ctx)
}

// useStdlibLogErrorHandler restores the behaviour of OTel's default error sink (the stdlib log),
// which an earlier test's WrapLogHandler may have replaced.
func useStdlibLogErrorHandler(t *testing.T) {
	t.Helper()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { log.Print(err) }))
}

// TestInitExportsOverOTLPHTTP is the feature-226 AC-1 regression: the exporter is configured only by
// the OTel spec env vars, so a path-prefixed gateway URL receives POST <path>/v1/traces with auth.
func TestInitExportsOverOTLPHTTP(t *testing.T) {
	for _, tc := range []struct{ name, headers string }{{"raw", rawHeaders}, {"encoded", encodedHeaders}} {
		t.Run(tc.name, func(t *testing.T) {
			rc := newOTLPReceiver(t, http.StatusOK)
			exportOneSpan(t, rc.url(), tc.headers)
			reqs := rc.find("/otlp/v1/traces")
			if len(reqs) == 0 {
				t.Fatal("receiver got no POST /otlp/v1/traces")
			}
			if reqs[0].method != http.MethodPost || reqs[0].auth != wantAuth {
				t.Fatalf("got %+v, want POST with Authorization: %s", reqs[0], wantAuth)
			}
		})
	}
}

// TestInitExportsMetricsAndLogsOverOTLPHTTP is feature 274 AC-19 (EXTEND @AC-1 @feature-226): metrics
// and logs reach the same gateway, with the same auth header, under both header forms.
func TestInitExportsMetricsAndLogsOverOTLPHTTP(t *testing.T) {
	for _, tc := range []struct{ name, headers string }{{"raw", rawHeaders}, {"encoded", encodedHeaders}} {
		t.Run(tc.name, func(t *testing.T) {
			rc := newOTLPReceiver(t, http.StatusOK)
			_, forceFlush := startTelemetry(t, rc.url(), tc.headers)

			counter, err := otel.Meter("t").Int64Counter("c")
			if err != nil {
				t.Fatalf("counter: %v", err)
			}
			counter.Add(context.Background(), 1)
			slog.New(WrapLogHandler(slog.DiscardHandler)).Info("hello")
			flush(t, forceFlush)

			for _, path := range []string{"/otlp/v1/metrics", "/otlp/v1/logs"} {
				reqs := rc.find(path)
				if len(reqs) == 0 {
					t.Fatalf("receiver got no POST %s", path)
				}
				if reqs[0].method != http.MethodPost || reqs[0].auth != wantAuth {
					t.Fatalf("%s: got %+v, want POST with Authorization: %s", path, reqs[0], wantAuth)
				}
			}
		})
	}
}

// TestExportedMetricsCarryResource is the AC-1 Go row: the exported metric request carries the
// service.name / deployment.environment / platform trio.
func TestExportedMetricsCarryResource(t *testing.T) {
	rc := newOTLPReceiver(t, http.StatusOK)
	_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)
	counter, _ := otel.Meter("t").Int64Counter("c")
	counter.Add(context.Background(), 1)
	flush(t, forceFlush)

	reqs := rc.find("/otlp/v1/metrics")
	if len(reqs) == 0 {
		t.Fatal("receiver got no metrics request")
	}
	var msg colmetrics.ExportMetricsServiceRequest
	if err := proto.Unmarshal(reqs[0].body, &msg); err != nil {
		t.Fatalf("decode metrics body: %v", err)
	}
	attrs := map[string]string{}
	for _, rm := range msg.GetResourceMetrics() {
		for _, kv := range rm.GetResource().GetAttributes() {
			attrs[kv.GetKey()] = kv.GetValue().GetStringValue()
		}
	}
	for k, want := range map[string]string{"service.name": "ingest", "deployment.environment": "staging", "platform": "xstockstrat"} {
		if attrs[k] != want {
			t.Errorf("resource attribute %s = %q, want %q (all: %v)", k, attrs[k], want, attrs)
		}
	}
	if _, ok := attrs["trading_mode"]; ok {
		t.Error("trading_mode attribute must not be exported")
	}
}

// exportedResource decodes the first request the receiver got on path and flattens its resource
// attributes.
func exportedResource(t *testing.T, rc *otlpReceiver, path string) map[string]string {
	t.Helper()
	reqs := rc.find(path)
	if len(reqs) == 0 {
		t.Fatalf("receiver got no POST %s", path)
	}
	var resources []*resourcepb.Resource
	switch path {
	case "/otlp/v1/traces":
		var msg coltrace.ExportTraceServiceRequest
		if err := proto.Unmarshal(reqs[0].body, &msg); err != nil {
			t.Fatalf("decode %s body: %v", path, err)
		}
		for _, r := range msg.GetResourceSpans() {
			resources = append(resources, r.GetResource())
		}
	case "/otlp/v1/metrics":
		var msg colmetrics.ExportMetricsServiceRequest
		if err := proto.Unmarshal(reqs[0].body, &msg); err != nil {
			t.Fatalf("decode %s body: %v", path, err)
		}
		for _, r := range msg.GetResourceMetrics() {
			resources = append(resources, r.GetResource())
		}
	case "/otlp/v1/logs":
		var msg collogs.ExportLogsServiceRequest
		if err := proto.Unmarshal(reqs[0].body, &msg); err != nil {
			t.Fatalf("decode %s body: %v", path, err)
		}
		for _, r := range msg.GetResourceLogs() {
			resources = append(resources, r.GetResource())
		}
	default:
		t.Fatalf("unknown OTLP path %s", path)
	}
	attrs := map[string]string{}
	for _, r := range resources {
		for _, kv := range r.GetAttributes() {
			attrs[kv.GetKey()] = kv.GetValue().GetStringValue()
		}
	}
	return attrs
}

// exportedDatapoints decodes every /otlp/v1/metrics request the receiver got and returns, per metric
// name, the attributes of each datapoint (empty when nothing was exported yet).
func exportedDatapoints(t *testing.T, rc *otlpReceiver) map[string][]map[string]string {
	t.Helper()
	out := map[string][]map[string]string{}
	flat := func(kvs []*commonpb.KeyValue) map[string]string {
		m := map[string]string{}
		for _, kv := range kvs {
			m[kv.GetKey()] = kv.GetValue().GetStringValue()
		}
		return m
	}
	for _, req := range rc.find("/otlp/v1/metrics") {
		var msg colmetrics.ExportMetricsServiceRequest
		if err := proto.Unmarshal(req.body, &msg); err != nil {
			t.Fatalf("decode metrics body: %v", err)
		}
		for _, rm := range msg.GetResourceMetrics() {
			for _, sm := range rm.GetScopeMetrics() {
				for _, m := range sm.GetMetrics() {
					for _, p := range m.GetGauge().GetDataPoints() {
						out[m.GetName()] = append(out[m.GetName()], flat(p.GetAttributes()))
					}
					for _, p := range m.GetSum().GetDataPoints() {
						out[m.GetName()] = append(out[m.GetName()], flat(p.GetAttributes()))
					}
					for _, p := range m.GetHistogram().GetDataPoints() {
						out[m.GetName()] = append(out[m.GetName()], flat(p.GetAttributes()))
					}
					for _, p := range m.GetExponentialHistogram().GetDataPoints() {
						out[m.GetName()] = append(out[m.GetName()], flat(p.GetAttributes()))
					}
				}
			}
		}
	}
	return out
}

// TestExportedSignalsCarryHostProvider is feature 332 AC-1 / AC-19 (Go rows): traces, metrics and logs
// all export host.provider and the deterministic <provider>-<service> instance id.
func TestExportedSignalsCarryHostProvider(t *testing.T) {
	t.Setenv("HOST_PROVIDER", "homelab")
	rc := newOTLPReceiver(t, http.StatusOK)
	_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)
	_, span := otel.Tracer("t").Start(context.Background(), "s")
	span.End()
	counter, _ := otel.Meter("t").Int64Counter("c")
	counter.Add(context.Background(), 1)
	slog.New(WrapLogHandler(slog.DiscardHandler)).Info("hello")
	flush(t, forceFlush)

	want := map[string]string{
		"host.provider":          "homelab",
		"service.name":           "ingest",
		"deployment.environment": "staging",
		"platform":               "xstockstrat",
		"service.instance.id":    "homelab-ingest",
	}
	for _, path := range []string{"/otlp/v1/traces", "/otlp/v1/metrics", "/otlp/v1/logs"} {
		attrs := exportedResource(t, rc, path)
		for k, v := range want {
			if attrs[k] != v {
				t.Errorf("%s: resource attribute %s = %q, want %q (all: %v)", path, k, attrs[k], v, attrs)
			}
		}
		if _, ok := attrs["trading_mode"]; ok {
			t.Errorf("%s: trading_mode attribute must not be exported", path)
		}
	}

	// @AC-2: every exported datapoint carries the provider, equal to the resource's (D-6).
	datapoints := exportedDatapoints(t, rc)
	if len(datapoints["c"]) == 0 {
		t.Fatalf("no datapoint exported for counter c: %v", datapoints)
	}
	for name, pts := range datapoints {
		for _, p := range pts {
			if p["host.provider"] != want["host.provider"] {
				t.Errorf("metric %s datapoint host.provider = %q, want %q (all: %v)", name, p["host.provider"], want["host.provider"], p)
			}
		}
	}
}

// TestExportedSpanCarriesDigitalOcean is feature 332 AC-2: a DO container exports
// host.provider=digitalocean and the digitalocean-<service> instance id.
func TestExportedSpanCarriesDigitalOcean(t *testing.T) {
	t.Setenv("HOST_PROVIDER", "digitalocean")
	rc := newOTLPReceiver(t, http.StatusOK)
	exportOneSpan(t, rc.url(), rawHeaders)
	attrs := exportedResource(t, rc, "/otlp/v1/traces")
	for k, v := range map[string]string{"host.provider": "digitalocean", "service.instance.id": "digitalocean-ingest"} {
		if attrs[k] != v {
			t.Errorf("resource attribute %s = %q, want %q (all: %v)", k, attrs[k], v, attrs)
		}
	}
}

type statusVectors struct {
	BucketBoundariesMs []float64 `json:"bucket_boundaries_ms"`
}

// TestServerDurationRecordsStatusCode is AC-2: a real gRPC server wrapped by otelgrpc records
// rpc.server.duration (unit ms) with the integer status code, and the Views drop the four siblings.
func TestServerDurationRecordsStatusCode(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithView(serverMetricViews()...))

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.StatsHandler(otelgrpc.NewServerHandler(otelgrpc.WithMeterProvider(mp))))
	srv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "t.T",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Get",
			Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
				if err := dec(new(emptypb.Empty)); err != nil {
					return nil, err
				}
				return nil, status.Error(codes.NotFound, "nope")
			},
		}},
	}, struct{}{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	err = conn.Invoke(context.Background(), "/t.T/Get", &emptypb.Empty{}, &emptypb.Empty{})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("call error = %v, want NotFound", err)
	}

	// grpc-go delivers the server's stats End event from a deferred call after the reply is written, so
	// the client can see the response before rpc.server.duration is recorded: poll rather than collect once.
	var rm metricdata.ResourceMetrics
	waitFor(t, func() bool {
		rm = metricdata.ResourceMetrics{}
		if err := reader.Collect(context.Background(), &rm); err != nil {
			return false
		}
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				if m.Name == "rpc.server.duration" {
					return true
				}
			}
		}
		return false
	}, "rpc.server.duration to be recorded")
	found := false
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			switch m.Name {
			case "rpc.server.request.size", "rpc.server.response.size", "rpc.server.requests_per_rpc", "rpc.server.responses_per_rpc":
				t.Errorf("instrument %s must be dropped by serverMetricViews", m.Name)
			case "rpc.server.duration":
				found = true
				if m.Unit != "ms" {
					t.Errorf("rpc.server.duration unit = %q, want ms", m.Unit)
				}
				hist, ok := m.Data.(metricdata.Histogram[float64])
				if !ok || len(hist.DataPoints) == 0 {
					t.Fatalf("rpc.server.duration data = %T with no points", m.Data)
				}
				dp := hist.DataPoints[0]
				code, present := dp.Attributes.Value("rpc.grpc.status_code")
				if !present || code.AsInt64() != 5 {
					t.Errorf("rpc.grpc.status_code = %v (present=%v), want 5", code, present)
				}
				raw, err := os.ReadFile("../../../../scripts/testdata/rpc-status-vectors.json")
				if err != nil {
					t.Fatalf("read vectors: %v", err)
				}
				var vec statusVectors
				if err := json.Unmarshal(raw, &vec); err != nil {
					t.Fatalf("parse vectors: %v", err)
				}
				if !equalFloats(dp.Bounds, vec.BucketBoundariesMs) {
					t.Errorf("bucket bounds = %v, want %v", dp.Bounds, vec.BucketBoundariesMs)
				}
			}
		}
	}
	if !found {
		t.Fatal("rpc.server.duration was not recorded")
	}
}

func equalFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestLogRecordCarriesTraceContext is AC-11 (Go row): a WARN logged with a context inside a span is
// exported with severity WARN and the span's trace_id / span_id.
func TestLogRecordCarriesTraceContext(t *testing.T) {
	rc := newOTLPReceiver(t, http.StatusOK)
	_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)

	logger := slog.New(WrapLogHandler(slog.DiscardHandler))
	ctx, span := otel.Tracer("t").Start(context.Background(), "s")
	logger.WarnContext(ctx, "inside span")
	sc := span.SpanContext()
	span.End()
	flush(t, forceFlush)

	reqs := rc.find("/otlp/v1/logs")
	if len(reqs) == 0 {
		t.Fatal("receiver got no logs request")
	}
	var msg collogs.ExportLogsServiceRequest
	if err := proto.Unmarshal(reqs[0].body, &msg); err != nil {
		t.Fatalf("decode logs body: %v", err)
	}
	for _, rl := range msg.GetResourceLogs() {
		for _, sl := range rl.GetScopeLogs() {
			for _, rec := range sl.GetLogRecords() {
				if rec.GetBody().GetStringValue() != "inside span" {
					continue
				}
				if rec.GetSeverityText() != "WARN" {
					t.Errorf("severity text = %q, want WARN", rec.GetSeverityText())
				}
				tid, sid := sc.TraceID(), sc.SpanID()
				if !bytes.Equal(rec.GetTraceId(), tid[:]) || !bytes.Equal(rec.GetSpanId(), sid[:]) {
					t.Errorf("trace/span id = %x/%x, want %s/%s", rec.GetTraceId(), rec.GetSpanId(), sc.TraceID(), sc.SpanID())
				}
				return
			}
		}
	}
	t.Fatal("no log record with body \"inside span\" in the exported request")
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// TestInitLogsExportFailure is the feature-226 AC-3 regression: a rejected export is logged. Without
// the bridge it goes to the stdlib log; with the bridge (feature 274 AC-6) it goes to stdout only and
// never re-enters the OTLP log pipeline.
func TestInitLogsExportFailure(t *testing.T) {
	t.Run("stdlib log without the bridge", func(t *testing.T) {
		useStdlibLogErrorHandler(t)
		var buf bytes.Buffer
		w := log.Writer()
		log.SetOutput(&buf)
		t.Cleanup(func() { log.SetOutput(w) })

		rc := newOTLPReceiver(t, http.StatusBadRequest)
		exportOneSpan(t, rc.url(), rawHeaders)
		if !strings.Contains(buf.String(), "400 Bad Request") {
			t.Fatalf("expected a logged 400 export failure, got log: %q", buf.String())
		}
	})

	for _, tc := range []struct {
		name string
		want string
		// reject points the exporter at a receiver answering 400; otherwise at a closed port.
		reject bool
	}{
		{"bridge, 400 response", "400 Bad Request", true},
		{"bridge, connection refused", "connection refused", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useStdlibLogErrorHandler(t)
			prev := slog.Default()
			t.Cleanup(func() {
				slog.SetDefault(prev)
				useStdlibLogErrorHandler(t)
			})

			rc := newOTLPReceiver(t, http.StatusBadRequest)
			endpoint := "http://127.0.0.1:1"
			if tc.reject {
				endpoint = rc.url()
			}
			stdout := &syncBuffer{}
			shutdown, _ := startTelemetry(t, endpoint, rawHeaders)
			logger := slog.New(WrapLogHandler(slog.NewJSONHandler(stdout, nil)))
			slog.SetDefault(logger)

			logger.Info("probe record")
			_, span := otel.Tracer("t").Start(context.Background(), "s")
			span.End()
			// Shutdown is the path that reports a failed batch export through the OTel error handler.
			sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdown(sctx)

			t.Cleanup(func() {
				if t.Failed() {
					t.Logf("stdout was: %q", stdout.String())
				}
			})
			waitFor(t, func() bool { return strings.Contains(stdout.String(), tc.want) }, "the export failure on stdout")
			if tc.reject {
				logs := rc.find("/otlp/v1/logs")
				if len(logs) == 0 {
					t.Fatal("expected the probe record to reach /otlp/v1/logs")
				}
				for _, r := range logs {
					if bytes.Contains(r.body, []byte(tc.want)) {
						t.Errorf("an export failure was re-exported over OTLP logs: %q", tc.want)
					}
				}
			}
		})
	}
}

// TestDisabledInstallsNothing is the AC-5 analogue: with telemetry off, Init returns no-ops, installs
// no provider, WrapLogHandler returns its argument unchanged, and nothing is sent.
func TestDisabledInstallsNothing(t *testing.T) {
	rc := newOTLPReceiver(t, http.StatusOK)
	t.Setenv("OTEL_ENABLED", "false")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", rc.url())

	sentinel, tracer := noop.NewMeterProvider(), otel.GetTracerProvider()
	otel.SetMeterProvider(sentinel)
	logProviderInstalled.Store(false)

	shutdown, forceFlush, err := Init(context.Background())
	if err != nil || shutdown == nil || forceFlush == nil {
		t.Fatalf("Init disabled = (%v, %v, %v), want non-nil no-op funcs and nil error", shutdown != nil, forceFlush != nil, err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Errorf("no-op shutdown: %v", err)
	}
	if err := forceFlush(context.Background()); err != nil {
		t.Errorf("no-op forceFlush: %v", err)
	}
	if otel.GetMeterProvider() != sentinel {
		t.Error("Init installed a MeterProvider while disabled")
	}
	if otel.GetTracerProvider() != tracer {
		t.Error("Init installed a TracerProvider while disabled")
	}
	base := slog.DiscardHandler
	if WrapLogHandler(base) != base {
		t.Error("WrapLogHandler must return its argument unchanged while disabled")
	}
	if n := rc.count(); n != 0 {
		t.Errorf("receiver saw %d requests while disabled, want 0", n)
	}
}

// An inbound W3C traceparent must parent the server span, or every RPC is a root trace.
func TestInitInstallsTraceContextPropagator(t *testing.T) {
	prev := otel.GetTextMapPropagator()
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })
	t.Setenv("OTEL_ENABLED", "true")
	shutdown, _, err := Init(context.Background())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	fields := otel.GetTextMapPropagator().Fields()
	if !slices.Contains(fields, "traceparent") {
		t.Fatalf("propagator fields %v lack traceparent", fields)
	}
}

// TestStdoutLineUnchangedByLogBridge is @AC-4 @274: the stdout line is byte-identical with the OTLP
// log bridge on and off.
func TestStdoutLineUnchangedByLogBridge(t *testing.T) {
	t.Cleanup(func() { useStdlibLogErrorHandler(t) })
	at := time.Date(2026, 1, 2, 3, 4, 5, 6000000, time.UTC)
	write := func(h slog.Handler) {
		t.Helper()
		plain := slog.NewRecord(at, slog.LevelInfo, "event appended", 0)
		withAttrs := slog.NewRecord(at, slog.LevelWarn, "listener reconnecting", 0)
		withAttrs.AddAttrs(slog.Int("attempt", 3), slog.String("error", "connection refused"))
		for _, step := range []struct {
			h   slog.Handler
			rec slog.Record
		}{{h, plain}, {h, withAttrs}, {h.WithAttrs([]slog.Attr{slog.String("namespace", "ingest")}), plain}} {
			if err := step.h.Handle(context.Background(), step.rec); err != nil {
				t.Fatalf("handle %q: %v", step.rec.Message, err)
			}
		}
	}

	t.Setenv("OTEL_ENABLED", "false")
	var bare bytes.Buffer
	write(WrapLogHandler(slog.NewJSONHandler(&bare, nil)))

	rc := newOTLPReceiver(t, http.StatusOK)
	_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)
	var bridged bytes.Buffer
	base := slog.NewJSONHandler(&bridged, nil)
	wrapped := WrapLogHandler(base)
	if wrapped == slog.Handler(base) {
		t.Fatal("WrapLogHandler returned its argument with OTEL_ENABLED=true: the bridge is off in both arms")
	}
	write(wrapped)
	flush(t, forceFlush)

	exported := false
	for _, r := range rc.find("/otlp/v1/logs") {
		exported = exported || bytes.Contains(r.body, []byte("event appended"))
	}
	if !exported {
		t.Fatal("the bridged record never reached /otlp/v1/logs: the bridge is off in both arms")
	}
	if bare.Len() == 0 {
		t.Fatal("the bare handler wrote nothing")
	}
	if bridged.String() != bare.String() {
		t.Errorf("stdout with the bridge:\n%s\nwithout it:\n%s", bridged.String(), bare.String())
	}
}

// TestTemporalityPreferenceReachesTheWire is @AC-14 @337: the host-label wrapper keeps the OTLP
// exporter's temporality selector, which only the wire shows.
func TestTemporalityPreferenceReachesTheWire(t *testing.T) {
	for _, tc := range []struct {
		name, preference string
		want             metricspb.AggregationTemporality
	}{
		{"no preference", "", metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE},
		{"delta", "delta", metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOST_PROVIDER", "homelab")
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE", tc.preference)
			rc := newOTLPReceiver(t, http.StatusOK)
			_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)
			counter, err := otel.Meter("t").Int64Counter("t.flush")
			if err != nil {
				t.Fatalf("counter: %v", err)
			}
			counter.Add(context.Background(), 2)
			flush(t, forceFlush)

			sums := 0
			for _, req := range rc.find("/otlp/v1/metrics") {
				var msg colmetrics.ExportMetricsServiceRequest
				if err := proto.Unmarshal(req.body, &msg); err != nil {
					t.Fatalf("decode metrics body: %v", err)
				}
				for _, rm := range msg.GetResourceMetrics() {
					for _, sm := range rm.GetScopeMetrics() {
						for _, m := range sm.GetMetrics() {
							if m.GetName() != "t.flush" {
								continue
							}
							sums++
							if got := m.GetSum().GetAggregationTemporality(); got != tc.want {
								t.Errorf("t.flush temporality = %v, want %v", got, tc.want)
							}
							if len(m.GetSum().GetDataPoints()) == 0 {
								t.Error("t.flush was exported with no datapoint")
							}
							for _, dp := range m.GetSum().GetDataPoints() {
								provider := ""
								for _, kv := range dp.GetAttributes() {
									if kv.GetKey() == "host.provider" {
										provider = kv.GetValue().GetStringValue()
									}
								}
								if provider != "homelab" {
									t.Errorf("t.flush datapoint host.provider = %q, want homelab", provider)
								}
							}
						}
					}
				}
			}
			if sums == 0 {
				t.Fatal("no t.flush metric reached /otlp/v1/metrics")
			}
		})
	}
}

// rpcEndSignal closes ended once the wrapped handler has processed the End event of the one RPC a
// test makes; grpc-go delivers that event after the reply is on the wire.
type rpcEndSignal struct {
	stats.Handler
	ended chan struct{}
}

func (h rpcEndSignal) HandleRPC(ctx context.Context, s stats.RPCStats) {
	h.Handler.HandleRPC(ctx, s)
	if _, ok := s.(*stats.End); ok {
		close(h.ended)
	}
}

// TestExportedRPCServerDurationCarriesHostProvider is AC-41: through the real Init pipeline the
// otelgrpc rpc.server.duration datapoint has its four keys plus host.provider, and no other.
func TestExportedRPCServerDurationCarriesHostProvider(t *testing.T) {
	t.Setenv("HOST_PROVIDER", "homelab")
	rc := newOTLPReceiver(t, http.StatusOK)
	_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)

	ended := make(chan struct{})
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.StatsHandler(rpcEndSignal{Handler: otelgrpc.NewServerHandler(), ended: ended}))
	srv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "t.T",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Get",
			Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
				if err := dec(new(emptypb.Empty)); err != nil {
					return nil, err
				}
				return nil, status.Error(codes.NotFound, "nope")
			},
		}},
	}, struct{}{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.Invoke(context.Background(), "/t.T/Get", &emptypb.Empty{}, &emptypb.Empty{}); status.Code(err) != codes.NotFound {
		t.Fatalf("call error = %v, want NotFound", err)
	}

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the server never reported the end of the RPC")
	}
	flush(t, forceFlush)
	points := exportedDatapoints(t, rc)["rpc.server.duration"]
	if len(points) != 1 {
		t.Fatalf("%d rpc.server.duration datapoints exported, want 1", len(points))
	}
	var got []string
	for k := range points[0] {
		got = append(got, k)
	}
	slices.Sort(got)
	want := []string{"host.provider", "rpc.grpc.status_code", "rpc.method", "rpc.service", "rpc.system"}
	if !slices.Equal(got, want) {
		t.Errorf("rpc.server.duration datapoint keys = %v, want %v", got, want)
	}
}

// @AC-1 @feature-226: an unset base endpoint is named "SDK default".
func TestStartupLineNamesTheEffectiveEndpoint(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector.test/otlp")
	buf := captureSlog(t)
	LogInitialised(context.Background())
	if err := os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT"); err != nil {
		t.Fatal(err)
	}
	LogInitialised(context.Background())
	t.Setenv("OTEL_ENABLED", "false")
	LogInitialised(context.Background())
	recs := decodeRecords(t, buf)
	if len(recs) != 2 {
		t.Fatalf("records = %v, want one per enabled start", recs)
	}
	for i, want := range []string{"http://collector.test/otlp", "SDK default"} {
		if r := recs[i]; r["msg"] != "OTel tracing initialised" || r["level"] != "INFO" || r["endpoint"] != want || r["service"] != "ingest" {
			t.Errorf("record %d = %v, want endpoint %q", i, r, want)
		}
	}
}

// The tick's fields must be attributes of the exported record: dashboards select on loop.
func TestTickFieldsAreExported(t *testing.T) {
	rc := newOTLPReceiver(t, http.StatusOK)
	_, forceFlush := startTelemetry(t, rc.url(), rawHeaders)
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	slog.SetDefault(slog.New(InfoFloor(WrapLogHandler(slog.DiscardHandler))))
	LogTickOK(context.Background(), LoopMCPClient, 1500*time.Millisecond, "idle")
	flush(t, forceFlush)

	got := map[string]*commonpb.AnyValue{}
	for _, req := range rc.find("/otlp/v1/logs") {
		var msg collogs.ExportLogsServiceRequest
		if err := proto.Unmarshal(req.body, &msg); err != nil {
			t.Fatal(err)
		}
		for _, rl := range msg.GetResourceLogs() {
			for _, sl := range rl.GetScopeLogs() {
				for _, rec := range sl.GetLogRecords() {
					if rec.GetBody().GetStringValue() == LoopTickOKMsg {
						for _, kv := range rec.GetAttributes() {
							got[kv.GetKey()] = kv.GetValue()
						}
					}
				}
			}
		}
	}
	if got["loop"].GetStringValue() != "mcp_client" || got["duration_ms"].GetIntValue() != 1500 || got["state"].GetStringValue() != "idle" {
		t.Errorf("exported attributes = %v", got)
	}
}
