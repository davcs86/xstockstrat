package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/testdata"
)

// A transcript is one scenario played against one process. Its "node", "logs", "audits" and
// "counters" are what the Node.js service did at provenance.base_sha; that service is gone, so they
// can never be made again: do not edit them. A deliberate Go difference is a "go" override that
// names its letter in product-spec FR-12 of feature 394.
type transcript struct {
	Provenance map[string]any   `json:"provenance"`
	Env        goldenEnv        `json:"env"`
	Steps      []*goldenStep    `json:"steps"`
	Counters   map[string]int64 `json:"counters"`
	Go         *counterOverride `json:"go,omitempty"`
}

// counterOverride names the recorded counters that stay zero in Go.
type counterOverride struct {
	Letter string   `json:"letter"`
	Absent []string `json:"absent"`
}

type goldenEnv struct {
	Production bool           `json:"production,omitempty"`
	NoSecret   bool           `json:"no_secret,omitempty"`
	NoLedger   bool           `json:"no_ledger,omitempty"`
	Config     map[string]any `json:"config,omitempty"`
}

type goldenStep struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // call | exec | rows | config

	SQL    string         `json:"sql,omitempty"`
	Values map[string]any `json:"values,omitempty"`

	RPC      string            `json:"rpc,omitempty"`
	Peer     string            `json:"peer,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
	Request  any               `json:"request,omitempty"`

	Node   map[string]any `json:"node,omitempty"`
	Logs   *[]any         `json:"logs,omitempty"`
	Audits *[]any         `json:"audits,omitempty"`
	Go     *override      `json:"go,omitempty"`
}

// override replaces the values at some paths of a step's observation.
type override struct {
	Letter string         `json:"letter"`
	Set    map[string]any `json:"set"`
}

// overridable says what each FR-12 letter may change. The other letters cannot show in a transcript.
var overridable = map[string]*regexp.Regexp{
	"b":   regexp.MustCompile(`^(message|logs\.\d+\.fields\.error)$`),
	"p":   regexp.MustCompile(`^(code|message|response|logs)$`),
	"q":   regexp.MustCompile(`^response\.`),
	"402": regexp.MustCompile(`^(audits|logs|logs\.\d+\.fields\.error)$`),
}

const (
	auditFailure = "ledger audit append failed (best-effort)"
	// The Node service left a required map out of every audit event, so its own encoder refused it.
	unencodable = "13 INTERNAL: Request message serialization failure: Cannot convert undefined or null to object"
)

// Lists the service returns in no particular order.
var unordered = map[string]string{"ListAuthorizedApps": "apps", "ListAdminUserIds": "user_ids"}

const seededUUID = "00000000-0000-4000-8000-"

var (
	symbolRef   = regexp.MustCompile(`\$(access|refresh|code|client|uuid|bcrypt)\.\d+`)
	nowRef      = regexp.MustCompile(`\$now([+-]\d+)?`)
	jwtText     = regexp.MustCompile(`^eyJ[\w-]+\.[\w-]+\.[\w-]+$`)
	tokenTime   = regexp.MustCompile(`"(issued_at|expires_at|iat|exp)":(\d+)`)
	volatile    = regexp.MustCompile(`\$2[aby]\$\d\d\$[./A-Za-z0-9]{53}|oauthc_[0-9a-f]{32}|[0-9a-f]{64}|[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}`)
	timeText    = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z$`)
	hexSecret   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	orderClause = regexp.MustCompile(`(?i)\border by\b`)
)

func parseTranscript(raw []byte) (*transcript, error) {
	var tr transcript
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tr); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, s := range tr.Steps {
		if err := s.validate(); err != nil {
			return nil, fmt.Errorf("step %q: %w", s.ID, err)
		}
		if seen[s.ID] {
			return nil, fmt.Errorf("step %q appears twice", s.ID)
		}
		seen[s.ID] = true
	}
	if len(tr.Steps) == 0 || tr.Counters == nil {
		return nil, errors.New("a transcript needs steps and counters")
	}
	_, err := tr.wantCounters()
	return &tr, err
}

func (tr *transcript) wantCounters() (map[string]int64, error) {
	want := maps.Clone(tr.Counters)
	if tr.Go == nil {
		return want, nil
	}
	for _, name := range tr.Go.Absent {
		if tr.Go.Letter != "402" || !strings.HasPrefix(name, "identity.audit.failures{") || want[name] == 0 {
			return nil, fmt.Errorf("letter (%s) does not cover counter %s", tr.Go.Letter, name)
		}
		delete(want, name)
	}
	return want, nil
}

