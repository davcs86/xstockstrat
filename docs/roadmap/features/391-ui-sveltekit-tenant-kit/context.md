# Context: ui-sveltekit-tenant-kit

**Feature**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/feature.md`
**Product Spec**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/391-ui-sveltekit-tenant-kit/implementation-spec.md`

---

## Owner decisions (2026-12-24, asked and answered in the authoring session)

1. Scope: full rewrite of `xstockstrat-ui` to SvelteKit on the tenant kit (not tokens only).
2. Light mode: add a light palette for both build themes.
3. Workspace pages (trader, insights, config-ui) need JavaScript; sign-in, account and error pages work without it.
4. Dense pages are fluid; the fluid layout is added to the kit too; cards are used strictly.
5. Navigation keeps its five groups; groups are added to the kit shell.
6. Charts stay on lightweight-charts 5, brought into the kit as `Chart`.
7. Feature number reserved by the allocator's push to `sdd/feature-cursor` (explicitly permitted).
8. **C-16 sign-off**: durable acceptance scenarios that name Next.js internals may be reworded to their SvelteKit
   equivalents with every asserted behaviour kept; each is listed here with before and after when changed.

Decisions 4 to 6 landed in the kit as `davcs86/homelab-tenant-kit#128` (targets kit v1.8.0).

## Session 2026-12-24 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the owner's request.
- Mandatory-entry override: none. The SDD pipeline runs for this feature on the harness branch
  `claude/admiring-hopper-6ibvyz` instead of `feature/<slug>`, because the session may push only there.
