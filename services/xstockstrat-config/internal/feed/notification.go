package feed

import (
	"encoding/json"

	"github.com/xstockstrat/config/internal/value"
)

// decodeNotification reads a config_changed payload; writers outside this service send only a
// namespace and maybe an environment. It decodes into a map because member names are case-sensitive.
func decodeNotification(payload string) (namespace, environment string, ok bool) {
	var members map[string]any
	if json.Unmarshal([]byte(payload), &members) != nil {
		return "", "", false
	}
	if namespace, _ = members["namespace"].(string); namespace == "" {
		return "", "", false
	}
	if members["environment"] == nil {
		return namespace, value.Staging, true
	}
	// Anything but a string names no scope that has rows or subscribers.
	environment, _ = members["environment"].(string)
	return namespace, environment, true
}