func (s *goldenStep) validate() error {
	switch s.Kind {
	case "call":
		if s.Logs == nil || s.Audits == nil || s.Node == nil {
			return errors.New("a call declares its result, logs and audits, empty or not")
		}
	case "config":
		if s.Logs == nil {
			return errors.New("a config update declares its logs, empty or not")
		}
	case "rows":
		if !orderClause.MatchString(s.SQL) {
			return errors.New("rows without ORDER BY compare by chance")
		}
	case "exec":
	default:
		return fmt.Errorf("unknown kind %q", s.Kind)
	}
	recorded, _ := json.Marshal([]any{s.Node, s.Logs, s.Audits})
	for _, literal := range volatile.FindAllString(string(recorded), -1) {
		if !strings.HasPrefix(literal, seededUUID) {
			return fmt.Errorf("the recording holds the literal %q, want a symbol", literal)
		}
	}
	if s.Go != nil {
		_, err := s.wantGo()
		return err
	}
	return nil
}

// observed is a step's result as one tree.
func (s *goldenStep) observed() map[string]any {
	tree := map[string]any{}
	maps.Copy(tree, s.Node)
	if s.Logs != nil {
		tree["logs"] = *s.Logs
	}
	if s.Audits != nil {
		tree["audits"] = *s.Audits
	}
	return clone(tree)
}

func clone(tree map[string]any) (copied map[string]any) {
	raw, err := json.Marshal(tree)
	if err == nil {
		err = json.Unmarshal(raw, &copied)
	}
	if err != nil {
		panic(err)
	}
	return copied
}

// wantGo is the Node result with the step's override applied.
func (s *goldenStep) wantGo() (map[string]any, error) {
	want := s.observed()
	if s.Go == nil {
		return want, nil
	}
	allowed, ok := overridable[s.Go.Letter]
	if !ok || len(s.Go.Set) == 0 {
		return nil, fmt.Errorf("override %q names no FR-12 letter that a transcript can show", s.Go.Letter)
	}
	for _, path := range slices.Sorted(maps.Keys(s.Go.Set)) {
		if !allowed.MatchString(path) {
			return nil, fmt.Errorf("letter (%s) does not cover %s", s.Go.Letter, path)
		}
		old, err := replace(want, strings.Split(path, "."), s.Go.Set[path])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if reflect.DeepEqual(old, s.Go.Set[path]) {
			return nil, fmt.Errorf("the override of %s equals the recording", path)
		}
		if s.Go.Letter == "402" {
			if err := s.auditOverride(path, old); err != nil {
				return nil, err
			}
			continue
		}
		if strings.HasPrefix(path, "logs.") && statusPrefix(old) != statusPrefix(s.Go.Set[path]) {
			return nil, fmt.Errorf("%s: only the details after the status may differ", path)
		}
	}
	return want, nil
}

// auditOverride keeps letter (402) to the audit events the Node service failed to encode.
func (s *goldenStep) auditOverride(path string, old any) error {
	rest := []any{}
	for _, l := range s.observed()["logs"].([]any) {
		line := l.(map[string]any)
		fields, _ := line["fields"].(map[string]any)
		if line["msg"] != auditFailure || fields["error"] != unencodable {
			rest = append(rest, l)
		}
	}
	switch {
	case len(rest) == len(*s.Logs):
		return errors.New("letter (402) needs a recorded encoder failure")
	case path == "logs" && !reflect.DeepEqual(s.Go.Set[path], any(rest)):
		return errors.New("letter (402) removes the encoder failure from the logs and nothing else")
	case path == "audits" && len(old.([]any)) > 0:
		return errors.New("letter (402) adds the event that was not sent, it changes none")
	case strings.HasPrefix(path, "logs.") && old != unencodable:
		return fmt.Errorf("letter (402) does not cover the error %q", old)
	}
	return nil
}

// statusPrefix is the "14 UNAVAILABLE" of an audit failure.
func statusPrefix(v any) string {
	text, _ := v.(string)
	prefix, _, _ := strings.Cut(text, ":")
	return prefix
}

