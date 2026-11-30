-- Migration: 033_strategy_eval_projection.up.sql
-- Service: xstockstrat-analysis, feature strategy-eval-projection. Plain tables, no foreign key.

CREATE TABLE IF NOT EXISTS analysis.evaluation_runs (
  session_date date PRIMARY KEY, pass smallint NOT NULL CHECK (pass BETWEEN 1 AND 3),
  pass_created_at timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  done_at timestamptz NULL, unevaluated integer NULL CHECK (unevaluated >= 0),
  last_job_finished_at timestamptz NULL,
  close_round smallint NOT NULL DEFAULT 1 CHECK (close_round BETWEEN 1 AND 3),
  closed_at timestamptz NULL,
  CHECK ((done_at IS NULL) = (unevaluated IS NULL)), CHECK (closed_at IS NULL OR done_at IS NOT NULL));
CREATE TABLE IF NOT EXISTS analysis.evaluation_symbols (
  session_date date NOT NULL, symbol text NOT NULL, pass smallint NOT NULL CHECK (pass BETWEEN 1 AND 3),
  complete boolean NOT NULL, deferred integer NOT NULL DEFAULT 0 CHECK (deferred >= 0),
  PRIMARY KEY (session_date, symbol));
CREATE TABLE IF NOT EXISTS analysis.strategy_eval_results (
  user_id text NOT NULL, strategy_id text NOT NULL, symbol text NOT NULL, bar_date date NOT NULL,
  fingerprint text NOT NULL, def_fingerprint text NOT NULL, run_id text NOT NULL,
  failure text NULL CHECK (failure IN ('formula_unreadable','evaluation_failed','data_unavailable','deferred')),
  defer_reason text NULL CHECK (defer_reason IN ('rpc','budget','unrun')),
  decision text NULL CHECK (decision IN ('entry','exit','neither')),
  in_position boolean NULL, entry_at timestamptz NULL, last_exit_at timestamptz NULL,
  state_source text NULL CHECK (state_source IN ('chained','caught_up','replayed')),
  entry_denied text NULL CHECK (entry_denied IN ('deny_list','fundamentals_unavailable')),
  inputs_differ boolean NOT NULL DEFAULT false,
  bar_time timestamptz NULL, bar_epoch bigint NULL, first_bar_time timestamptz NULL,
  conviction double precision NULL, entry_readiness jsonb NULL, exit_readiness jsonb NULL,
  computed_at timestamptz NOT NULL,
  CHECK ((failure IS NULL) = (decision IS NOT NULL)),
  CHECK ((failure IS NOT DISTINCT FROM 'deferred') = (defer_reason IS NOT NULL)),
  CHECK (failure IS NOT NULL OR (in_position IS NOT NULL AND state_source IS NOT NULL AND bar_time IS NOT NULL
         AND bar_epoch IS NOT NULL AND first_bar_time IS NOT NULL
         AND entry_readiness IS NOT NULL AND exit_readiness IS NOT NULL)),
  CHECK (failure IS DISTINCT FROM 'formula_unreadable' OR (entry_readiness IS NOT NULL AND exit_readiness IS NOT NULL)),
  PRIMARY KEY (user_id, strategy_id, symbol, bar_date, fingerprint));
CREATE INDEX IF NOT EXISTS idx_strategy_eval_results_symbol_bar ON analysis.strategy_eval_results (symbol, bar_date);
CREATE INDEX IF NOT EXISTS idx_strategy_eval_results_bar ON analysis.strategy_eval_results (bar_date);
CREATE TABLE IF NOT EXISTS analysis.strategy_eval_outbox (
  user_id text NOT NULL, strategy_id text NOT NULL, symbol text NOT NULL, bar_date date NOT NULL,
  kind text NOT NULL CHECK (kind IN ('entry','exit')), fingerprint text NOT NULL,
  bar_time timestamptz NOT NULL, conviction double precision NOT NULL,
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','suppressed')),
  created_at timestamptz NOT NULL DEFAULT now(), drained_at timestamptz NULL,
  CHECK ((state = 'pending') = (drained_at IS NULL)),
  PRIMARY KEY (user_id, strategy_id, symbol, bar_date, kind));
CREATE INDEX IF NOT EXISTS idx_strategy_eval_outbox_pending ON analysis.strategy_eval_outbox (created_at) WHERE state='pending';
CREATE TABLE IF NOT EXISTS analysis.evaluation_parity (
  session_date date PRIMARY KEY, report jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
