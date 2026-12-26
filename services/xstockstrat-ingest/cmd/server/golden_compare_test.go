package main

import (
	"bytes"
	"crypto/sha256"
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

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// The "python" results under goldenDir are recordings of the Python service at provenance.base_sha:
// never edit one by hand. A Go difference is a "go" override with its FR-10 letter, or
// with the number of the bug fix that made it, or a defect.
const goldenDir = "../../internal/testdata/golden/"

// scenario is a database seed, the peers' scripted replies and the steps, each with its recorded result.
type scenario struct {
	Provenance map[string]string          `json:"provenance"`
	Config     map[string]json.RawMessage `json:"config,omitempty"` // key -> ConfigValue
	Seed       []string                   `json:"seed,omitempty"`   // SQL, run before the first boot
	Peers      []*peerRule                `json:"peers,omitempty"`
	Steps      []*goldenStep              `json:"steps"`

	source string // the file's text: a UUID or time written in it is a literal, not a symbol
}

// peerRule scripts one reply. The first rule that fits a request and is not used up answers it; a request
// no rule fits gets an empty success.
type peerRule struct {
	Method  string          `json:"method"`          // an RPC, or "tools/call" of the MCP server
	Match   string          `json:"match,omitempty"` // text the request's JSON must contain
	Times   int             `json:"times,omitempty"` // 0: any number
	Hold    string          `json:"hold,omitempty"`  // wait for the release step of this name first
	Reply   json.RawMessage `json:"reply,omitempty"`
	Code    codes.Code      `json:"code,omitempty"`
	Message string          `json:"message,omitempty"`
	Status  int             `json:"status,omitempty"` // of the MCP server's HTTP response
}

// goldenStep is an RPC, or an action: idle (all jobs ended), handoff and poll (one cycle of that loop),
// await and release (Name is a held reply), restart (kill and boot), sql.
type goldenStep struct {
	ID        string            `json:"id"`
	RPC       string            `json:"rpc,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Request   json.RawMessage   `json:"request,omitempty"`
	Do        string            `json:"do,omitempty"`
	Name      string            `json:"name,omitempty"`
	Async     bool              `json:"async,omitempty"`     // work goes on: calls and rows belong to the next step that is not async
	Unordered bool              `json:"unordered,omitempty"` // the calls are made concurrently
	Python    map[string]any    `json:"python"`
	Go        []override        `json:"go,omitempty"`
}

type override struct {
	Letter string `json:"letter"`
	Path   string `json:"path"`
	Value  any    `json:"value"`
}

// decode reads JSON keeping numbers as written, so 0.70 and 0.7 differ.
func decode(data []byte, into any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	d.DisallowUnknownFields()
	return d.Decode(into)
}

func parseScenario(data []byte) (*scenario, error) {
	sc := &scenario{source: string(data)}
	if err := decode(data, sc); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, s := range sc.Steps {
		if s.ID == "" || seen[s.ID] {
			return nil, fmt.Errorf("step id %q is empty or repeated", s.ID)
		}
		seen[s.ID] = true
		if (s.RPC == "") == (s.Do == "") {
			return nil, fmt.Errorf("step %s must be either an rpc or an action", s.ID)
		}
	}
	if last := sc.Steps[len(sc.Steps)-1]; last.Async {
		return nil, fmt.Errorf("the scenario ends with the async step %s: its calls would not be compared", last.ID)
	}
	return sc, nil
}

func protoTree(m proto.Message) any {
	data, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(m)
	if err != nil {
		panic(err)
	}
	var tree any
	if err := decode(data, &tree); err != nil {
		panic(err)
	}
	return tree
}

// symbols replaces what differs between two runs: {{id:n}} is the n-th UUID to appear, {{now}} a time
// inside the run and {{mcp}} the MCP server's address. A text over textMax bytes is kept as a digest.
type symbols struct {
	source  string
	started time.Time
	mcp     string
	ids     []string
}

const textMax = 400

var (
	uuidPattern = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	timePattern = regexp.MustCompile(`(\d{4}-\d\d-\d\d)[T ](\d\d:\d\d:\d\d(?:\.\d+)?)(?:Z|\+00:00)`)
	idSymbol    = regexp.MustCompile(`\{\{id:(\d+)\}\}`)
)

func (s *symbols) text(v string) string {
	v = strings.ReplaceAll(v, s.mcp, "{{mcp}}")
	v = uuidPattern.ReplaceAllStringFunc(v, func(id string) string {
		if strings.Contains(s.source, id) {
			return id
		}
		n := slices.Index(s.ids, id)
		if n < 0 {
			n = len(s.ids)
			s.ids = append(s.ids, id)
		}
		return fmt.Sprintf("{{id:%d}}", n+1)
	})
	v = timePattern.ReplaceAllStringFunc(v, func(text string) string {
		part := timePattern.FindStringSubmatch(text)
		at, err := time.Parse(time.RFC3339Nano, part[1]+"T"+part[2]+"Z")
		if err != nil || at.Before(s.started) || at.After(time.Now()) {
			return text
		}
		return "{{now}}"
	})
	if len(v) > textMax {
		return strings.ToValidUTF8(v[:60], "") + fmt.Sprintf("... sha256:%x", sha256.Sum256([]byte(v)))
	}
	return v
}

func (s *symbols) tree(v any) any {
	switch node := v.(type) {
	case string:
		return s.text(node)
	case []any:
		out := make([]any, len(node))
		for i, child := range node {
			out[i] = s.tree(child)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(node))
		for _, key := range slices.Sorted(maps.Keys(node)) {
			out[s.text(key)] = s.tree(node[key])
		}
		return out
	}
	return v
}

// expand is the reverse of text, for requests and SQL.
func (s *symbols) expand(v string) string {
	return idSymbol.ReplaceAllStringFunc(strings.ReplaceAll(v, "{{mcp}}", s.mcp), func(ref string) string {
		n, _ := strconv.Atoi(idSymbol.FindStringSubmatch(ref)[1])
		if n < 1 || n > len(s.ids) {
			panic("reference to the unseen " + ref)
		}
		return s.ids[n-1]
	})
}

// sortKey orders concurrent calls independently of their UUIDs.
func sortKey(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return uuidPattern.ReplaceAllString(string(data), "*")
}

// want is the recorded result with the overrides applied. An override is refused unless its letter allows
// that field and the recorded value is of the kind the letter is about.
func (s *goldenStep) want() (map[string]any, error) {
	out := s.Python
	for _, o := range s.Go {
		recorded, ok := at(out, strings.Split(o.Path, "."))
		if !ok {
			return nil, fmt.Errorf("override of %s: the recording has no such field", o.Path)
		}
		if reflect.DeepEqual(recorded, o.Value) {
			return nil, fmt.Errorf("override of %s equals the recording", o.Path)
		}
		if err := s.allowed(o, recorded); err != nil {
			return nil, fmt.Errorf("override of %s by letter (%s): %w", o.Path, o.Letter, err)
		}
		replaced, err := replaceAt(out, strings.Split(o.Path, "."), o.Value)
		if err != nil {
			return nil, err
		}
		out = replaced.(map[string]any)
	}
	return out, nil
}

// exceptionText starts where a Python library's exception text does; what precedes it is ingest's own.
var exceptionText = regexp.MustCompile(`<AioRpcError |Expecting |'utf-8' codec can't decode|unhandled errors in a TaskGroup|OFFSET must not be negative`)

func (s *goldenStep) allowed(o override, recorded any) error {
	text, _ := recorded.(string)
	field := o.Path[strings.LastIndex(o.Path, ".")+1:]
	switch o.Letter {
	case "b":
		found := exceptionText.FindStringIndex(text)
		if found == nil {
			return fmt.Errorf("%q is not exception text", text)
		}
		if value, _ := o.Value.(string); !strings.HasPrefix(value, text[:found[0]]) {
			return fmt.Errorf("the fixed prefix %q is not kept", text[:found[0]])
		}
	case "c":
		if o.Path != "message" || s.Python["code"] != "UNKNOWN" {
			return errors.New("it covers only the message of an UNKNOWN status")
		}
	case "i":
		if field != "message" && field != "last_error" || !strings.Contains(text, "direction must be one of") {
			return errors.New("it covers only the direction message")
		}
	case "401":
		if o.Path != "calls" && o.Path != "rows" && field != "bars_processed" && field != "chunks_completed" {
			return errors.New("it covers only the work a resumed job does")
		}
	default:
		return errors.New("the letter changes nothing a transcript shows")
	}
	return nil
}

func at(node any, path []string) (any, bool) {
	if len(path) == 0 {
		return node, true
	}
	switch parent := node.(type) {
	case map[string]any:
		if child, ok := parent[path[0]]; ok {
			return at(child, path[1:])
		}
	case []any:
		if i, err := strconv.Atoi(path[0]); err == nil && i >= 0 && i < len(parent) {
			return at(parent[i], path[1:])
		}
	}
	return nil, false
}

// replaceAt returns node with the value at path replaced; node itself is not changed.
func replaceAt(node any, path []string, value any) (any, error) {
	if len(path) == 0 {
		return value, nil
	}
	child, ok := at(node, path[:1])
	if !ok {
		return nil, fmt.Errorf("no field %s", path[0])
	}
	replaced, err := replaceAt(child, path[1:], value)
	if err != nil {
		return nil, err
	}
	if list, ok := node.([]any); ok {
		out := slices.Clone(list)
		i, _ := strconv.Atoi(path[0])
		out[i] = replaced
		return out, nil
	}
	out := maps.Clone(node.(map[string]any))
	out[path[0]] = replaced
	return out, nil
}

// differences lists the paths at which got is not want.
func differences(path string, got, want any) []string {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			break
		}
		keys := maps.Clone(w)
		maps.Copy(keys, g)
		var out []string
		for _, k := range slices.Sorted(maps.Keys(keys)) {
			gv, inGot := g[k]
			wv, inWant := w[k]
			if inGot && inWant {
				out = append(out, differences(path+"."+k, gv, wv)...)
			} else {
				out = append(out, fmt.Sprintf("%s.%s: got %s, want %s", path, k, shown(gv, inGot), shown(wv, inWant)))
			}
		}
		return out
	case []any:
		g, ok := got.([]any)
		if !ok {
			break
		}
		var out []string
		for i := range max(len(g), len(w)) {
			at := path + "." + strconv.Itoa(i)
			switch {
			case i >= len(g):
				out = append(out, at+": got nothing, want "+shown(w[i], true))
			case i >= len(w):
				out = append(out, at+": got "+shown(g[i], true)+", want nothing")
			default:
				out = append(out, differences(at, g[i], w[i])...)
			}
		}
		return out
	}
	if reflect.DeepEqual(got, want) {
		return nil
	}
	return []string{fmt.Sprintf("%s: got %s, want %s", path, shown(got, true), shown(want, true))}
}

func shown(v any, present bool) string {
	if !present {
		return "nothing"
	}
	data, _ := json.Marshal(v)
	return string(data)
}
