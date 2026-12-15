# Defect: warm pool logs rss_bytes=0 on DigitalOcean (gVisor has no RssAnon/RssShmem)

**Recorded**: 2026-12-15
**Severity**: SEV-3
**Impact type**: observability
**Environment**: dev (main-dev)
**Affected service(s)**: xstockstrat-indicators
**Config-only fix possible**: no

## Observed

On DO staging (`digitalocean-indicators`, warm pool on since 2026-12-09) the first ready child logs
`warm_pool: child ready pid=1814 prestart_ms=1890 rss_bytes=0`. Homelab logs `rss_bytes=53014528`
for the same code. The 386 pool-size review (O-19) has no DO memory figure to work from.

## Expected

`rss_bytes` reports the ready child's resident memory on every runtime, and the line says which
`/proc` source the figure came from.

## Reproduction

1. Run indicators with `sandbox.warm_pool_enabled=true` on a gVisor runtime (DO App Platform).
2. Wait for the first `warm_pool: child ready` INFO line.
3. `rss_bytes=0`.

## Evidence

`services/xstockstrat-indicators/app/services/warm_pool.py:232`
> rss = fields.get("RssAnon", 0) + fields.get("RssShmem", 0)

`services/xstockstrat-indicators/app/services/sandbox.py:102`
> _STATUS_FIELDS = ("VmData", "RssAnon", "RssShmem")

DO boot probe (Loki, 2026-12-09 09:43 UTC): `uname='Linux 4.4.0 x86_64' proc_version='Linux version
4.4.0 #1 SMP Sun Jan 10 15:06:54 PST 2016' ... rssanon_delta=None probe_rss=0`. That is gVisor's
fixed kernel identity. gVisor `pkg/sentry/fsimpl/proc/task_files.go` `statusFD.Generate` writes
`VmSize`, `VmHWM`, `VmRSS`, `VmData`, `VmSwap` and no `RssAnon`/`RssShmem`.

## Root cause hypothesis

Both keys are absent on gVisor, so the `.get(..., 0)` defaults sum to 0. It is not an `OSError`.

## Confidence

high
