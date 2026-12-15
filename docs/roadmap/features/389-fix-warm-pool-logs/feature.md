# Feature: fix-warm-pool-logs

**Type**: bug
**Development Branch**: `claude/fix-warm-pool-rss-gvisor`
**GitHub Issue**: none (Issues disabled) — report `docs/reports/2026-12-15-warm-pool-rss-zero-on-gvisor-defect.md`
**Severity**: SEV-3
**Created**: 2026-12-15
**Last Updated**: 2026-12-15

---

## Status History

| Date | Status | Updated by | Note |
|---|---|---|---|
| 2026-12-15 | `bug-reported` → `draft` | /sdd-triage | Product spec pre-populated from the defect report |

---

## Artifacts

- [Product Spec](product-spec.md) — bug description and fix scope
- [Acceptance Scenarios](acceptance.feature) — regression scenario (`@AC-1`, C-15)
- [Implementation Spec](implementation-spec.md) — _not generated (design depth skip; one-file fix, see context.md)_
- [Context Log](context.md) — session history, decisions, deviations

---

## Summary

The warm pool's ready-child line logs `rss_bytes=0` on DigitalOcean because gVisor's
`/proc/<pid>/status` has no `RssAnon`/`RssShmem`; fall back to `VmRSS` and log the source.

## Next Action

`/sdd-spec fix-warm-pool-logs` — design depth skip (see context.md)
