package rules

import (
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/authz"
)

var admin = authz.Caller{Scope: "4", UserID: "u-1"}

func admitFloat(fqn string, f float64) *Refusal {
	namespace, key, _ := strings.Cut(fqn, ".")
	return NewDecision(&configv1.SetConfigRequest{
		Namespace: namespace, Key: key, Value: &configv1.ConfigValue{Value: &configv1.ConfigValue_FloatVal{FloatVal: f}},
	}, admin).Admit()
}

func TestTablesMatchNode(t *testing.T) {
	node := loadNode(t)
	if len(node.Bounds) != 46 || !maps.Equal(ScalarBounds, node.Bounds) {
		t.Errorf("ScalarBounds differs from the %d recorded rows", len(node.Bounds))
	}
	var rules []crossKeyRule
	for _, r := range node.CrossKey {
		rules = append(rules, crossKeyRule{r.Greater, r.Lesser})
	}
	if len(rules) != 2 || !reflect.DeepEqual(crossKeyRules, rules) {
		t.Errorf("cross-key rules = %+v, want %+v", crossKeyRules, rules)
	}
	for _, rule := range crossKeyRules {
		for _, key := range append([]string{rule.greater}, rule.lesser...) {
			if _, ok := ScalarBounds[key]; !ok {
				t.Errorf("%s takes part in a cross-key rule but has no bounds", key)
			}
		}
	}
}

func TestEveryKeyIsBoundedInclusively(t *testing.T) {
	for fqn, b := range ScalarBounds {
		for f, wantOK := range map[float64]bool{b.Min: true, b.Max: true, b.Min - 0.5: false, b.Max + 0.5: false} {
			refusal := admitFloat(fqn, f)
			if (refusal == nil) != wantOK {
				t.Errorf("%s = %v: %+v, want accepted: %v", fqn, f, refusal, wantOK)
			}
			if refusal != nil && (refusal.Code != codes.InvalidArgument || !strings.HasPrefix(refusal.Message, fqn+" must be a number in [")) {
				t.Errorf("%s = %v: %+v", fqn, f, refusal)
			}
		}
		if float64(float32(b.Min)) != b.Min || float64(float32(b.Max)) != b.Max {
			t.Errorf("%s: a bound is not exact in the float32 ListKeys sends", fqn)
		}
	}
	if r := admitFloat("analysis.opportunity.sparkline_bars", -1); r != nil {
		t.Errorf("a retired key has no bounds: %+v", r)
	}
}

