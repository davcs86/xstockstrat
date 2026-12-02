-- Migration: 034_eval_parity_opportunities.up.sql
-- Service: xstockstrat-analysis, feature eval-parity-opportunities. Plain tables, no foreign key.

CREATE TABLE IF NOT EXISTS analysis.data_stage_signals (
  session_date date NOT NULL, user_id text NOT NULL, symbol text NOT NULL,
  best_conviction double precision NOT NULL, best_direction text NOT NULL, best_headline text NOT NULL,
  fundsignal boolean NOT NULL,
  PRIMARY KEY (session_date, user_id, symbol));
CREATE TABLE IF NOT EXISTS analysis.data_stage_bindings (
  session_date date NOT NULL, user_id text NOT NULL, symbol text NOT NULL, strategy_id text NOT NULL,
  PRIMARY KEY (session_date, user_id, symbol, strategy_id));
ALTER TABLE analysis.data_stage_users ADD COLUMN IF NOT EXISTS signals_truncated boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS analysis.evaluation_legacy_parity (
  session_date date NOT NULL, aspect text NOT NULL CHECK (aspect IN ('readiness','opportunity')),
  counts boolean NOT NULL, report jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (session_date, aspect));
