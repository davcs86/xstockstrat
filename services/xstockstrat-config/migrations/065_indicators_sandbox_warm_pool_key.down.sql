-- Migration: 065_indicators_sandbox_warm_pool_key.down.sql
-- Service: xstockstrat-config, feature indicators-warm-sandbox-pool. A row an operator has changed is never deleted.

DELETE FROM config.config_values
WHERE namespace = 'indicators'
  AND key = 'sandbox.warm_pool_enabled'
  AND environment IN ('staging', 'production')
  AND user_id IS NULL
  AND updated_by = 'system:config-migration-feature-indicators-warm-sandbox-pool'
  AND value_data = 'false';
