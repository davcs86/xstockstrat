package service

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/value"
)

type recorded struct {
	Name     string
	Request  json.RawMessage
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
	}
}

// AC-11..AC-14: the decisions recorded from Node, over mTLS. A refusal without a read reaches no
// repository call at all.
func TestSetConfigDecisionsOverTheWire(t *testing.T) {
	raw, err := os.ReadFile("../rules/testdata/node-registry.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Decisions []recorded }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Decisions) < 80 {
		t.Fatalf("%d decisions, want at least 80", len(file.Decisions))
	}
	r := newRig(t)
	for _, n := range file.Decisions {
		t.Run(n.Name, func(t *testing.T) {
			req := &configv1.SetConfigRequest{}
			if err := protojson.Unmarshal(n.Request, req); err != nil {
				t.Fatal(err)
			}
			environment := value.Environment(req.GetEnvironment())
			var rows []memRow
			for _, s := range n.DB.Siblings {
				rows = append(rows, global(s[1], "float", s[2], in(s[0])))
			}
			stored := func(secret *bool, userID string) {
				if secret != nil {
					rows = append(rows, global(req.GetKey(), "string", "old", in(req.GetNamespace()), env(environment), owned(userID),
						func(r *memRow) { r.Secret = *secret }))
				}
			}
			stored(n.DB.Exact, req.GetUserId())
			if req.GetUserId() != "" {
				stored(n.DB.Global, "")
			}
			r.db.mu.Lock()
			r.db.rows = rows
			r.db.mu.Unlock()
			r.db.took()

			var headers []string
			for k, v := range n.Metadata {
				headers = append(headers, k, v)
			}
			_, err := r.as(n.Sans...).SetConfig(with(t, headers...), req)
			if st := status.Convert(err); st.Code() != n.Result.Code || st.Message() != n.Result.Message {
				t.Errorf("got  %v %q\nwant %v %q", st.Code(), st.Message(), n.Result.Code, n.Result.Message)
			}
			if got := r.db.took(); !slices.Equal(got, n.Result.Calls) {
				t.Errorf("repository calls %v, want %v", got, n.Result.Calls)
			}
			if n.Result.Code != codes.OK {
				return
			}
			r.db.mu.Lock()
			defer r.db.mu.Unlock()
			row := r.db.find(req.GetNamespace(), req.GetKey(), environment, req.GetUserId())
			want := n.Result.Upsert
			if row.Data != want[3] || (len(row.blob) > 0) != (want[4] != nil) || row.Secret != want[5] || row.author != want[6] || row.reason != want[7] {
				t.Errorf("stored %+v, want %v", row, want)
			}
			if identity, _ := want[10].(string); row.identity != identity {
				t.Errorf("caller_identity %q, want %q", row.identity, identity)
			}
		})
	}
}

func set(key string, v *configv1.ConfigValue) *configv1.SetConfigRequest {
	return &configv1.SetConfigRequest{Namespace: acme, Key: key, Value: v}
}

// Feature 409 AC-3: the stored type of a key never changes, so a value it cannot hold is refused.
func TestSetConfigRefusesAValueTheStoredTypeCannotHold(t *testing.T) {
	r := newRig(t, global("int", "int", "5"), global("float", "float", "1.5"), global("bool", "bool", "true"),
		global("string", "string", "x"), global("json", "json", "{}"), global("secret", "int", "[redacted]", func(m *memRow) { m.Secret = true }))
	for key, values := range map[string]struct{ refused, stored []string }{
		"int":    {[]string{"abc", "", "12abc", "9.5", "1e3", "0x10", "9223372036854775808", "NaN"}, []string{"-7", " 7 ", "7.0", "0"}},
		"float":  {[]string{"abc", "", "1.5x", "NaN", "Infinity", "1e999"}, []string{"2", "1e3", "-0.5"}},
		"bool":   {[]string{"yes", "True", "1", ""}, []string{"false", "true"}},
		"string": {nil, []string{"", "9", "abc"}},
		"json":   {nil, []string{"not json"}},
		"secret": {nil, []string{"abc"}},
	} {
		for _, v := range values.refused {
			_, err := r.as().SetConfig(asAdmin(t), set(key, text(v)))
			wantStatus(t, err, codes.InvalidArgument, "acme."+key+" is stored as "+key+" and cannot hold the value sent")
		}
		for _, v := range values.stored {
			if _, err := r.as().SetConfig(asAdmin(t), set(key, text(v))); err != nil {
				t.Errorf("%s = %q: %v", key, v, err)
			}
		}
	}
	// A first per-user write is held to the global row's type.
	req := set("int", text("abc"))
	req.UserId = "u-7"
	_, err := r.as().SetConfig(with(t, "x-user-id", "u-7"), req)
	wantStatus(t, err, codes.InvalidArgument, "acme.int is stored as int and cannot hold the value sent")
}

