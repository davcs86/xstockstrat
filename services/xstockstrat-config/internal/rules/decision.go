package rules

import (
	"log/slog"
	"math"
	"slices"
	"strings"
	"unicode/utf16"

	"google.golang.org/grpc/codes"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/authz"
	"github.com/xstockstrat/config/internal/jsvalue"
	"github.com/xstockstrat/config/internal/value"
)

// Refusal is a request the service turns down. Log is nil when nothing is logged for it.
type Refusal struct {
	Code    codes.Code
	Message string
	Log     *Line
}

// Line is a log line; it never holds a config value other than a refused trading state.
type Line struct {
	Level   slog.Level
	Message string
	Attrs   []slog.Attr
}

func invalid(message string) *Refusal {
	return &Refusal{Code: codes.InvalidArgument, Message: message}
}

// Decision takes a SetConfig request through its checks. Callers run Admit, then Order when Siblings
// is not empty, then Resolve; the first refusal in that order is what a client sees.
type Decision struct {
	Namespace   string
	Key         string
	Environment string
	UserID      string // "" writes the global row
	Reason      string
	ValueType   string
	Text        string // plaintext, also for a secret

	// Set by Admit.
	Author         string
	CallerIdentity string // only when the internal grant authorized the write
	// Set by Resolve.
	Secret bool

	caller        authz.Caller
	value         *configv1.ConfigValue
	createKey     bool
	requestSecret bool
}

func NewDecision(req *configv1.SetConfigRequest, caller authz.Caller) *Decision {
	v := req.GetValue()
	return &Decision{
		Namespace:     req.GetNamespace(),
		Key:           req.GetKey(),
		Environment:   value.Environment(req.GetEnvironment()),
		UserID:        req.GetUserId(),
		Reason:        req.GetReason(),
		ValueType:     value.InferType(v),
		Text:          value.Text(v),
		caller:        caller,
		value:         v,
		createKey:     req.GetCreateKey(),
		requestSecret: v.GetIsSecret(),
	}
}

func (d *Decision) fqn() string { return d.Namespace + "." + d.Key }

func (d *Decision) isTradingState() bool {
	return d.Namespace == "platform" && d.Key == "trading_state"
}

// Admit runs every check that needs no stored row. Their order is a contract.
func (d *Decision) Admit() *Refusal {
	if !value.IntInRange(d.value) {
		return &Refusal{Code: codes.Internal, Message: "Error deserializing request"}
	}
	if text := PrefixedKey(d.Namespace, d.Key); text != "" {
		return invalid(text)
	}
	if refusal := d.admitScope(); refusal != nil {
		return refusal
	}
	d.Author = d.caller.UserID
	if d.Author == "" {
		d.Author = d.CallerIdentity
	}
	if d.Author == "" {
		return invalid("propagated identity required: send x-user-id or an authorized x-internal-caller")
	}
	if text := d.tradingStateViolation(); text != "" {
		return invalid(text)
	}
	if text := d.boundsViolation(); text != "" {
		return invalid(text)
	}
	return nil
}

// admitScope: a global write needs the ADMIN bit or an internal grant; a per-user write needs the owner,
// and an ADMIN bit is no override.
func (d *Decision) admitScope() *Refusal {
	if d.UserID != "" {
		if d.caller.UserID == d.UserID {
			return nil
		}
		return &Refusal{
			Code:    codes.PermissionDenied,
			Message: "per-user config is self-service: you may only write your own user_id",
			Log: &Line{slog.LevelWarn, "SetConfig denied — per-user write must target the caller's own user_id", []slog.Attr{
				slog.String("namespace", d.Namespace),
				slog.String("key", d.Key),
				slog.String("target_user_id", d.UserID),
				slog.Any("caller_user_id", OrNull(d.caller.UserID)),
				slog.String("reason", "not_owner"),
			}},
		}
	}
	// Judged on the string member: a target of another type matches no grant.
	target := d.value.GetStringVal()
	if d.caller.InternalWriteGranted(d.Namespace, d.Key, target) {
		d.CallerIdentity = d.caller.Internal
		return nil
	}
	if d.caller.Admin() {
		return nil
	}
	line := &Line{slog.LevelWarn, "SetConfig denied — global write without admin scope or internal-caller authority", []slog.Attr{
		slog.String("namespace", d.Namespace),
		slog.String("key", d.Key),
		slog.String("reason", "no_admin_or_internal_grant"),
	}}
	if d.caller.Internal != "" {
		line.Level = slog.LevelError
		if d.isTradingState() {
			line.Attrs = append(line.Attrs, slog.String("targetState", LogID(target)))
		}
		san := ""
		if len(d.caller.SANs) > 0 {
			san = d.caller.SANs[0]
		}
		line.Attrs = append(line.Attrs,
			slog.String("internalCaller", LogID(d.caller.Internal)),
			slog.Bool("hadPeerSan", len(d.caller.SANs) > 0),
			slog.String("peerSan", LogID(san)),
		)
	}
	return &Refusal{Code: codes.PermissionDenied, Message: "admin scope required", Log: line}
}

var tradingStates = []string{"ACTIVE", "REDUCE_ONLY", "HALTED"}

func (d *Decision) tradingStateViolation() string {
	state := d.value.GetStringVal()
	if !d.isTradingState() || slices.Contains(tradingStates, state) {
		return ""
	}
	return "platform.trading_state must be one of " + strings.Join(tradingStates, ", ") +
		" (got: " + string(jsvalue.AppendString(nil, state)) + ")"
}

