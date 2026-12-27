package value_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

const (
	snapshot = configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT
	delta    = configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_DELTA
)

type vectorRow struct {
	Key       string
	Type      string
	Data      string
	Secret    bool
	UpdatedAt string `json:"updated_at"`
}

type vector struct {
	Name        string
	Rows        []vectorRow
	Overlay     []vectorRow
	Version     string
	ChangedKeys []string `json:"changed_keys"`
}

func vectorRows(t *testing.T, in []vectorRow) []value.Row {
	t.Helper()
	var out []value.Row
	for _, r := range in {
		at := time.UnixMilli(0)
		if r.UpdatedAt != "" {
			var err error
			if at, err = time.Parse(time.RFC3339Nano, r.UpdatedAt); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, testdata.Row(r.Key, r.Type, r.Data, func(row *value.Row) {
			row.Secret, row.UpdatedAt = r.Secret, at
		}))
	}
	return out
}

func TestVersionMatchesNode(t *testing.T) { // AC-3
	raw, err := os.ReadFile("testdata/version-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Vectors []vector }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) < 30 {
		t.Fatalf("%d vectors, want at least 30", len(file.Vectors))
	}
	empty := value.Empty(testdata.Namespace, value.Staging).Version()
	for _, v := range file.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			// Node hashed the one row that has no int64 form; feature 409 leaves it out.
			if slices.Contains([]string{"int nan", "int 2^63", "int 1e23"}, v.Name) {
				v.Version, v.ChangedKeys = empty, nil
			}
			ns := value.Build(testdata.Namespace, value.Staging, vectorRows(t, v.Rows)).Overlay("u-7", vectorRows(t, v.Overlay))
			if ns.Version() != v.Version {
				t.Errorf("version = %s, want %s", ns.Version(), v.Version)
			}
			msg := ns.Message(delta)
			if !slices.Equal(msg.GetChangedKeys(), v.ChangedKeys) {
				t.Errorf("changed_keys = %q, want %q", msg.GetChangedKeys(), v.ChangedKeys)
			}
		})
	}
}

func TestMessageCarriesTheFullNamespace(t *testing.T) { // AC-1
	ns := value.Build(testdata.Namespace, value.Staging, testdata.LimitRows())
	want := &configv1.ConfigSnapshot{
		Namespace: testdata.Namespace,
		Version:   ns.Version(),
		Values: map[string]*configv1.ConfigValue{
			"limits.max": {Value: &configv1.ConfigValue_IntVal{IntVal: 5}},
			"feature.on": {Value: &configv1.ConfigValue_BoolVal{BoolVal: true}},
		},
		UpdateType:  snapshot,
		ChangedKeys: []string{"limits.max", "feature.on"},
		Environment: commonv1.Environment_ENVIRONMENT_STAGING,
		TradingMode: -1, //nolint:staticcheck // deprecated, still on the wire
	}
	if got := ns.Message(snapshot); !proto.Equal(got, want) {
		t.Errorf("message = %v\nwant %v", got, want)
	}
	if got := ns.Message(delta); got.GetUpdateType() != delta || len(got.GetValues()) != 2 {
		t.Errorf("a DELTA must carry the full namespace: %v", got)
	}
	production := value.Empty(testdata.Namespace, value.Production).Message(snapshot)
	if production.GetEnvironment() != commonv1.Environment_ENVIRONMENT_PRODUCTION {
		t.Errorf("environment = %v", production.GetEnvironment())
	}
}

func TestStoredZeroesSurviveTheWire(t *testing.T) { // AC-2
	current := value.Build(testdata.Namespace, value.Staging, testdata.ZeroRows()).Current()
	if len(current.GetChangedKeys()) != 0 || current.GetUpdateType() != snapshot {
		t.Errorf("GetConfig form: changed_keys %q, type %v", current.GetChangedKeys(), current.GetUpdateType())
	}
	wire, err := proto.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	var got configv1.ConfigSnapshot
	if err := proto.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]*configv1.ConfigValue{
		"z.int":   {Value: &configv1.ConfigValue_IntVal{}},
		"z.float": {Value: &configv1.ConfigValue_FloatVal{}},
		"z.str":   {Value: &configv1.ConfigValue_StringVal{}},
		"p.int":   {Value: &configv1.ConfigValue_IntVal{IntVal: 5}},
		"j.doc":   {Value: &configv1.ConfigValue_StringVal{StringVal: `{"a":1}`}},
		"b.yes":   {Value: &configv1.ConfigValue_BoolVal{}},
	} {
		if !proto.Equal(got.GetValues()[key], want) {
			t.Errorf("%s = %v, want %v", key, got.GetValues()[key], want)
		}
	}
}

