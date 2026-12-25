package sources

import (
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// TemplateRow is an ingest.source_templates row.
type TemplateRow struct {
	TemplateID  string
	Name        string
	Description string
	Payload     string
	Version     int32
	RetiredAt   *time.Time
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// TemplateProto maps a row to its message; a payload field this version does not know is ignored.
func TemplateProto(row *TemplateRow) (*ingestv1.SourceTemplate, error) {
	payload := &ingestv1.SignalSource{}
	if row.Payload != "null" {
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal([]byte(row.Payload), payload); err != nil {
			return nil, err
		}
	}
	return &ingestv1.SourceTemplate{
		Meta: &commonv1.TemplateMeta{
			TemplateId:  row.TemplateID,
			Kind:        commonv1.TemplateKind_TEMPLATE_KIND_SIGNAL_SOURCE,
			Name:        row.Name,
			Description: row.Description,
			Version:     row.Version,
			Retired:     row.RetiredAt != nil,
			ReadOnly:    row.CreatedBy == SystemOwner,
			CreatedAt:   timestamppb.New(row.CreatedAt),
			UpdatedAt:   timestamppb.New(row.UpdatedAt),
		},
		Payload: payload,
	}, nil
}

// TemplatePayload validates a template's source and returns the JSON to store. Only the authorable
// fields are kept: owner, credentials, health and origin belong to an instance, so a template never
// carries a credential.
func TemplatePayload(src *ingestv1.SignalSource) (payload, invalid string, err error) {
	src = orEmpty(src)
	config, err := requestConfig(src.GetConfigJson())
	if err != nil {
		return "", "", err
	}
	instructions := normalizeInstructions(src.GetExtractionInstructions())
	for _, msg := range []string{
		validateConfig(src.GetSourceType(), config),
		validateInstructions(src.GetSourceType(), instructions, true),
		validateWeight(src),
	} {
		if msg != "" {
			return "", msg, nil
		}
	}
	return payloadText(src, config, instructions), "", nil
}

func payloadText(src *ingestv1.SignalSource, config *pycompat.Object, instructions string) string {
	out := pycompat.NewObject()
	for _, f := range []struct{ key, value string }{
		{"slug", src.GetSlug()},
		{"display_name", src.GetDisplayName()},
		{"source_type", src.GetSourceType()},
		{"extractor_module", src.GetExtractorModule()},
		{"extraction_instructions", instructions},
	} {
		if f.value != "" {
			out.Set(f.key, f.value)
		}
	}
	if src.ConfigJson != nil {
		if config == nil {
			config = pycompat.NewObject()
		}
		out.Set("config_json", config)
	}
	if src.ReliabilityWeight != nil {
		out.Set("reliability_weight", *src.ReliabilityWeight)
	}
	return pycompat.EncodeJSON(out)
}
