package rules

import (
	"encoding/json"
	"log/slog"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/authz"
)

type nodeValue struct {
	StringVal *string
	IntVal    *int64
	FloatVal  json.RawMessage
	BoolVal   *bool
	JSONVal   map[string]any `json:"jsonVal"`
	IsSecret  bool
}

type nodeDecision struct {
	Name    string
	Request struct {
		Namespace, Key, Reason, UserID, Environment string
		CreateKey                                   bool
		Value                                       *nodeValue
	}
	Metadata map[string]string
	Sans     []string
	DB       struct {
		Siblings      [][3]string
		Exact, Global *bool
	}
	Result struct {
		Code    codes.Code
		Message string
		Calls   []string
		Upsert  []any
		Notify  string
		Logs    []struct {
			Level, Msg string
			Fields     map[string]any
		}
	}
}

type nodeFile struct {
	Bounds   map[string]Bounds
	CrossKey []struct {
		Greater string
		Lesser  []string
	} `json:"cross_key"`
	Decisions []nodeDecision
}

func loadNode(t *testing.T) nodeFile {
	t.Helper()
	raw, err := os.ReadFile("testdata/node-registry.json")
	if err != nil {
		t.Fatal(err)
	}
	var f nodeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func (v *nodeValue) proto(t *testing.T) *configv1.ConfigValue {
	t.Helper()
	if v == nil {
		return nil
	}
	out := &configv1.ConfigValue{IsSecret: v.IsSecret}
	switch {
	case v.StringVal != nil:
		out.Value = &configv1.ConfigValue_StringVal{StringVal: *v.StringVal}
	case v.IntVal != nil:
		out.Value = &configv1.ConfigValue_IntVal{IntVal: *v.IntVal}
	case v.FloatVal != nil:
		f := math.NaN()
		if string(v.FloatVal) != `"NaN"` {
			if err := json.Unmarshal(v.FloatVal, &f); err != nil {
				t.Fatal(err)
			}
		}
		out.Value = &configv1.ConfigValue_FloatVal{FloatVal: f}
	case v.BoolVal != nil:
		out.Value = &configv1.ConfigValue_BoolVal{BoolVal: *v.BoolVal}
	case v.JSONVal != nil:
		s, err := structpb.NewStruct(v.JSONVal)
		if err != nil {
			t.Fatal(err)
		}
		out.Value = &configv1.ConfigValue_JsonVal{JsonVal: s}
	}
	return out
}

func (n nodeDecision) request(t *testing.T) (*configv1.SetConfigRequest, authz.Caller) {
	t.Helper()
	env := commonv1.Environment(commonv1.Environment_value[n.Request.Environment])
	return &configv1.SetConfigRequest{
		Namespace: n.Request.Namespace, Key: n.Request.Key, Value: n.Request.Value.proto(t), Reason: n.Request.Reason,
		Environment: env, CreateKey: n.Request.CreateKey, UserId: n.Request.UserID,
	}, authz.Caller{
		Scope: n.Metadata["x-access-scope"], UserID: n.Metadata["x-user-id"], Internal: n.Metadata["x-internal-caller"], SANs: n.Sans,
	}
}

// decide runs the stages in the documented order and lists the reads it would have made.
func decide(d *Decision, n nodeDecision) (refusal *Refusal, calls []string, lines []Line) {
	if refusal = d.Admit(); refusal != nil {
		if refusal.Log != nil {
			lines = append(lines, *refusal.Log)
		}
		return refusal, nil, lines
	}
	if len(d.Siblings()) > 0 {
		calls = append(calls, "siblings")
		var rows []SiblingRow
		for _, s := range n.DB.Siblings {
			rows = append(rows, SiblingRow{s[0], s[1], s[2]})
		}
		if lines, refusal = d.Order(rows); refusal != nil {
			return refusal, calls, lines
		}
	}
	calls = append(calls, "exact")
	stored := func(secret *bool) *StoredKey {
		if secret == nil {
			return nil
		}
		return &StoredKey{Secret: *secret, ValueType: "string"}
	}
	var global *StoredKey
	if d.UserID != "" {
		calls = append(calls, "global")
		global = stored(n.DB.Global)
	}
	if refusal = d.Resolve(stored(n.DB.Exact), global); refusal != nil {
		return refusal, calls, lines
	}
	return nil, append(calls, "upsert", "notify"), lines
}

func fields(attrs []slog.Attr) map[string]any {
	out := map[string]any{}
	for _, a := range attrs {
		out[a.Key] = a.Value.Any()
	}
	return out
}

func sqlNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AC-11, AC-12, AC-13, AC-14: every decision, text, read and log line equals what Node did. The
// "order:" cases violate the named check and all later ones, so swapping two checks fails here.
func TestDecisionsMatchNode(t *testing.T) {
	decisions := loadNode(t).Decisions
	if len(decisions) < 80 {
		t.Fatalf("%d decisions, want at least 80", len(decisions))
	}
	for _, n := range decisions {
		t.Run(n.Name, func(t *testing.T) {
			d := NewDecision(n.request(t))
			refusal, calls, lines := decide(d, n)

			code, message := codes.OK, ""
			if refusal != nil {
				code, message = refusal.Code, refusal.Message
			}
			if code != n.Result.Code || message != n.Result.Message {
				t.Errorf("got  %v %q\nwant %v %q", code, message, n.Result.Code, n.Result.Message)
			}
			if !slices.Equal(calls, n.Result.Calls) {
				t.Errorf("reads and writes %v, want %v", calls, n.Result.Calls)
			}
			if len(lines) != len(n.Result.Logs) {
				t.Fatalf("%d log lines, want %d: %+v", len(lines), len(n.Result.Logs), lines)
			}
			for i, want := range n.Result.Logs {
				level := map[string]slog.Level{"warn": slog.LevelWarn, "error": slog.LevelError}[want.Level]
				if lines[i].Level != level || lines[i].Message != want.Msg || !reflect.DeepEqual(fields(lines[i].Attrs), want.Fields) {
					t.Errorf("log line %d:\n got %v %q %v\nwant %v %q %v", i, lines[i].Level, lines[i].Message, fields(lines[i].Attrs), level, want.Msg, want.Fields)
				}
			}
			if refusal != nil {
				return
			}
			text, blob := d.Text, any(nil)
			if d.Secret {
				text, blob = "[redacted]", "<blob>"
			}
			row := []any{
				d.Namespace, d.Key, d.ValueType, text, blob, d.Secret, d.Author, d.Reason, d.Environment, sqlNull(d.UserID), sqlNull(d.CallerIdentity),
			}
			if !reflect.DeepEqual(row, n.Result.Upsert) {
				t.Errorf("row  %v\nwant %v", row, n.Result.Upsert)
			}
			if d.ChangePayload() != n.Result.Notify {
				t.Errorf("notify %s, want %s", d.ChangePayload(), n.Result.Notify)
			}
		})
	}
}

// Features 296, 306: no caller and no target may send a prefixed key.
func TestAPrefixedKeyIsRefusedForEveryCaller(t *testing.T) {
	poller := authz.Caller{Internal: "trading-reconciliation-poller", SANs: []string{"xstockstrat-trading"}}
	for name, tc := range map[string]struct {
		caller         authz.Caller
		namespace, key string
		userID         string
		create         bool
	}{
		"poller":                    {poller, "platform", "platform.trading_state", "", false},
		"poller creating":           {poller, "platform", "platform.trading_state", "", true},
		"poller for a user":         {poller, "platform", "platform.trading_state", "u-1", false},
		"poller, another namespace": {poller, "marketdata", "marketdata.trading_state", "", false},
		"admin creating":            {admin, "analysis", "analysis.engine.x", "", true},
		"admin, prefixed twice":     {admin, "platform", "platform.platform.trading_state", "", false},
	} {
		r := NewDecision(&configv1.SetConfigRequest{
			Namespace: tc.namespace, Key: tc.key, UserId: tc.userID, CreateKey: tc.create,
			Value: &configv1.ConfigValue{Value: &configv1.ConfigValue_StringVal{StringVal: "REDUCE_ONLY"}},
		}, tc.caller).Admit()
		if r == nil || r.Code != codes.InvalidArgument || r.Message != PrefixedKey(tc.namespace, tc.key) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// Feature 241: an internal-caller header without its grant is not an identity.
func TestAnUngrantedCallerHeaderIsNoAuthor(t *testing.T) {
	r := NewDecision(&configv1.SetConfigRequest{Namespace: "acme", Key: "k"},
		authz.Caller{Scope: "4", Internal: "trading-reconciliation-poller", SANs: []string{"xstockstrat-notify"}}).Admit()
	if r == nil || r.Code != codes.InvalidArgument || r.Message != "propagated identity required: send x-user-id or an authorized x-internal-caller" {
		t.Errorf("refusal = %+v", r)
	}
}

// Node's decoder refused such an integer before any check ran (measured, design D-5).
func TestUnsafeIntegerIsRefusedFirst(t *testing.T) {
	req := &configv1.SetConfigRequest{
		Namespace: "analysis", Key: "analysis.x",
		Value: &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: 1 << 53}},
	}
	refusal := NewDecision(req, authz.Caller{}).Admit()
	if refusal == nil || refusal.Code != codes.Internal || refusal.Message != "Error deserializing request" {
		t.Errorf("refusal = %+v", refusal)
	}
}

func TestAdmitSecretJudgesTheSpellingFirst(t *testing.T) { // AC-27
	req := &configv1.GetSecretRequest{Namespace: "marketdata", Key: "marketdata.alpaca.api_key"}
	want := `config key must be namespace-relative: send "alpaca.api_key" with namespace "marketdata" (got "marketdata.alpaca.api_key")`
	granted := authz.Caller{Internal: "marketdata", SANs: []string{"xstockstrat-marketdata"}}
	for _, caller := range []authz.Caller{{}, granted} {
		if r := AdmitSecret(req, caller); r == nil || r.Code != codes.InvalidArgument || r.Message != want || r.Log != nil {
			t.Errorf("caller %+v: %+v", caller, r)
		}
	}

	req.Key = "alpaca.api_key"
	if r := AdmitSecret(req, granted); r != nil {
		t.Errorf("the granted caller was refused: %+v", r)
	}
	r := AdmitSecret(req, authz.Caller{Internal: "marketdata", SANs: []string{"xstockstrat-ingest"}})
	if r == nil || r.Code != codes.PermissionDenied || r.Message != "not authorized to resolve this secret" {
		t.Fatalf("refusal = %+v", r)
	}
	wantFields := map[string]any{
		"callerId": "marketdata", "namespace": "marketdata", "key": "alpaca.api_key", "reason": "peer_san_mismatch", "hadPeerSan": true,
	}
	if r.Log == nil || r.Log.Level != slog.LevelWarn || r.Log.Message != "GetSecret denied — caller not on the secret allow-list" ||
		!reflect.DeepEqual(fields(r.Log.Attrs), wantFields) {
		t.Errorf("log = %+v", r.Log)
	}
}
