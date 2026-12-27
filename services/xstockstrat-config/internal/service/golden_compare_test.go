package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The "node" results under goldenDir are recordings of the Node service at provenance.base_sha:
// never edit one by hand. A Go difference is a "go" override with its FR-13 letter, or a defect.
const (
	goldenDir = "../testdata/golden"
	runToken  = "{{run}}"
)

type transcript struct {
	Provenance map[string]any `json:"provenance"`
	// Teardown names every row of a namespace the services own that a sql step sets; the replay puts
	// those rows back as it found them.
	Teardown []goldenScope `json:"teardown,omitempty"`
	Steps    []goldenStep  `json:"steps"`
}

type goldenScope struct {
	Namespace   string `json:"namespace"`
	Key         string `json:"key"`
	Environment string `json:"environment"`
	UserID      string `json:"user_id,omitempty"`
}

type goldenRow struct {
	goldenScope
	ValueType        string  `json:"value_type"`
	Data             string  `json:"value_data"`
	Secret           bool    `json:"is_secret,omitempty"`
	Blob             []byte  `json:"value_encrypted,omitzero"`
	Description      *string `json:"description,omitempty"`
	DefaultValue     *string `json:"default_value,omitempty"`
	ConsumingService *string `json:"consuming_service,omitempty"`
	UpdatedAt        string  `json:"updated_at"`
}

