// Package value turns config rows into the immutable snapshots every read edge serves.
package value

import (
	"time"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
)

// Redacted is what value_data holds for a secret row and what every read edge shows for one.
const Redacted = "[redacted]"

// The two environment strings the config_values CHECK constraint accepts.
const (
	Staging    = "staging"
	Production = "production"
)

// Row is one config_values row; Data is value_data.
type Row struct {
	Namespace   string
	Key         string
	ValueType   string
	Data        string
	Secret      bool
	Environment string
	UpdatedAt   time.Time
}

// Environment maps the request enum; everything but PRODUCTION is staging.
func Environment(e commonv1.Environment) string {
	if e == commonv1.Environment_ENVIRONMENT_PRODUCTION {
		return Production
	}
	return Staging
}

// EnvironmentEnum is what a response carries for an environment string.
func EnvironmentEnum(environment string) commonv1.Environment {
	if environment == Production {
		return commonv1.Environment_ENVIRONMENT_PRODUCTION
	}
	return commonv1.Environment_ENVIRONMENT_STAGING
}

// TradingModeUnset is the -1 the service has always sent for the deprecated trading_mode fields.
const TradingModeUnset = commonv1.TradingMode(-1)

// UpdatedAtText is Date.toISOString: UTC, floored to the millisecond.
func UpdatedAtText(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