func replace(node any, path []string, value any) (old any, err error) {
	switch n := node.(type) {
	case map[string]any:
		child, ok := n[path[0]]
		if !ok {
			return nil, fmt.Errorf("no %q in the recording", path[0])
		}
		if len(path) == 1 {
			n[path[0]] = value
			return child, nil
		}
		return replace(child, path[1:], value)
	case []any:
		if i, err := strconv.Atoi(path[0]); err == nil && i < len(n) && len(path) > 1 {
			return replace(n[i], path[1:], value)
		}
	}
	return nil, fmt.Errorf("no %q in the recording", path[0])
}

// symbols name the values that differ from run to run, in order of appearance. The same value
// always has the same name, so a transcript still pins which token or id came back where.
type symbols struct {
	values map[string]string // name → value
	names  map[string]string // value → name
	count  map[string]int
	now    func() time.Time
	anchor int64 // Unix seconds that $iat stands for in this step; 0: no token in it
}

func newSymbols() *symbols {
	return &symbols{values: map[string]string{}, names: map[string]string{}, count: map[string]int{}, now: time.Now}
}

func (y *symbols) name(kind, value string) string {
	if name, ok := y.names[value]; ok {
		return name
	}
	y.count[kind]++
	name := fmt.Sprintf("$%s.%d", kind, y.count[kind])
	y.values[name], y.names[value] = value, name
	return name
}

