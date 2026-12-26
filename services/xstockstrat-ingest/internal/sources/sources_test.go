package sources

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/testdata"
)

func orEmptyText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestValidatorsMatchPython(t *testing.T) {
	var v struct {
		ValidateConfig []struct {
			SourceType string `json:"source_type"`
			Config     json.RawMessage
			Error      *string
		} `json:"validate_config"`
		Instructions []struct {
			SourceType      string `json:"source_type"`
			Unit            string
			Count           int
			NormalizedEmpty bool    `json:"normalized_empty"`
			Require         *string `json:"err_require"`
			NoRequire       *string `json:"err_norequire"`
			Mediated        bool
		}
		Health []struct {
			AgeUS     *string `json:"age_us"`
			LastError *string `json:"last_error"`
			Health    string
		}
		Weights []struct {
			Bits  *string
			Error *string
		}
		Conflicts []struct {
			Owner, Slug string
			Holders     []string
			Result      *[2]string
		}
	}
	testdata.Vectors(t, "sources", &v)
	for _, c := range v.ValidateConfig {
		text := string(c.Config)
		config, err := Config(&text)
		if err != nil {
			t.Fatal(err)
		}
		if got := validateConfig(c.SourceType, config); got != orEmptyText(c.Error) {
			t.Errorf("validateConfig(%q, %s) = %q, want %q", c.SourceType, c.Config, got, orEmptyText(c.Error))
		}
	}
	for _, c := range v.Instructions {
		text := strings.Repeat(c.Unit, c.Count)
		n := normalizeInstructions(text)
		if (n == "") != c.NormalizedEmpty || (n != "" && n != text) {
			t.Errorf("normalizeInstructions(%q x%d) = %q", c.Unit, c.Count, pycompat.Truncate(n, 10))
		}
		if got := validateInstructions(c.SourceType, n, true); got != orEmptyText(c.Require) {
			t.Errorf("required: %q %q x%d = %q, want %q", c.SourceType, c.Unit, c.Count, got, orEmptyText(c.Require))
		}
		if got := validateInstructions(c.SourceType, n, false); got != orEmptyText(c.NoRequire) {
			t.Errorf("optional: %q %q x%d = %q, want %q", c.SourceType, c.Unit, c.Count, got, orEmptyText(c.NoRequire))
		}
		if isMediated(c.SourceType) != c.Mediated {
			t.Errorf("isMediated(%q) = %v", c.SourceType, !c.Mediated)
		}
	}
	now := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range v.Health {
		row := &Row{LastError: c.LastError}
		if c.AgeUS != nil {
			us, err := strconv.ParseInt(*c.AgeUS, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			seen := now.Add(-time.Duration(us) * time.Microsecond)
			row.LastSeenAt = &seen
		}
		var out ingestv1.SignalSource
		WithHealth(&out, row, now)
		if want := "SOURCE_HEALTH_STATUS_" + strings.ToUpper(c.Health); out.GetHealth().String() != want {
			t.Errorf("health(age %v us, error %v) = %v, want %s", orEmptyText(c.AgeUS), orEmptyText(c.LastError), out.GetHealth(), want)
		}
	}
	for _, c := range v.Weights {
		src := &ingestv1.SignalSource{}
		if c.Bits != nil {
			bits, err := strconv.ParseUint(*c.Bits, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			w := math.Float64frombits(bits)
			src.ReliabilityWeight = &w
		}
		if got := validateWeight(src); got != orEmptyText(c.Error) {
			t.Errorf("validateWeight(%v) = %q, want %q", src.ReliabilityWeight, got, orEmptyText(c.Error))
		}
	}
	for _, c := range v.Conflicts {
		code, msg := RegisterConflict(c.Owner, c.Slug, c.Holders)
		want := [2]string{"OK", ""}
		if c.Result != nil {
			want = *c.Result
		}
		if pycompat.StatusName(code) != want[0] || msg != want[1] {
			t.Errorf("RegisterConflict(%q, %v) = %v %q, want %v", c.Owner, c.Holders, code, msg, want)
		}
	}
}

func TestOperationMatchesPython(t *testing.T) {
	var v struct {
		Operations []struct {
			Operation string
			Enum      int32 `json:"operation_enum"`
			Resolved  *string
		}
	}
	testdata.Vectors(t, "requests", &v)
	for _, c := range v.Operations {
		//nolint:staticcheck // the deprecated string is the subject
		req := &ingestv1.ManageSignalSourceRequest{Operation: c.Operation, OperationEnum: ingestv1.SignalSourceOperation(c.Enum)}
		if got := Operation(req); got != orEmptyText(c.Resolved) {
			t.Errorf("Operation(%q, %d) = %q, want %q", c.Operation, c.Enum, got, orEmptyText(c.Resolved))
		}
	}
}

func TestRowMappingsMatchPython(t *testing.T) {
	var v struct {
		Sources []struct {
			Row struct {
				UserID        *string `json:"user_id"`
				Slug          string
				DisplayName   string  `json:"display_name"`
				SourceType    string  `json:"source_type"`
				Extractor     string  `json:"extractor_module"`
				Credentials   *string `json:"credentials_ref"`
				Active        bool
				Config        *string `json:"config_json"`
				Weight        float64 `json:"reliability_weight"`
				Origin        *string `json:"origin_template_id"`
				OriginVersion *int32  `json:"origin_template_version"`
				Instructions  string  `json:"extraction_instructions"`
			}
			Latest map[string]int32
			testdata.Outcome[json.RawMessage]
		}
		Templates []struct {
			Row struct {
				ID          string `json:"template_id"`
				Name        string
				Description *string
				Payload     string
				Version     int32
				RetiredAt   testdata.Micros `json:"retired_at"`
				CreatedBy   string          `json:"created_by"`
				CreatedAt   testdata.Micros `json:"created_at"`
				UpdatedAt   testdata.Micros `json:"updated_at"`
			}
			testdata.Outcome[json.RawMessage]
		}
		Payloads []struct {
			Source     json.RawMessage
			HasWeight  bool   `json:"has_weight"`
			HasConfig  bool   `json:"has_config"`
			StoredJSON string `json:"stored_json"`
		} `json:"template_payload"`
	}
	testdata.Vectors(t, "mapping", &v)
	for i, c := range v.Sources {
		r := c.Row
		got, err := Proto(&Row{
			UserID: orEmptyText(r.UserID), Slug: r.Slug, DisplayName: r.DisplayName, SourceType: r.SourceType, ExtractorModule: r.Extractor,
			CredentialsRef: r.Credentials, Active: r.Active, ConfigJSON: r.Config, ReliabilityWeight: r.Weight,
			OriginTemplateID: r.Origin, OriginTemplateVersion: r.OriginVersion, ExtractionInstructions: r.Instructions,
		}, c.Latest)
		if c.Raise == "SerializeToJsonError" {
			// The recorder could not print an infinite config number; the mapping itself accepts it.
			if err != nil {
				t.Errorf("source %d: %v", i, err)
			}
			continue
		}
		if (err != nil) != (c.Raise != "") {
			t.Errorf("source %d: error %v, want raise %q", i, err, c.Raise)
		}
		if err != nil {
			continue
		}
		if diff := testdata.SameProto(t, got, c.OK); diff != "" {
			t.Errorf("source %d:\n%s", i, diff)
		}
	}
	for i, c := range v.Templates {
		r := c.Row
		if r.CreatedAt.Time == nil {
			continue // both columns are NOT NULL
		}
		got, err := TemplateProto(&TemplateRow{
			TemplateID: r.ID, Name: r.Name, Description: orEmptyText(r.Description), Payload: r.Payload, Version: r.Version,
			RetiredAt: r.RetiredAt.Time, CreatedBy: r.CreatedBy, CreatedAt: *r.CreatedAt.Time, UpdatedAt: *r.UpdatedAt.Time,
		})
		if (err != nil) != (c.Raise != "") {
			t.Errorf("template %d: error %v, want raise %q", i, err, c.Raise)
		}
		if err != nil {
			continue
		}
		if diff := testdata.SameProto(t, got, c.OK); diff != "" {
			t.Errorf("template %d:\n%s", i, diff)
		}
	}
	for i, c := range v.Payloads {
		src := &ingestv1.SignalSource{}
		if err := protojson.Unmarshal(c.Source, src); err != nil {
			t.Fatal(err)
		}
		if (src.ReliabilityWeight != nil) != c.HasWeight || (src.ConfigJson != nil) != c.HasConfig {
			t.Fatalf("payload %d lost its presence", i)
		}
		config, err := requestConfig(src.GetConfigJson())
		if err != nil {
			t.Fatal(err)
		}
		if diff := testdata.SameJSON(t, payloadText(src, config, src.GetExtractionInstructions()), c.StoredJSON); diff != "" {
			t.Errorf("payload %d:\n%s", i, diff)
		}
	}
}

// A retired template has no latest version, which is never an available update.
func TestProtoOfARetiredTemplateOrigin(t *testing.T) {
	got, err := Proto(&Row{OriginTemplateID: ptr("t1"), OriginTemplateVersion: ptr(int32(2))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o := got.GetOrigin(); o.GetTemplateVersion() != 2 || o.GetLatestVersion() != 0 || o.GetUpdateAvailable() {
		t.Errorf("origin = %v", o)
	}
}

func mustStruct(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ptr[T any](v T) *T { return &v }

// Clients, the seeded templates and stored rows carry this text, so it is spelled out here.
func TestEveryMediatedTypeStoresTheNoopLabel(t *testing.T) {
	const label = "app.extractors.noop"
	mediated := 0
	for sourceType, fields := range requiredConfig {
		if !isMediated(sourceType) {
			continue
		}
		mediated++
		config := map[string]any{}
		for _, f := range fields {
			config[f] = "v"
			if strings.HasSuffix(f, "s") {
				config[f] = []any{"v"}
			}
		}
		src := &ingestv1.SignalSource{SourceType: sourceType, ExtractorModule: "mine", ConfigJson: mustStruct(t, config), ExtractionInstructions: "do"}
		ref := ""
		if credentialTypes[sourceType] {
			ref = "ingest.k"
		}
		w, invalid, err := Register(src, ref)
		if err != nil || invalid != "" || w.ExtractorModule != label {
			t.Errorf("%s: register stores %q (%q, %v)", sourceType, w.ExtractorModule, invalid, err)
		}
		stored := &Row{SourceType: sourceType, ExtractorModule: "", ConfigJSON: w.ConfigJSON, CredentialsRef: w.CredentialsRef, ExtractionInstructions: "do"}
		w, invalid, err = Update(stored, &ingestv1.ManageSignalSourceRequest{Source: &ingestv1.SignalSource{DisplayName: "N"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}}})
		if err != nil || invalid != "" || w.ExtractorModule != label {
			t.Errorf("%s: update stores %q (%q, %v)", sourceType, w.ExtractorModule, invalid, err)
		}
		stored.ExtractorModule = label
		if out, err := Proto(stored, nil); err != nil || out.GetExtractorModule() != label {
			t.Errorf("%s: a stored row reads back %q, %v", sourceType, out.GetExtractorModule(), err)
		}
	}
	if mediated != 5 {
		t.Errorf("%d mediated types, want 5", mediated)
	}
}

func TestRegister(t *testing.T) {
	mcp := mustStruct(t, map[string]any{"mcp_endpoint": "https://m", "mcp_tool": "t", "n": 3})
	w, invalid, err := Register(&ingestv1.SignalSource{Slug: "s", SourceType: "mcp_client", ExtractorModule: "x", ConfigJson: mcp}, "ingest.k")
	if err != nil || invalid != "" {
		t.Fatalf("Register = %q, %v", invalid, err)
	}
	if w.ReliabilityWeight != 1 || w.ExtractorModule != "x" || *w.CredentialsRef != "ingest.k" || *w.ConfigJSON != `{"mcp_endpoint": "https://m", "mcp_tool": "t", "n": 3.0}` {
		t.Errorf("write = %+v config %s", w, *w.ConfigJSON)
	}
	if _, invalid, _ = Register(&ingestv1.SignalSource{SourceType: "mcp_client", ConfigJson: mcp}, ""); invalid != "mcp_client source requires credentials_ref" {
		t.Errorf("invalid = %q", invalid)
	}
	website := mustStruct(t, map[string]any{"url": "u", "scrape_selector": "s"})
	w, invalid, _ = Register(&ingestv1.SignalSource{SourceType: "mediated_simple_website", ExtractorModule: "mine", ConfigJson: website, ExtractionInstructions: " do ", ReliabilityWeight: ptr(0.0)}, "")
	if invalid != "" || w.ExtractorModule != mediatedExtractor || w.ReliabilityWeight != 0 || w.ExtractionInstructions != " do " {
		t.Errorf("mediated write = %+v, %q", w, invalid)
	}
	if _, invalid, _ = Register(&ingestv1.SignalSource{SourceType: "derived", ReliabilityWeight: ptr(2.0)}, ""); invalid != "reliability_weight must be between 0.0 and 1.0" {
		t.Errorf("invalid = %q", invalid)
	}
	if w, invalid, _ = Register(&ingestv1.SignalSource{SourceType: "derived", ConfigJson: &structpb.Struct{}}, ""); invalid != "" || w.ConfigJSON != nil {
		t.Errorf("an empty config must be stored as NULL: %+v, %q", w, invalid)
	}
	if _, invalid, err = Register(nil, ""); err != nil || invalid != "unsupported source_type ''" {
		t.Errorf("no source: %q, %v", invalid, err)
	}
	if _, _, err = Register(&ingestv1.SignalSource{ConfigJson: mustStruct(t, map[string]any{"x": math.NaN()})}, ""); err == nil {
		t.Error("a NaN in config_json must be an error")
	}
}

func TestUpdateMergesByMask(t *testing.T) {
	stored := &Row{
		Slug: "s", DisplayName: "Old", SourceType: "simple_website", ExtractorModule: "old", CredentialsRef: ptr("ingest.k"),
		ConfigJSON: ptr(`{"url": "u", "scrape_selector": "x", "n": 1}`), ReliabilityWeight: 0.25,
	}
	update := func(stored *Row, src *ingestv1.SignalSource, cred string, paths ...string) (Write, string) {
		req := &ingestv1.ManageSignalSourceRequest{Source: src, CredentialsRef: cred}
		if paths != nil {
			req.UpdateMask = &fieldmaskpb.FieldMask{Paths: paths}
		}
		w, invalid, err := Update(stored, req)
		if err != nil {
			t.Fatal(err)
		}
		return w, invalid
	}
	w, invalid := update(stored, &ingestv1.SignalSource{Slug: "s", DisplayName: "New", SourceType: "ignored"}, "", "display_name")
	if invalid != "" || w.DisplayName != "New" || w.SourceType != "simple_website" || w.ExtractorModule != "old" || *w.CredentialsRef != "ingest.k" ||
		w.ReliabilityWeight != 0.25 || *w.ConfigJSON != `{"url": "u", "scrape_selector": "x", "n": 1}` {
		t.Errorf("masked update = %+v, %q", w, invalid)
	}
	if w, invalid = update(stored, &ingestv1.SignalSource{Slug: "s"}, "", "credentials_ref"); invalid != "" || w.CredentialsRef != nil {
		t.Errorf("masking credentials_ref with an empty value must clear it: %+v, %q", w, invalid)
	}
	if w, invalid = update(stored, &ingestv1.SignalSource{Slug: "s"}, ""); invalid != "unsupported source_type ''" {
		t.Errorf("no mask replaces every field: %+v, %q", w, invalid)
	}
	req := &ingestv1.ManageSignalSourceRequest{Source: &ingestv1.SignalSource{Slug: "s", DisplayName: "X"}, UpdateMask: &fieldmaskpb.FieldMask{}}
	if w, invalid, err := Update(stored, req); err != nil || invalid != "" || w.DisplayName != "Old" {
		t.Errorf("an empty mask changes nothing: %+v, %q, %v", w, invalid, err)
	}
	if w, _ = update(stored, &ingestv1.SignalSource{Slug: "s"}, "", "reliability_weight"); w.ReliabilityWeight != 0.25 {
		t.Errorf("a masked but absent weight must keep the stored one: %v", w.ReliabilityWeight)
	}

	for want, paths := range map[string][]string{
		"cannot update column-authoritative field(s) ['active'] via update_mask; use reactivate/deactivate for `active`":         {"active"},
		"cannot update column-authoritative field(s) ['active', 'slug'] via update_mask; use reactivate/deactivate for `active`": {"slug", "zzz", "active", "slug"},
		"unknown update_mask path(s): ['a', 'zzz']": {"zzz", "display_name", "a", "zzz"},
	} {
		if _, invalid = update(stored, nil, "", paths...); invalid != want {
			t.Errorf("mask %v: %q, want %q", paths, invalid, want)
		}
	}

	// Stored instructions are re-required only when the source becomes mediated.
	mediated := &Row{SourceType: "mediated_simple_website", ConfigJSON: stored.ConfigJSON}
	if _, invalid = update(mediated, &ingestv1.SignalSource{DisplayName: "N"}, "", "display_name"); invalid != "" {
		t.Errorf("a legacy mediated row without instructions must stay editable: %q", invalid)
	}
	const missing = "mediated_simple_website source requires non-empty extraction_instructions"
	if _, invalid = update(stored, &ingestv1.SignalSource{SourceType: "mediated_simple_website"}, "", "source_type"); invalid != missing {
		t.Errorf("turning mediated: %q", invalid)
	}
	if _, invalid = update(mediated, &ingestv1.SignalSource{ExtractionInstructions: " "}, "", "extraction_instructions"); invalid != missing {
		t.Errorf("clearing instructions: %q", invalid)
	}
	bad := &Row{SourceType: "derived", ConfigJSON: ptr("[1]")}
	if _, _, err := Update(bad, &ingestv1.ManageSignalSourceRequest{UpdateMask: &fieldmaskpb.FieldMask{}}); err == nil {
		t.Error("a stored config that is not an object must be an error")
	}
}

func TestTemplatePayloadValidation(t *testing.T) {
	website := mustStruct(t, map[string]any{"url": "u", "scrape_selector": "s"})
	for want, src := range map[string]*ingestv1.SignalSource{
		"unsupported source_type ''": nil,
		"mediated_simple_website source requires non-empty extraction_instructions": {SourceType: "mediated_simple_website", ConfigJson: website, ExtractionInstructions: "\t"},
		"reliability_weight must be between 0.0 and 1.0":                            {SourceType: "derived", ReliabilityWeight: ptr(-1.0)},
	} {
		if _, invalid, err := TemplatePayload(src); invalid != want || err != nil {
			t.Errorf("TemplatePayload = %q, %v; want %q", invalid, err, want)
		}
	}
	payload, invalid, err := TemplatePayload(&ingestv1.SignalSource{SourceType: "derived", HasCredentials: true, UserId: "u", ExtractionInstructions: " "})
	if payload != `{"source_type": "derived"}` || invalid != "" || err != nil {
		t.Errorf("payload = %s, %q, %v", payload, invalid, err)
	}
}
