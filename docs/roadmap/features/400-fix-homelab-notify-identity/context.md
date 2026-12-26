# Context: fix-homelab-notify-identity

**Feature**: `docs/roadmap/features/400-fix-homelab-notify-identity/feature.md`
**Product Spec**: `docs/roadmap/features/400-fix-homelab-notify-identity/product-spec.md`

---

## Session 2026-12-26 — triage and fix

- **Order**: each fix has its own pull request into `main-dev`. The owner first wanted them after the config port, then
  on 2026-12-26: "merge them when green".
- **Track**: C. The report is SEV-2, but production is not covered: merging to `main` stays the owner's decision.
- **Phases skipped**: no recon, design debate or implementation spec, although the rubric says `quick` for SEV-2. The
  change is one environment line that three other deploy files already carry, plus its assertion.
- **RED**: the two new mutations of `test_homelab_release_env.py` pass the old check (`[]`). **GREEN**: 157 passed.
- **Effect to expect**: from this deploy on, WARNING and higher alerts without a target user are pushed to the devices of
  every admin with a subscription (`push.min_severity` 2 on staging).

## Session 2026-12-26 — staging verification

- Merged as `f08a5f96` (#1741); homelab staging deploy finished 08:30Z. No `IDENTITY_ENDPOINT unset` line since.
- **Proven by a real alert**: at 08:47:16Z ingest raised a WARNING without a target user (feature 401's old job). Notify
  called `ListAdminUserIds` once (code 0) and sent 2 pushes. Whether a device displayed them was not checked.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