// expand turns the symbols and generators of a request into values.
func (y *symbols) expand(node any) (any, error) {
	switch n := node.(type) {
	case string:
		var unbound error
		text := symbolRef.ReplaceAllStringFunc(n, func(name string) string {
			value, ok := y.values[name]
			if !ok {
				unbound = fmt.Errorf("%s is not bound by an earlier step", name)
			}
			if payload, err := tokenPayload(value); err == nil {
				y.anchor = payload.iat
			}
			return value
		})
		return text, unbound
	case []any:
		out := make([]any, len(n))
		for i := range n {
			var err error
			if out[i], err = y.expand(n[i]); err != nil {
				return nil, err
			}
		}
		return out, nil
	case map[string]any:
		if repeat, ok := n["$repeat"].([]any); ok {
			return strings.Repeat(repeat[0].(string), int(repeat[1].(float64))), nil
		}
		if forged, ok := n["$jwt"].(map[string]any); ok {
			return y.forge(forged)
		}
		out := make(map[string]any, len(n))
		for key, child := range n {
			var err error
			if out[key], err = y.expand(child); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return node, nil
}

// forge signs {header, payload, key} with HMAC-SHA256, whatever the header claims.
func (y *symbols) forge(spec map[string]any) (any, error) {
	y.anchor = y.now().Unix()
	payload, err := y.expand(nowRef.ReplaceAllStringFunc(spec["payload"].(string), func(ref string) string {
		offset, _ := strconv.ParseInt(strings.TrimPrefix(ref, "$now"), 10, 64)
		return strconv.FormatInt(y.anchor+offset, 10)
	}))
	if err != nil {
		return nil, err
	}
	b64 := base64.RawURLEncoding.EncodeToString
	unsigned := b64([]byte(spec["header"].(string))) + "." + b64([]byte(payload.(string)))
	mac := hmac.New(sha256.New, []byte(spec["key"].(string)))
	mac.Write([]byte(unsigned))
	return unsigned + "." + b64(mac.Sum(nil)), nil
}

type tokenParts struct {
	header, payload string
	iat             int64
}

func tokenPayload(token string) (tokenParts, error) {
	var p tokenParts
	if !jwtText.MatchString(token) {
		return p, errors.New("not a token")
	}
	parts := strings.Split(token, ".")
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return p, err
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return p, err
	}
	var claims struct{ Iat int64 }
	if err := json.Unmarshal(payload, &claims); err != nil {
		return p, err
	}
	return tokenParts{header: string(header), payload: string(payload), iat: claims.Iat}, nil
}

// normalize replaces every run-dependent value of a result by its symbol.
func (y *symbols) normalize(key string, node any) (any, error) {
	switch n := node.(type) {
	case []any:
		out := make([]any, len(n))
		for i := range n {
			var err error
			if out[i], err = y.normalize(key, n[i]); err != nil {
				return nil, err
			}
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(n))
		for _, k := range slices.Sorted(maps.Keys(n)) {
			var err error
			if out[k], err = y.normalize(k, n[k]); err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
		}
		return out, nil
	case string:
		return y.text(key, n)
	}
	return node, nil
}

func (y *symbols) text(key, text string) (any, error) {
	switch {
	case key == "access_token" && text != "":
		return y.token(text)
	case key == "refresh_token" && text != "":
		if !uuidV4.MatchString(text) || y.names[text] != "" {
			return nil, fmt.Errorf("%q is not a new UUIDv4", text)
		}
		return y.name("refresh", text), nil
	case key == "code" && text != "":
		if !hexSecret.MatchString(text) || y.names[text] != "" {
			return nil, fmt.Errorf("%q is not a new 32-byte hex code", text)
		}
		return y.name("code", text), nil
	case timeText.MatchString(text):
		return y.time(text)
	case len(text) > 256 && strings.Count(text, text[:1]) == len(text):
		return map[string]any{"$repeat": []any{text[:1], float64(len(text))}}, nil
	}
	var unknown error
	replaced := volatile.ReplaceAllStringFunc(text, func(value string) string {
		if name, ok := y.names[value]; ok {
			return name
		}
		switch {
		case strings.HasPrefix(value, "$2b$10$"):
			return y.name("bcrypt", value)
		case strings.HasPrefix(value, "oauthc_"):
			return y.name("client", value)
		case hexSecret.MatchString(value):
			for name, secret := range y.values {
				if credential.SHA256Hex(secret) == value {
					return "sha256(" + name + ")"
				}
			}
		case strings.HasPrefix(value, seededUUID):
			return value
		case strings.Contains(value, "-") && value == strings.ToLower(value):
			return y.name("uuid", value)
		}
		unknown = fmt.Errorf("%q is neither a known value nor its SHA-256", value)
		return value
	})
	return replaced, unknown
}

// token keeps the header and the payload as raw text: key order and escapes are part of the contract.
func (y *symbols) token(text string) (any, error) {
	p, err := tokenPayload(text)
	if err != nil {
		return nil, err
	}
	if p.iat == 0 || y.now().Unix()-p.iat > 60 || p.iat > y.now().Unix() {
		return nil, fmt.Errorf("iat %d is not the present", p.iat)
	}
	y.anchor = p.iat
	payload, err := y.text("", tokenTime.ReplaceAllStringFunc(p.payload, func(claim string) string {
		m := tokenTime.FindStringSubmatch(claim)
		seconds, _ := strconv.ParseInt(m[2], 10, 64)
		return `"` + m[1] + `":` + y.relative(seconds)
	}))
	// Two logins within a second mint the same bytes, so a token is named by its reply.
	y.count["access"]++
	name := fmt.Sprintf("$access.%d", y.count["access"])
	y.values[name] = text
	return map[string]any{"token": name, "header": p.header, "payload": payload}, err
}

func (y *symbols) relative(seconds int64) string {
	if seconds == y.anchor {
		return "$iat"
	}
	return fmt.Sprintf("$iat%+d", seconds-y.anchor)
}

// time leaves a seeded timestamp as it is.
func (y *symbols) time(text string) (any, error) {
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return nil, err
	}
	if at.Nanosecond()%1_000_000 != 0 {
		return nil, fmt.Errorf("%s is finer than a millisecond", text)
	}
	if away := at.Unix() - y.anchor; y.anchor != 0 && at.Nanosecond() == 0 && max(away, -away) < 40*24*3600 {
		return y.relative(at.Unix()), nil
	}
	if y.now().Sub(at).Abs() < 24*time.Hour {
		return "$time", nil
	}
	return text, nil
}

// integers restores the config integers that JSON turned into floats.
func integers(values map[string]any) map[string]any {
	out := maps.Clone(values)
	for key, value := range out {
		if f, ok := value.(float64); ok {
			out[key] = int(f)
		}
	}
	return out
}

// target is a running identity service with everything around it.
type target struct {
	conn      func(peer string) *grpc.ClientConn
	exec      func(sql string)
	rows      func(sql string) string // a JSON array
	configure func(values map[string]any)
	logs      func() []testdata.LogLine
	audits    func() []testdata.Append
	settle    func(logs, audits int) // returns once that many have arrived in all, or never will
}

type player struct {
	target
	syms   *symbols
	logs   int
	audits int
}

func toTree(message proto.Message) (tree any, err error) {
	raw, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(message)
	if err != nil {
		return nil, err
	}
	return tree, json.Unmarshal(raw, &tree)
}