func TestSetConfigAnswersWithTheTimeOfTheWrite(t *testing.T) {
	r := newRig(t, global("k", "string", "x"))
	resp, err := r.as().SetConfig(asAdmin(t), set("k", text("y")))
	if err != nil {
		t.Fatal(err)
	}
	at := time.UnixMilli(fixedNow.UnixMilli())
	if resp.GetVersion() != "1792584000123" || !resp.GetUpdatedAt().AsTime().Equal(at) {
		t.Errorf("response %v", resp)
	}
}

func TestSetConfigStoresASecretOnlyEncrypted(t *testing.T) { // AC-17
	r := newRig(t, global("s", "string", value.Redacted, secretRow(nil)))
	if _, err := r.as().SetConfig(asAdmin(t), set("s", text("s3cr3t-ü"))); err != nil {
		t.Fatal(err)
	}
	row := r.db.row(t, acme, "s", "")
	if row.Data != "[redacted]" || strings.Contains(string(row.blob), "s3cr3t") {
		t.Errorf("stored %+v", row)
	}
	if got, err := decrypt(row.blob); err != nil || got != "s3cr3t-ü" {
		t.Errorf("the blob holds %q, %v", got, err)
	}
	if strings.Contains(r.logs.all(), "s3cr3t") {
		t.Error("the plaintext was logged")
	}
}

func TestSetConfigWithoutAMasterKey(t *testing.T) {
	r := newRig(t, global("s", "string", value.Redacted, secretRow(nil)))
	t.Setenv("CONFIG_SECRETS_ENCRYPTION_KEY", "")
	_, err := r.as().SetConfig(asAdmin(t), set("s", text("x")))
	wantStatus(t, err, codes.Internal,
		"secret encryption failed: CONFIG_SECRETS_ENCRYPTION_KEY is required (64 hex chars / 32 bytes) to encrypt config secrets")
	if calls := r.db.took(); slices.Contains(calls, "upsert") {
		t.Errorf("calls %v", calls)
	}
	unregistered := set("nope", text("x"))
	unregistered.Value.IsSecret = true
	if _, err := r.as().SetConfig(asAdmin(t), unregistered); status.Code(err) != codes.NotFound {
		t.Errorf("an unregistered key is judged before encryption: %v", err)
	}
}

