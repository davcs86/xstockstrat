package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
)

// Every "node" result in goldenPath is a recording of the Node service at provenance.base_sha: never edit
// one by hand. A Go difference is a "go" override with its FR-10 letter, or a defect.
const goldenPath = "../testdata/golden/main.json"

type transcript struct {
	Provenance map[string]any `json:"provenance"`
	Steps      []goldenStep   `json:"steps"`
	Dump       map[string]any `json:"dump"` // table -> rows as Node left them
}

// goldenStep is one call. A string "$id.N" or "$at.N" in it stands for the N-th server-assigned id or time.
type goldenStep struct {
	ID       string            `json:"id"`
	RPC      string            `json:"rpc"` // "drain" collects what the streams got so far
	Peer     string            `json:"peer,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
	Request  map[string]any    `json:"request,omitempty"`
	Node     any               `json:"node"`
	Go       *goldenOverride   `json:"go,omitempty"`
}

type goldenOverride struct {
	Letter string `json:"letter"`
	Result any    `json:"result"`
}

// The fields an FR-10 letter may change in a response; no other letter reaches one.
var overridable = map[string][]string{"b": {"message"}, "c": {"code", "message"}}

func parseTranscript(data []byte) (*transcript, error) {
	var tr transcript
	if err := json.Unmarshal(data, &tr); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, s := range tr.Steps {
		if s.ID == "" || seen[s.ID] {
			return nil, fmt.Errorf("step id %q is empty or repeated", s.ID)
		}
		seen[s.ID] = true
		if s.Node == nil {
			return nil, fmt.Errorf("step %s has no node result", s.ID)
		}
		if s.Go == nil {
			continue
		}
		fields, ok := overridable[s.Go.Letter]
		if !ok {
			return nil, fmt.Errorf("step %s: letter %q changes no response", s.ID, s.Go.Letter)
		}
		node, _ := s.Node.(map[string]any)
		result, _ := s.Go.Result.(map[string]any)
		if node["code"] == nil || result["code"] == nil {
			return nil, fmt.Errorf("step %s: an override is for error results only", s.ID)
		}
		if reflect.DeepEqual(node, result) {
			return nil, fmt.Errorf("step %s: the override changes nothing", s.ID)
		}
		for key := range result {
			if !slices.Contains(fields, key) && !reflect.DeepEqual(node[key], result[key]) {
				return nil, fmt.Errorf("step %s: letter %s may not change %q", s.ID, s.Go.Letter, key)
			}
		}
		if len(result) != len(node) {
			return nil, fmt.Errorf("step %s: the override has other fields", s.ID)
		}
	}
	return &tr, nil
}

// symbols names server-assigned values in the order they first appear.
type symbols struct {
	names  map[string]string // canonical value -> symbol
	values map[string]string // symbol -> value as first seen
}

func newSymbols() *symbols { return &symbols{names: map[string]string{}, values: map[string]string{}} }

var (
	uuidValue = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	timeValue = regexp.MustCompile(`^\d{4}-\d\d-\d\dT[\d:.]+Z$`)
	symbolRef = regexp.MustCompile(`^\$(id|at)\.\d+$`)
)

func (s *symbols) name(kind, canonical, value string) string {
	if name, ok := s.names[canonical]; ok {
		return name
	}
	n := 1
	for name := range s.values {
		if strings.HasPrefix(name, "$"+kind) {
			n++
		}
	}
	name := "$" + kind + "." + strconv.Itoa(n)
	s.names[canonical], s.values[name] = name, value
	return name
}

// abstract replaces server-assigned values by their symbols. Map keys are visited in order, so that the
// numbering is the same on every run.
func (s *symbols) abstract(tree any) any {
	switch node := tree.(type) {
	case []any:
		out := make([]any, len(node))
		for i, child := range node {
			out[i] = s.abstract(child)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(node))
		for _, key := range sortedKeys(node) {
			out[key] = s.abstract(node[key])
		}
		return out
	case string:
		if uuidValue.MatchString(node) {
			return s.name("id", node, node)
		}
		if timeValue.MatchString(node) {
			if at, err := time.Parse(time.RFC3339Nano, node); err == nil {
				return s.name("at", at.Format(time.RFC3339Nano), node)
			}
		}
	}
	return tree
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func (s *symbols) resolve(tree any) (any, error) {
	switch node := tree.(type) {
	case []any:
		out := make([]any, len(node))
		for i, child := range node {
			value, err := s.resolve(child)
			if err != nil {
				return nil, err
			}
			out[i] = value
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(node))
		for key, child := range node {
			value, err := s.resolve(child)
			if err != nil {
				return nil, err
			}
			out[key] = value
		}
		return out, nil
	case string:
		if symbolRef.MatchString(node) {
			value, ok := s.values[node]
			if !ok {
				return nil, fmt.Errorf("%s is not assigned yet", node)
			}
			return value, nil
		}
	}
	return tree, nil
}

// player runs steps against one server, Node or Go.
type player struct {
	connect func(peer string) notifyv1.NotifyServiceClient
	symbols *symbols
	streams []grpc.ServerStreamingClient[notifyv1.Alert]
}

const (
	defaultPeer   = "xstockstrat-ui"
	sentinelTitle = "sentinel"
)

func (p *player) play(ctx context.Context, step goldenStep) (any, error) {
	// Two emits never share a millisecond: it is the only order ListAlerts has.
	time.Sleep(3 * time.Millisecond)
	if step.RPC == "drain" {
		return p.drain()
	}
	peer := step.Peer
	if peer == "" {
		peer = defaultPeer
	}
	for _, key := range sortedKeys(anyMap(step.Metadata)) {
		ctx = metadata.AppendToOutgoingContext(ctx, key, step.Metadata[key])
	}
	resolved, err := p.symbols.resolve(any(step.Request))
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(resolved)
	if err != nil {
		return nil, err
	}
	c := p.connect(peer)
	switch step.RPC {
	case "EmitAlert":
		return call(ctx, p, raw, &notifyv1.EmitAlertRequest{}, c.EmitAlert)
	case "AcknowledgeAlert":
		return call(ctx, p, raw, &notifyv1.AcknowledgeAlertRequest{}, c.AcknowledgeAlert)
	case "ListAlerts":
		return call(ctx, p, raw, &notifyv1.ListAlertsRequest{}, c.ListAlerts)
	case "MarkAlertRead":
		return call(ctx, p, raw, &notifyv1.MarkAlertReadRequest{}, c.MarkAlertRead)
	case "GetAlert":
		return call(ctx, p, raw, &notifyv1.GetAlertRequest{}, c.GetAlert)
	case "RegisterPushSubscription":
		return call(ctx, p, raw, &notifyv1.RegisterPushSubscriptionRequest{}, c.RegisterPushSubscription)
	case "UnregisterPushSubscription":
		return call(ctx, p, raw, &notifyv1.UnregisterPushSubscriptionRequest{}, c.UnregisterPushSubscription)
	case "FanoutWebhook":
		return call(ctx, p, raw, &notifyv1.FanoutWebhookRequest{}, c.FanoutWebhook)
	case "StreamAlerts":
		req := &notifyv1.StreamAlertsRequest{}
		if err := protojson.Unmarshal(raw, req); err != nil {
			return nil, err
		}
		stream, err := c.StreamAlerts(ctx, req)
		if err != nil {
			return nil, err
		}
		if step.Metadata["x-user-id"] == "" {
			_, err := stream.Recv()
			return errorResult(err), nil
		}
		p.streams = append(p.streams, stream)
		// The server gives no sign that it has registered a stream.
		time.Sleep(500 * time.Millisecond)
		return map[string]any{"open": true}, nil
	}
	return nil, fmt.Errorf("unknown rpc %q", step.RPC)
}

func anyMap(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for key, value := range m {
		out[key] = value
	}
	return out
}

func call[Req, Resp proto.Message](ctx context.Context, p *player, raw []byte, req Req, rpc func(context.Context, Req, ...grpc.CallOption) (Resp, error)) (any, error) {
	if err := protojson.Unmarshal(raw, req); err != nil {
		return nil, err
	}
	resp, err := rpc(ctx, req)
	if err != nil {
		return errorResult(err), nil
	}
	tree, err := messageTree(resp)
	return p.symbols.abstract(tree), err
}

func errorResult(err error) any {
	s := status.Convert(err)
	return map[string]any{"code": float64(s.Code()), "message": s.Message()}
}

// messageTree shows every field, so that an absent and an empty value of a message field differ.
func messageTree(m proto.Message) (any, error) {
	raw, err := protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true, UseEnumNumbers: true}.Marshal(m)
	if err != nil {
		return nil, err
	}
	var tree any
	return tree, json.Unmarshal(raw, &tree)
}

// drain reads every stream up to and including the next sentinel alert.
func (p *player) drain() (any, error) {
	out := []any{}
	for i, stream := range p.streams {
		got := []any{}
		for {
			a, err := stream.Recv()
			if err != nil {
				return nil, fmt.Errorf("stream %d: %w", i, err)
			}
			tree, err := messageTree(a)
			if err != nil {
				return nil, err
			}
			got = append(got, p.symbols.abstract(tree))
			if a.GetTitle() == sentinelTitle {
				break
			}
		}
		out = append(out, got)
	}
	return out, nil
}

func compareResult(step goldenStep, got any) error {
	want := step.Node
	if step.Go != nil {
		want = step.Go.Result
	}
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		return fmt.Errorf("step %s:\n got %s\nwant %s", step.ID, g, w)
	}
	return nil
}

func TestGolden_TranscriptIsWellFormed(t *testing.T) {
	data, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := parseTranscript(data)
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, s := range tr.Steps {
		covered[s.RPC] = true
	}
	for _, method := range notifyv1.NotifyService_ServiceDesc.Methods {
		if !covered[method.MethodName] {
			t.Errorf("no step calls %s", method.MethodName)
		}
	}
	if !covered["StreamAlerts"] || !covered["drain"] || len(tr.Dump) != 5 || tr.Provenance["base_sha"] == nil || tr.Provenance["node_image"] == nil {
		t.Errorf("incomplete: %v, %d tables, provenance %v", covered, len(tr.Dump), tr.Provenance)
	}
}

func TestGolden_OverridesAreLimited(t *testing.T) {
	step := func(override string) string {
		return `{"steps":[{"id":"a","rpc":"GetAlert","node":{"code":13,"message":"x"},"go":` + override + `}]}`
	}
	for name, c := range map[string]struct {
		transcript string
		ok         bool
	}{
		"text of a database error": {step(`{"letter":"b","result":{"code":13,"message":"y"}}`), true},
		"another code under (b)":   {step(`{"letter":"b","result":{"code":14,"message":"y"}}`), false},
		"unknown letter":           {step(`{"letter":"s","result":{"code":13,"message":"y"}}`), false},
		"no change":                {step(`{"letter":"b","result":{"code":13,"message":"x"}}`), false},
		"an extra field":           {step(`{"letter":"b","result":{"code":13,"message":"y","z":1}}`), false},
		"a success":                {step(`{"letter":"b","result":{"alert":1}}`), false},
		"repeated id":              {`{"steps":[{"id":"a","node":1},{"id":"a","node":1}]}`, false},
		"no recording":             {`{"steps":[{"id":"a"}]}`, false},
	} {
		if _, err := parseTranscript([]byte(c.transcript)); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestGolden_Symbols(t *testing.T) {
	const id1, id2 = "0f8fad5b-d9cb-469f-a165-70867728950e", "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	s := newSymbols()
	got := s.abstract(map[string]any{"b": []any{id2, id1, id2}, "a": id1, "c": "2026-12-25T06:55:07.140Z", "d": "2026-12-25T06:55:07.14Z",
		"e": "2026-12-25T06:55:07.141Z", "f": "not-an-id", "g": 1.0, "h": nil})
	want := map[string]any{"b": []any{"$id.2", "$id.1", "$id.2"}, "a": "$id.1", "c": "$at.1", "d": "$at.1", "e": "$at.2", "f": "not-an-id", "g": 1.0, "h": nil}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
	back, err := s.resolve(map[string]any{"x": []any{"$id.2", "$5.00"}})
	if err != nil || !reflect.DeepEqual(back, map[string]any{"x": []any{id2, "$5.00"}}) {
		t.Errorf("%v, %v", back, err)
	}
	if _, err := s.resolve("$id.3"); err == nil {
		t.Error("an unassigned symbol was accepted")
	}
}

func TestGolden_ComparisonFindsADifference(t *testing.T) {
	step := goldenStep{ID: "a", Node: map[string]any{"code": 13.0, "message": "x"}}
	other := map[string]any{"code": 13.0, "message": "y"}
	if compareResult(step, step.Node) != nil || compareResult(step, other) == nil {
		t.Error("node result")
	}
	step.Go = &goldenOverride{Letter: "b", Result: other}
	if compareResult(step, other) != nil || compareResult(step, step.Node) == nil {
		t.Error("override")
	}
}
