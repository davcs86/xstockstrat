-- Migration: 064_marketdata_warm_ttl.down.sql
-- Service: xstockstrat-config, feature marketdata-warm-set-ttl-prune. A row an operator has changed is never deleted.

DELETE FROM config.config_values
WHERE namespace = 'marketdata'
  AND key = 'stream.warm_ttl_ms'
  AND environment IN ('staging', 'production')
  AND user_id IS NULL
  AND updated_by = 'system:config-migration-feature-marketdata-warm-set-ttl-prune'
  AND value_data = '86400000';
