package sources

import (
	"slices"

	"google.golang.org/protobuf/types/known/structpb"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// Write holds the caller-controlled columns of a register or update.
type Write struct {
	Slug                   string
	DisplayName            string
	SourceType             string
	ExtractorModule        string
	CredentialsRef         *string
	ConfigJSON             *string
	ReliabilityWeight      float64
	ExtractionInstructions string
}

// Origin is the template version a source was instantiated from.
type Origin struct {
	TemplateID string
	Version    int32
}

// Operation prefers the enum; the deprecated string counts only when the enum is unset. An unknown
// operation is "".
func Operation(req *ingestv1.ManageSignalSourceRequest) string {
	switch req.GetOperationEnum() {
	case ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_REGISTER:
		return "register"
	case ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_UPDATE:
		return "update"
	case ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_REACTIVATE:
		return "reactivate"
	case ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_DEACTIVATE:
		return "deactivate"
	case ingestv1.SignalSourceOperation_SIGNAL_SOURCE_OPERATION_UNSPECIFIED:
		//nolint:staticcheck // the deprecated string is still accepted from older clients
		if op := req.GetOperation(); slices.Contains([]string{"register", "update", "reactivate", "deactivate"}, op) {
			return op
		}
	}
	return ""
}

// requestConfig reads a request's config_json; an empty struct counts as absent.
func requestConfig(s *structpb.Struct) (*pycompat.Object, error) {
	if len(s.GetFields()) == 0 {
		return nil, nil
	}
	return pycompat.FromStruct(s)
}

func configText(config *pycompat.Object) *string {
	if config == nil {
		return nil
	}
	text := pycompat.EncodeJSON(config)
	return &text
}

func orEmpty(src *ingestv1.SignalSource) *ingestv1.SignalSource {
	if src == nil {
		return &ingestv1.SignalSource{}
	}
	return src
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func extractorFor(sourceType, requested string) string {
	if isMediated(sourceType) {
		return mediatedExtractor
	}
	return requested
}

// Register builds the row of a new source. invalid is the INVALID_ARGUMENT detail; the caller reports
// it only after the slug conflict check.
func Register(src *ingestv1.SignalSource, credentialsRef string) (w Write, invalid string, err error) {
	src = orEmpty(src)
	config, err := requestConfig(src.GetConfigJson())
	if err != nil {
		return Write{}, "", err
	}
	w = Write{
		Slug:                   src.GetSlug(),
		DisplayName:            src.GetDisplayName(),
		SourceType:             src.GetSourceType(),
		ExtractorModule:        extractorFor(src.GetSourceType(), src.GetExtractorModule()),
		CredentialsRef:         nonEmpty(credentialsRef),
		ConfigJSON:             configText(config),
		ReliabilityWeight:      1,
		ExtractionInstructions: normalizeInstructions(src.GetExtractionInstructions()),
	}
	if src.ReliabilityWeight != nil {
		w.ReliabilityWeight = *src.ReliabilityWeight
	}
	invalid = validateWrite(w.SourceType, config, w.CredentialsRef, w.ExtractionInstructions, true)
	if invalid == "" {
		invalid = validateWeight(src)
	}
	return w, invalid, nil
}

var maskablePaths = []string{
	"display_name", "source_type", "extractor_module", "config_json", "credentials_ref",
	"reliability_weight", "extraction_instructions",
}

// The slug is the key and active changes only through reactivate and deactivate.
var columnAuthoritativePaths = []string{"active", "slug"}

func maskError(paths []string) string {
	var authoritative, unknown []string
	for _, p := range paths {
		if slices.Contains(columnAuthoritativePaths, p) {
			authoritative = append(authoritative, p)
		} else if !slices.Contains(maskablePaths, p) {
			unknown = append(unknown, p)
		}
	}
	if len(authoritative) > 0 {
		return "cannot update column-authoritative field(s) " + reprSet(authoritative) +
			" via update_mask; use reactivate/deactivate for `active`"
	}
	if len(unknown) > 0 {
		return "unknown update_mask path(s): " + reprSet(unknown)
	}
	return ""
}

func reprSet(paths []string) string {
	slices.Sort(paths)
	return pycompat.ReprList(slices.Compact(paths))
}

// Update merges a request onto the stored row (AIP-161): without a mask every field is replaced, with
// one only the listed fields are. credentials_ref is a virtual path; masking it with "" clears it.
func Update(stored *Row, req *ingestv1.ManageSignalSourceRequest) (w Write, invalid string, err error) {
	src := orEmpty(req.GetSource())
	if req.UpdateMask != nil {
		if msg := maskError(req.GetUpdateMask().GetPaths()); msg != "" {
			return Write{}, msg, nil
		}
	}
	use := func(path string) bool {
		return req.UpdateMask == nil || slices.Contains(req.GetUpdateMask().GetPaths(), path)
	}
	w = Write{
		Slug:                   src.GetSlug(),
		DisplayName:            stored.DisplayName,
		SourceType:             stored.SourceType,
		ExtractorModule:        stored.ExtractorModule,
		CredentialsRef:         stored.CredentialsRef,
		ReliabilityWeight:      stored.ReliabilityWeight,
		ExtractionInstructions: stored.ExtractionInstructions,
	}
	if use("display_name") {
		w.DisplayName = src.GetDisplayName()
	}
	if use("source_type") {
		w.SourceType = src.GetSourceType()
	}
	if use("extractor_module") {
		w.ExtractorModule = src.GetExtractorModule()
	}
	w.ExtractorModule = extractorFor(w.SourceType, w.ExtractorModule)
	var config *pycompat.Object
	if use("config_json") {
		config, err = requestConfig(src.GetConfigJson())
	} else {
		config, err = Config(stored.ConfigJSON)
	}
	if err != nil {
		return Write{}, "", err
	}
	w.ConfigJSON = configText(config)
	if use("credentials_ref") {
		w.CredentialsRef = nonEmpty(req.GetCredentialsRef())
	}
	// Stored instructions are only re-required when the update turns the source into a mediated one.
	require := isMediated(w.SourceType) && !isMediated(stored.SourceType)
	if use("extraction_instructions") {
		w.ExtractionInstructions = normalizeInstructions(src.GetExtractionInstructions())
		require = isMediated(w.SourceType)
	}
	if use("reliability_weight") && src.ReliabilityWeight != nil {
		w.ReliabilityWeight = *src.ReliabilityWeight
	}
	invalid = validateWrite(w.SourceType, config, w.CredentialsRef, w.ExtractionInstructions, require)
	if invalid == "" {
		invalid = validateWeight(src)
	}
	return w, invalid, nil
}
