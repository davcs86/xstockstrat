# Context: notify-go-port

**Feature**: `docs/roadmap/features/395-notify-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/395-notify-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/395-notify-go-port/implementation-spec.md`

---

## Standing operator instructions (program, 2026-12-25)

- Task as relayed by the orchestrating session (`session_01NpS3HTCaZXMz9xj5mSRSDc`), quoting the
  operator: migrate backend services to Go to reduce memory; keep only the Python services that
  need NumPy/scientific libraries; preserve existing logic; do not fix bugs found along the way,
  report them through the SDD pipeline; "full autonomy for merging"; "keep going, merge PRs without
  my approval"; "Parallelize other services".
- Operator-confirmed interpretation (recorded in feature 393 `context.md`): the autonomy grant
  covers the SDD phase gates (P-04) and merges into `main-dev`; each self-approval is logged here as
  "approved by session under the operator's autonomy grant". Promotion to `main` is NOT covered.
- This is the explicit sign-off for the phase gates and for the C-16 CHANGE items that follow
  necessarily from replacing the Node runtime.
- Development branch: `claude/notify-go-port-n7k2` (created by this session from `origin/main-dev`;
  the session started on a detached `main-dev` with no pre-assigned branch), not
  `feature/notify-go-port`. One commit per step, one integration PR into `main-dev` (squash).
- Template: feature 393 `ledger-go-port` (PR #1718, branch `claude/friendly-newton-lgk1l3`, not yet
  merged when this feature started). No Go code is written before it is on `main-dev`, or — if it is
  still open at execution — the shared files are copied from that branch and re-synced after it merges.
- Merge coordination: four ports run in parallel (identity, notify, ingest, config); config merges last.

## Session 2026-12-25T07:00Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the user story.
- Assumptions made by the session (basis in parentheses):
  - Slug `notify-go-port`, number 395 (allocator).
  - Port in place, no proto/schema/config-key change (program brief; feature 393 template).
  - FR-10 starts from feature 393's list; notify-specific letters (m)–(t) added from probes below.
- Facts verified against the running Node service (native process, Node v22.24.0, base
  `origin/main-dev@0db7a79`; session probes, not committed):
  - `StreamAlerts` without `x-user-id` → INVALID_ARGUMENT `x-user-id header required` delivered in
    41 ms (the `call.emit('error')` chain delivers a status, unlike the ledger's `call.destroy`).
  - `x-user-id` `" u1"` / `"u1 "` → INVALID_ARGUMENT (the Node runtime drops the header) → FR-10(m).
  - `EmitAlert` context keys named `__proto__` are dropped at the top level, in nested objects and
    inside lists; `-0` is stored as `0`; `GetAlert` returns integer-like keys first (`"9","10"`).
  - Severity 99 and `UNRECOGNIZED` are stored as `-1` and re-encoded on the wire as `-1`.
  - Title `U+FEFF U+00A0 SPACE` is rejected as blank; title `U+0085` is accepted (ECMAScript `trim`).
  - `MarkAlertRead ["nope"]` → INTERNAL `invalid input syntax for type uuid: "nope"`.
  - `FanoutWebhook` from the `xstockstrat-ui` certificate → PERMISSION_DENIED.
  - `fetch` (undici 6.29.2): HTTP/1.1; default headers `accept: */*`, `accept-language: *`,
    `sec-fetch-mode: cors`, `user-agent: node`, `accept-encoding: gzip, deflate`; the request target
    is the WHATWG-serialized path and query (`%zz`, `|`, `^` kept; `{}"<>` and backtick encoded);
    `redirect: 'manual'` returns the 3xx itself (`type` `basic`).
  - node-pg timestamp parsing truncates microseconds to milliseconds with no rounding edge case
    (all 1,000,000 fractional values checked).
  - `web-push` 3.6.7 sends with `https.request` (no `User-Agent`, no redirect following, socket
    inactivity timeout), parses the endpoint with legacy `url.parse`, and always speaks TLS.
- Baseline: idle RSS of the Node notify service 77 MiB (program measurement, telemetry on).
