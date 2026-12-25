# Hotfix Incident Register

Append-only operational log of all Track A hotfixes (SEV-1 and production bugs).
**Never edit or delete existing entries.** Each entry is appended by `/sdd-triage` or manually
following the format in `docs/runbooks/bug-triage.md#hotfix-log-format`.

---

<!-- New entries are prepended below this line, most-recent first -->

## 2026-12-25T02:19:12Z — hotfix/ui-session-token-audience

- **GitHub issue**: none; reported to the owner directly on 2026-12-24 by the code review of feature 391 (a security finding, so no public issue before the fix is deployed)
- **Severity**: SEV-2
- **Affected service(s)**: xstockstrat-ui
- **Root cause**: The UI's session check (`verifySessionJwt`) accepted any token identity had signed, also one issued for another audience (`aud`), although identity writes `aud` only on tokens that are not first-party sessions (IDENTITY-4).
- **Fix summary**: `verifySessionJwt` treats a token that carries an `aud` claim as invalid, so only a first-party token is a UI session.
- **PR**: https://github.com/davcs86/xstockstrat/pull/1711
- **Platform-lead approver**: davcs86 (asked for the merge, 2026-12-25)
- **Back-merge commit**: 6db2a9b90ead0df6df3baee7f21c5953c2956814
- **Maintenance mode applied**: no
- **Status**: deployed

## 2026-11-05T08:34:14Z — hotfix/ci-gate-promotion-skip

