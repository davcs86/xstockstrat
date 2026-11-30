-- Migration: 062_analysis_data_stage_keys.down.sql
-- Service: xstockstrat-config, feature symbol-data-stage. A row an operator has changed is never deleted; the outer parentheses are load-bearing.

UPDATE config.config_values
SET default_value = 'vendor',
    description = CASE WHEN description = 'Live-read serving source for the latest-fundamentals snapshot RPCs (feature 211): "edgar" derives the snapshot from the latest as-reported SEC filing + a live price; "vendor" is the FMP/Finnhub path. The code default and the seeded default are edgar (feature 368). A migration never changes a stored value, so an environment whose stored value is vendor keeps serving vendor until an operator sets edgar. Unrecognized value → WARN + fail-safe to edgar.'
      THEN 'Live-read serving source for the latest-fundamentals snapshot RPCs (feature 211): "edgar" derives the snapshot from the latest as-reported SEC filing + a live price; "vendor" is the FMP/Finnhub path. Seeded vendor (no serving change at deploy); the live-flip to edgar is the rollout. Unrecognized value → WARN + fail-safe to vendor.'
      ELSE description END
WHERE namespace = 'marketdata'
  AND key = 'fundamentals.snapshot_source'
  AND default_value = 'edgar';

DELETE FROM config.config_values
WHERE namespace = 'analysis'
  AND environment IN ('staging', 'production')
  AND user_id IS NULL
  AND updated_by = 'system:config-migration-feature-symbol-data-stage'
  AND ((key = 'pipeline.data_stage_enabled' AND value_data = 'true')
    OR (key = 'pipeline.data_stage_delay_minutes' AND value_data = '30'));
