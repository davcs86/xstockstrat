package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
)

// The "node" results under goldenDir are recordings of the Node service at provenance.base_sha:
// never edit one by hand. A Go difference is a "go" override with its FR-10 letter, or a defect.
const (
	goldenDir = "../testdata/golden"
	runToken  = "{{run}}"
	// A longer string is stored as {"$repeat": [unit, count]}.
	repeatOver = 256
)

type transcript struct {
	Provenance map[string]any `json:"provenance"`
	Steps      []goldenStep   `json:"steps"`
}

type goldenStep struct {
	ID          string            `json:"id"`
	RPC         string            `json:"rpc"`
	Request     map[string]any    `json:"request"`
	Metadata    map[string]string `json:"metadata"`
	DeadlineMs  int               `json:"deadline_ms"`
	Bind        int               `json:"bind,omitempty"`
	WhileOpen   []goldenAppend    `json:"while_open,omitempty"`
	ExpectCount int               `json:"expect_count,omitempty"`
	Node        map[string]any    `json:"node"`
	Go          map[string]any    `json:"go,omitempty"`
}

// goldenAppend is an AppendEvent sent while a stream step is open.
type goldenAppend struct {
	Request  map[string]any    `json:"request"`
	Metadata map[string]string `json:"metadata"`
	Bind     int               `json:"bind,omitempty"`
}

// goldenRun is one execution of a transcript: its row namespace and the symbols bound so far.
type goldenRun struct {
	prefix  string
	ids     map[int]string
	seqs    map[int]string
	recs    map[int]string
	lastSeq int64
}

func newGoldenRun() *goldenRun {
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		panic(err)
	}
	return &goldenRun{prefix: "g" + hex.EncodeToString(random), ids: map[int]string{}, seqs: map[int]string{}, recs: map[int]string{}}
}

var (
	goldenRPCs      = []string{"AppendEvent", "QueryEvents", "GetEvent", "StreamEvents", "ExportEvents"}
	sequenceKeys    = []string{"sequence", "next_page_token", "page_token", "from_sequence"}
	namespacedKeys  = []string{"stream_key", "event_type", "user_id", "idempotency_key"}
	symbolReference = regexp.MustCompile(`^\$(id|seq|rec)\.([1-9][0-9]*)$`)
)

func parseTranscript(data []byte) (*transcript, error) {
	var tr transcript
	if err := json.Unmarshal(data, &tr); err != nil {
		return nil, err
	}
	seen, binds := map[string]bool{}, map[int]bool{}
	for _, s := range tr.Steps {
		if s.ID == "" || seen[s.ID] {
			return nil, fmt.Errorf("step id %q is empty or repeated", s.ID)
		}
		seen[s.ID] = true
		if err := checkStep(s, binds); err != nil {
			return nil, fmt.Errorf("step %s: %w", s.ID, err)
		}
	}
	return &tr, nil
}

func checkStep(s goldenStep, binds map[int]bool) error {
	if !slices.Contains(goldenRPCs, s.RPC) {
		return fmt.Errorf("unknown rpc %q", s.RPC)
	}
	if s.Node == nil || s.DeadlineMs <= 0 {
		return errors.New("a step needs a node result and a deadline_ms")
	}
	calls := []goldenAppend{{Request: s.Request, Metadata: s.Metadata, Bind: s.Bind}}
	for _, call := range append(calls, s.WhileOpen...) {
		if err := checkNamespace(s.RPC, call); err != nil {
			return err
		}
		if call.Bind == 0 {
			continue
		}
		if call.Bind < 0 || binds[call.Bind] {
			return fmt.Errorf("bind %d is not a new positive number", call.Bind)
		}
		binds[call.Bind] = true
	}
	stream := s.RPC == "StreamEvents"
	if (s.Bind != 0 && s.RPC != "AppendEvent") || (!stream && (len(s.WhileOpen) > 0 || s.ExpectCount != 0)) {
		return errors.New("bind belongs to AppendEvent, while_open and expect_count to StreamEvents")
	}
	if stream && s.ExpectCount <= len(s.WhileOpen) {
		return errors.New("expect_count must cover one replayed row before the while_open appends")
	}
	if !scopedRead(s) {
		return errors.New("a read needs a run-namespaced filter: stream_key, event_type or the owner")
	}
	for _, tree := range []any{s.Request, s.WhileOpen, s.Node, s.Go} {
		if at := sequenceLiteral(jsonTree(tree)); at != "" {
			return fmt.Errorf("positive sequence literal at %q: sequences compare by $seq symbol", at)
		}
	}
	_, err := expectedGo(s)
	return err
}

// jsonTree is v as decoded JSON: maps, slices, strings, float64, bool and nil only.
func jsonTree(v any) any {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		panic(err)
	}
	return tree
}

func checkNamespace(rpc string, call goldenAppend) error {
	for _, key := range namespacedKeys {
		value, _ := call.Request[key].(string)
		parts := []string{value}
		if rpc == "ExportEvents" && key == "event_type" {
			parts = strings.Split(value, ",")
		}
		for _, part := range parts {
			if part = strings.TrimSpace(part); part != "" && !strings.HasPrefix(part, runToken) {
				return fmt.Errorf("request %s %q does not start with %s", key, part, runToken)
			}
		}
	}
	if caller, sent := call.Metadata["x-user-id"]; sent && !strings.HasPrefix(caller, runToken) {
		return fmt.Errorf("metadata x-user-id %q does not start with %s", caller, runToken)
	}
	return nil
}

func scopedRead(s goldenStep) bool {
	text := func(key string) bool { v, _ := s.Request[key].(string); return v != "" }
	ownerOnly, _ := s.Request["owner_only"].(bool)
	switch s.RPC {
	case "QueryEvents":
		return text("stream_key") || text("event_type") || (ownerOnly && s.Metadata["x-user-id"] != "")
	case "StreamEvents":
		return text("stream_key") || text("event_type")
	case "ExportEvents":
		return s.Metadata["x-user-id"] != ""
	}
	return true
}