func agentConstant(t *testing.T, file, name string) float64 {
	t.Helper()
	src, err := os.ReadFile("../../../xstockstrat-agent/app/" + file)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^` + name + `\s*=\s*([0-9.]+)\s*$`).FindSubmatch(src)
	if m == nil {
		t.Fatalf("%s is not assigned in %s", name, file)
	}
	f, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// @AC-2 @feature-314: auth, the policy read and the largest accepted read timeout stay within 57 s.
func TestAgentReadBudget(t *testing.T) {
	const key = "agent.opportunities.read_timeout_seconds"
	if admitFloat(key, 44) != nil || admitFloat(key, 45) == nil {
		t.Fatal("44 must be the largest accepted read timeout")
	}
	if total := agentConstant(t, "client.py", "_RPC_TIMEOUT_S") + agentConstant(t, "tools.py", "_POLICY_READ_TIMEOUT_S") + 44; total > 57 {
		t.Errorf("worst case %v s exceeds 57 s", total)
	}
}

// The agent suite reads its ceilings out of registry.go with this expression.
func TestRegistryStaysParseableByTheAgentTests(t *testing.T) {
	src, err := os.ReadFile("registry.go")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"agent.extract.call_budget_seconds": "35", "agent.opportunities.read_timeout_seconds": "44"} {
		re := regexp.MustCompile(regexp.QuoteMeta(`"`+key+`"`) + `:\s*\{Min:\s*[\d.]+,\s*Max:\s*([\d.]+)\}`)
		if m := re.FindSubmatch(src); m == nil || string(m[1]) != want {
			t.Errorf("%s: match %q, want Max %s", key, m, want)
		}
	}
}

func TestSiblings(t *testing.T) {
	for fqn, want := range map[string][]string{
		"portfolio.marketdata.quote_timeout_ms":       {"marketdata.quotes.batch_timeout_ms", "marketdata.quotes.mark_timeout_ms"},
		"marketdata.quotes.mark_timeout_ms":           {"portfolio.marketdata.quote_timeout_ms"},
		"analysis.opportunity.live_enrich_timeout_ms": {"marketdata.price.batch_timeout_ms"},
		"marketdata.price.batch_timeout_ms":           {"analysis.opportunity.live_enrich_timeout_ms"},
		"marketdata.retention.quotes_days":            nil,
	} {
		if got := Siblings(fqn); !slices.Equal(got, want) {
			t.Errorf("Siblings(%s) = %q, want %q", fqn, got, want)
		}
	}
}

// @AC-8 @feature-229: a write that keeps the order passes from either side of the rule.
func TestOrderedWritesPassInBothDirections(t *testing.T) {
	const quote, batch, mark = "portfolio.marketdata.quote_timeout_ms", "marketdata.quotes.batch_timeout_ms", "marketdata.quotes.mark_timeout_ms"
	stored := map[string]SiblingRow{
		quote: {"portfolio", "marketdata.quote_timeout_ms", "4000"},
		batch: {"marketdata", "quotes.batch_timeout_ms", "2500"},
		mark:  {"marketdata", "quotes.mark_timeout_ms", "1000"},
	}
	for fqn, f := range map[string]float64{quote: 2501, batch: 3999, mark: 2000} {
		namespace, key, _ := strings.Cut(fqn, ".")
		d := NewDecision(&configv1.SetConfigRequest{
			Namespace: namespace, Key: key, Value: &configv1.ConfigValue{Value: &configv1.ConfigValue_FloatVal{FloatVal: f}},
		}, admin)
		if r := d.Admit(); r != nil {
			t.Fatalf("%s = %v: %+v", fqn, f, r)
		}
		var rows []SiblingRow
		for _, sibling := range Siblings(fqn) {
			rows = append(rows, stored[sibling])
		}
		if lines, r := d.Order(rows); r != nil || len(lines) != 0 {
			t.Errorf("%s = %v: refused %+v, logged %+v", fqn, f, r, lines)
		}
	}
}

func TestKeyMeta(t *testing.T) { // AC-16
	at := time.Date(2026, 1, 2, 3, 4, 5, 678_999_000, time.UTC)
	row := KeyRow{
		Key: "quotes.batch_timeout_ms", Description: "d", DefaultValue: "2500", Data: "2000", ConsumingService: "marketdata",
		Environment: "production", UpdatedAt: at,
	}
	want := &configv1.ConfigKeyMeta{
		Key: "quotes.batch_timeout_ms", Description: "d", DefaultValue: "2500", CurrentValue: "2000", ConsumingService: "marketdata",
		Environment: commonv1.Environment_ENVIRONMENT_PRODUCTION, TradingMode: -1, //nolint:staticcheck // still on the wire
		UpdatedAt:  timestamppb.New(time.Date(2026, 1, 2, 3, 4, 5, 678_000_000, time.UTC)),
		Validation: &configv1.ValidationRule{ValueType: configv1.ValueType_VALUE_TYPE_FLOAT_SCALAR, MinValue: 500, MaxValue: 5000},
	}
	if got := KeyMeta("marketdata", row); !proto.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}

	secret := KeyMeta("marketdata", KeyRow{Key: "alpaca.api_key", Data: "PK123", Secret: true, Environment: "staging", UpdatedAt: at})
	if !secret.GetIsSecret() || secret.GetCurrentValue() != "[redacted]" || secret.GetValidation() != nil ||
		secret.GetEnvironment() != commonv1.Environment_ENVIRONMENT_STAGING {
		t.Errorf("secret key = %v", secret)
	}
}

func TestLogID(t *testing.T) {
	for in, want := range map[string]string{
		"":                            "",
		strings.Repeat("a", 64):       strings.Repeat("a", 64),
		strings.Repeat("a", 65):       strings.Repeat("a", 64),
		strings.Repeat("😀", 33):       strings.Repeat("😀", 32),
		"a" + strings.Repeat("😀", 40): "a" + strings.Repeat("😀", 31),
	} {
		if got := LogID(in); got != want {
			t.Errorf("LogID(%q) = %q, want %q", in, got, want)
		}
	}
}
