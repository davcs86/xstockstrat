# Context: fix-go-otlp-debug-logs

**Feature**: `docs/roadmap/features/399-fix-go-otlp-debug-logs/feature.md`
**Product Spec**: `docs/roadmap/features/399-fix-go-otlp-debug-logs/product-spec.md`

---

## Session 2026-12-25 — triage and fix

- **Phases skipped**: no recon, design debate or implementation spec. The rubric recommends `full`
  because four services change; the change is one 14-line type in one file kept byte-identical in all
  four. Operator instruction, verbatim: "fix the debug log export now, keep going". Same shape as 389.
- **Choice**: a small wrapper handler instead of the `minsev` processor from otel-contrib, which would
  add a dependency to every Go service and sits in `otel.go`, which differs per service.
- **Choice**: a fixed INFO floor, not `base.Enabled`. The existing telemetry tests wrap
  `slog.DiscardHandler`, which reports every level disabled, and every service's stdout handler uses
  slog's default level, INFO.
- **RED**: the new test failed in all four services: "exported 3 DEBUG and 3 INFO records, want 0 and 3".
  **GREEN**: all four telemetry packages pass with `-race`; `check-watcher-copies.py` clean.
- **Nothing depends on the dropped lines**: no dashboard, alert, runbook or script queries them.
- **Report correction**: the report counted only "config snapshot received" (26% of portfolio's lines).
  Counting every DEBUG record, portfolio is at 96%: it also logs "skipping delete on empty broker
  position snapshot".

## Session 2026-12-26 — staging verification

- Merged as `96e4fabe` (#1735); homelab staging deploy finished 2026-12-25 09:35Z.
- **Result**: 0 DEBUG records from trading, portfolio, marketdata and ledger in the 19 h to
  2026-12-26 05:24Z (before: about 57,600 a day from the first three). INFO and WARN still arrive.
- **What is left**: marketdata sends about 1,600 WARN records an hour. Not looked into here.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
