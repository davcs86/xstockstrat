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
