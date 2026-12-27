package service

import (
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

func rowsOf(rows []value.Row) []memRow {
	out := make([]memRow, len(rows))
	for i, row := range rows {
		out[i] = memRow{Row: row}
	}
	return out
}

func get(namespace, userID string) *configv1.GetConfigRequest {
	return &configv1.GetConfigRequest{Namespace: namespace, UserId: userID}
}

func TestGetConfig(t *testing.T) { // AC-2, AC-3
	r := newRig(t, rowsOf(testdata.ZeroRows())...)
	got, err := r.as().GetConfig(with(t), get(acme, ""))
	if err != nil {
		t.Fatal(err)
	}
	want := &configv1.ConfigSnapshot{
		Namespace: acme,
		// Recorded from Node for these rows: value/testdata/version-vectors.json, "zero values".
		Version: "b48a660f0fa62773",
		Values: map[string]*configv1.ConfigValue{
			"z.int": integer(0), "z.float": number(0), "z.str": text(""), "p.int": integer(5), "j.doc": text(`{"a":1}`),
			"b.yes": {Value: &configv1.ConfigValue_BoolVal{}},
		},
		UpdateType: snapshot, Environment: staging, TradingMode: -1, //nolint:staticcheck // still on the wire
	}
	if !proto.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestEnvironments(t *testing.T) {
	r := newRig(t, global("k", "string", "s"), global("k", "string", "p", env(value.Production)))
	for e, want := range map[commonv1.Environment]string{0: "s", 1: "s", 2: "p", 3: "s", 9: "s"} {
		snap, err := r.as().GetConfig(with(t), &configv1.GetConfigRequest{Namespace: acme, Environment: e})
		if err != nil {
			t.Fatal(err)
		}
		keys, err := r.as().ListKeys(with(t), &configv1.ListKeysRequest{Namespace: acme, Environment: e})
		if err != nil {
			t.Fatal(err)
		}
		if got := snap.GetValues()["k"].GetStringVal(); got != want || keys.GetKeys()[0].GetCurrentValue() != want {
			t.Errorf("environment %d: GetConfig %q, ListKeys %q, want %q", e, got, keys.GetKeys()[0].GetCurrentValue(), want)
		}
		if production := want == "p"; (snap.GetEnvironment() == 2) != production || (keys.GetKeys()[0].GetEnvironment() == 2) != production {
			t.Errorf("environment %d is answered as %v and %v", e, snap.GetEnvironment(), keys.GetKeys()[0].GetEnvironment())
		}
	}
}

func TestReadsAreBoundToTheCaller(t *testing.T) { // AC-5, AC-15
	r := newRig(t, global("ui.theme", "string", "light"), global("ui.theme", "string", "dark", owned("u-7")), global("ui.theme", "string", "blue", owned("u-8")))
	for _, tc := range []struct {
		name    string
		headers []string
		body    string
		want    string
	}{
		{"a foreign id reads the caller's own", []string{"x-user-id", "u-7"}, "u-8", "dark"},
		{"the own id", []string{"x-user-id", "u-7"}, "u-7", "dark"},
		{"no id stays global", []string{"x-user-id", "u-7"}, "", "light"},
		{"an admin keeps the id", []string{"x-user-id", "u-7", "x-access-scope", "4"}, "u-8", "blue"},
		{"no identity keeps the id", nil, "u-8", "blue"},
		{"an internal caller with an identity is bound, not refused", []string{"x-user-id", "u-7", "x-internal-caller", "marketdata"}, "u-8", "dark"},
	} {
		snap, err := r.as().GetConfig(with(t, tc.headers...), get(acme, tc.body))
		if err != nil {
			t.Fatal(err)
		}
		keys, err := r.as().ListKeys(with(t, tc.headers...), &configv1.ListKeysRequest{Namespace: acme, UserId: tc.body})
		if err != nil {
			t.Fatal(err)
		}
		if got := snap.GetValues()["ui.theme"].GetStringVal(); got != tc.want {
			t.Errorf("%s: GetConfig %q, want %q", tc.name, got, tc.want)
		}
		if got := keys.GetKeys(); len(got) != 1 || got[0].GetCurrentValue() != tc.want {
			t.Errorf("%s: ListKeys %v, want one entry %q", tc.name, got, tc.want)
		}
	}
}

func TestListKeys(t *testing.T) { // AC-16
	at := time.Date(2026, 5, 4, 3, 2, 1, 987_654_000, time.UTC)
	r := newRig(t,
		global("alpaca.api_key", "string", "LEAKED", in("marketdata"), secretRow([]byte("LEAKED-BLOB"))),
		global("quotes.batch_timeout_ms", "float", "2000", in("marketdata"), func(r *memRow) {
			r.description, r.defaultText, r.consumer, r.UpdatedAt = "d", "2500", "marketdata", at
		}))
	resp, err := r.as().ListKeys(with(t), &configv1.ListKeysRequest{Namespace: "marketdata"})
	if err != nil {
		t.Fatal(err)
	}
	keys := resp.GetKeys()
	if len(keys) != 2 || !keys[0].GetIsSecret() || keys[0].GetCurrentValue() != "[redacted]" || keys[0].GetUpdatedAt() == nil || keys[0].GetValidation() != nil {
		t.Fatalf("keys = %v", keys)
	}
	k := keys[1]
	if k.GetCurrentValue() != "2000" || k.GetDefaultValue() != "2500" || k.GetDescription() != "d" || k.GetConsumingService() != "marketdata" ||
		k.GetIsSecret() || k.GetTradingMode() != -1 || !k.GetUpdatedAt().AsTime().Equal(at.Truncate(time.Millisecond)) { //nolint:staticcheck // deprecated, on the wire
		t.Errorf("key = %v", k)
	}
	v := k.GetValidation()
	if v.GetValueType() != configv1.ValueType_VALUE_TYPE_FLOAT_SCALAR || v.GetMinValue() != 500 || v.GetMaxValue() != 5000 {
		t.Errorf("validation = %v", v)
	}
	if strings.Contains(resp.String(), "LEAKED") {
		t.Error("ListKeys exposed a secret row's data")
	}
}

func TestSecretsAreRedactedOnEveryRead(t *testing.T) {
	r := newRig(t, global("s", "string", "LEAKED", secretRow([]byte("x"))), global("s", "string", "LEAKED-OWN", secretRow([]byte("y")), owned("u-7")))
	for _, headers := range [][]string{nil, {"x-user-id", "u-7"}, {"x-user-id", "u-1", "x-access-scope", "4"}} {
		for _, userID := range []string{"", "u-7"} {
			snap, err := r.as().GetConfig(with(t, headers...), get(acme, userID))
			if err != nil {
				t.Fatal(err)
			}
			first := watch(t, r.as(), &configv1.WatchConfigRequest{Namespace: acme, UserId: userID}).want(snapshot)
			for _, s := range []*configv1.ConfigSnapshot{snap, first} {
				if v := s.GetValues()["s"]; !v.GetIsSecret() || v.GetStringVal() != "[redacted]" || strings.Contains(s.String(), "LEAKED") {
					t.Errorf("%v reading %q sees %v", headers, userID, s)
				}
			}
		}
	}
	if strings.Contains(r.logs.all(), "LEAKED") {
		t.Error("a secret row's data was logged")
	}
}

func TestReadFailures(t *testing.T) {
	r := newRig(t, global("n", "int", "abc"), global("ok", "string", "x", in("fine")))
	_, err := r.as().GetConfig(with(t), get(acme, ""))
	wantStatus(t, err, codes.Internal, "Error serializing response")
	if len(r.logs.records(t, "getConfig failed")) != 0 {
		t.Error("an unserializable row is not a read failure")
	}

	r.db.failing("user u-7", errBoom)
	_, err = r.as().GetConfig(with(t), get("fine", "u-7"))
	wantStatus(t, err, codes.Internal, "boom")
	line := r.logs.want(t, "getConfig failed")
	if line["level"] != "ERROR" || line["namespace"] != "fine" || line["env"] != "staging" || line["userId"] != "u-7" || line["error"] != "boom" {
		t.Errorf("log = %v", line)
	}

	r.db.failing("keys", errBoom)
	_, err = r.as().ListKeys(with(t), &configv1.ListKeysRequest{Namespace: "fine"})
	wantStatus(t, err, codes.Internal, "boom")
}

// Feature 306: keys are served as stored, never doubled into another spelling.
func TestKeysAreServedAsStored(t *testing.T) {
	r := newRig(t, global("export.enabled", "bool", "false", in("ledger")), global("marker", "string", "relative_keys_v1", in("ledger")))
	snap, err := r.as().GetConfig(with(t), get("ledger", ""))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range snap.GetValues() {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"export.enabled", "marker"}) || snap.GetValues()["export.enabled"].GetBoolVal() {
		t.Errorf("values = %v", snap.GetValues())
	}
}