func TestOverlay(t *testing.T) { // AC-5
	global := value.Build(testdata.Namespace, value.Staging, []value.Row{
		testdata.Row("ui.theme", "string", "light"), testdata.Row("limits.max", "int", "5"),
	})
	before, beforeVersion := proto.Clone(global.Message(snapshot)), global.Version()

	own := global.Overlay("u-7", []value.Row{testdata.Row("ui.theme", "string", "dark")})
	msg := own.Message(snapshot)
	if got := msg.GetValues()["ui.theme"].GetStringVal(); got != "dark" {
		t.Errorf("ui.theme = %q, want dark", got)
	}
	if got := msg.GetValues()["limits.max"].GetIntVal(); got != 5 {
		t.Errorf("limits.max = %d, want the global 5", got)
	}
	if own.Version() == beforeVersion {
		t.Error("the overlay has the global version")
	}
	if !proto.Equal(before, global.Message(snapshot)) || global.Version() != beforeVersion {
		t.Error("Overlay changed its receiver")
	}
	if global.Overlay("u-7", nil) != global {
		t.Error("an overlay without rows must be the namespace itself")
	}
}

func TestSecretRowsNeverCarryTheirData(t *testing.T) {
	const plaintext = "PLAINTEXT-LEAK"
	row := testdata.Row("alpaca.api_key", "string", plaintext, testdata.Secret)
	for name, ns := range map[string]*value.Namespace{
		"global":  value.Build(testdata.Namespace, value.Staging, []value.Row{row}),
		"overlay": value.Empty(testdata.Namespace, value.Staging).Overlay("u-7", []value.Row{row}),
	} {
		msg := ns.Message(snapshot)
		if v := msg.GetValues()["alpaca.api_key"]; !v.GetIsSecret() || v.GetStringVal() != "[redacted]" {
			t.Errorf("%s: %v", name, v)
		}
		if dump := fmt.Sprintf("%+v %v", ns, msg); strings.Contains(dump, plaintext) {
			t.Errorf("%s: the row's data is reachable from the namespace", name)
		}
	}
}

func TestAnIntRowWithoutAnInt64FormIsSkipped(t *testing.T) { // feature 409 AC-1, AC-2
	good := testdata.Row("ok", "string", "x")
	without := value.Build(testdata.Namespace, value.Staging, []value.Row{good})
	for data, skipped := range map[string]bool{
		"abc": true, "": true, "9223372036854775807": true, "9223372036854775808": true, "-99999999999999999999999": true,
		"9007199254740993": false, "-9223372036854775809": false, "9223372036854774784": false,
	} {
		row := testdata.Row("n", "int", data)
		ns := value.Build(testdata.Namespace, value.Staging, []value.Row{row, good})
		if got := proto.Equal(ns.Message(delta), without.Message(delta)); got != skipped {
			t.Errorf("int %q: skipped = %v, want %v", data, got, skipped)
		}
		base := value.Build(testdata.Namespace, value.Staging, []value.Row{testdata.Row("n", "int", "5")})
		if got := base.Overlay("u-7", []value.Row{row}).Version() == base.Version(); got != skipped {
			t.Errorf("user's int %q: the global value stays in force = %v, want %v", data, got, skipped)
		}
	}
	big := value.Build(testdata.Namespace, value.Staging, []value.Row{testdata.Row("n", "int", "9007199254740993")})
	if got := big.Message(delta).GetValues()["n"].GetIntVal(); got != 9007199254740992 {
		t.Errorf("2^53+1 is served as %d, want its double 9007199254740992", got)
	}
}

func TestConcurrentReadersShareOneNamespace(t *testing.T) {
	ns := value.Build(testdata.Namespace, value.Staging, testdata.ZeroRows())
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				if _, err := proto.Marshal(ns.Message(delta)); err != nil {
					t.Error(err)
				}
				ns.Overlay("u-7", []value.Row{testdata.Row("z.int", "int", "1")})
			}
		})
	}
	wg.Wait()
}