// sequenceLiteral returns the path of the first positive integer in a sequence position.
func sequenceLiteral(tree any) string {
	switch node := tree.(type) {
	case []any:
		for i, child := range node {
			if at := sequenceLiteral(child); at != "" {
				return strconv.Itoa(i) + "." + at
			}
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(node)) {
			if slices.Contains(sequenceKeys, key) && positiveInteger(node[key]) {
				return key
			}
			if at := sequenceLiteral(node[key]); at != "" {
				return key + "." + at
			}
		}
	}
	return ""
}

func positiveInteger(v any) bool {
	switch value := v.(type) {
	case float64:
		return value > 0
	case string:
		n, err := strconv.ParseUint(value, 10, 64)
		return err == nil && n > 0
	}
	return false
}

// expand turns a stored request into the one sent: the run prefix, bound symbols, $repeat strings.
func (r *goldenRun) expand(v any) (any, error) {
	switch node := v.(type) {
	case string:
		if ref := symbolReference.FindStringSubmatch(node); ref != nil {
			n, _ := strconv.Atoi(ref[2])
			value, bound := map[string]map[int]string{"id": r.ids, "seq": r.seqs, "rec": r.recs}[ref[1]][n]
			if !bound {
				return nil, fmt.Errorf("reference to the unbound symbol %s", node)
			}
			return value, nil
		}
		return strings.ReplaceAll(node, runToken, r.prefix), nil
	case []any:
		out := make([]any, len(node))
		for i, child := range node {
			expanded, err := r.expand(child)
			if err != nil {
				return nil, err
			}
			out[i] = expanded
		}
		return out, nil
	case map[string]any:
		if repeat, ok := node["$repeat"]; ok {
			parts, _ := repeat.([]any)
			if len(node) != 1 || len(parts) != 2 {
				return nil, fmt.Errorf("$repeat wants [unit, count], got %v", repeat)
			}
			unit, isText := parts[0].(string)
			count, isNumber := parts[1].(float64)
			if !isText || !isNumber || unit == "" || count < 1 {
				return nil, fmt.Errorf("$repeat wants [unit, count], got %v", repeat)
			}
			return strings.Repeat(unit, int(count)), nil
		}
		out := make(map[string]any, len(node))
		for key, child := range node {
			expanded, err := r.expand(child)
			if err != nil {
				return nil, err
			}
			out[key] = expanded
		}
		return out, nil
	}
	return v, nil
}

// collapse is what both the recorder and the comparator apply to a result before it is stored or
// compared: an event's symbols follow its event_id, never a value shared with another event.
func (r *goldenRun) collapse(v any) any {
	switch node := v.(type) {
	case string:
		text := strings.ReplaceAll(node, r.prefix, runToken)
		if len(text) <= repeatOver {
			return text
		}
		unit := repeatUnit(text)
		return map[string]any{"$repeat": []any{unit, float64(len(text) / len(unit))}}
	case []any:
		out := make([]any, len(node))
		for i, child := range node {
			out[i] = r.collapse(child)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(node))
		for key, child := range node {
			out[key] = r.collapse(child)
		}
		if n := boundAs(r.ids, node["event_id"]); n != 0 {
			symbol := strconv.Itoa(n)
			out["event_id"] = "$id." + symbol
			if node["sequence"] == r.seqs[n] {
				out["sequence"] = "$seq." + symbol
			}
			for _, key := range []string{"recorded_at", "occurred_at"} {
				if node[key] == r.recs[n] {
					out[key] = "$rec." + symbol
				}
			}
		}
		if n := boundAs(r.seqs, node["next_page_token"]); n != 0 {
			out["next_page_token"] = "$seq." + strconv.Itoa(n)
		}
		return out
	}
	return v
}

func boundAs(symbols map[int]string, value any) int {
	for n, bound := range symbols {
		if value == bound {
			return n
		}
	}
	return 0
}

// repeatUnit is the shortest string that text is a whole number of copies of.
func repeatUnit(text string) string {
	for size := 1; size <= len(text)/2; size++ {
		if len(text)%size == 0 && strings.Repeat(text[:size], len(text)/size) == text {
			return text[:size]
		}
	}
	return text
}

// bind records an append's response as $id.n, $seq.n and $rec.n.
func (r *goldenRun) bind(n int, response any) error {
	fields, _ := response.(map[string]any)
	id, _ := fields["event_id"].(string)
	sequence, _ := fields["sequence"].(string)
	recordedAt, _ := fields["recorded_at"].(string)

	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("$id.%d = %q is not a UUID", n, id)
	}
	if boundAs(r.ids, id) != 0 {
		return fmt.Errorf("$id.%d = %s repeats an id bound earlier", n, id)
	}
	seq, err := strconv.ParseInt(sequence, 10, 64)
	if err != nil || seq <= r.lastSeq {
		return fmt.Errorf("$seq.%d = %q is not greater than every sequence bound earlier (%d)", n, sequence, r.lastSeq)
	}
	at, err := time.Parse(time.RFC3339Nano, recordedAt)
	if err != nil || at.Nanosecond()%int(time.Millisecond) != 0 {
		return fmt.Errorf("$rec.%d = %q is not a time at millisecond precision", n, recordedAt)
	}
	r.ids[n], r.seqs[n], r.recs[n], r.lastSeq = id, sequence, recordedAt, seq
	return nil
}

// expectedGo is the node result with only the fields the override's FR-10 letter binds replaced.
func expectedGo(s goldenStep) (map[string]any, error) {
	if s.Go == nil {
		return s.Node, nil
	}
	letter, _ := s.Go["letter"].(string)
	if len(letter) != 1 || letter < "a" || letter > "v" {
		return nil, fmt.Errorf("an override needs an FR-10 letter (a-v), got %q", letter)
	}
	var fields []string
	named, _ := s.Go["fields"].([]any)
	for _, field := range named {
		path, _ := field.(string)
		fields = append(fields, path)
	}
	if len(fields) == 0 {
		return nil, errors.New("an override needs the explicit list of fields it changes")
	}

	values := maps.Clone(s.Go)
	delete(values, "letter")
	delete(values, "fields")
	expected, _ := jsonTree(s.Node).(map[string]any)
	for _, field := range fields {
		value, set := valueAt(values, field)
		if !set || !replaceAt(expected, field, value) {
			return nil, fmt.Errorf("fields names %q, which the override or the node result does not hold", field)
		}
	}
	for _, leaf := range leafPaths("", values) {
		if !slices.ContainsFunc(fields, func(field string) bool { return leaf == field || strings.HasPrefix(leaf, field+".") }) {
			return nil, fmt.Errorf("the override changes %q, which its fields do not name", leaf)
		}
	}
	if reflect.DeepEqual(expected, jsonTree(s.Node)) {
		return nil, errors.New("the override equals the node result")
	}

	status := func(field string) bool { return field == "code" || field == "message" }
	failed := s.Node["code"] != 0.0 || expected["code"] != 0.0
	serverStream := s.RPC == "StreamEvents" || s.RPC == "ExportEvents"
	if letter == "a" && (!serverStream || !failed || !allOf(fields, status)) {
		return nil, fmt.Errorf("letter (a) changes only the code and message of a failed server stream, not %v of %s", fields, s.RPC)
	}
	if letter == "c" && !allOf(fields, func(field string) bool { return field == "message" }) {
		return nil, fmt.Errorf("letter (c) changes only the message, not %v", fields)
	}
	return expected, nil
}

