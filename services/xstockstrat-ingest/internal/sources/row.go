// Package sources holds the rules of signal sources and source templates.
package sources

import (
	"errors"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// SystemOwner holds the platform's own sources and templates.
const SystemOwner = "system"

// mediatedExtractor is stored for every mediated source whatever the caller sends. It is a label that
// clients display, not a module that exists.
const mediatedExtractor = "app.extractors.noop"

// Row is an ingest.signal_sources row.
type Row struct {
	UserID                 string
	Slug                   string
	DisplayName            string
	SourceType             string
	ExtractorModule        string
	CredentialsRef         *string
	Active                 bool
	ConfigJSON             *string
	LastSeenAt             *time.Time
	LastError              *string
	SignalsFed             int64
	ReliabilityWeight      float64
	OriginTemplateID       *string
	OriginTemplateVersion  *int32
	ExtractionInstructions string
}

// Config decodes a stored config_json; NULL and JSON null are nil.
func Config(stored *string) (*pycompat.Object, error) {
	if stored == nil {
		return nil, nil
	}
	v, err := pycompat.DecodeJSON(*stored)
	if err != nil || v == nil {
		return nil, err
	}
	o, ok := v.(*pycompat.Object)
	if !ok {
		return nil, errors.New("config_json is not an object")
	}
	return o, nil
}

// Proto maps a row to its message. latest holds the current version of each active template; a missing
// one is retired, which is never an update. Health is filled by WithHealth.
func Proto(row *Row, latest map[string]int32) (*ingestv1.SignalSource, error) {
	stored, err := Config(row.ConfigJSON)
	if err != nil {
		return nil, err
	}
	config, err := pycompat.ToStruct(stored)
	if err != nil {
		return nil, err
	}
	out := &ingestv1.SignalSource{
		UserId:                 row.UserID,
		Slug:                   row.Slug,
		DisplayName:            row.DisplayName,
		SourceType:             row.SourceType,
		ExtractorModule:        row.ExtractorModule,
		Active:                 row.Active,
		HasCredentials:         row.CredentialsRef != nil,
		ConfigJson:             config,
		ReliabilityWeight:      &row.ReliabilityWeight,
		ExtractionInstructions: row.ExtractionInstructions,
	}
	if row.OriginTemplateID != nil && *row.OriginTemplateID != "" {
		id, version := *row.OriginTemplateID, int32(0)
		if row.OriginTemplateVersion != nil {
			version = *row.OriginTemplateVersion
		}
		out.Origin = &commonv1.TemplateOrigin{
			TemplateId:      id,
			TemplateVersion: version,
			LatestVersion:   latest[id],
			UpdateAvailable: latest[id] > version,
		}
	}
	return out, nil
}

// WithHealth adds the fields only ListSignalSources returns.
func WithHealth(out *ingestv1.SignalSource, row *Row, now time.Time) {
	if row.LastError != nil {
		out.LastError = *row.LastError
	}
	out.Health = health(row.LastSeenAt, out.LastError, now)
	out.SignalsFed = row.SignalsFed
	if row.LastSeenAt != nil {
		out.LastSeenAt = timestamppb.New(*row.LastSeenAt)
	}
}

const (
	liveWithin  = 24 * time.Hour
	staleWithin = 7 * 24 * time.Hour
)

// health: a feed inside the live window outweighs an error; a source that never fed and never failed
// is unspecified.
func health(lastSeen *time.Time, lastError string, now time.Time) ingestv1.SourceHealthStatus {
	const (
		live  = ingestv1.SourceHealthStatus_SOURCE_HEALTH_STATUS_LIVE
		stale = ingestv1.SourceHealthStatus_SOURCE_HEALTH_STATUS_STALE
		down  = ingestv1.SourceHealthStatus_SOURCE_HEALTH_STATUS_DOWN
	)
	if lastSeen == nil {
		if lastError != "" {
			return down
		}
		return ingestv1.SourceHealthStatus_SOURCE_HEALTH_STATUS_UNSPECIFIED
	}
	switch age := now.Sub(*lastSeen); {
	case age < liveWithin:
		return live
	case age < staleWithin && lastError == "":
		return stale
	}
	return down
}

func isMediated(sourceType string) bool { return strings.HasPrefix(sourceType, "mediated_") }
