package service

import "time"

const (
	warmTTLKey             = "stream.warm_ttl_ms"
	defaultWarmTTLMs int64 = 86400000
)

// resolveWarmTTL reads the prune horizon live; <= 0 means pruning off, not "use the default".
func resolveWarmTTL(cfg intGetter) time.Duration {
	v := defaultWarmTTLMs
	if cfg != nil {
		v = cfg.GetInt(warmTTLKey, defaultWarmTTLMs)
	}
	if v <= 0 {
		return 0
	}
	return time.Duration(v) * time.Millisecond
}
