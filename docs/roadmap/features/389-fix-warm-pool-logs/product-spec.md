# Product Spec: fix-warm-pool-logs

**Type**: bug
**GitHub Issue**: none — `docs/reports/2026-12-15-warm-pool-rss-zero-on-gvisor-defect.md`
**Severity**: SEV-3
**Created**: 2026-12-15

---

## Problem Statement

Observed: on DO staging the warm pool logs `warm_pool: child ready ... rss_bytes=0`; homelab logs
about 53 MB. Expected: a real resident figure on every runtime, with its `/proc` source named, so
the 386 pool-size review (O-19) has DO data.

## Reproduction Steps

1. Run indicators with `sandbox.warm_pool_enabled=true` on gVisor (DO App Platform).
2. Read the first `warm_pool: child ready` INFO line: `rss_bytes=0`.

## Root Cause Hypothesis

Confirmed: gVisor's `/proc/<pid>/status` writes `VmRSS` but no `RssAnon`/`RssShmem`;
`_log_ready` sums the two absent keys with default 0.

## Affected Services

xstockstrat-indicators

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated

## Acceptance Criteria

See `acceptance.feature`. Plus: existing tests pass; on DO the next `warm_pool: child ready` line
shows a non-zero `rss_bytes` with `rss_source=VmRSS`.

## Out of Scope

- The memory watchdog's R2 (resident) leg, which reads the same absent RssAnon on gVisor, and
  `memory_used_bytes` reading 0 on DO (recorded in context.md, not fixed here).
- Refactoring unrelated to the bug.
