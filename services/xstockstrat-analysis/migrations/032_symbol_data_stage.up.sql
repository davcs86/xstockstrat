-- Migration: 032_symbol_data_stage.up.sql
-- Service: xstockstrat-analysis, feature symbol-data-stage. Plain tables, no foreign key.

CREATE TABLE IF NOT EXISTS analysis.data_stage_runs (
  session_date date PRIMARY KEY, closed_at timestamptz NOT NULL,
  day_start timestamptz NOT NULL, day_end timestamptz NOT NULL,
  delay_minutes integer NOT NULL CHECK (delay_minutes BETWEEN 5 AND 360),
  pass smallint NOT NULL CHECK (pass BETWEEN 1 AND 4),
  pass_created_at timestamptz NOT NULL, done_at timestamptz NULL,
  CHECK (day_end > day_start AND closed_at > day_start AND closed_at < day_end));
CREATE TABLE IF NOT EXISTS analysis.data_stage_users (
  session_date date NOT NULL, user_id text NOT NULL, snapshotted boolean NOT NULL,
  failed_source text NULL CHECK (failed_source IN ('held','watchlist','signals','system_signals','budget')),
  symbol_count integer NOT NULL CHECK (symbol_count >= 0),
  CHECK (snapshotted = (failed_source IS NULL)), PRIMARY KEY (session_date, user_id));
CREATE TABLE IF NOT EXISTS analysis.data_stage_universe (
  session_date date NOT NULL, user_id text NOT NULL, symbol text NOT NULL, held boolean NOT NULL,
  PRIMARY KEY (session_date, user_id, symbol));
CREATE INDEX IF NOT EXISTS idx_data_stage_universe_session_symbol ON analysis.data_stage_universe (session_date, symbol);
CREATE TABLE IF NOT EXISTS analysis.symbol_coverage (
  symbol text NOT NULL, session_date date NOT NULL, run_id text NOT NULL,
  pass smallint NOT NULL CHECK (pass BETWEEN 1 AND 4),
  bar_verdict text NOT NULL CHECK (bar_verdict IN ('covered','no_vendor_data','fetch_failed')),
  fail_reason text NULL CHECK (fail_reason IN ('rpc','symbol','budget')),
  earliest_bar date NULL, latest_bar date NULL,
  bars_in_window integer NULL CHECK (bars_in_window >= 0),
  confirmed_gaps integer NULL CHECK (confirmed_gaps >= 0),
  history_outcome text NULL CHECK (history_outcome IN ('written','empty','skipped','failed')),
  final_outcome text NULL CHECK (final_outcome IN ('written','empty','skipped','failed')),
  fundamentals_state text NOT NULL CHECK (fundamentals_state IN ('fresh','stale','unavailable')),
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((bar_verdict = 'fetch_failed') = (fail_reason IS NOT NULL)),
  CHECK (bar_verdict = 'fetch_failed' OR (final_outcome IN ('written','empty','skipped')
         AND bars_in_window IS NOT NULL AND confirmed_gaps IS NOT NULL)),
  CHECK (bar_verdict <> 'covered' OR (final_outcome = 'written' AND latest_bar = session_date)),
  PRIMARY KEY (symbol, session_date));
CREATE INDEX IF NOT EXISTS idx_symbol_coverage_session ON analysis.symbol_coverage (session_date, bar_verdict);
CREATE TABLE IF NOT EXISTS analysis.symbol_bar (
  symbol text NOT NULL, session_date date NOT NULL, run_id text NOT NULL,
  open double precision NULL, high double precision NULL, low double precision NULL,
  close double precision NULL, volume bigint NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((close IS NULL) = (open IS NULL) AND (close IS NULL) = (high IS NULL)
         AND (close IS NULL) = (low IS NULL) AND (close IS NULL) = (volume IS NULL)),
  PRIMARY KEY (symbol, session_date));
CREATE INDEX IF NOT EXISTS idx_symbol_bar_session ON analysis.symbol_bar (session_date);
CREATE TABLE IF NOT EXISTS analysis.symbol_bar_hole (
  symbol text NOT NULL, first_session date NOT NULL, last_session date NOT NULL,
  confirmed_on date NOT NULL, CHECK (last_session >= first_session), PRIMARY KEY (symbol, first_session));
CREATE TABLE IF NOT EXISTS analysis.symbol_filings_check (
  symbol text PRIMARY KEY, next_check_on date NOT NULL, last_checked_on date NULL,
  last_outcome text NULL CHECK (last_outcome IN ('written','empty','skipped','failed','disabled','error')));
CREATE TABLE IF NOT EXISTS analysis.data_stage_finality (
  session_date date NOT NULL, symbol text NOT NULL,
  result text NOT NULL CHECK (result IN ('match','drift','adjusted','unavailable')),
  open double precision NULL, high double precision NULL, low double precision NULL,
  close double precision NULL, volume bigint NULL,
  checked_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((result = 'unavailable') = (close IS NULL)),
  CHECK ((close IS NULL) = (open IS NULL) AND (close IS NULL) = (high IS NULL)
         AND (close IS NULL) = (low IS NULL) AND (close IS NULL) = (volume IS NULL)),
  PRIMARY KEY (session_date, symbol));