type goldenStep struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`

	// sql: the rows to set, then the payloads to send on config_changed. Without "notify" every
	// namespace that was touched is announced.
	Rows   []goldenRow `json:"rows,omitempty"`
	Notify *[]string   `json:"notify,omitempty"`

	// call, open. Raw is hex appended to the encoded request, for bytes protojson cannot express.
	RPC      string         `json:"rpc,omitempty"`
	Request  map[string]any `json:"request,omitempty"`
	Raw      string         `json:"raw,omitempty"`
	Metadata [][2]string    `json:"metadata,omitempty"`
	SANs     []string       `json:"sans,omitempty"`
	OnlyKeys []string       `json:"only_keys,omitempty"`
	// Symbolic replaces each snapshot version by $version.N: it hashes something the run decides.
	Symbolic bool `json:"symbolic,omitempty"`
	// AnyOrder sorts changed_keys: PostgreSQL decides the order of several plain keys of one read.
	AnyOrder bool `json:"any_order,omitempty"`

	// open, await, close name a stream; quiet covers every open one.
	Stream     string `json:"stream,omitempty"`
	N          int    `json:"n,omitempty"`
	Ending     bool   `json:"ending,omitempty"`
	MS         int    `json:"ms,omitempty"`
	DeadlineMS int    `json:"deadline_ms,omitempty"`

	Node map[string]any `json:"node,omitempty"`
	Go   *goldenGo      `json:"go,omitempty"`
}

// goldenGo replaces parts of the node result, each named by a JSON pointer.
type goldenGo struct {
	Letter string         `json:"letter"`
	Set    map[string]any `json:"set"`
	// N messages arrive on a stream that Node ended here. The Go result has code 0; the step then closes it.
	N int `json:"n,omitempty"`
}

func parseTranscript(data []byte) (*transcript, error) {
	var tr transcript
	if err := json.Unmarshal(data, &tr); err != nil {
		return nil, err
	}
	l := loader{teardown: tr.Teardown, ids: map[string]bool{}, open: map[string]bool{}}
	for _, s := range tr.Steps {
		if err := l.check(s); err != nil {
			return nil, fmt.Errorf("step %q: %w", s.ID, err)
		}
	}
	if len(l.open) > 0 {
		return nil, fmt.Errorf("streams are still open at the end: %v", slices.Sorted(maps.Keys(l.open)))
	}
	return &tr, nil
}

// loader refuses a step whose result could change with the database it runs on.
type loader struct {
	teardown []goldenScope
	ids      map[string]bool
	open     map[string]bool
	set      []goldenScope
}

func (l *loader) check(s goldenStep) error {
	if s.ID == "" || l.ids[s.ID] {
		return errors.New("the id is empty or repeated")
	}
	l.ids[s.ID] = true
	if recorded := s.Kind == "call" || s.Kind == "await"; recorded != (s.Node != nil) {
		return fmt.Errorf("a node result belongs to call and await, not to %s without one", s.Kind)
	}
	switch s.Kind {
	case "sql":
		return l.sql(s)
	case "call":
		if err := l.call(s); err != nil {
			return err
		}
		return checkOverride(s)
	case "open":
		request, _ := s.Request["namespace"].(string)
		if s.Stream == "" || l.open[s.Stream] || s.DeadlineMS <= 0 || !free(request) {
			return errors.New("open needs a new stream name, a deadline_ms and a {{run}} namespace")
		}
		l.open[s.Stream] = true
		return checkIdentities(s)
	case "await":
		if !l.open[s.Stream] || (s.N <= 0 && !s.Ending) {
			return errors.New("await needs an open stream and a message count or its ending")
		}
		if s.Ending {
			delete(l.open, s.Stream)
		}
		return checkOverride(s)
	case "quiet":
		if len(l.open) == 0 || s.MS <= 0 {
			return errors.New("quiet needs an open stream and its ms")
		}
	case "close":
		if !l.open[s.Stream] {
			return errors.New("close needs an open stream")
		}
		delete(l.open, s.Stream)
	default:
		return fmt.Errorf("unknown kind %q", s.Kind)
	}
	return nil
}

func free(namespace string) bool { return strings.HasPrefix(namespace, runToken) }

func (l *loader) sql(s goldenStep) error {
	for _, row := range s.Rows {
		if !free(row.Namespace) && !slices.Contains(l.teardown, row.goldenScope) {
			return fmt.Errorf("%s/%s is not a {{run}} namespace and no teardown entry restores it", row.Namespace, row.Key)
		}
		if row.UserID != "" && !free(row.UserID) {
			return fmt.Errorf("user_id %q does not start with {{run}}", row.UserID)
		}
		if _, err := time.Parse(time.RFC3339Nano, row.UpdatedAt); err != nil {
			return fmt.Errorf("%s needs an explicit updated_at: %w", row.Key, err)
		}
		l.set = append(l.set, row.goldenScope)
	}
	return nil
}

func (l *loader) call(s goldenStep) error {
	if !slices.Contains([]string{"GetConfig", "SetConfig", "ListKeys", "GetSecret"}, s.RPC) {
		return fmt.Errorf("unknown rpc %q", s.RPC)
	}
	if err := checkIdentities(s); err != nil {
		return err
	}
	namespace, _ := s.Request["namespace"].(string)
	if free(namespace) || s.Node["code"] != 0.0 {
		return nil
	}
	scope := goldenScope{Namespace: namespace, Environment: "staging"}
	if s.Request["environment"] == "ENVIRONMENT_PRODUCTION" {
		scope.Environment = "production"
	}
	keys := s.OnlyKeys
	if s.RPC == "SetConfig" || s.RPC == "GetSecret" {
		key, _ := s.Request["key"].(string)
		keys = []string{key}
	}
	if len(keys) == 0 {
		return fmt.Errorf("an answered read of %q needs only_keys", namespace)
	}
	for _, scope.Key = range keys {
		if !slices.Contains(l.set, scope) {
			return fmt.Errorf("no earlier sql step sets %s/%s", namespace, scope.Key)
		}
	}
	return nil
}

func checkIdentities(s goldenStep) error {
	if user, _ := s.Request["user_id"].(string); user != "" && !free(user) {
		return fmt.Errorf("user_id %q does not start with {{run}}", user)
	}
	for _, header := range s.Metadata {
		if header[0] == "x-user-id" && strings.Trim(header[1], " \t") != "" && !strings.Contains(header[1], runToken) {
			return fmt.Errorf("x-user-id %q does not name a {{run}} user", header[1])
		}
	}
	return nil
}

func checkOverride(s goldenStep) error {
	_, err := expectedGo(s)
	return err
}

// The pointers each letter may change. A letter that is not here has no effect one call can show.
var letterFields = map[string]*regexp.Regexp{
	// Feature 409: a bad int row costs its own key, and SetConfig refuses to store one.
	"409": regexp.MustCompile(`^/(code|message|response|messages)$`),
	"a":   regexp.MustCompile(`^/(code|message)$`),
	"c":   regexp.MustCompile(`^/message$`),
	"f":   regexp.MustCompile(`^/(code|message)$`),
	"m":   regexp.MustCompile(`^/message$`),
	"n":   regexp.MustCompile(`^/response/values/[^/]+/string_val$`),
	"o":   regexp.MustCompile(`^/response/values/[^/]+$`),
	"q":   regexp.MustCompile(`^/response/values/__proto__$`),
}

// expectedGo is the node result with only what the override's letter allows replaced.
func expectedGo(s goldenStep) (map[string]any, error) {
	if s.Go == nil {
		return s.Node, nil
	}
	allowed := letterFields[s.Go.Letter]
	if allowed == nil {
		return nil, fmt.Errorf("%q is not an FR-13 letter a call can show", s.Go.Letter)
	}
	if len(s.Go.Set) == 0 {
		return nil, errors.New("the override changes nothing")
	}
	if s.Go.Letter == "a" && !s.Ending {
		return nil, errors.New("letter (a) changes the ending of a stream only")
	}
	if s.Go.N != 0 && (s.Go.Letter != "409" || !s.Ending) {
		return nil, errors.New("n replaces the ending of a stream, under letter (409) only")
	}
	expected, _ := jsonTree(s.Node).(map[string]any)
	for _, pointer := range slices.Sorted(maps.Keys(s.Go.Set)) {
		if !allowed.MatchString(pointer) {
			return nil, fmt.Errorf("letter (%s) may not change %s", s.Go.Letter, pointer)
		}
		if err := replaceAt(expected, pointer, s.Go.Set[pointer]); err != nil {
			return nil, err
		}
	}
	return expected, nil
}

func replaceAt(tree map[string]any, pointer string, v any) error {
	segments := strings.Split(pointer, "/")[1:]
	last := segments[len(segments)-1]
	for _, segment := range segments[:len(segments)-1] {
		next, ok := tree[segment].(map[string]any)
		if !ok {
			return fmt.Errorf("the node result holds nothing at %s", pointer)
		}
		tree = next
	}
	if old, present := tree[last]; present && reflect.DeepEqual(old, jsonTree(v)) {
		return fmt.Errorf("the override equals the node result at %s", pointer)
	}
	tree[last] = jsonTree(v)
	return nil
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

func compareResult(s goldenStep, got map[string]any) error {
	want, err := expectedGo(s)
	if err != nil {
		return err
	}
	if at := firstDifference("", jsonTree(want), jsonTree(got)); at != "" {
		return errors.New("differs from the recording at " + at)
	}
	return nil
}

func firstDifference(path string, want, got any) string {
	wantMap, _ := want.(map[string]any)
	gotMap, _ := got.(map[string]any)
	if wantMap != nil && gotMap != nil {
		for _, key := range slices.Compact(slices.Sorted(iterKeys(wantMap, gotMap))) {
			w, wanted := wantMap[key]
			g, present := gotMap[key]
			if wanted != present {
				return fmt.Sprintf("%s/%s: got %v (present %t), want %v (present %t)", path, key, g, present, w, wanted)
			}
			if at := firstDifference(path+"/"+key, w, g); at != "" {
				return at
			}
		}
		return ""
	}
	wantList, _ := want.([]any)
	gotList, _ := got.([]any)
	if wantList != nil && len(wantList) == len(gotList) {
		for i := range wantList {
			if at := firstDifference(path+"/"+strconv.Itoa(i), wantList[i], gotList[i]); at != "" {
				return at
			}
		}
		return ""
	}
	if reflect.DeepEqual(want, got) {
		return ""
	}
	return fmt.Sprintf("%s: got %v, want %v", path, got, want)
}

func iterKeys(trees ...map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for _, tree := range trees {
			for key := range tree {
				if !yield(key) {
					return
				}
			}
		}
	}
}

// goldenSymbols gives the run-dependent parts of the results names that are equal in every run.
type goldenSymbols struct {
	started  time.Time
	versions map[string]string
}

var millis = regexp.MustCompile(`^[0-9]{13}$`)

// settle rewrites one response or stream message in place.
func (g *goldenSymbols) settle(s goldenStep, message map[string]any) error {
	if s.RPC == "SetConfig" {
		version, _ := message["version"].(string)
		if !millis.MatchString(version) {
			return fmt.Errorf("version %q is not epoch milliseconds", version)
		}
		message["version"] = "$millis"
		return g.settleTime(message)
	}
	if s.RPC == "ListKeys" {
		return g.settleKeys(s, message)
	}
	version, versioned := message["version"].(string)
	if !versioned {
		return nil
	}
	if len(s.OnlyKeys) > 0 {
		values, _ := message["values"].(map[string]any)
		maps.DeleteFunc(values, func(key string, _ any) bool { return !slices.Contains(s.OnlyKeys, key) })
		changed, _ := message["changed_keys"].([]any)
		message["changed_keys"] = append([]any{}, slices.DeleteFunc(changed, func(key any) bool { return !slices.Contains(s.OnlyKeys, key.(string)) })...)
	}
	if changed, _ := message["changed_keys"].([]any); s.AnyOrder {
		slices.SortFunc(changed, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
	}
	if s.Symbolic || len(s.OnlyKeys) > 0 {
		if g.versions[version] == "" {
			g.versions[version] = "$version." + strconv.Itoa(len(g.versions)+1)
		}
		message["version"] = g.versions[version]
	}
	return nil
}

func (g *goldenSymbols) settleKeys(s goldenStep, message map[string]any) error {
	keys, _ := message["keys"].([]any)
	if len(s.OnlyKeys) > 0 {
		keys = slices.DeleteFunc(keys, func(k any) bool {
			name, _ := k.(map[string]any)["key"].(string)
			return !slices.Contains(s.OnlyKeys, name)
		})
		message["keys"] = append([]any{}, keys...)
	}
	for _, k := range keys {
		if err := g.settleTime(k.(map[string]any)); err != nil {
			return err
		}
	}
	return nil
}

// settleTime names a time the run itself produced; one a sql step wrote compares as it is.
func (g *goldenSymbols) settleTime(message map[string]any) error {
	stamp, _ := message["updated_at"].(string)
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return fmt.Errorf("updated_at: %w", err)
	}
	if at.Nanosecond()%int(time.Millisecond) != 0 {
		return fmt.Errorf("updated_at %s is finer than a millisecond", stamp)
	}
	if at.After(g.started.Add(-time.Minute)) {
		message["updated_at"] = "$now"
	}
	return nil
}

func goldenAnswer(values map[string]any) map[string]any {
	return map[string]any{"code": 0.0, "message": "", "response": map[string]any{"version": "v", "values": values}}
}

func read(id string, change ...func(*goldenStep)) goldenStep {
	s := goldenStep{ID: id, Kind: "call", RPC: "GetConfig", Request: map[string]any{"namespace": runToken + "-a"}, Node: goldenAnswer(map[string]any{})}
	for _, fn := range change {
		fn(&s)
	}
	return s
}

func opened(change ...func(*goldenStep)) goldenStep {
	return read("open", append([]func(*goldenStep){func(s *goldenStep) {
		s.Kind, s.RPC, s.Stream, s.DeadlineMS, s.Node = "open", "", "s", 1000, nil
	}}, change...)...)
}

func setting(namespace string) goldenStep {
	row := goldenRow{goldenScope: goldenScope{Namespace: namespace, Key: "k", Environment: "staging"}, ValueType: "int", UpdatedAt: "2025-01-02T03:04:05Z"}
	return goldenStep{ID: "sql " + namespace, Kind: "sql", Rows: []goldenRow{row}}
}

func fixed(rpc string, keys ...string) func(*goldenStep) {
	return func(s *goldenStep) {
		s.RPC, s.Request, s.OnlyKeys = rpc, map[string]any{"namespace": "trading", "key": "k"}, keys
	}
}

func TestGoldenLoaderRules(t *testing.T) {
	tradingRow := []goldenScope{{Namespace: "trading", Key: "k", Environment: "staging"}}
	for name, tc := range map[string]struct {
		teardown []goldenScope
		steps    []goldenStep
		want     string // "" is accepted
	}{
		"free read":                      {steps: []goldenStep{read("a")}},
		"repeated id":                    {steps: []goldenStep{read("a"), read("a")}, want: "repeated"},
		"unknown kind":                   {steps: []goldenStep{{ID: "a", Kind: "sleep"}}, want: "unknown kind"},
		"unknown rpc":                    {steps: []goldenStep{read("a", func(s *goldenStep) { s.RPC = "WatchConfig" })}, want: "unknown rpc"},
		"call without a recording":       {steps: []goldenStep{read("a", func(s *goldenStep) { s.Node = nil })}, want: "node result"},
		"foreign user":                   {steps: []goldenStep{read("a", func(s *goldenStep) { s.Request["user_id"] = "u-1" })}, want: "user_id"},
		"foreign caller":                 {steps: []goldenStep{read("a", func(s *goldenStep) { s.Metadata = [][2]string{{"x-user-id", "u-1"}} })}, want: "x-user-id"},
		"fixed read":                     {steps: []goldenStep{read("a", fixed("GetConfig"))}, want: "needs only_keys"},
		"fixed read of an unset key":     {steps: []goldenStep{read("a", fixed("ListKeys", "k"))}, want: "no earlier sql step"},
		"fixed write of an unset key":    {steps: []goldenStep{read("a", fixed("SetConfig"))}, want: "no earlier sql step"},
		"fixed read of a set key":        {teardown: tradingRow, steps: []goldenStep{setting("trading"), read("a", fixed("GetConfig", "k"))}},
		"fixed secret of a set key":      {teardown: tradingRow, steps: []goldenStep{setting("trading"), read("a", fixed("GetSecret"))}},
		"fixed refusal":                  {steps: []goldenStep{read("a", fixed("SetConfig"), func(s *goldenStep) { s.Node = map[string]any{"code": 7.0} })}},
		"fixed row without teardown":     {steps: []goldenStep{setting("trading")}, want: "no teardown entry"},
		"sql without updated_at":         {steps: []goldenStep{{ID: "a", Kind: "sql", Rows: []goldenRow{{goldenScope: goldenScope{Namespace: runToken}}}}}, want: "explicit updated_at"},
		"fixed stream":                   {steps: []goldenStep{opened(func(s *goldenStep) { s.Request = map[string]any{"namespace": "trading"} })}, want: "open needs"},
		"stream left open":               {steps: []goldenStep{opened()}, want: "still open"},
		"stream closed":                  {steps: []goldenStep{opened(), {ID: "c", Kind: "close", Stream: "s"}}},
		"await on nothing":               {steps: []goldenStep{{ID: "a", Kind: "await", Stream: "s", N: 1, Node: goldenAnswer(nil)}}, want: "await needs"},
		"quiet on nothing":               {steps: []goldenStep{{ID: "a", Kind: "quiet", MS: 5}}, want: "quiet needs"},
		"override checked while loading": {steps: []goldenStep{read("a", func(s *goldenStep) { s.Go = &goldenGo{Letter: "b"} })}, want: "not an FR-13 letter"},
	} {
		data, err := json.Marshal(transcript{Teardown: tc.teardown, Steps: tc.steps})
		if err != nil {
			t.Fatal(err)
		}
		_, err = parseTranscript(data)
		if (tc.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", name, err, tc.want)
		}
	}
}

func TestGoldenOverrideRules(t *testing.T) { // AC-23
	override := func(letter string, set map[string]any) func(*goldenStep) {
		return func(s *goldenStep) { s.Go = &goldenGo{Letter: letter, Set: set} }
	}
	node := map[string]any{"j": map[string]any{"string_val": `{"b":1}`}, "k": map[string]any{"int_val": "5"}}
	got := func(change func(map[string]any)) map[string]any {
		tree := jsonTree(goldenAnswer(node)).(map[string]any)
		change(tree)
		return tree
	}
	value := func(key string, v any) func(map[string]any) {
		return func(tree map[string]any) { tree["response"].(map[string]any)["values"].(map[string]any)[key] = v }
	}
	refused := func(s *goldenStep) { s.Node = map[string]any{"code": 7.0, "message": "no", "response": nil} }
	ending := func(s *goldenStep) {
		s.Kind, s.Ending, s.Node = "await", true, map[string]any{"code": 4.0, "message": "late"}
	}
	same := func(map[string]any) {}
	for name, tc := range map[string]struct {
		change []func(*goldenStep)
		got    map[string]any
		want   string // "" is accepted
	}{
		"equal":                         {got: got(same)},
		"difference without override":   {got: got(value("k", map[string]any{"int_val": "6"})), want: "/response/values/k/int_val: got 6, want 5"},
		"extra value":                   {got: got(value("x", 1)), want: "/response/values/x"},
		"409 outside its fields":        {change: []func(*goldenStep){override("409", map[string]any{"/response/values/k/int_val": "6"})}, got: got(same), want: "letter (409) may not change"},
		"messages without an ending":    {change: []func(*goldenStep){override("409", map[string]any{"/code": 1}), func(s *goldenStep) { s.Go.N = 1 }}, got: got(same), want: "n replaces the ending"},
		"no letter":                     {change: []func(*goldenStep){override("", map[string]any{"/message": "x"})}, got: got(same), want: "not an FR-13 letter"},
		"letter outside FR-13":          {change: []func(*goldenStep){override("z", map[string]any{"/message": "x"})}, got: got(same), want: "not an FR-13 letter"},
		"letter no call can show":       {change: []func(*goldenStep){override("b", map[string]any{"/message": "x"})}, got: got(same), want: "not an FR-13 letter"},
		"empty override":                {change: []func(*goldenStep){override("c", nil)}, got: got(same), want: "changes nothing"},
		"override equal to node":        {change: []func(*goldenStep){override("c", map[string]any{"/message": ""})}, got: got(same), want: "equals the node result"},
		"(c) and the code":              {change: []func(*goldenStep){refused, override("c", map[string]any{"/code": 13})}, got: got(same), want: "may not change /code"},
		"(m) and the response":          {change: []func(*goldenStep){override("m", map[string]any{"/response": nil})}, got: got(same), want: "may not change /response"},
		"(n) and another member":        {change: []func(*goldenStep){override("n", map[string]any{"/response/values/k/int_val": "6"})}, got: got(same), want: "may not change"},
		"(n) and the version":           {change: []func(*goldenStep){override("n", map[string]any{"/response/version": "w"})}, got: got(same), want: "may not change"},
		"(q) and another key":           {change: []func(*goldenStep){override("q", map[string]any{"/response/values/k": 1})}, got: got(same), want: "may not change"},
		"(a) on a unary call":           {change: []func(*goldenStep){refused, override("a", map[string]any{"/code": 13})}, got: got(same), want: "ending of a stream"},
		"(f) applied":                   {change: []func(*goldenStep){refused, override("f", map[string]any{"/code": 13, "/message": "utf"})}, got: map[string]any{"code": 13.0, "message": "utf", "response": nil}},
		"(a) applied":                   {change: []func(*goldenStep){ending, override("a", map[string]any{"/code": 13})}, got: map[string]any{"code": 13.0, "message": "late"}},
		"(n) applied":                   {change: []func(*goldenStep){override("n", map[string]any{"/response/values/j/string_val": "x"})}, got: got(value("j", map[string]any{"string_val": "x"}))},
		"(n) applied, not seen":         {change: []func(*goldenStep){override("n", map[string]any{"/response/values/j/string_val": "x"})}, got: got(same), want: "want x"},
		"(o) applied":                   {change: []func(*goldenStep){override("o", map[string]any{"/response/values/k": "x"})}, got: got(value("k", "x"))},
		"(q) adds the key":              {change: []func(*goldenStep){override("q", map[string]any{"/response/values/__proto__": "x"})}, got: got(value("__proto__", "x"))},
		"(o) and a second difference":   {change: []func(*goldenStep){override("o", map[string]any{"/response/values/k": "x"})}, got: got(func(tree map[string]any) { value("k", "x")(tree); tree["message"] = "y" }), want: "/message"},
		"override inside a missing one": {change: []func(*goldenStep){refused, override("o", map[string]any{"/response/values/k": "x"})}, got: got(same), want: "holds nothing"},
	} {
		s := read("s", append([]func(*goldenStep){func(s *goldenStep) { s.Node = goldenAnswer(node) }}, tc.change...)...)
		err := compareResult(s, tc.got)
		if (tc.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", name, err, tc.want)
		}
	}
	if at := firstDifference("", []any{"a", "b"}, []any{"b", "a"}); at == "" {
		t.Error("the order of a list is not compared")
	}
}

func TestGoldenSymbols(t *testing.T) {
	g := &goldenSymbols{started: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), versions: map[string]string{}}
	const now, old = "2026-01-01T00:00:01.123Z", "2025-01-02T03:04:05.123Z"
	settle := func(s goldenStep, message map[string]any) (any, error) {
		err := g.settle(s, message)
		return jsonTree(message), err
	}
	set, list := goldenStep{RPC: "SetConfig"}, goldenStep{RPC: "ListKeys", OnlyKeys: []string{"k"}}
	symbolic, only := goldenStep{Symbolic: true}, goldenStep{OnlyKeys: []string{"k"}}
	keys := func(stamps ...string) map[string]any {
		return map[string]any{"keys": []any{map[string]any{"key": "k", "updated_at": stamps[0]}, map[string]any{"key": "x"}}}
	}
	for name, tc := range map[string]struct {
		step    goldenStep
		message map[string]any
		want    string // JSON, or the error
	}{
		"write":              {set, map[string]any{"version": "1767225601123", "updated_at": now}, `{"updated_at":"$now","version":"$millis"}`},
		"write, bad version": {set, map[string]any{"version": "abc", "updated_at": now}, "epoch milliseconds"},
		"write, too fine":    {set, map[string]any{"version": "1767225601123", "updated_at": "2026-01-01T00:00:01.123456Z"}, "finer than"},
		"list":               {list, keys(old), `{"keys":[{"key":"k","updated_at":"` + old + `"}]}`},
		"list, new row":      {list, keys(now), `{"keys":[{"key":"k","updated_at":"$now"}]}`},
		"literal version":    {goldenStep{}, map[string]any{"version": "aa"}, `{"version":"aa"}`},
		"symbolic, repeated": {symbolic, map[string]any{"version": "first"}, `{"version":"$version.1"}`},
		"any order":          {goldenStep{AnyOrder: true}, map[string]any{"version": "aa", "changed_keys": []any{"b", "a", "a"}}, `{"changed_keys":["a","a","b"],"version":"aa"}`},
		"in order":           {goldenStep{}, map[string]any{"version": "aa", "changed_keys": []any{"b", "a"}}, `{"changed_keys":["b","a"],"version":"aa"}`},
		"only_keys": {only, map[string]any{"version": "first", "values": map[string]any{"k": 1, "x": 2}, "changed_keys": []any{"x", "k"}},
			`{"changed_keys":["k"],"values":{"k":1},"version":"$version.1"}`},
	} {
		g.versions = map[string]string{"first": "$version.1"}
		got, err := settle(tc.step, tc.message)
		text, _ := json.Marshal(got)
		if err != nil {
			text = []byte(err.Error())
		}
		if string(text) != tc.want && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %s, want %s", name, text, tc.want)
		}
	}
	if _, err := settle(symbolic, map[string]any{"version": "second"}); err != nil || g.versions["second"] != "$version.2" {
		t.Errorf("a new version became %q (%v)", g.versions["second"], err)
	}
}
