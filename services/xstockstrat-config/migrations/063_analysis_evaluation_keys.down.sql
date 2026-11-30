-- Migration: 063_analysis_evaluation_keys.down.sql
-- Service: xstockstrat-config, feature strategy-eval-projection. A row an operator has changed is never deleted; the outer parentheses are load-bearing.

DELETE FROM config.config_values
WHERE namespace = 'analysis'
  AND environment IN ('staging', 'production')
  AND user_id IS NULL
  AND updated_by = 'system:config-migration-feature-strategy-eval-projection'
  AND ((key = 'pipeline.evaluation_enabled' AND value_data = 'true')
    OR (key = 'projection.read_source' AND value_data = 'legacy'));
