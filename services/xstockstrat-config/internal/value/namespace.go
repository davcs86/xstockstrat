package value

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"maps"
	"math"
	"slices"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/jsvalue"
)

type kind uint8

const (
	kindString kind = iota
	kindInt
	kindFloat
	kindBool
)

// entry is a parsed value; an int keeps its float64 because the version hashes that form.
type entry struct {
	kind      kind
	text      string
	number    float64
	truth     bool
	secret    bool
	updatedAt string // secret entries only
}

// Namespace is the effective values of one (namespace, environment). It is immutable, so one instance
// is shared by the cache, every global subscriber and every queued message.
type Namespace struct {
	name        string
	environment string
	inserted    []string
	keys        []string
	entries     map[string]entry
	values      map[string]*configv1.ConfigValue
	version     string
}

// Build parses rows in the order given, which decides the order of changed_keys. Build and Overlay log
// the rows they skip, so no caller may hold a lock.
func Build(namespace, environment string, rows []Row) *Namespace {
	return assemble(namespace, environment, "", nil, make(map[string]entry, len(rows)), rows)
}

// Empty is a namespace without rows.
func Empty(namespace, environment string) *Namespace {
	return Build(namespace, environment, nil)
}

// Overlay returns n with userID's rows on top; a key n already has keeps its position.
func (n *Namespace) Overlay(userID string, rows []Row) *Namespace {
	if len(rows) == 0 {
		return n
	}
	return assemble(n.name, n.environment, userID, slices.Clone(n.inserted), maps.Clone(n.entries), rows)
}

func assemble(name, environment, userID string, inserted []string, entries map[string]entry, rows []Row) *Namespace {
	for _, row := range rows {
		e := parse(row)
		if e.kind == kindInt && !isInt64(e.number) {
			// One bad row costs its own key only: readers of the others must still boot.
			attrs := []any{"namespace", name, "key", row.Key, "env", environment}
			if userID != "" {
				attrs = append(attrs, "userId", userID)
			}
			slog.Error("config row skipped: its value is not an int64", attrs...)
			continue
		}
		if _, known := entries[row.Key]; !known {
			inserted = append(inserted, row.Key)
		}
		entries[row.Key] = e
	}
	n := &Namespace{
		name:        name,
		environment: environment,
		inserted:    inserted,
		keys:        jsvalue.PropertyOrder(inserted),
		entries:     entries,
		values:      make(map[string]*configv1.ConfigValue, len(entries)),
	}
	for key, e := range entries {
		n.values[key] = e.proto()
	}
	n.version = n.hash()
	return n
}

// parse is the redaction choke point: a secret row's Data goes no further than this function.
func parse(row Row) entry {
	if row.Secret {
		return entry{kind: kindString, text: Redacted, secret: true, updatedAt: UpdatedAtText(row.UpdatedAt)}
	}
	switch row.ValueType {
	case "int":
		return entry{kind: kindInt, number: jsvalue.ParseInt(row.Data)}
	case "float":
		return entry{kind: kindFloat, number: jsvalue.ParseFloat(row.Data)}
	case "bool":
		return entry{kind: kindBool, truth: row.Data == "true"}
	default:
		return entry{kind: kindString, text: row.Data}
	}
}

// isInt64 is false for NaN.
func isInt64(n float64) bool { return n >= math.MinInt64 && n < -math.MinInt64 }

func (e entry) proto() *configv1.ConfigValue {
	v := &configv1.ConfigValue{IsSecret: e.secret}
	switch e.kind {
	case kindInt:
		v.Value = &configv1.ConfigValue_IntVal{IntVal: int64(e.number)}
	case kindFloat:
		v.Value = &configv1.ConfigValue_FloatVal{FloatVal: e.number}
	case kindBool:
		v.Value = &configv1.ConfigValue_BoolVal{BoolVal: e.truth}
	default:
		v.Value = &configv1.ConfigValue_StringVal{StringVal: e.text}
	}
	return v
}

// hash must stay byte-equal to what the Node service computed: clients compare versions across a
// deploy, and testdata/version-vectors.json pins it.
func (n *Namespace) hash() string {
	h := sha256.New()
	sorted := slices.SortedFunc(maps.Keys(n.entries), jsvalue.CompareUTF16)
	var line []byte
	for _, key := range sorted {
		line = append(jsvalue.AppendString(append(line[:0], '['), key), `,{"`...)
		e := n.entries[key]
		switch e.kind {
		case kindInt:
			line = jsvalue.AppendNumber(append(line, `int_val":`...), e.number)
		case kindFloat:
			line = jsvalue.AppendNumber(append(line, `float_val":`...), e.number)
		case kindBool:
			line = append(line, `bool_val":`...)
			line = appendBool(line, e.truth)
		default:
			line = jsvalue.AppendString(append(line, `string_val":`...), e.text)
		}
		line = appendBool(append(line, `,"is_secret":`...), e.secret)
		line = appendBool(append(line, `},`...), e.secret)
		h.Write(append(line, "]\n"...))
	}
	for _, key := range sorted {
		if e := n.entries[key]; e.secret {
			line = jsvalue.AppendString(append(line[:0], `["secret_updated_at",`...), key)
			line = jsvalue.AppendString(append(line, ','), e.updatedAt)
			h.Write(append(line, "]\n"...))
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func appendBool(dst []byte, b bool) []byte {
	if b {
		return append(dst, "true"...)
	}
	return append(dst, "false"...)
}

// Version identifies the content; equal values have equal versions.
func (n *Namespace) Version() string { return n.version }

// Message is a WatchConfig message: every update carries the full namespace and lists every key.
func (n *Namespace) Message(updateType configv1.ConfigUpdateType) *configv1.ConfigSnapshot {
	return n.snapshot(updateType, n.keys)
}

// Current is the GetConfig response, which lists no changed keys.
func (n *Namespace) Current() *configv1.ConfigSnapshot {
	return n.snapshot(configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, nil)
}

func (n *Namespace) snapshot(updateType configv1.ConfigUpdateType, changed []string) *configv1.ConfigSnapshot {
	return &configv1.ConfigSnapshot{
		Namespace:   n.name,
		Version:     n.version,
		Values:      n.values,
		UpdateType:  updateType,
		ChangedKeys: changed,
		Environment: EnvironmentEnum(n.environment),
		TradingMode: TradingModeUnset, //nolint:staticcheck // deprecated, still on the wire
	}
}
