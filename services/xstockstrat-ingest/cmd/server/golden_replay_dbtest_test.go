//go:build dbtest

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/testdata"
)

// AC-17: every recorded scenario gives the same responses, peer calls and rows as the Python service did.
func TestGoldenTranscripts(t *testing.T) {
	files, err := filepath.Glob(goldenDir + "*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no transcripts in %s: %v", goldenDir, err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			sc, err := parseScenario(data)
			if err != nil {
				t.Fatal(err)
			}
			for i, got := range play(t, sc, startGo) {
				want, err := sc.Steps[i].want()
				if err != nil {
					t.Fatalf("%s: %v", sc.Steps[i].ID, err)
				}
				for _, d := range differences(sc.Steps[i].ID, got, want) {
					t.Error(d)
				}
			}
		})
	}
}

// subject is a booted ingest service without its loops: the steps run their cycles.
type subject struct {
	idle    func() // returns when no backfill job is running
	handoff func()
	poll    func()
	kill    func()
}

func startGo(t *testing.T) subject {
	t.Helper()
	cfg := config.LoadFromEnv()
	watcher, err := config.NewWatcher(cfg.ConfigEndpoint, "ingest", cfg.ApplicationEnv)
	if err != nil {
		t.Fatal(err)
	}
	if err = watcher.WaitForSnapshot(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool, err := openDatabase(t.Context(), cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(cfg, watcher, pool)
	if err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = a.server.Serve(lis) }()
	if _, err := a.engine.Resume(a.life); err != nil {
		t.Fatal(err)
	}
	return subject{
		idle:    a.engine.Wait,
		handoff: func() { _ = a.webhooks.RunCycle(a.life) },
		poll:    func() { _ = a.poll.RunCycle(a.life) },
		kill:    func() { a.stop(nil) },
	}
}

// player runs one scenario.
type player struct {
	*platform
	sc      *scenario
	db      *pgxpool.Pool
	symbols *symbols
	rows    map[string]string // the last dump, by table and key

	mu    sync.Mutex
	calls []any
	used  map[*peerRule]int
	gates map[string]*gate
}

type gate struct{ reached, open chan struct{} }

var wordStart = regexp.MustCompile(`([a-z])([A-Z])`)

// play returns the result of each step, in the form it is recorded.
func play(t *testing.T, sc *scenario, start func(*testing.T) subject) []map[string]any {
	t.Helper()
	started := time.Now().Truncate(time.Microsecond)
	p := &player{platform: newPlatform(t), sc: sc, db: testdata.ResetDatabase(t), used: map[*peerRule]int{}, gates: map[string]*gate{}}
	mcp := httptest.NewServer(http.HandlerFunc(p.serveMCP))
	t.Cleanup(mcp.Close)
	p.symbols = &symbols{source: sc.source, started: started, mcp: mcp.URL}
	p.script = p.answer
	for key, raw := range sc.Config {
		p.settings[key] = &configv1.ConfigValue{}
		if err := protojson.Unmarshal(raw, p.settings[key]); err != nil {
			t.Fatal(err)
		}
	}
	for _, rule := range sc.Peers {
		if rule.Hold != "" {
			p.gates[rule.Hold] = &gate{make(chan struct{}), make(chan struct{})}
		}
	}
	for _, sql := range sc.Seed {
		exec(t, p.db, p.symbols.expand(sql))
	}
	p.changedRows(t)

	// The leaf only analysis holds: the system-owner grants need it, and no other rule reads it.
	t.Setenv("DATABASE_URL", testdata.DatabaseURL(t))
	s := start(t)
	defer func() { s.kill() }()
	p.ca.UseLeaf(t, "xstockstrat-analysis")
	creds, err := mtls.ClientConfig("xstockstrat-ingest")
	if err != nil {
		t.Fatal(err)
	}
	p.ca.UseLeaf(t, "xstockstrat-ingest")
	conn, err := grpc.NewClient("127.0.0.1:"+os.Getenv("GRPC_PORT"), grpc.WithTransportCredentials(creds), grpc.WithDefaultCallOptions(grpc.WaitForReady(true)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	var results []map[string]any
	for _, step := range sc.Steps {
		result := map[string]any{}
		switch step.Do {
		case "":
			result = p.invoke(t, conn, step)
		case "idle":
			s.idle()
		case "handoff":
			s.handoff()
		case "poll":
			s.poll()
		case "await":
			<-p.gates[step.Name].reached
		case "release":
			close(p.gates[step.Name].open)
		case "restart":
			s.kill()
			s = start(t)
		case "sql":
			exec(t, p.db, p.symbols.expand(step.Name))
		default:
			t.Fatalf("%s: unknown action %q", step.ID, step.Do)
		}
		if !step.Async {
			p.mu.Lock()
			calls := p.calls
			p.calls = nil
			p.mu.Unlock()
			if step.Unordered {
				slices.SortFunc(calls, func(a, b any) int { return cmp.Compare(sortKey(a), sortKey(b)) })
			}
			if len(calls) > 0 {
				result["calls"] = calls
			}
			if rows := p.changedRows(t); len(rows) > 0 {
				result["rows"] = rows
			}
		}
		result = p.symbols.tree(result).(map[string]any)
		results = append(results, result)
	}
	return results
}

func (p *player) invoke(t *testing.T, conn *grpc.ClientConn, step *goldenStep) map[string]any {
	t.Helper()
	method := methodOf("xstockstrat.ingest.v1.IngestService." + step.RPC)
	req, resp := message(method.Input()), message(method.Output())
	if err := protojson.Unmarshal([]byte(p.symbols.expand(string(step.Request))), req); err != nil {
		t.Fatalf("%s: %v", step.ID, err)
	}
	ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(t.Context(), metadata.New(step.Headers)), 20*time.Second)
	defer cancel()
	err := conn.Invoke(ctx, "/xstockstrat.ingest.v1.IngestService/"+step.RPC, req, resp)
	if err != nil {
		return map[string]any{"code": strings.ToUpper(codeName(err)), "message": status.Convert(err).Message()}
	}
	return map[string]any{"code": "OK", "response": protoTree(resp)}
}

// codeName is the code as the gRPC specification spells it.
func codeName(err error) string {
	return wordStart.ReplaceAllString(status.Code(err).String(), "${1}_$2")
}

// answer replies to a gRPC peer call by the scenario's rules.
func (p *player) answer(ctx context.Context, fullMethod string, req proto.Message) (any, error) {
	method := methodOf(strings.ReplaceAll(strings.TrimPrefix(fullMethod, "/"), "/", "."))
	name := string(method.Name())
	md, _ := metadata.FromIncomingContext(ctx)
	headers := map[string]any{}
	for _, k := range []string{"x-user-id", "x-access-scope", "x-trace-id", "x-internal-caller"} {
		// FR-10 (o): an empty header is an absent one.
		if v := strings.Join(md.Get(k), ","); v != "" {
			headers[k] = v
		}
	}
	request := protoTree(req)
	rule := p.note(name, headers, request)
	resp := message(method.Output())
	if rule == nil {
		return resp, nil
	}
	if err := p.pass(ctx, rule); err != nil {
		return nil, err
	}
	if rule.Code != 0 {
		return nil, status.Error(rule.Code, rule.Message)
	}
	if len(rule.Reply) == 0 {
		return resp, nil
	}
	return resp, protojson.Unmarshal([]byte(p.symbols.expand(string(rule.Reply))), resp)
}

// note records a call and picks its rule.
func (p *player) note(method string, headers map[string]any, request any) *peerRule {
	text, _ := json.Marshal(request)
	p.mu.Lock()
	defer p.mu.Unlock()
	call := map[string]any{"method": method, "request": request}
	if len(headers) > 0 {
		call["headers"] = headers
	}
	p.calls = append(p.calls, call)
	for _, rule := range p.sc.Peers {
		if rule.Method == method && strings.Contains(string(text), rule.Match) && (rule.Times == 0 || p.used[rule] < rule.Times) {
			p.used[rule]++
			return rule
		}
	}
	return nil
}

func (p *player) pass(ctx context.Context, rule *peerRule) error {
	g := p.gates[rule.Hold]
	if g == nil {
		return nil
	}
	close(g.reached)
	select {
	case <-g.open:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// serveMCP is a Streamable HTTP server that answers tools/call by the rules. Only tools/call is recorded:
// the rest of the exchange is the client library's (FR-10 (j)).
func (p *player) serveMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var msg struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params map[string]any  `json:"params"`
	}
	body, _ := io.ReadAll(r.Body)
	d := json.NewDecoder(strings.NewReader(string(body)))
	d.UseNumber()
	_ = d.Decode(&msg)
	result := json.RawMessage(`{"tools":[]}`)
	switch msg.Method {
	case "initialize":
		result, _ = json.Marshal(map[string]any{"protocolVersion": msg.Params["protocolVersion"], "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "s", "version": "1"}})
	case "tools/call":
		request := map[string]any{"path": r.URL.Path, "name": msg.Params["name"], "arguments": msg.Params["arguments"]}
		rule := p.note(msg.Method, map[string]any{"authorization": strings.Join(r.Header.Values("Authorization"), ",")}, request)
		if rule != nil && rule.Status != 0 {
			w.WriteHeader(rule.Status)
			return
		}
		result = json.RawMessage(`{"content":[]}`)
		if rule != nil {
			result = rule.Reply
		}
	}
	if len(msg.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(msg.ID)+`,"result":`+string(result)+`}`)
}

func methodOf(name string) protoreflect.MethodDescriptor {
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(name))
	if err != nil {
		panic(name + ": " + err.Error())
	}
	return d.(protoreflect.MethodDescriptor)
}

func message(d protoreflect.MessageDescriptor) proto.Message {
	t, err := protoregistry.GlobalTypes.FindMessageByName(d.FullName())
	if err != nil {
		panic(err)
	}
	return t.New().Interface()
}

// Each query gives a row's key and its columns as JSON, with a jsonb column as its stored text, except
// symbol_results: PostgreSQL orders its keys by their random chunk ids. Chunks come first so that their
// ids are numbered in chunk order.
var tableDumps = []string{
	`SELECT 'backfill_chunks ' || chunk_id, to_jsonb(t) FROM ingest.backfill_chunks t ORDER BY job_id, range_start, symbols`,
	`SELECT 'backfill_jobs ' || job_id, to_jsonb(t) FROM ingest.backfill_jobs t ORDER BY created_at, job_id`,
	`SELECT 'newsletter_signals ' || id, to_jsonb(t) FROM ingest.newsletter_signals t ORDER BY id`,
	`SELECT 'signal_dedup_claims ' || concat_ws('/', user_id, source, symbol, direction), to_jsonb(t) FROM ingest.signal_dedup_claims t ORDER BY 1`,
	`SELECT 'signal_sources ' || concat_ws('/', user_id, slug), to_jsonb(t) || jsonb_build_object('config_json', config_json::text) FROM ingest.signal_sources t ORDER BY 1`,
	`SELECT 'source_templates ' || template_id, to_jsonb(t) || jsonb_build_object('payload', payload::text) FROM ingest.source_templates t ORDER BY 1`,
}

// changedRows returns the rows written or deleted since the last call. A NULL column is left out.
func (p *player) changedRows(t *testing.T) []any {
	t.Helper()
	conn, err := p.db.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(t.Context(), `SET TIME ZONE 'UTC'`); err != nil {
		t.Fatal(err)
	}
	var changed []any
	seen := map[string]string{}
	for _, sql := range tableDumps {
		rows, err := conn.Query(t.Context(), `SELECT key, jsonb_strip_nulls(columns)::text FROM (`+sql+`) d(key, columns)`)
		if err != nil {
			t.Fatal(err)
		}
		var key, text string
		if _, err = pgx.ForEachRow(rows, []any{&key, &text}, func() error {
			seen[key] = text
			if p.rows[key] == text {
				return nil
			}
			row := map[string]any{}
			changed = append(changed, row)
			if err := decode([]byte(text), &row); err != nil {
				return err
			}
			row["table"], _, _ = strings.Cut(key, " ")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for key := range p.rows {
		if _, ok := seen[key]; !ok {
			changed = append(changed, map[string]any{"deleted": key})
		}
	}
	p.rows = seen
	return changed
}
