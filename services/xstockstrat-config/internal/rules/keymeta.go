package rules

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/value"
)

// KeyRow is the row ListKeys resolved for a key; NULL text columns are "".
type KeyRow struct {
	Key              string
	Description      string
	DefaultValue     string
	Data             string
	Secret           bool
	ConsumingService string
	Environment      string
	UpdatedAt        time.Time
}

// KeyMeta describes a key; a secret's data is redacted here whatever the row holds.
func KeyMeta(namespace string, row KeyRow) *configv1.ConfigKeyMeta {
	current := row.Data
	if row.Secret {
		current = value.Redacted
	}
	meta := &configv1.ConfigKeyMeta{
		Key:              row.Key,
		Description:      row.Description,
		DefaultValue:     row.DefaultValue,
		CurrentValue:     current,
		UpdatedAt:        Timestamp(row.UpdatedAt),
		IsSecret:         row.Secret,
		ConsumingService: row.ConsumingService,
		Environment:      value.EnvironmentEnum(row.Environment),
		TradingMode:      value.TradingModeUnset, //nolint:staticcheck // deprecated, still on the wire
	}
	if bounds, ok := BoundsFor(namespace, row.Key); ok {
		meta.Validation = &configv1.ValidationRule{
			ValueType: configv1.ValueType_VALUE_TYPE_FLOAT_SCALAR,
			MinValue:  float32(bounds.Min),
			MaxValue:  float32(bounds.Max),
		}
	}
	return meta
}

// Timestamp floors t to the millisecond, the precision every timestamp of this service has.
func Timestamp(t time.Time) *timestamppb.Timestamp {
	return timestamppb.New(time.UnixMilli(t.UnixMilli()))
}
