-- Migration: 065_indicators_sandbox_warm_pool_key.up.sql
-- Service: xstockstrat-config, feature indicators-warm-sandbox-pool. Stored keys are namespace-relative (045 CHECK).

INSERT INTO config.config_values
  (namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)
VALUES
  ('indicators', 'sandbox.warm_pool_enabled', 'bool', 'false',
   'Kill switch of the sandbox warm pool (feature 386). When true, at most one single-use sandbox child is pre-started (numpy and pandas imported, UID dropped) and handed the next formula; when false or when the row is missing every ExecuteFormula takes the cold path. Read fresh before each pre-start and hand-off; turning it off retires ready and pre-starting children without a restart.',
   'false', 'xstockstrat-indicators', 'system:config-migration-feature-indicators-warm-sandbox-pool', 'staging', NULL),
  ('indicators', 'sandbox.warm_pool_enabled', 'bool', 'false',
   'Kill switch of the sandbox warm pool (feature 386). When true, at most one single-use sandbox child is pre-started (numpy and pandas imported, UID dropped) and handed the next formula; when false or when the row is missing every ExecuteFormula takes the cold path. Read fresh before each pre-start and hand-off; turning it off retires ready and pre-starting children without a restart.',
   'false', 'xstockstrat-indicators', 'system:config-migration-feature-indicators-warm-sandbox-pool', 'production', NULL)
ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;
