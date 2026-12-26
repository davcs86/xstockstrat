-- Migration: 067_trading_reconciliation_unreachable_ticks.down.sql
-- Service: xstockstrat-config, feature 390. A row an operator has changed is never deleted.
-- Restores the two rows of 041. Operator edits and per-user rows are not restored.
DELETE FROM config.config_values
WHERE namespace = 'trading'
  AND key = 'reconciliation.unreachable_ticks'
  AND environment IN ('staging', 'production')
  AND user_id IS NULL
  AND updated_by = 'system:config-migration-feature-390'
  AND value_data = '10';

INSERT INTO config.config_values
  (namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)
VALUES
  ('trading', 'reconciliation.systemic_threshold_pct', 'float', '0.5',
   'Share of accounts erroring/unprotected in one tick that escalates to `platform.trading_state=REDUCE_ONLY`.',
   '0.5', 'xstockstrat-trading', 'system:config-migration-041', 'staging', NULL),
  ('trading', 'reconciliation.systemic_threshold_pct', 'float', '0.5',
   'Share of accounts erroring/unprotected in one tick that escalates to `platform.trading_state=REDUCE_ONLY`.',
   '0.5', 'xstockstrat-trading', 'system:config-migration-041', 'production', NULL)
ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;