- **GitHub issue**: docs/reports/2026-11-05-ci-gate-promotion-skip-defect.md (pruned 2026-11-10; `git show adf411c3:docs/reports/2026-11-05-ci-gate-promotion-skip-defect.md`) (GitHub Issues disabled on this repo)
- **Severity**: SEV-2
- **Affected service(s)**: ci-workflow (.github/workflows/ci.yml)
- **Root cause**: The `changes` job was skipped on main-dev to main promotion PRs (#1439), which skipped every downstream job; `CI Gate` treats skipped as pass, so PR #1448 merged green while the main-dev push CI was still queued.
- **Fix summary**: Removed the `changes` job guard so promotion PRs run full CI, and corrected docs/patterns/ci-overview.md.
- **PR**: #1449 (merged to `main` 2026-11-05, merge commit 3b263086)
- **Platform-lead approver**: davcs86 (merged #1449; no separate approval review recorded)
- **Back-merge commit**: d6775319 (implicit — reached `main-dev` via the 2026-11-06 promotion merge #1459; `/sdd-triage backmerge` was not run)
- **Maintenance mode applied**: no
- **Status**: deployed

## 2026-10-20T02:59:43Z — hotfix/fix-sandbox-overrides-unclamped

- **GitHub issue**: docs/reports/2026-10-19-indicators-sandbox-overrides-unclamped-defect.md (pruned 2026-11-04; git show 9892b610:docs/reports/2026-10-19-indicators-sandbox-overrides-unclamped-defect.md) (GitHub Issues disabled on this repo)
- **Severity**: SEV-1
- **Affected service(s)**: xstockstrat-indicators (caller: xstockstrat-agent `test_formula`)
- **Root cause**: ExecuteFormula used `timeout_ms_override` / `memory_bytes_override` verbatim (`or` fallback only on 0): any caller could hold a sandbox slot for up to int32 ms (4 calls exhaust `max_concurrent`), and a negative memory override skipped RLIMIT_DATA.
- **Fix summary**: `_clamp_override()` — a positive override is `min(override, configured)`; `≤ 0` falls back to the configured value.
- **PR**: #1263
- **Platform-lead approver**: davcs86 (operator; merge instructed 2026-10-21)
- **Back-merge commit**: b7e2aa94 (`Sync main → main-dev`)
- **Maintenance mode applied**: no
- **Status**: deployed


## 2026-10-20T02:40:18Z — hotfix/fix-refresh-token-rotation

- **GitHub issue**: docs/reports/2026-10-19-identity-refresh-rotation-not-atomic-defect.md (pruned 2026-11-04; git show 9892b610:docs/reports/2026-10-19-identity-refresh-rotation-not-atomic-defect.md) (GitHub Issues disabled on this repo)
- **Severity**: SEV-1
- **Affected service(s)**: xstockstrat-identity, xstockstrat-ui, xstockstrat-agent
- **Root cause**: refreshToken and refreshOAuthToken rotate with SELECT (no FOR UPDATE) → unconditional revoke UPDATE → INSERT as separate autocommit queries; concurrent refreshes both succeed and a failure between revoke and insert loses the session.
- **Fix summary**: rotateRefreshToken() — one transaction: conditional claim `UPDATE … SET revoked_at = NOW() … WHERE revoked_at IS NULL … RETURNING`, then the successor INSERT on the same client; loser of a concurrent refresh gets UNAUTHENTICATED, an INSERT failure rolls the revoke back. Used by RefreshToken and RefreshOAuthToken.
- **PR**: #1262
- **Platform-lead approver**: davcs86 (operator; merge instructed 2026-10-21)
- **Back-merge commit**: bd70ff79 (`Sync main → main-dev`)
- **Maintenance mode applied**: no
- **Status**: deployed


## 2026-10-02T14:01:51Z — hotfix/fix-opportunity-actions-unimplemented

- **GitHub issue**: docs/reports/2026-10-02-opportunity-actions-unimplemented-defect.md (pruned 2026-10-05; `git show 2ce8de0a:docs/reports/2026-10-02-opportunity-actions-unimplemented-defect.md`) (GitHub Issues disabled on this repo)
- **Severity**: SEV-2
- **Affected service(s)**: xstockstrat-ui
- **Root cause**: insightsBff never registers AnalysisService.setOpportunityAction, so Snooze/Dismiss return Unimplemented; the e2e browser-level page.route mock masks it.
- **Fix summary**: _pending_
- **PR**: _pending_
- **Platform-lead approver**: _pending_
- **Back-merge commit**: not required — main ⊂ main-dev at d70e3592; fix cc3a20c (#1213) reached main via promotion #1214 (4c996fa7)
- **Maintenance mode applied**: no
- **Status**: deployed


## 2026-10-02T14:01:50Z — hotfix/fix-alpaca-cancel-422

- **GitHub issue**: docs/reports/2026-10-02-alpaca-cancel-422-defect.md (pruned 2026-10-05; `git show 2ce8de0a:docs/reports/2026-10-02-alpaca-cancel-422-defect.md`) (GitHub Issues disabled on this repo)
- **Severity**: SEV-1
- **Affected service(s)**: xstockstrat-trading
- **Root cause**: Alpaca adapter treats HTTP 422 (already filled/canceled) on cancel as success; CancelOrder then records CANCELED unconditionally, so an already-filled order never emits order.filled.
- **Fix summary**: _pending_
- **PR**: _pending_
- **Platform-lead approver**: _pending_
- **Back-merge commit**: not required — main ⊂ main-dev at d70e3592; fix cc3a20c (#1213) reached main via promotion #1214 (4c996fa7)
- **Maintenance mode applied**: no
- **Status**: deployed


## 2026-10-02T14:01:50Z — hotfix/fix-portfolio-fill-db-errors

- **GitHub issue**: docs/reports/2026-10-02-portfolio-fill-db-errors-defect.md (pruned 2026-10-05; `git show 2ce8de0a:docs/reports/2026-10-02-portfolio-fill-db-errors-defect.md`) (GitHub Issues disabled on this repo)
- **Severity**: SEV-1
- **Affected service(s)**: xstockstrat-portfolio
- **Root cause**: processOrderFill discards GetPosition/UpsertPosition/ClosePosition errors but still emits ledger position events and advances the stream cursor, so a DB error corrupts or loses position state.
- **Fix summary**: _pending_
- **PR**: _pending_
- **Platform-lead approver**: _pending_
- **Back-merge commit**: not required — main ⊂ main-dev at d70e3592; fix cc3a20c (#1213) reached main via promotion #1214 (4c996fa7)
- **Maintenance mode applied**: no
- **Status**: deployed


## 2026-10-02T14:01:50Z — hotfix/fix-flatten-rejection-skips-halt

- **GitHub issue**: docs/reports/2026-10-02-flatten-rejection-skips-halt-defect.md (pruned 2026-10-05; `git show 2ce8de0a:docs/reports/2026-10-02-flatten-rejection-skips-halt-defect.md`) (GitHub Issues disabled on this repo)
- **Severity**: SEV-1
- **Affected service(s)**: xstockstrat-trading
- **Root cause**: flattenAndHalt reuses one client_order_id across retries; a broker-REJECTED intent is replayed by submitOrder as a stored response with nil error, so the loop reports success and never halts. Agreed fix: status-aware retry.
- **Fix summary**: _pending_
- **PR**: _pending_
- **Platform-lead approver**: _pending_
- **Back-merge commit**: not required — main ⊂ main-dev at d70e3592; fix cc3a20c (#1213) reached main via promotion #1214 (4c996fa7)
- **Maintenance mode applied**: no
- **Status**: deployed


## 2026-10-02T14:01:50Z — hotfix/fix-oauth-login-unvalidated-redirect

- **GitHub issue**: docs/reports/2026-10-02-oauth-login-unvalidated-redirect-defect.md (pruned 2026-10-05; `git show 2ce8de0a:docs/reports/2026-10-02-oauth-login-unvalidated-redirect-defect.md`) (GitHub Issues disabled on this repo)
- **Severity**: SEV-1
- **Affected service(s)**: xstockstrat-ui
- **Root cause**: /auth/oauth-login assigns the client-supplied agent_cb query value to window.location.href with no validation (open redirect / javascript: execution on the session origin).
- **Fix summary**: _pending_
- **PR**: _pending_
- **Platform-lead approver**: _pending_
- **Back-merge commit**: not required — main ⊂ main-dev at d70e3592; fix cc3a20c (#1213) reached main via promotion #1214 (4c996fa7)
- **Maintenance mode applied**: no
- **Status**: deployed


## 2026-08-07T06:53:51Z — hotfix/fix-watchconfig-clients-omit

- **GitHub issue**: docs/reports/2026-08-07-watchconfig-scope-omission-defect.md (pruned 2026-10-05; `git show 2ce8de0a:docs/reports/2026-08-07-watchconfig-scope-omission-defect.md`) (GitHub Issues disabled on this repo)
- **Severity**: SEV-1
- **Affected service(s)**: xstockstrat-trading, xstockstrat-portfolio, xstockstrat-marketdata, xstockstrat-indicators, xstockstrat-ingest, xstockstrat-analysis, xstockstrat-config
- **Root cause**: All six backend WatchConfig clients omit `environment`/`trading_mode` on their subscription request, so every deployment resolves to the `dev`/`all` scope regardless of its own `APPLICATION_ENV`/`TRADING_MODE` — production never reads the more-conservative `production`-tagged risk config seeded by migration 002.
- **Fix summary**: Each of the six services' `WatchConfig` client now resolves its own deployment's `APPLICATION_ENV`/`TRADING_MODE` into the proto `Environment`/`TradingMode` enums and passes them on the subscription request (Go: new `resolveEnvironment`/`resolveTradingMode` helpers in `internal/config/config.go`; Python: new `resolve_environment`/`resolve_trading_mode` helpers in `app/config/watcher.py`, mirroring the existing `xstockstrat-agent` `_config_scope` pattern). `xstockstrat-config` itself needed no change — it already resolves an explicitly-sent scope correctly; only the omission on the client side was the bug.
- **PR**: https://github.com/davcs86/xstockstrat/pull/891
- **Platform-lead approver**: davcs86 (merged PR)
- **Back-merge commit**: 474d9ee0e9f429cc632b38a9f1b6c1b0475e53af
- **Maintenance mode applied**: no
- **Status**: deployed