func allOf(fields []string, allowed func(string) bool) bool {
	return !slices.ContainsFunc(fields, func(field string) bool { return !allowed(field) })
}

// child is one path segment below a decoded JSON node: an object key or an array index.
func child(node any, segment string) (any, bool) {
	switch parent := node.(type) {
	case map[string]any:
		value, ok := parent[segment]
		return value, ok
	case []any:
		if i, err := strconv.Atoi(segment); err == nil && i >= 0 && i < len(parent) {
			return parent[i], true
		}
	}
	return nil, false
}

func valueAt(tree any, path string) (any, bool) {
	for _, segment := range strings.Split(path, ".") {
		next, ok := child(tree, segment)
		if !ok {
			return nil, false
		}
		tree = next
	}
	return tree, true
}

// replaceAt sets an existing field: an override may not add one the node result lacks.
func replaceAt(tree any, path string, value any) bool {
	segments := strings.Split(path, ".")
	last := segments[len(segments)-1]
	parent, ok := valueAt(tree, strings.Join(segments[:len(segments)-1], "."))
	if len(segments) == 1 {
		parent, ok = tree, true
	}
	if _, exists := child(parent, last); !ok || !exists {
		return false
	}
	switch node := parent.(type) {
	case map[string]any:
		node[last] = value
	case []any:
		i, _ := strconv.Atoi(last)
		node[i] = value
	}
	return true
}

// leafPaths lists the values an override carries; a null entry only holds an array position.
func leafPaths(prefix string, tree any) []string {
	var paths []string
	walk := func(segment string, value any) {
		paths = append(paths, leafPaths(strings.TrimPrefix(prefix+"."+segment, "."), value)...)
	}
	switch node := tree.(type) {
	case nil:
		return nil
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(node)) {
			walk(key, node[key])
		}
	case []any:
		for i, value := range node {
			walk(strconv.Itoa(i), value)
		}
	}
	if len(paths) == 0 && prefix != "" {
		return []string{prefix}
	}
	return paths
}

func compareResult(s goldenStep, got map[string]any) error {
	want, err := expectedGo(s)
	if err != nil {
		return fmt.Errorf("step %s: %w", s.ID, err)
	}
	if at := firstDifference("", jsonTree(want), jsonTree(got)); at != "" {
		return fmt.Errorf("step %s differs from the recording at %s", s.ID, at)
	}
	return nil
}

func firstDifference(path string, want, got any) string {
	wantMap, isMap := want.(map[string]any)
	gotMap, gotIsMap := got.(map[string]any)
	wantList, isList := want.([]any)
	gotList, gotIsList := got.([]any)
	switch {
	case isMap && gotIsMap:
		keys := slices.Sorted(maps.Keys(wantMap))
		for key := range gotMap {
			if _, known := wantMap[key]; !known {
				keys = append(keys, key)
			}
		}
		for _, key := range keys {
			wantChild, wanted := wantMap[key]
			gotChild, present := gotMap[key]
			at := strings.TrimPrefix(path+"."+key, ".")
			if wanted != present {
				return fmt.Sprintf("%s: got %v (present %t), want %v (present %t)", at, gotChild, present, wantChild, wanted)
			}
			if diff := firstDifference(at, wantChild, gotChild); diff != "" {
				return diff
			}
		}
		return ""
	case isList && gotIsList && len(wantList) == len(gotList):
		for i := range wantList {
			if diff := firstDifference(strings.TrimPrefix(path+"."+strconv.Itoa(i), "."), wantList[i], gotList[i]); diff != "" {
				return diff
			}
		}
		return ""
	case isList && gotIsList:
		return fmt.Sprintf("%s: got %d entries, want %d", path, len(gotList), len(wantList))
	case reflect.DeepEqual(want, got):
		return ""
	}
	return fmt.Sprintf("%s: got %v, want %v", path, got, want)
}

var goldenJSON = protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}

func protoTree(m proto.Message) any {
	data, err := goldenJSON.Marshal(m)
	if err != nil {
		panic(err)
	}
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		panic(err)
	}
	return tree
}

func (r *goldenRun) request(stored map[string]any, into proto.Message) error {
	expanded, err := r.expand(jsonTree(stored))
	if err != nil {
		return err
	}
	data, err := json.Marshal(expanded)
	if err != nil {
		return err
	}
	if string(data) == "null" {
		return nil
	}
	return protojson.Unmarshal(data, into)
}

func (r *goldenRun) outgoing(ctx context.Context, md map[string]string) context.Context {
	for key, value := range md {
		ctx = metadata.AppendToOutgoingContext(ctx, key, strings.ReplaceAll(value, runToken, r.prefix))
	}
	return ctx
}

func goldenEnding(err error) map[string]any {
	st := status.Convert(err)
	return map[string]any{"code": float64(st.Code()), "message": st.Message()}
}

func goldenCall[Req, Resp proto.Message](ctx context.Context, r *goldenRun, stored map[string]any, req Req,
	call func(context.Context, Req, ...grpc.CallOption) (Resp, error)) (map[string]any, error) {
	if err := r.request(stored, req); err != nil {
		return nil, err
	}
	resp, err := call(ctx, req)
	result := goldenEnding(err)
	if err == nil {
		result["response"] = protoTree(resp)
	}
	return result, nil
}

