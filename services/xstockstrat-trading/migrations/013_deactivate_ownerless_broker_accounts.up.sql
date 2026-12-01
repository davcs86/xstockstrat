-- Migration: 013_deactivate_ownerless_broker_accounts.up.sql
-- Service: xstockstrat-trading — feature 379: deactivate, never re-own, pre-feature-312 owner-less rows (no caller was recorded).
UPDATE trading.broker_accounts
SET is_active = FALSE, updated_at = NOW()
WHERE user_id = '' AND is_active;
