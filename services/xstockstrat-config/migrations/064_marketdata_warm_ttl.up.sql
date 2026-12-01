-- Migration: 064_marketdata_warm_ttl.up.sql
-- Service: xstockstrat-config, feature marketdata-warm-set-ttl-prune. Stored keys are namespace-relative (045 CHECK).

INSERT INTO config.config_values
  (namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)
VALUES
  ('marketdata', 'stream.warm_ttl_ms', 'int', '86400000',
   'Marketdata warm set: a warm symbol that no request has marked within this many milliseconds is dropped from the warm set, so the quote poller, bar ingester and classification refresh stop working on it. Read live on each prune pass. A value of 0 or less disables pruning. SetConfig bounds it to 0 through 604800000. A pruned symbol is re-warmed by its next read at the cost of one cold quote fetch.',
   '86400000', 'xstockstrat-marketdata', 'system:config-migration-feature-marketdata-warm-set-ttl-prune', 'staging', NULL),
  ('marketdata', 'stream.warm_ttl_ms', 'int', '86400000',
   'Marketdata warm set: a warm symbol that no request has marked within this many milliseconds is dropped from the warm set, so the quote poller, bar ingester and classification refresh stop working on it. Read live on each prune pass. A value of 0 or less disables pruning. SetConfig bounds it to 0 through 604800000. A pruned symbol is re-warmed by its next read at the cost of one cold quote fetch.',
   '86400000', 'xstockstrat-marketdata', 'system:config-migration-feature-marketdata-warm-set-ttl-prune', 'production', NULL)
ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;
