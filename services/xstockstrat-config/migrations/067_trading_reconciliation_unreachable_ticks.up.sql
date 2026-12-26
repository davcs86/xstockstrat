-- Migration: 067_trading_reconciliation_unreachable_ticks.up.sql
-- Service: xstockstrat-config, feature 390. Stored keys are namespace-relative (045 CHECK).
-- A failed broker read now blocks only its own account, so nothing reads the platform-wide
-- threshold. The delete covers every environment and user_id.
DELETE FROM config.config_values
WHERE namespace = 'trading'
  AND key = 'reconciliation.systemic_threshold_pct';

INSERT INTO config.config_values
  (namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)
VALUES
  ('trading', 'reconciliation.unreachable_ticks', 'int', '10',
   'Consecutive reconciliation ticks with a failed broker read before new and replaced orders on that account are refused. A rejected credential or a rate-limit refusal is not counted. The effective value is max(value, 1 + reconciliation.grace_ticks). Read live on every tick.',
   '10', 'xstockstrat-trading', 'system:config-migration-feature-390', 'staging', NULL),
  ('trading', 'reconciliation.unreachable_ticks', 'int', '10',
   'Consecutive reconciliation ticks with a failed broker read before new and replaced orders on that account are refused. A rejected credential or a rate-limit refusal is not counted. The effective value is max(value, 1 + reconciliation.grace_ticks). Read live on every tick.',
   '10', 'xstockstrat-trading', 'system:config-migration-feature-390', 'production', NULL)
ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;
