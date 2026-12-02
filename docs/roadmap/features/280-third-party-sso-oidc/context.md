# Context: third-party-sso-oidc  (archived 2026-12-01)

**Feature**: ./feature.md
**Status**: demoted/canceled — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-01 — /sdd-archiver

**Ledger entries written**: insights.md (0), fails.md (1) — see the 2026-12-01 entries keyed `third-party-sso-oidc`.
**Scenario promotion (C-16)**: none. The feature was canceled and never shipped, so all 21 `@AC-*` were deliberately not promoted. `acceptance.feature` is retained as the record of the abandoned model.
**Pruned artifacts**: product-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/280-third-party-sso-oidc/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: none.
**Open threads**: `docs/roadmap/features/merge-order.md` still has rows naming 280, including the 280-vs-296 row and the 306 row's migration-`047` tie. They are moot now, and the archiver leaves them for the owner because that file is outside its write scope.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What**: Draft generic-OIDC SSO (Authentik-style IdP) that never advanced past /sdd-story (2026-10-30): no review, recon, design, impl-spec, or branch. Model: xstockstrat-identity as OIDC RP; link by verified email then (issuer, sub); IdP groups → admin role grant+revoke; config under identity.sso.*. Canceled 2026-11-24 by the owner — superseded by 345-authelia-sso, whose model contradicts it on every axis (context.md:21-30).

**Why (irrecoverable)**: Operator Q&A 2026-10-30 (context.md:12-16): pre-provisioned users only (no JIT); one generic provider with client_secret as encrypted config secret; three sign-in surfaces (UI login, agent OAuth authorize, config-ui test page); password login retained; IdP groups → admin. Superseded because 345 follows the homelab-edge respec (docs/superpowers/specs/2026-11-23-authelia-sso-respec.md), which reverses: UI is the RP (not identity), agent is a resource server of the issuer; explicit "Link SSO" only, never verified-email matching (respec decision 7; 345 FR-3); roles stay in identity.users.roles, no group→role mapping (respec decision 6; 345 FR-6); keys identity/auth.mode, ui/oidc.*, agent/oidc.issuer.

**Rejected alternatives** (280's model IS the rejected alternative):
- identity as OIDC RP with agent calling identity begin/complete RPCs — lost to "UI is RP, agent is resource server".
- silent link by verified email on first login — lost to explicit links only (rejected twice: 345's early design also linked by email before the respec).
- IdP groups → admin with SSO-managed revoke — lost because ListAdminUserIds, SetUserRoles last-admin guard and per-env roles depend on the DB role set (345 D8).
- identity.sso.* namespace + user_sso_links table + SSO-managed-role marker — replaced by 345's keys/schema.

**Scars**: none (nothing built). Only cited existing trap: pre-login signed blob must not carry post-login identity (fails.md:545).
**Permanent deviations**: n/a.
**Cross-feature signal**: 280 and 345 co-existed open for weeks; 345 recon R-11 (recon.md:174) and product-spec re-review (context.md:390) parked overlap as "owner decision", resolved only at 345 final pre-merge review Finding 8 (345 context.md:567, :477). 280's nine open questions were all resolved in 345.
**Deferred follow-ons**: merge-order.md rows 28, 32, 100, 101, 126 still name 280 (incl. 280 vs 296 "Resolved: No", and 306 row "047 owner is whichever of 306/280 merges first") — now moot; left by 345 for owner/archiver (345 context.md:606-608). Wider IdP support / multi-IdP / group→role untracked; restart from 345's model.
**Failure post-mortem**: generic-IdP draft written before the actual deployment (homelab-edge Authelia) decisions existed; early signal (draft with no /sdd-review; 345 R-11) parked rather than resolved.

#### Ledger candidates
- fails.md [NEW] duplication: second feature (345) opened for same capability while draft 280 open; R-11 + re-review flagged overlap as "owner decision", unresolved until final pre-merge review; stale draft held merge-order rows (migration 047 tie with 306) left after cancel. Evidence: 345-authelia-sso/recon.md:174@a47de0e9; 345 context.md:390,:477,:567,:606-608; 280 context.md:21-31; merge-order.md:28,32,100,101,126. Rule: when recon finds an open draft covering the same capability, get owner ruling (merge/supersede/cancel) before the design debate, and cancel the loser + clean its merge-order rows in the same change.
- [DUP fails.md:545] pre-login blob trap. [DUP 345 D8] group→role rejection.

#### Runtime invariants: none.
#### Scenario promotion: none (canceled; 21 @AC deliberately not promoted).

#### Verify folds (verdict: complete, MISSED empty)
- Deferred: 280 targeted Authentik; the owner's xstockstrat-only Authentik exploration (345 D-112, 345 context.md:427-429) is the live route for 280's original goal.
- Open questions were "resolved or made moot" by 345 (email/group questions moot; redirect URI + JWKS/live-config answered in 345 D-9, D-65).
- Additional reversal: 280 ruled out SSO-only mode and required password login (FR-8); 345 added identity/auth.mode local|both|oidc.
