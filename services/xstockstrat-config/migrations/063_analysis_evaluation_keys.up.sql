-- Migration: 063_analysis_evaluation_keys.up.sql
-- Service: xstockstrat-config, feature strategy-eval-projection. Stored keys are namespace-relative (045 CHECK).

INSERT INTO config.config_values
  (namespace, key, value_type, value_data, description, default_value, consuming_service, updated_by, environment, user_id)
VALUES
  ('analysis', 'pipeline.evaluation_enabled', 'bool', 'true',
   'Kill switch of strategy evaluation on the pipeline job graph (feature 369). When false no evaluation run, job, result row, outbox row, closing row or parity report is created; jobs already created run to completion. A missing row reads true. Read fresh at each use.',
   'true', 'xstockstrat-analysis', 'system:config-migration-feature-strategy-eval-projection', 'staging', NULL),
  ('analysis', 'pipeline.evaluation_enabled', 'bool', 'true',
   'Kill switch of strategy evaluation on the pipeline job graph (feature 369). When false no evaluation run, job, result row, outbox row, closing row or parity report is created; jobs already created run to completion. A missing row reads true. Read fresh at each use.',
   'true', 'xstockstrat-analysis', 'system:config-migration-feature-strategy-eval-projection', 'production', NULL),
  ('analysis', 'projection.read_source', 'string', 'legacy',
   'Source of EvaluateReadiness and GetWatchlistReadiness (feature 369): legacy or projection; any other value reads legacy. ListOpportunities never reads it. Differences from legacy under projection: fundamentals and sector-override strategies use point-in-time inputs; a formula the owner may not read gives a formula_unreadable row; intraday reads serve the last final bar, not the forming bar; a strategy edited after its bar is served its last evaluated row until the next bar.',
   'legacy', 'xstockstrat-analysis', 'system:config-migration-feature-strategy-eval-projection', 'staging', NULL),
  ('analysis', 'projection.read_source', 'string', 'legacy',
   'Source of EvaluateReadiness and GetWatchlistReadiness (feature 369): legacy or projection; any other value reads legacy. ListOpportunities never reads it. Differences from legacy under projection: fundamentals and sector-override strategies use point-in-time inputs; a formula the owner may not read gives a formula_unreadable row; intraday reads serve the last final bar, not the forming bar; a strategy edited after its bar is served its last evaluated row until the next bar.',
   'legacy', 'xstockstrat-analysis', 'system:config-migration-feature-strategy-eval-projection', 'production', NULL)
ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING;