func (r *goldenRun) append(ctx context.Context, client ledgerv1.LedgerServiceClient, call goldenAppend) (map[string]any, error) {
	result, err := goldenCall(r.outgoing(ctx, call.Metadata), r, call.Request, &ledgerv1.AppendEventRequest{}, client.AppendEvent)
	if err != nil || call.Bind == 0 {
		return result, err
	}
	if result["code"] != 0.0 {
		return nil, fmt.Errorf("the append binding %d failed: %v", call.Bind, result)
	}
	return result, r.bind(call.Bind, result["response"])
}

// readStream reads n messages (n < 0: to the end) and reports the ending when the stream ended.
func readStream[M proto.Message](recv func() (M, error), n int, into *[]any) (ended bool, ending error) {
	for ; n != 0; n-- {
		message, err := recv()
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		if err != nil {
			return true, err
		}
		*into = append(*into, protoTree(message))
	}
	return false, nil
}

// play runs one step against a ledger and returns its normalized result.
func (r *goldenRun) play(ctx context.Context, client ledgerv1.LedgerServiceClient, s goldenStep) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.DeadlineMs)*time.Millisecond)
	defer cancel()
	result, err := r.run(ctx, client, s)
	if err != nil {
		return nil, err
	}
	collapsed, _ := r.collapse(result).(map[string]any)
	return collapsed, nil
}

func (r *goldenRun) run(ctx context.Context, client ledgerv1.LedgerServiceClient, s goldenStep) (map[string]any, error) {
	call := r.outgoing(ctx, s.Metadata)
	messages := []any{}
	streamed := func(ending error) (map[string]any, error) {
		result := goldenEnding(ending)
		result["stream"] = messages
		return result, nil
	}
	switch s.RPC {
	case "AppendEvent":
		return r.append(ctx, client, goldenAppend{Request: s.Request, Metadata: s.Metadata, Bind: s.Bind})
	case "QueryEvents":
		return goldenCall(call, r, s.Request, &ledgerv1.QueryEventsRequest{}, client.QueryEvents)
	case "GetEvent":
		return goldenCall(call, r, s.Request, &ledgerv1.GetEventRequest{}, client.GetEvent)
	case "ExportEvents":
		req := &ledgerv1.ExportEventsRequest{}
		if err := r.request(s.Request, req); err != nil {
			return nil, err
		}
		stream, err := client.ExportEvents(call, req)
		if err != nil {
			return streamed(err)
		}
		_, ending := readStream(stream.Recv, -1, &messages)
		return streamed(ending)
	}

	req := &ledgerv1.StreamEventsRequest{}
	if err := r.request(s.Request, req); err != nil {
		return nil, err
	}
	stream, err := client.StreamEvents(call, req)
	if err != nil {
		return streamed(err)
	}
	// The replayed rows have arrived before the first live append: the subscription exists by then.
	if ended, ending := readStream(stream.Recv, s.ExpectCount-len(s.WhileOpen), &messages); ended {
		return streamed(ending)
	}
	for _, live := range s.WhileOpen {
		if result, err := r.append(ctx, client, live); err != nil || result["code"] != 0.0 {
			return nil, fmt.Errorf("append while the stream is open: %v %v", result, err)
		}
	}
	_, ending := readStream(stream.Recv, len(s.WhileOpen), &messages)
	return streamed(ending)
}

func wantRuleError(t *testing.T, err error, fragment string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), fragment) {
		t.Fatalf("error = %v, want one naming %q", err, fragment)
	}
}

func parseSteps(steps ...goldenStep) error {
	data, err := json.Marshal(transcript{Provenance: map[string]any{}, Steps: steps})
	if err != nil {
		panic(err)
	}
	_, err = parseTranscript(data)
	return err
}

func goldenStatus(code float64, message string) map[string]any {
	return map[string]any{"code": code, "message": message}
}

func goldenUnary(response map[string]any) map[string]any {
	return map[string]any{"code": 0.0, "message": "", "response": response}
}

func goldenStream(code float64, message string, messages ...any) map[string]any {
	return map[string]any{"code": code, "message": message, "stream": append([]any{}, messages...)}
}

func goldenEvent(n string, overrides map[string]any) map[string]any {
	ev := map[string]any{
		"event_id": "$id." + n, "sequence": "$seq." + n, "recorded_at": "$rec." + n, "occurred_at": "2026-06-01T12:00:00Z",
		"event_type": runToken + ".order.created", "stream_key": runToken + ":o1", "source_service": "golden",
		"correlation_id": "", "user_id": "", "payload": map[string]any{}, "metadata": map[string]any{},
	}
	for k, v := range overrides {
		ev[k] = v
	}
	return ev
}

func goldenPage(nextToken string, events ...any) map[string]any {
	return map[string]any{
		"events": append([]any{}, events...),
		"page":   map[string]any{"next_page_token": nextToken, "total_count": float64(len(events))},
	}
}

func appendStep(bind int, request map[string]any) goldenStep {
	n := itoa(int64(bind))
	return goldenStep{
		ID: "append-" + n, RPC: "AppendEvent", Request: request, DeadlineMs: 5000, Bind: bind,
		Node: goldenUnary(map[string]any{"event_id": "$id." + n, "sequence": "$seq." + n, "recorded_at": "$rec." + n}),
	}
}

func queryStep(request map[string]any, metadata map[string]string, response map[string]any) goldenStep {
	return goldenStep{ID: "query", RPC: "QueryEvents", Request: request, Metadata: metadata, DeadlineMs: 5000, Node: goldenUnary(response)}
}

func getStep(node map[string]any) goldenStep {
	return goldenStep{ID: "get", RPC: "GetEvent", Request: map[string]any{"event_id": "not-a-uuid"}, DeadlineMs: 5000, Node: node}
}

func exportStep(metadata map[string]string, node map[string]any) goldenStep {
	return goldenStep{ID: "export", RPC: "ExportEvents", Request: map[string]any{}, Metadata: metadata, DeadlineMs: 2000, Node: node}
}

var (
	onRunKey  = map[string]any{"stream_key": runToken + ":o1"}
	asRunUser = map[string]string{"x-user-id": runToken + "alice"}
)