func TestSetConfigDatabaseFailures(t *testing.T) {
	const ruled = "marketdata.quote_timeout_ms"
	for _, tc := range []struct {
		call   string
		err    error
		code   codes.Code
		log    string
		writes []string
	}{
		{"siblings", errBoom, codes.Internal, "setConfig cross-key sibling read failed", []string{"siblings"}},
		{"exact", errBoom, codes.Internal, "setConfig existence gate failed", []string{"siblings", "exact"}},
		{"upsert", errBoom, codes.Internal, "", []string{"siblings", "exact", "upsert"}},
		{"upsert", &pgconn.PgError{Code: "23514", Message: "boom"}, codes.InvalidArgument, "", []string{"siblings", "exact", "upsert"}},
		{"upsert", &pgconn.PgError{Code: "23505", Message: "boom"}, codes.InvalidArgument, "", []string{"siblings", "exact", "upsert"}},
		{"upsert", &pgconn.PgError{Code: "23502", Message: "boom"}, codes.Internal, "", []string{"siblings", "exact", "upsert"}},
		{"notify", errBoom, codes.Internal, "", []string{"siblings", "exact", "upsert", "notify"}},
	} {
		t.Run(tc.call+" "+tc.code.String(), func(t *testing.T) {
			r := newRig(t, global(ruled, "float", "4000", in("portfolio")))
			r.db.failing(tc.call, tc.err)
			req := set(ruled, number(5000))
			req.Namespace = "portfolio"
			_, err := r.as().SetConfig(asAdmin(t), req)
			if st := status.Convert(err); st.Code() != tc.code || !strings.Contains(st.Message(), "boom") {
				t.Errorf("error = %v, want %v", err, tc.code)
			}
			if calls := r.db.took(); !slices.Equal(calls, tc.writes) {
				t.Errorf("calls %v, want %v", calls, tc.writes)
			}
			if tc.log != "" {
				line := r.logs.want(t, tc.log)
				if line["level"] != "ERROR" || line["namespace"] != "portfolio" || line["key"] != ruled || line["env"] != "staging" || line["error"] != "boom" {
					t.Errorf("log = %v", line)
				}
			}
		})
	}
	t.Run("the global row of a per-user write", func(t *testing.T) {
		r := newRig(t)
		r.db.failing("global", errBoom)
		req := set("k", text("x"))
		req.UserId = "u-1"
		_, err := r.as().SetConfig(with(t, "x-user-id", "u-1"), req)
		wantStatus(t, err, codes.Internal, "boom")
		r.logs.want(t, "setConfig existence gate failed")
	})
}

func TestSetConfigLogsItsRefusals(t *testing.T) {
	r := newRig(t, global("k", "string", "x"))
	_, err := r.as().SetConfig(with(t, "x-user-id", "u-1"), set("k", text("SENSITIVE")))
	wantStatus(t, err, codes.PermissionDenied, "admin scope required")
	line := r.logs.want(t, "SetConfig denied — global write without admin scope or internal-caller authority")
	if line["level"] != "WARN" || line["key"] != "k" || line["reason"] != "no_admin_or_internal_grant" {
		t.Errorf("log = %v", line)
	}
	if strings.Contains(r.logs.all(), "SENSITIVE") {
		t.Error("a refused value was logged")
	}
}

func TestSetConfigReportsSkippedSiblings(t *testing.T) {
	r := newRig(t, global("marketdata.quote_timeout_ms", "float", "4000", in("portfolio")))
	req := set("marketdata.quote_timeout_ms", number(5000))
	req.Namespace = "portfolio"
	if _, err := r.as().SetConfig(asAdmin(t), req); err != nil {
		t.Fatal(err)
	}
	lines := r.logs.records(t, "setConfig cross-key sibling absent or non-numeric — ordering check skipped")
	if len(lines) != 2 || lines[0]["level"] != "WARN" || lines[0]["key"] != "quotes.batch_timeout_ms" || lines[1]["key"] != "quotes.mark_timeout_ms" {
		t.Errorf("log = %v", lines)
	}
}

func TestSetConfigRefusesAnUnsafeInteger(t *testing.T) {
	r := newRig(t, global("k", "int", "1"))
	_, err := r.as().SetConfig(asAdmin(t), set("k", integer(1<<53)))
	wantStatus(t, err, codes.Internal, "Error deserializing request")
	if calls := r.db.took(); len(calls) != 0 {
		t.Errorf("calls %v", calls)
	}
}

func TestSetConfigWritesTheEnvironmentItIsTold(t *testing.T) {
	r := newRig(t, global("k", "string", "old"), global("k", "string", "old", env(value.Production)))
	req := set("k", text("new"))
	req.Environment = production
	if _, err := r.as().SetConfig(asAdmin(t), req); err != nil {
		t.Fatal(err)
	}
	r.db.mu.Lock()
	defer r.db.mu.Unlock()
	if got := []string{r.db.rows[0].Data, r.db.rows[1].Data}; !reflect.DeepEqual(got, []string{"old", "new"}) {
		t.Errorf("staging and production hold %q", got)
	}
}
