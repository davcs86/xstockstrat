// Package testdata holds the config service's canonical fixtures (Constitution C-13).
package testdata

import (
	"time"

	"github.com/xstockstrat/config/internal/value"
)

// Namespace is the free namespace of the acceptance scenarios.
const Namespace = "acme"

// MasterKey is the one hex key .gitleaks.toml allow-lists.
const MasterKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

// Row is a global staging row of Namespace.
func Row(key, valueType, data string, overrides ...func(*value.Row)) value.Row {
	row := value.Row{
		Namespace:   Namespace,
		Key:         key,
		ValueType:   valueType,
		Data:        data,
		Environment: value.Staging,
		UpdatedAt:   time.UnixMilli(1767323045678).UTC(), // 2026-01-02T03:04:05.678Z
	}
	for _, override := range overrides {
		override(&row)
	}
	return row
}

// Secret marks a row secret; Data stays as given, so a test can prove it never leaves.
func Secret(row *value.Row) { row.Secret = true }

// LimitRows are the rows of AC-1 and AC-4.
func LimitRows() []value.Row {
	return []value.Row{Row("limits.max", "int", "5"), Row("feature.on", "bool", "true")}
}

// ZeroRows are the rows of AC-2.
func ZeroRows() []value.Row {
	return []value.Row{
		Row("z.int", "int", "0"), Row("z.float", "float", "0.0"), Row("z.str", "string", ""),
		Row("p.int", "int", "5.9"), Row("j.doc", "json", `{"a":1}`), Row("b.yes", "bool", "TRUE"),
	}
}