func TestGoldenCompare_LoaderRejectsAPositiveSequenceLiteral(t *testing.T) {
	bound := appendStep(1, map[string]any{"stream_key": runToken + ":o1", "event_type": runToken + ".order.created"})
	literal := map[string]goldenStep{
		"sequence in a result":        queryStep(onRunKey, nil, goldenPage("", goldenEvent("1", map[string]any{"sequence": "7"}))),
		"sequence as a number":        queryStep(onRunKey, nil, goldenPage("", goldenEvent("1", map[string]any{"sequence": 7.0}))),
		"next_page_token in a result": queryStep(onRunKey, nil, goldenPage("7", goldenEvent("1", nil))),
		"page_token in a request":     queryStep(map[string]any{"stream_key": runToken + ":o1", "page": map[string]any{"page_token": "7"}}, nil, goldenPage("")),
		"from_sequence in a request":  queryStep(map[string]any{"stream_key": runToken + ":o1", "from_sequence": "7"}, nil, goldenPage("")),
		"sequence in an override": func() goldenStep {
			s := queryStep(onRunKey, nil, goldenPage("", goldenEvent("1", nil)))
			s.Go = map[string]any{"letter": "k", "fields": []any{"response.events.0.sequence"},
				"response": map[string]any{"events": []any{map[string]any{"sequence": "7"}}}}
			return s
		}(),
	}
	for name, step := range literal {
		t.Run(name, func(t *testing.T) {
			wantRuleError(t, parseSteps(bound, step), "positive sequence literal")
		})
	}

	allowed := []goldenStep{
		bound,
		queryStep(map[string]any{"stream_key": runToken + ":o1", "from_sequence": 0.0, "page": map[string]any{"page_token": "$seq.1"}}, nil,
			goldenPage("$seq.1", goldenEvent("1", nil))),
		func() goldenStep {
			s := queryStep(map[string]any{"stream_key": runToken + ":o1", "page": map[string]any{"page_token": "abc"}}, nil, nil)
			s.Node = goldenStatus(3, "invalid page_token")
			return s
		}(),
	}
	allowed[2].ID = "bad-token"
	if err := parseSteps(allowed...); err != nil {
		t.Fatalf("symbols, from_sequence 0, an empty next_page_token and page_token \"abc\" were rejected: %v", err)
	}
}

func TestGoldenCompare_LoaderRejectsAnUnscopedRead(t *testing.T) {
	stream := func(request map[string]any) goldenStep {
		return goldenStep{ID: "stream", RPC: "StreamEvents", Request: request, DeadlineMs: 5000, ExpectCount: 1, Node: goldenStream(0, "", goldenEvent("1", nil))}
	}
	unscoped := map[string]goldenStep{
		"query without a filter":                queryStep(map[string]any{"source_service": "golden"}, nil, goldenPage("")),
		"query owner_only without a caller":     queryStep(map[string]any{"owner_only": true}, nil, goldenPage("")),
		"query with a caller but no owner_only": queryStep(map[string]any{}, asRunUser, goldenPage("")),
		"stream without a filter":               stream(map[string]any{"from_sequence": 0.0}),
		"export without a caller":               exportStep(nil, goldenStream(0, "")),
	}
	for name, step := range unscoped {
		t.Run(name, func(t *testing.T) {
			wantRuleError(t, parseSteps(step), "run-namespaced filter")
		})
	}

	scoped := []goldenStep{
		appendStep(1, map[string]any{"stream_key": runToken + ":o1", "event_type": runToken + ".order.created"}),
		queryStep(onRunKey, nil, goldenPage("")),
		queryStep(map[string]any{"event_type": runToken + ".order.created"}, nil, goldenPage("")),
		queryStep(map[string]any{"owner_only": true}, asRunUser, goldenPage("")),
		stream(onRunKey),
		stream(map[string]any{"event_type": runToken + ".order.created"}),
		exportStep(asRunUser, goldenStream(0, "")),
	}
	for i := range scoped {
		scoped[i].ID += itoa(int64(i))
	}
	if err := parseSteps(scoped...); err != nil {
		t.Fatalf("scoped reads were rejected: %v", err)
	}
}

func TestGoldenCompare_LoaderRejectsARequestOutsideTheRunNamespace(t *testing.T) {
	withField := func(field string) goldenStep {
		request := map[string]any{"stream_key": runToken + ":o1", "event_type": runToken + ".order.created"}
		request[field] = "shared-" + field
		return appendStep(1, request)
	}
	outside := map[string]goldenStep{
		"stream_key":      withField("stream_key"),
		"event_type":      withField("event_type"),
		"user_id":         withField("user_id"),
		"idempotency_key": withField("idempotency_key"),
		"x-user-id": func() goldenStep {
			s := appendStep(1, map[string]any{"stream_key": runToken + ":o1", "event_type": runToken + ".order.created"})
			s.Metadata = map[string]string{"x-user-id": "u-7"}
			return s
		}(),
		"one type of an export subset": func() goldenStep {
			s := exportStep(asRunUser, goldenStream(0, ""))
			s.Request = map[string]any{"event_type": runToken + ".order.created, order.filled"}
			return s
		}(),
		"an append sent while a stream is open": {
			ID: "stream", RPC: "StreamEvents", Request: onRunKey, DeadlineMs: 5000, ExpectCount: 2,
			WhileOpen: []goldenAppend{{Request: map[string]any{"stream_key": "order:1", "event_type": runToken + ".order.created"}, Bind: 2}},
			Node:      goldenStream(0, "", goldenEvent("1", nil), goldenEvent("2", nil)),
		},
	}
	for name, step := range outside {
		t.Run(name, func(t *testing.T) {
			wantRuleError(t, parseSteps(step), runToken)
		})
	}
}

