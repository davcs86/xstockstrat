-- Migration: 062_analysis_data_stage_keys.up.sql
-- Service: xstockstrat-config, feature symbol-data-stage. Stored keys are namespace-relative (045 CHECK).
-- Statement 2 changes only default_value and the guarded description: no stored value changes, so no notify.

INSERT INTO config.config_values
  (namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)
VALUES
  ('analysis', 'pipeline.data_stage_enabled', 'bool', 'true',
   'Kill switch of the daily data stage (feature 368): when false no run, pass or job is created; jobs already created run to completion. Read fresh at each use.',
   'true', 'xstockstrat-analysis', 'system:config-migration-feature-symbol-data-stage', 'staging', NULL),
  ('analysis', 'pipeline.data_stage_enabled', 'bool', 'true',
   'Kill switch of the daily data stage (feature 368): when false no run, pass or job is created; jobs already created run to completion. Read fresh at each use.',
   'true', 'xstockstrat-analysis', 'system:config-migration-feature-symbol-data-stage', 'production', NULL),
  ('analysis', 'pipeline.data_stage_delay_minutes', 'int', '30',
   'Daily data stage (feature 368): minutes after the 16:00 New York close before the run of a session starts; read once per run and frozen on the run row. Bounds [5,360]. A value of 0 or less reads as 30.',
   '30', 'xstockstrat-analysis', 'system:config-migration-feature-symbol-data-stage', 'staging', NULL),
  ('analysis', 'pipeline.data_stage_delay_minutes', 'int', '30',
   'Daily data stage (feature 368): minutes after the 16:00 New York close before the run of a session starts; read once per run and frozen on the run row. Bounds [5,360]. A value of 0 or less reads as 30.',
   '30', 'xstockstrat-analysis', 'system:config-migration-feature-symbol-data-stage', 'production', NULL)
ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;

WITH u AS (
  UPDATE config.config_values
  SET default_value = 'edgar',
      description = CASE WHEN description = 'Live-read serving source for the latest-fundamentals snapshot RPCs (feature 211): "edgar" derives the snapshot from the latest as-reported SEC filing + a live price; "vendor" is the FMP/Finnhub path. Seeded vendor (no serving change at deploy); the live-flip to edgar is the rollout. Unrecognized value → WARN + fail-safe to vendor.'
        THEN 'Live-read serving source for the latest-fundamentals snapshot RPCs (feature 211): "edgar" derives the snapshot from the latest as-reported SEC filing + a live price; "vendor" is the FMP/Finnhub path. The code default and the seeded default are edgar (feature 368). A migration never changes a stored value, so an environment whose stored value is vendor keeps serving vendor until an operator sets edgar. Unrecognized value → WARN + fail-safe to edgar.'
        ELSE description END
  WHERE namespace = 'marketdata'
    AND key = 'fundamentals.snapshot_source'
    AND default_value = 'vendor'
  RETURNING namespace, key, environment, user_id
)
INSERT INTO config.config_audit
  (namespace, key, old_value, new_value, changed_by, reason, environment, user_id, caller_identity)
SELECT u.namespace, u.key, 'vendor', 'edgar', 'system:config-migration-feature-symbol-data-stage',
       'metadata: default_value and description', u.environment, u.user_id, NULL
FROM u;
