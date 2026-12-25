# Context: identity-go-port

**Feature**: `docs/roadmap/features/394-identity-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/394-identity-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/394-identity-go-port/implementation-spec.md`

---

## Standing operator instructions

Relayed by the orchestrating session (`session_01NpS3HTCaZXMz9xj5mSRSDc`, this session's parent) on
2026-12-25, quoting the repo owner: migrate backend services to Go to reduce memory; preserve existing
logic; bugs found are reported through the SDD pipeline, not fixed; "You have full autonomy for merging
changes"; "keep going, merge PRs without my approval"; "Parallelize other services".
Owner-confirmed interpretation: the grant covers the SDD phase gates and merging into `main-dev`; it does
not cover promotion to `main`. Every gate below marked "approved by session under the operator's autonomy
grant" rests on this.

## Assumptions made by the session (basis)

- Development branch is `claude/identity-go-port` from `main-dev` — the harness assigned no branch name;
  root CLAUDE.md § Branch Strategy puts harness work on `claude/*` based on `main-dev`.
- Template is feature 393 read from `origin/claude/friendly-newton-lgk1l3` until PR #1718 merges.

---

## Session 2026-12-25T07:00Z — sdd-story

- Reserved feature number 394 with `scripts/sdd-allocate-feature-number.py`.
- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the story.
- Ledger read (P-05): `fails.md` 2026-09-06 / 2026-10-20 entries on identity's vacuous node:test suite
  (strip-types) — the Go suite replaces that harness; no trap carries over. Feature 393's four insights
  (closed difference list, golden transcripts, beside-then-cutover ordering, measured limit) are adopted.

## Session 2026-12-25T07:30Z — sdd-review product-spec

- First pass FAIL (3 blockers: no seed-migration column, test-case count 188 not matching the code and
  without a unit, four open questions unresolved). Fixed in the spec; second pass PASS WITH WARNINGS.
- Product spec approved by session under the operator's autonomy grant. Status: draft → spec-ready.
- Warnings: (1) FR-11/AC-20 literal pair pending the measurement — filled at the measurement step;
  (2) AC-9 IssueAuthCode lacked redirect_uri — fixed; (3) C-16: design must check the durable identity
  suites, in particular `fix-identity-ledger-test-suites` AC-1.
- Overlap findings: none (live set 297, 298, 320, 330, 333, 357 does not touch identity). Sibling ports
  (393 ledger, notify, ingest, config) share only the cross-service registry files — merge-time.
- Recommended design depth: full (language rewrite of the auth service; wire contracts with UI and agent).
- Tree: claude/identity-go-port @ cd881f8 (based on origin/main-dev 0db7a79).