func goldenTwoRunSteps() []goldenStep {
	keyed := func(amount float64) map[string]any {
		return map[string]any{
			"stream_key": runToken + ":o1", "event_type": runToken + ".order.filled", "source_service": "golden",
			"idempotency_key": runToken + ":fill:1", "payload": map[string]any{"amount": amount},
		}
	}
	first := appendStep(1, keyed(500))
	retry := appendStep(1, keyed(900))
	retry.ID, retry.Bind = "retry", 0
	long := appendStep(2, map[string]any{
		"stream_key": runToken + ":o2", "event_type": runToken + ".blob.stored", "source_service": "golden",
		"payload": map[string]any{"blob": map[string]any{"$repeat": []any{"x", 8000.0}}},
	})
	long.Metadata = asRunUser
	return []goldenStep{first, retry, long, queryStep(map[string]any{"stream_key": runToken + ":none"}, nil, goldenPage(""))}
}

func TestGoldenCompare_TwoRunsDifferOnlyInTheirPrefix(t *testing.T) {
	steps := goldenTwoRunSteps()
	if err := parseSteps(steps...); err != nil {
		t.Fatalf("parse: %v", err)
	}
	type played struct {
		prefix  string
		results []map[string]any
		appends []string
		owner   string
	}
	playOnce := func() played {
		t.Helper()
		h := start(t, setup{})
		run := newGoldenRun()
		out := played{prefix: run.prefix}
		for _, step := range steps {
			result, err := run.play(testContext(t), h.client, step)
			if err != nil {
				t.Fatalf("step %s: %v", step.ID, err)
			}
			if err := compareResult(step, result); err != nil {
				t.Fatalf("%v", err)
			}
			out.results = append(out.results, result)
		}
		h.repo.mu.Lock()
		defer h.repo.mu.Unlock()
		if len(h.repo.appends) != 3 {
			t.Fatalf("the repository saw %d appends, want 3", len(h.repo.appends))
		}
		for _, in := range h.repo.appends {
			out.appends = append(out.appends, in.StreamKey+"|"+in.EventType+"|"+in.IdempotencyKey)
			out.owner = in.UserID
		}
		if got := len(h.repo.appends[2].PayloadJSON); got < 8000 {
			t.Fatalf("the $repeat payload reached the repository as %d bytes, want over 8000", got)
		}
		return out
	}
	first, second := playOnce(), playOnce()

	for _, run := range []played{first, second} {
		if len(run.prefix) != 13 || run.prefix[0] != 'g' || strings.Trim(run.prefix[1:], "0123456789abcdef") != "" {
			t.Fatalf("prefix = %q, want g and 12 hex digits", run.prefix)
		}
		want := []string{
			run.prefix + ":o1|" + run.prefix + ".order.filled|" + run.prefix + ":fill:1",
			run.prefix + ":o1|" + run.prefix + ".order.filled|" + run.prefix + ":fill:1",
			run.prefix + ":o2|" + run.prefix + ".blob.stored|",
		}
		if strings.Join(run.appends, "\n") != strings.Join(want, "\n") || run.owner != run.prefix+"alice" {
			t.Fatalf("the service received %v owned by %q, want every key, type, user and idempotency key under %s", run.appends, run.owner, run.prefix)
		}
	}
	if first.prefix == second.prefix {
		t.Fatalf("both runs used the prefix %s", first.prefix)
	}
	a, _ := json.Marshal(first.results)
	b, _ := json.Marshal(second.results)
	if string(a) != string(b) {
		t.Fatalf("normalized results differ between two runs:\n%s\n%s", a, b)
	}
	if strings.Contains(string(a), first.prefix) || !strings.Contains(string(a), `"$id.1"`) || !strings.Contains(string(a), `"$seq.2"`) {
		t.Fatalf("results are not normalized: %s", a)
	}
}

