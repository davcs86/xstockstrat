-- Migration: 066_trading_account_mode_keys.up.sql
-- Service: xstockstrat-config, feature 390. Stored keys are namespace-relative (045 CHECK).
-- Retires trading.broker.paper: paper or live is a property of each broker account, so nothing reads
-- the key. Covers every environment and user_id.
DELETE FROM config.config_values
WHERE namespace = 'trading'
  AND key = 'broker.paper';