// play runs one step and returns its normalized observation.
// want says how many logs and audits to wait for.
func (p *player) play(s *goldenStep, want map[string]any) (map[string]any, error) {
	p.syms.anchor = 0
	result := map[string]any{}
	switch s.Kind {
	case "exec":
		p.exec(s.SQL)
		return result, nil
	case "rows":
		var rows any
		if err := json.Unmarshal([]byte(p.rows(s.SQL)), &rows); err != nil {
			return nil, err
		}
		tree, err := p.syms.normalize("", rows)
		result["rows"] = tree
		return result, err
	case "config":
		p.configure(integers(s.Values))
	case "call":
		if err := p.call(s, result); err != nil {
			return nil, err
		}
	}
	wantLogs, _ := want["logs"].([]any)
	wantAudits, _ := want["audits"].([]any)
	p.settle(p.logs+len(wantLogs), p.audits+len(wantAudits))
	logs, audits := []any{}, []any{}
	all := p.target.logs()
	for _, l := range all[min(p.logs, len(all)):] {
		logs = append(logs, map[string]any{"level": l.Level, "msg": l.Msg, "fields": l.Fields})
	}
	p.logs = len(all)
	appended := p.target.audits()
	for _, a := range appended[p.audits:] {
		request, err := toTree(a.Request)
		if err != nil {
			return nil, err
		}
		headers := map[string]any{}
		for name, values := range a.Headers {
			if strings.HasPrefix(name, "x-") {
				headers[name] = values
			}
		}
		audits = append(audits, map[string]any{"request": request, "headers": headers})
	}
	p.audits = len(appended)
	result["logs"] = logs
	if s.Kind == "call" {
		result["audits"] = audits
	} else if len(audits) > 0 {
		return nil, errors.New("an audit event arrived outside a call")
	}
	tree, err := p.syms.normalize("", clone(result))
	if err != nil {
		return nil, err
	}
	return tree.(map[string]any), nil
}

func (p *player) call(s *goldenStep, result map[string]any) error {
	method := identityv1.File_identity_v1_identity_proto.Services().ByName("IdentityService").Methods().ByName(protoreflect.Name(s.RPC))
	if method == nil {
		return fmt.Errorf("no RPC %q", s.RPC)
	}
	request, reply := newMessage(method.Input().FullName()), newMessage(method.Output().FullName())
	if s.Request != nil {
		tree, err := p.syms.expand(s.Request)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(tree)
		if err := protojson.Unmarshal(raw, request); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(context.Background(), metadata.New(s.Metadata)), 20*time.Second)
	defer cancel()
	err := p.conn(s.Peer).Invoke(ctx, "/"+string(method.Parent().FullName())+"/"+s.RPC, request, reply)
	result["code"], result["message"], result["response"] = int(status.Code(err)), status.Convert(err).Message(), nil
	if err != nil {
		return nil
	}
	tree, err := toTree(reply)
	if list, ok := unordered[s.RPC]; ok && err == nil {
		if entries, ok := tree.(map[string]any)[list].([]any); ok {
			slices.SortFunc(entries, func(a, b any) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
		}
	}
	result["response"] = tree
	return err
}

func newMessage(fullName protoreflect.FullName) proto.Message {
	kind, err := protoregistry.GlobalTypes.FindMessageByName(fullName)
	if err != nil {
		panic(err)
	}
	return kind.New().Interface()
}

// difference is the first path at which two trees differ, or "".
func difference(path string, got, want any) string {
	switch w := want.(type) {
	case map[string]any:
		if g, ok := got.(map[string]any); ok {
			keys := maps.Clone(w)
			maps.Copy(keys, g)
			for _, k := range slices.Sorted(maps.Keys(keys)) {
				_, inGot := g[k]
				_, inWant := w[k]
				if inGot != inWant {
					return fmt.Sprintf("%s.%s: present %t, want %t", path, k, inGot, inWant)
				}
				if d := difference(path+"."+k, g[k], w[k]); d != "" {
					return d
				}
			}
			return ""
		}
	case []any:
		if g, ok := got.([]any); ok && len(g) == len(w) {
			for i := range w {
				if d := difference(fmt.Sprintf("%s.%d", path, i), g[i], w[i]); d != "" {
					return d
				}
			}
			return ""
		}
	}
	if reflect.DeepEqual(got, want) {
		return ""
	}
	return fmt.Sprintf("%s: %#v, want %#v", path, got, want)
}