func TestGoldenCompare_RepeatExpandsAndCollapses(t *testing.T) {
	run := newGoldenRun()
	stored := map[string]any{"blob": map[string]any{"$repeat": []any{"ab", 4000.0}}, "note": strings.Repeat("y", repeatOver)}

	expanded, err := run.expand(stored)
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	blob, _ := expanded.(map[string]any)["blob"].(string)
	if len(blob) != 8000 || blob != strings.Repeat("ab", 4000) {
		t.Fatalf("$repeat expanded to %d characters, want \"ab\" 4000 times", len(blob))
	}
	if collapsed := run.collapse(expanded); !jsonEqual(collapsed, stored) {
		t.Fatalf("collapse = %v, want %v: only a string over %d characters is folded", collapsed, stored, repeatOver)
	}
	if _, err := run.expand(map[string]any{"$repeat": []any{"x"}}); err == nil {
		t.Fatal("a $repeat without a count expanded")
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

const (
	goldenIDOne = "11111111-1111-4111-8111-111111111111"
	goldenIDTwo = "22222222-2222-4222-8222-222222222222"
	goldenAt    = "2026-10-21T12:00:00.123Z"
)

func appended(eventID, sequence, recordedAt string) map[string]any {
	return map[string]any{"event_id": eventID, "sequence": sequence, "recorded_at": recordedAt}
}

func TestGoldenCompare_SymbolRules(t *testing.T) {
	bindOne := func(t *testing.T) *goldenRun {
		t.Helper()
		run := newGoldenRun()
		if err := run.bind(1, appended(goldenIDOne, "41", goldenAt)); err != nil {
			t.Fatalf("bind 1: %v", err)
		}
		return run
	}
	t.Run("a $seq that does not increase fails", func(t *testing.T) {
		for _, sequence := range []string{"41", "40"} {
			wantRuleError(t, bindOne(t).bind(2, appended(goldenIDTwo, sequence, goldenAt)), "$seq.2")
		}
	})
	t.Run("a repeated $id fails", func(t *testing.T) {
		wantRuleError(t, bindOne(t).bind(2, appended(goldenIDOne, "42", goldenAt)), "$id.2")
		wantRuleError(t, newGoldenRun().bind(1, appended("evt-1", "41", goldenAt)), "$id.1")
	})
	t.Run("a $rec with digits below the millisecond fails", func(t *testing.T) {
		wantRuleError(t, newGoldenRun().bind(1, appended(goldenIDOne, "41", "2026-10-21T12:00:00.123456Z")), "$rec.1")
	})
	t.Run("a reference to an unbound symbol fails", func(t *testing.T) {
		run := bindOne(t)
		for _, ref := range []string{"$id.2", "$seq.2", "$rec.2"} {
			_, err := run.expand(map[string]any{"page": map[string]any{"page_token": ref}})
			wantRuleError(t, err, ref)
		}
	})
	t.Run("bound symbols replace their values both ways", func(t *testing.T) {
		run := bindOne(t)
		if err := run.bind(2, appended(goldenIDTwo, "42", goldenAt)); err != nil {
			t.Fatalf("bind 2: %v", err)
		}
		request, err := run.expand(map[string]any{"event_id": "$id.2", "from_sequence": "$seq.1", "stream_key": runToken + ":o1"})
		if err != nil {
			t.Fatalf("expand: %v", err)
		}
		if want := map[string]any{"event_id": goldenIDTwo, "from_sequence": "41", "stream_key": run.prefix + ":o1"}; !jsonEqual(request, want) {
			t.Fatalf("expand = %v, want %v", request, want)
		}
		// Both events share one recorded_at: the symbol follows the event, not the value.
		got := run.collapse(map[string]any{
			"events": []any{
				map[string]any{"event_id": goldenIDTwo, "sequence": "42", "recorded_at": goldenAt, "occurred_at": goldenAt, "stream_key": run.prefix + ":o1"},
				map[string]any{"event_id": goldenIDOne, "sequence": "42", "recorded_at": goldenAt, "occurred_at": "2026-06-01T12:00:00Z"},
			},
			"page": map[string]any{"next_page_token": "42", "total_count": 2.0},
		})
		want := map[string]any{
			"events": []any{
				map[string]any{"event_id": "$id.2", "sequence": "$seq.2", "recorded_at": "$rec.2", "occurred_at": "$rec.2", "stream_key": runToken + ":o1"},
				map[string]any{"event_id": "$id.1", "sequence": "42", "recorded_at": "$rec.1", "occurred_at": "2026-06-01T12:00:00Z"},
			},
			"page": map[string]any{"next_page_token": "$seq.2", "total_count": 2.0},
		}
		if !jsonEqual(got, want) {
			t.Fatalf("collapse = %v, want %v", got, want)
		}
	})
}

const (
	deadlineText = "context deadline exceeded"
	malformedID  = `invalid input syntax for type uuid: "not-a-uuid"`
)

func withOverride(s goldenStep, override map[string]any) goldenStep {
	s.Go = override
	return s
}

func TestGoldenCompare_ADifferenceWithoutAnOverrideFails(t *testing.T) {
	step := getStep(goldenStatus(13, malformedID))
	if err := compareResult(step, goldenStatus(13, malformedID)); err != nil {
		t.Fatalf("the recorded result was rejected: %v", err)
	}
	wantRuleError(t, compareResult(step, goldenStatus(13, "another text")), "message")
	wantRuleError(t, compareResult(step, goldenStatus(3, malformedID)), "code")
	wantRuleError(t, compareResult(step, goldenUnary(goldenEvent("1", nil))), "code")

	found := queryStep(onRunKey, nil, goldenPage("", goldenEvent("1", nil)))
	wantRuleError(t, compareResult(found, goldenUnary(goldenPage("", goldenEvent("1", map[string]any{"payload": nil})))), "response.events.0.payload")
	wantRuleError(t, compareResult(found, goldenUnary(goldenPage("", goldenEvent("1", nil), goldenEvent("2", nil)))), "response.events")
	extra := goldenUnary(goldenPage("", goldenEvent("1", nil)))
	extra["stream"] = []any{}
	wantRuleError(t, compareResult(found, extra), "stream")
}

func TestGoldenCompare_AnOverrideWithoutALetterFails(t *testing.T) {
	step := withOverride(getStep(goldenStatus(13, malformedID)), map[string]any{"fields": []any{"message"}, "message": "pgx wording"})
	wantRuleError(t, parseSteps(step), "FR-10 letter")
	wantRuleError(t, compareResult(step, goldenStatus(13, "pgx wording")), "FR-10 letter")

	step.Go["letter"] = "z"
	wantRuleError(t, parseSteps(step), "FR-10 letter")
}

func TestGoldenCompare_AnOverrideEqualToNodeFails(t *testing.T) {
	step := withOverride(getStep(goldenStatus(13, malformedID)), map[string]any{"letter": "c", "fields": []any{"message"}, "message": malformedID})
	wantRuleError(t, parseSteps(step), "equals the node result")
	wantRuleError(t, compareResult(step, goldenStatus(13, malformedID)), "equals the node result")
}

func TestGoldenCompare_LetterAChangesOnlyAFailedStreamsStatus(t *testing.T) {
	hung := exportStep(asRunUser, goldenStream(4, deadlineText))
	status := map[string]any{"letter": "a", "fields": []any{"code", "message"}, "code": 3.0, "message": windowTooWide}

	step := withOverride(hung, status)
	if err := parseSteps(step); err != nil {
		t.Fatalf("a status override on a failed server stream was rejected: %v", err)
	}
	if err := compareResult(step, goldenStream(3, windowTooWide)); err != nil {
		t.Fatalf("the Go status was rejected: %v", err)
	}
	wantRuleError(t, compareResult(step, goldenStream(4, deadlineText)), "code")

	const outside = "its fields do not name"
	rejected := map[string]struct {
		step goldenStep
		want string
	}{
		"on a unary call": {withOverride(getStep(goldenStatus(13, malformedID)), status), "letter (a)"},
		"naming a stream message": {withOverride(hung, map[string]any{"letter": "a", "fields": []any{"code", "stream"},
			"code": 3.0, "stream": []any{goldenEvent("1", nil)}}), "letter (a)"},
		"carrying a stream message it does not name": {withOverride(hung, map[string]any{"letter": "a", "fields": []any{"code", "message"},
			"code": 3.0, "message": windowTooWide, "stream": []any{goldenEvent("1", nil)}}), outside},
		"carrying an empty stream it does not name": {withOverride(hung, map[string]any{"letter": "a", "fields": []any{"code", "message"},
			"code": 3.0, "message": windowTooWide, "stream": []any{}}), outside},
		"on a stream that did not fail": {withOverride(exportStep(asRunUser, goldenStream(0, "")),
			map[string]any{"letter": "a", "fields": []any{"message"}, "message": "done"}), "letter (a)"},
	}
	for name, c := range rejected {
		t.Run(name, func(t *testing.T) {
			wantRuleError(t, parseSteps(c.step), c.want)
		})
	}
}

func TestGoldenCompare_LetterCChangesOnlyTheMessage(t *testing.T) {
	recorded := getStep(goldenStatus(13, malformedID))
	step := withOverride(recorded, map[string]any{"letter": "c", "fields": []any{"message"}, "message": "pgx wording"})
	if err := parseSteps(step); err != nil {
		t.Fatalf("a message override was rejected: %v", err)
	}
	if err := compareResult(step, goldenStatus(13, "pgx wording")); err != nil {
		t.Fatalf("the Go message was rejected: %v", err)
	}
	wantRuleError(t, compareResult(step, goldenStatus(3, "pgx wording")), "code")
	wantRuleError(t, compareResult(step, goldenStatus(13, malformedID)), "message")

	rejected := map[string]struct {
		override map[string]any
		want     string
	}{
		"naming the code":                  {map[string]any{"letter": "c", "fields": []any{"code", "message"}, "code": 3.0, "message": "pgx wording"}, "letter (c)"},
		"carrying a code it does not name": {map[string]any{"letter": "c", "fields": []any{"message"}, "code": 3.0, "message": "pgx wording"}, "its fields do not name"},
	}
	for name, c := range rejected {
		t.Run(name, func(t *testing.T) {
			wantRuleError(t, parseSteps(withOverride(recorded, c.override)), c.want)
		})
	}
}

func TestGoldenCompare_AnotherLetterChangesOnlyTheFieldsItNames(t *testing.T) {
	recorded := queryStep(onRunKey, nil, goldenPage("", goldenEvent("1", nil), goldenEvent("2", nil)))
	bound := []goldenStep{
		appendStep(1, map[string]any{"stream_key": runToken + ":o1", "event_type": runToken + ".order.created"}),
		appendStep(2, map[string]any{"stream_key": runToken + ":o1", "event_type": runToken + ".order.created"}),
	}
	owner := func(userID string) map[string]any {
		return map[string]any{"events": []any{nil, map[string]any{"user_id": userID}}}
	}
	step := withOverride(recorded, map[string]any{"letter": "v", "fields": []any{"response.events.1.user_id"}, "response": owner(runToken + " alice")})
	if err := parseSteps(append(bound, step)...); err != nil {
		t.Fatalf("an override of one named field was rejected: %v", err)
	}
	want := goldenUnary(goldenPage("", goldenEvent("1", nil), goldenEvent("2", map[string]any{"user_id": runToken + " alice"})))
	if got, err := expectedGo(step); err != nil || !jsonEqual(got, want) {
		t.Fatalf("expectedGo = %v, %v; want the node result with only events.1.user_id replaced", got, err)
	}
	if err := compareResult(step, want); err != nil {
		t.Fatalf("the Go result was rejected: %v", err)
	}

	rejected := map[string]map[string]any{
		"without a field list": {"letter": "v", "response": owner("x")},
		"carrying a field it does not name": {"letter": "v", "fields": []any{"response.events.1.user_id"},
			"response": map[string]any{"events": []any{nil, map[string]any{"user_id": "x", "event_type": "y"}}}},
		"carrying an empty value it does not name": {"letter": "v", "fields": []any{"response.events.1.user_id"},
			"response": map[string]any{"events": []any{map[string]any{}, map[string]any{"user_id": "x"}}}},
		"naming a field it does not set": {"letter": "v", "fields": []any{"response.events.1.user_id", "response.events.0.user_id"}, "response": owner("x")},
		"naming a field the result does not have": {"letter": "v", "fields": []any{"response.events.5.user_id"},
			"response": map[string]any{"events": []any{nil, nil, nil, nil, nil, map[string]any{"user_id": "x"}}}},
	}
	for name, override := range rejected {
		t.Run(name, func(t *testing.T) {
			wantRuleError(t, parseSteps(append(bound, withOverride(recorded, override))...), "fields")
		})
	}
}

func TestGoldenCompare_FieldsOutsideTheBindingStillCompareToNode(t *testing.T) {
	page := map[string]any{"events": []any{goldenEvent("1", nil)}}
	hung := withOverride(exportStep(asRunUser, goldenStream(4, deadlineText, page)),
		map[string]any{"letter": "a", "fields": []any{"code", "message"}, "code": 13.0, "message": "Internal error: boom"})
	if err := compareResult(hung, goldenStream(13, "Internal error: boom", page)); err != nil {
		t.Fatalf("the Go result was rejected: %v", err)
	}
	other := map[string]any{"events": []any{goldenEvent("1", map[string]any{"user_id": runToken + "bob"})}}
	wantRuleError(t, compareResult(hung, goldenStream(13, "Internal error: boom", other)), "stream.0.events.0.user_id")
	wantRuleError(t, compareResult(hung, goldenStream(13, "Internal error: boom")), "stream")

	owned := withOverride(queryStep(onRunKey, nil, goldenPage("", goldenEvent("1", nil))),
		map[string]any{"letter": "v", "fields": []any{"response.events.0.user_id"}, "response": map[string]any{"events": []any{map[string]any{"user_id": "u 7"}}}})
	got := goldenUnary(goldenPage("", goldenEvent("1", map[string]any{"user_id": "u 7", "correlation_id": "corr-9"})))
	wantRuleError(t, compareResult(owned, got), "response.events.0.correlation_id")
}

func TestGoldenCompare_CommittedTranscriptsLoad(t *testing.T) {
	for _, name := range []string{"main", "export_disabled"} {
		t.Run(name, func(t *testing.T) {
			tr := loadTranscript(t, name)
			if sha, _ := tr.Provenance["base_sha"].(string); !strings.HasPrefix(sha, "baf38f93") {
				t.Fatalf("provenance.base_sha = %q, want the recorded Node commit", sha)
			}
			if len(tr.Steps) == 0 {
				t.Fatal("the transcript has no steps")
			}
		})
	}
}

func loadTranscript(t *testing.T, name string) *transcript {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(goldenDir, name+".json"))
	if err != nil {
		t.Fatalf("read transcript: %v", err)
	}
	tr, err := parseTranscript(data)
	if err != nil {
		t.Fatalf("transcript %s: %v", name, err)
	}
	return tr
}