func TestEnvironment(t *testing.T) {
	for in, want := range map[commonv1.Environment]string{0: "staging", 1: "staging", 2: "production", 3: "staging", 7: "staging"} {
		if got := value.Environment(in); got != want {
			t.Errorf("Environment(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestUpdatedAtTextFloorsToTheMillisecond(t *testing.T) {
	for in, want := range map[string]string{
		"2026-01-02T03:04:05.123999Z":      "2026-01-02T03:04:05.123Z",
		"2026-01-02T03:04:05Z":             "2026-01-02T03:04:05.000Z",
		"1969-12-31T23:59:59.9995Z":        "1969-12-31T23:59:59.999Z",
		"2026-01-02T05:04:05.678901+02:00": "2026-01-02T03:04:05.678Z",
	} {
		at, err := time.Parse(time.RFC3339Nano, in)
		if err != nil {
			t.Fatal(err)
		}
		if got := value.UpdatedAtText(at); got != want {
			t.Errorf("UpdatedAtText(%s) = %s, want %s", in, got, want)
		}
	}
}

func jsonValue(t *testing.T, m map[string]any) *configv1.ConfigValue {
	t.Helper()
	s, err := structpb.NewStruct(m)
	if err != nil {
		t.Fatal(err)
	}
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_JsonVal{JsonVal: s}}
}

func float(f float64) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_FloatVal{FloatVal: f}}
}

func integer(i int64) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: i}}
}

func TestStoredTextAndType(t *testing.T) { // recorded from Node, recon fact 5
	for _, tc := range []struct {
		in         *configv1.ConfigValue
		wantType   string
		wantStored string
	}{
		{nil, "string", ""},
		{&configv1.ConfigValue{}, "string", ""},
		{&configv1.ConfigValue{Value: &configv1.ConfigValue_StringVal{StringVal: "s"}}, "string", "s"},
		{&configv1.ConfigValue{Value: &configv1.ConfigValue_StringVal{}}, "string", ""},
		{integer(0), "int", "0"},
		{integer(-7), "int", "-7"},
		{integer(9007199254740991), "int", "9007199254740991"},
		{float(5.0), "float", "5"},
		{float(math.Copysign(0, -1)), "float", "0"},
		{float(1e21), "float", "1e+21"},
		{float(1e-7), "float", "1e-7"},
		{float(123456789012345680000), "float", "123456789012345680000"},
		{float(math.NaN()), "float", "NaN"},
		{float(math.Inf(1)), "float", "Infinity"},
		{&configv1.ConfigValue{Value: &configv1.ConfigValue_BoolVal{BoolVal: true}}, "bool", "true"},
		{&configv1.ConfigValue{Value: &configv1.ConfigValue_BoolVal{}}, "bool", "false"},
		{jsonValue(t, nil), "json", "{}"},
		{
			jsonValue(t, map[string]any{"1": "one", "2": "two", "a": []any{1.0, "x", nil, true, map[string]any{"z": 1.5}}, "b": 1.0, "e": 1e21}),
			"json", `{"1":"one","2":"two","a":[1,"x",null,true,{"z":1.5}],"b":1,"e":1e+21}`,
		},
	} {
		if got := value.InferType(tc.in); got != tc.wantType {
			t.Errorf("InferType(%v) = %q, want %q", tc.in, got, tc.wantType)
		}
		if got := value.Text(tc.in); got != tc.wantStored {
			t.Errorf("Text(%v) = %q, want %q", tc.in, got, tc.wantStored)
		}
	}
}

func TestIntInRange(t *testing.T) {
	for i, want := range map[int64]bool{
		0: true, 1<<53 - 1: true, -(1<<53 - 1): true, 1 << 53: false, -(1 << 53): false, math.MaxInt64: false, math.MinInt64: false,
	} {
		if got := value.IntInRange(integer(i)); got != want {
			t.Errorf("IntInRange(%d) = %v, want %v", i, got, want)
		}
	}
	if !value.IntInRange(nil) || !value.IntInRange(float(1e300)) {
		t.Error("a value without int_val is in range")
	}
}
