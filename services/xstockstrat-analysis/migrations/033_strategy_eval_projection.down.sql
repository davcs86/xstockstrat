-- Migration: 033_strategy_eval_projection.down.sql
-- Service: xstockstrat-analysis, feature strategy-eval-projection.

DROP TABLE IF EXISTS analysis.evaluation_parity;
DROP TABLE IF EXISTS analysis.strategy_eval_outbox;
DROP TABLE IF EXISTS analysis.strategy_eval_results;
DROP TABLE IF EXISTS analysis.evaluation_symbols;
DROP TABLE IF EXISTS analysis.evaluation_runs;
