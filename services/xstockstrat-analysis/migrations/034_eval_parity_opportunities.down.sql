-- Migration: 034_eval_parity_opportunities.down.sql
-- Service: xstockstrat-analysis, feature eval-parity-opportunities.

DROP TABLE IF EXISTS analysis.evaluation_legacy_parity;
ALTER TABLE analysis.data_stage_users DROP COLUMN IF EXISTS signals_truncated;
DROP TABLE IF EXISTS analysis.data_stage_bindings;
DROP TABLE IF EXISTS analysis.data_stage_signals;