func (d *Decision) boundsViolation() string {
	bounds, ok := BoundsFor(d.Namespace, d.Key)
	if !ok {
		return ""
	}
	if n := jsvalue.Number(d.Text); n >= bounds.Min && n <= bounds.Max { // false for NaN
		return ""
	}
	return d.fqn() + " must be a number in [" + jsvalue.FormatNumber(bounds.Min) + ", " + jsvalue.FormatNumber(bounds.Max) +
		"] (got: " + d.Text + ")"
}

// Siblings are the fully qualified keys Order needs the stored global rows of. Per-user writes have
// none: every reader of a ruled deadline watches the global value.
func (d *Decision) Siblings() []string {
	if d.UserID != "" {
		return nil
	}
	return Siblings(d.fqn())
}

// SiblingRow is a stored global row of a sibling key.
type SiblingRow struct{ Namespace, Key, Data string }

// Order checks the write against its stored siblings. A sibling that is absent or not a finite number
// is skipped and reported, also when the write is refused.
func (d *Decision) Order(rows []SiblingRow) ([]Line, *Refusal) {
	stored := make(map[string]float64, len(rows))
	for _, row := range rows {
		if n := jsvalue.Number(row.Data); !math.IsNaN(n) && !math.IsInf(n, 0) {
			stored[row.Namespace+"."+row.Key] = n
		}
	}
	var skipped []Line
	for _, sibling := range d.Siblings() {
		if _, ok := stored[sibling]; !ok {
			namespace, key, _ := strings.Cut(sibling, ".")
			skipped = append(skipped, Line{
				slog.LevelWarn, "setConfig cross-key sibling absent or non-numeric — ordering check skipped",
				[]slog.Attr{slog.String("namespace", namespace), slog.String("key", key)},
			})
		}
	}
	if text := OrderingViolation(d.fqn(), jsvalue.Number(d.Text), stored); text != "" {
		return skipped, invalid(text)
	}
	return skipped, nil
}

// StoredKey is what an existing row fixes for every later write of its key.
type StoredKey struct {
	Secret    bool
	ValueType string
}

// Resolve takes the stored row at the exact scope and the global row, nil for no row. The stored row
// decides encryption and which values fit; the request does so only when the key is new.
func (d *Decision) Resolve(exact, global *StoredKey) *Refusal {
	stored := exact
	if stored == nil {
		stored = global
	}
	switch {
	case stored != nil:
		d.Secret = stored.Secret
		if !d.Secret && !value.Fits(stored.ValueType, d.Text) {
			return invalid(d.fqn() + " is stored as " + stored.ValueType + " and cannot hold the value sent")
		}
	case d.createKey:
		d.Secret = d.requestSecret
	default:
		user := d.UserID
		if user == "" {
			user = "global"
		}
		return &Refusal{Code: codes.NotFound, Message: "config key not registered: " + d.fqn() + " (env=" + d.Environment +
			", user=" + user + "); pass create_key=true to register it"}
	}
	return nil
}

// ChangePayload is the config_changed NOTIFY body of the write.
func (d *Decision) ChangePayload() string {
	b := jsvalue.AppendString([]byte(`{"namespace":`), d.Namespace)
	b = jsvalue.AppendString(append(b, `,"key":`...), d.Key)
	b = jsvalue.AppendString(append(b, `,"environment":`...), d.Environment)
	b = append(b, `,"user_id":`...)
	if d.UserID == "" {
		b = append(b, "null"...)
	} else {
		b = jsvalue.AppendString(b, d.UserID)
	}
	return string(append(b, '}'))
}

// PrefixedKey is why a key that repeats its namespace is refused, or "".
func PrefixedKey(namespace, key string) string {
	relative := authz.Relative(namespace, key)
	if namespace == "" || key == "" || relative == key {
		return ""
	}
	return `config key must be namespace-relative: send "` + relative + `" with namespace "` + namespace + `" (got "` + key + `")`
}

// AdmitSecret decides a GetSecret request; the spelling is judged before the caller.
func AdmitSecret(req *configv1.GetSecretRequest, caller authz.Caller) *Refusal {
	if text := PrefixedKey(req.GetNamespace(), req.GetKey()); text != "" {
		return invalid(text)
	}
	reason := caller.SecretDenialReason(req.GetNamespace(), req.GetKey())
	if reason == "" {
		return nil
	}
	return &Refusal{
		Code:    codes.PermissionDenied,
		Message: "not authorized to resolve this secret",
		Log: &Line{slog.LevelWarn, "GetSecret denied — caller not on the secret allow-list", []slog.Attr{
			slog.String("callerId", LogID(caller.Internal)),
			slog.String("namespace", req.GetNamespace()),
			slog.String("key", req.GetKey()),
			slog.String("reason", reason),
			slog.Bool("hadPeerSan", len(caller.SANs) > 0),
		}},
	}
}

// OrNull is id as a log field: null when there is none.
func OrNull(id string) any {
	if id == "" {
		return nil
	}
	return id
}

const logIDUnits = 64

// LogID cuts a caller-supplied id to 64 UTF-16 units, never inside a character.
func LogID(id string) string {
	units := 0
	for i, r := range id {
		if units += utf16.RuneLen(r); units > logIDUnits {
			return id[:i]
		}
	}
	return id
}
