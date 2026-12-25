# Context Log: fix-warm-pool-logs

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-12-15 (/sdd-triage)

- Bug recorded as `docs/reports/2026-12-15-warm-pool-rss-zero-on-gvisor-defect.md` (Issues disabled): warm pool logs rss_bytes=0 on DO.
- Severity: SEV-3; routed to SDD path (Track C).
- Created: feature.md, product-spec.md, acceptance.feature (regression scenarios), context.md
- Affected services: xstockstrat-indicators
- Root cause (confirmed): DO App Platform runs gVisor (boot probe kernel `Linux 4.4.0 #1 SMP Sun Jan 10
  15:06:54 PST 2016`); gVisor `statusFD.Generate` writes VmSize/VmHWM/VmRSS/VmData/VmSwap only.
- Recommended design depth: skip → `/sdd-spec fix-warm-pool-logs` (one file + its parser field
  list; no proto, schema or config).
- **Deviation (user-directed, 2026-12-15):** the user asked to fix the defect directly on a
  `claude/*` branch with a PR into main-dev, so /sdd-spec and /sdd-execute were not run; the fix
  and its red-then-green regression test land in the same PR as these artifacts.
- Decision: prefer RssAnon+RssShmem when either line exists, else VmRSS, and log `rss_source`.
  VmRSS also counts file-backed pages, so DO and homelab figures are not directly comparable.
- Finding (not fixed, out of scope): the watchdog's R2 resident leg reads the same absent RssAnon
  (`sandbox.py` sampling: anon None → resident None), so R2 is blind on gVisor; R1 (VmData) works.
  Separately the DO boot self-test logs `memory_measured=0` although gVisor writes VmHWM; cause not
  investigated.
