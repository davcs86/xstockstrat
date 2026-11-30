-- Migration: 032_symbol_data_stage.down.sql
-- Service: xstockstrat-analysis, feature symbol-data-stage. Indexes drop with their tables.

DROP TABLE IF EXISTS analysis.data_stage_finality;
DROP TABLE IF EXISTS analysis.symbol_filings_check;
DROP TABLE IF EXISTS analysis.symbol_bar_hole;
DROP TABLE IF EXISTS analysis.symbol_bar;
DROP TABLE IF EXISTS analysis.symbol_coverage;
DROP TABLE IF EXISTS analysis.data_stage_universe;
DROP TABLE IF EXISTS analysis.data_stage_users;
DROP TABLE IF EXISTS analysis.data_stage_runs;
