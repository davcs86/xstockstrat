package sources

import (
	"fmt"
	"unicode/utf8"

	"google.golang.org/grpc/codes"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

const maxInstructionChars = 16_000

// requiredConfig lists the config_json fields each source type needs, in reporting order. A type
// missing here is refused: the list is a superset of the table's source_type CHECK.
var requiredConfig = map[string][]string{
	"simple_email":                   {"sender_patterns", "subject_patterns"},
	"email_attachment":               {"sender_patterns", "subject_patterns", "attachment_mime_types"},
	"linked_email":                   {"sender_patterns", "subject_patterns", "url_patterns"},
	"mediated_simple_email":          {"sender_patterns", "subject_patterns"},
	"mediated_email_attachment":      {"sender_patterns", "subject_patterns", "attachment_mime_types"},
	"mediated_linked_email":          {"sender_patterns", "subject_patterns", "url_patterns"},
	"simple_website":                 {"url", "scrape_selector"},
	"authenticated_website":          {"url", "scrape_selector"},
	"mediated_simple_website":        {"url", "scrape_selector"},
	"mediated_authenticated_website": {"url", "scrape_selector"},
	"derived":                        {},
	"mcp_client":                     {"mcp_endpoint", "mcp_tool"},
}

var credentialTypes = map[string]bool{
	"authenticated_website":          true,
	"mediated_authenticated_website": true,
	"mcp_client":                     true,
}

// The validators return the INVALID_ARGUMENT detail, or "" when the value is accepted.

func validateConfig(sourceType string, config *pycompat.Object) string {
	fields, ok := requiredConfig[sourceType]
	if !ok {
		return "unsupported source_type " + pycompat.Repr(sourceType)
	}
	for _, f := range fields {
		if !pycompat.Truthy(config.Get(f)) {
			return fmt.Sprintf("%s requires non-empty %s in config_json", sourceType, f)
		}
	}
	return ""
}

// normalizeInstructions reads whitespace-only text as empty and keeps any other text verbatim.
func normalizeInstructions(text string) string {
	if pycompat.Strip(text) == "" {
		return ""
	}
	return text
}

func validateInstructions(sourceType, text string, require bool) string {
	switch mediated := isMediated(sourceType); {
	case utf8.RuneCountInString(text) > maxInstructionChars:
		return fmt.Sprintf("extraction_instructions must be at most %d characters", maxInstructionChars)
	case mediated && require && text == "":
		return sourceType + " source requires non-empty extraction_instructions"
	case !mediated && text != "":
		return "extraction_instructions is only allowed on mediated_* sources, not " + sourceType
	}
	return ""
}

func validateWeight(src *ingestv1.SignalSource) string {
	// Written so that NaN fails.
	if w := src.ReliabilityWeight; w != nil && !(*w >= 0 && *w <= 1) { //nolint:staticcheck // QF1001 would admit NaN
		return "reliability_weight must be between 0.0 and 1.0"
	}
	return ""
}

func validateWrite(sourceType string, config *pycompat.Object, credentialsRef *string, instructions string, requireInstructions bool) string {
	if msg := validateConfig(sourceType, config); msg != "" {
		return msg
	}
	if credentialTypes[sourceType] && credentialsRef == nil {
		return sourceType + " source requires credentials_ref"
	}
	return validateInstructions(sourceType, instructions, requireInstructions)
}

// RegisterConflict refuses a REGISTER of slug given everyone who holds it: a slug the system holds is
// reserved. The code is OK when there is no conflict.
func RegisterConflict(owner, slug string, holders []string) (codes.Code, string) {
	own, system, user := false, false, false
	for _, h := range holders {
		own = own || h == owner
		system = system || h == SystemOwner
		user = user || h != SystemOwner
	}
	if owner == SystemOwner && user {
		return codes.FailedPrecondition, fmt.Sprintf("slug '%s' is already held by a user", slug)
	}
	if own || system {
		return codes.AlreadyExists, fmt.Sprintf("source '%s' already exists", slug)
	}
	return codes.OK, ""
}
