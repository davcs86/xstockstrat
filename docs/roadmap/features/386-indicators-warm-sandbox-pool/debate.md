# Debate Register: indicators-warm-sandbox-pool

**State**: in-debate
**Mode**: full
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-09 | /sdd-design | 7 | 7 | 2 | 16 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Single-use two-phase child. The script (request-independent values only: allow-set, safe builtins, drop_uid, vmdata probe, seccomp allow-set, fd numbers; no source, nonce or secret) is passed via `[sys.executable, "-c", script]`. Phase A: allow-set → eager import → restricted builtins → `gettempdir` → `drop_uid` → NO_NEW_PRIVS → `import pyseccomp` → write 1 byte to an inherited ready fd and close it → block reading stdin to EOF as UID 65534. Request on stdin: a parent-built header line `{memory_bytes, hr, cpu, nproc, nonce}`, then the raw payload `{source, data, params}`, read before the baseline probe. Phase B: VmData baseline → `/proc/self/status` fd → RLIMIT_DATA + H1 → CPU/NPROC/FSIZE/NOFILE → `json.loads` → seccomp load → `exec` → `_status(nonce)`. Empty stdin → exit without a formula. Security reviewed in round 1: argv holds nothing secret; setuid clears dumpable, so siblings cannot read `/proc/P/{mem,fd,environ}`; ptrace, `process_vm_*` and `openat` are denied by seccomp; ordering is preserved. | `sandbox.py:549-685,773-782`; adversary security review r1 | settled |
| D-2 | 1 | Cold path = `prestart` + immediate hand-off through one shared code path (`execute_formula(..., child=None)`). `start`, the deadline and `oom_before` are anchored at hand-off. `hr` and a per-request lower `memory_bytes` travel in the header. The H1 pipe is created at pre-start and owned by that child only (300 @AC-12). | `sandbox.py:741-787` | settled |
| D-3 | 1 | Every live child (pre-starting, ready or running) holds one `ResizableLimiter` slot, so ready + running = `in_use` ≤ `limit` (FR-5) is enforced by the existing limiter. `live_limits.py` stays byte-identical (`scripts/check-watcher-copies.py` group `py-limits`). | `live_limits.py:12-73`; `servicer.py:116` | settled |
| D-4 | 1 | FR-9 detection reads the proxy's state, not an exception class: `isinstance(con, asyncpg.pool.PoolConnectionProxy) and con._con is None` (a `__slots__` read, no proxy method). asyncpg 0.31 runs `_cleanup` (detach) before it raises `ConnectionDoesNotExistError`. `pg_terminate_backend` on an **active** statement deterministically yields `ConnectionDoesNotExistError` with a detached proxy, so the AC-10 test must wait for `pg_stat_activity.state='active'`. The WARN wording is "connection lost", not "closed by the server", because a local `Pool.close()` also detaches. | `protocol.pyx:689-696,950-952`; `coreproto.pyx:250-265,346-353`; `pool.py:61-67,82,921` | settled |
| D-5 | 1 | The `path` label goes on the `indicators.sandbox.executions` counter only; duration keeps `{exit_reason}` (380 @AC-4). `record_sandbox_execution(exit_reason, seconds, path)` takes `path` with no default, so every caller (incl. tests) must choose one. | `telemetry.py:472-476`; `tests/test_sandbox_telemetry.py:19-35` | settled |
| D-6 | 1 | The boot probe and self-test stay on the cold path (they run before `ConfigWatcher`). No pool-level latch or gauge is set by them. | `main.py:46-51`; fails.md:4320-4323 | settled |
| D-7 | 1 | Config seed `065_indicators_sandbox_warm_pool_key` (bool `'false'`/`'false'`, sentinel `system:config-migration-feature-indicators-warm-sandbox-pool`, the down deletes only an unchanged seeded row). Reader `ConfigWatcher.sandbox_warm_pool_enabled()` (a method, `get_bool(..., default=False)`); the pool tests `is True`, so a `MagicMock` cfg never enables it. Registries: config-governance log, indicators `CLAUDE.md`, `scripts/config-wiring-stored.json`. | `063_*.up.sql:1-19`; `watch_core.py:223`; `tests/test_execute_formula_concurrency.py:32-39` | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Zygote / fork-server (a pre-imported template forks a fresh child per formula) | Not an FR-2 breach (each child is still single-use), but the server stops being the child's parent. `communicate()` as the only reaper (insight 4258), `killpg`, the stdout pipes and OOM attribution would all need a redesign (SCM_RIGHTS fds, subreaper). Every child also shares one ASLR layout, which weakens a memory-corruption escape defence. Its CPU/CoW benefit does not justify reworking the security-critical reaping contract. | locked |
| R-2 | 1 | Add `try_acquire` (or any edit) to `live_limits.py` | The file is guarded byte-identical across 3 services (`check-watcher-copies.py` `py-limits`) | locked |
| R-3 | 1 | Ready children that hold no limiter slot | FR-5 would need a second count beside the limiter | locked |
| R-4 | 1 | Readiness marker on the child's stdout | It shares the formula's output stream and must be stripped; the classifier contract (INDICATORS-14) gets a new edge | locked |
| R-5 | 1 | Detect FR-9 by exception class (`ConnectionDoesNotExistError`/`InterfaceError`) | The class does not prove the proxy is detached; the state check (D-4) is exact | locked |
| R-6 | 1 | Ready target = every free slot (`limit − running`), refilled in parallel | Up to 24 resident interpreters inside homelab's 768 MiB (300 @AC-9). Under cgroup OOM (all adj 1000) the running formula dies first and is misattributed `memory_exceeded`. Parallel imports on DO's 1 vCPU compete with requests (FR-4). | locked |
| R-7 | 1 | Hand-off by `lim.release()` then `run_bounded` re-acquire | Depends on no loop yield between steps; every release wakes and re-queues all waiters (`live_limits.py:38-46`). A slot adapter whose `acquire` is a no-op keeps the slot without either problem. | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | A request parks in `lim.acquire()` while a pre-starting or ready child holds a slot it could use. When the pre-start completes, nothing hands the slot to the waiter, which then waits for a running formula (> cold). FR-4, P-03. Needs readiness/death observed on the loop (`add_reader`) and hand-to-waiter or retire-on-waiter; AC-5 variant "3 running + 1 pre-starting". | yes | open |
| O-2 | 1 | Refill must take its slot synchronously (`in_use < limit and not waiting` check + increment in one tick), never `await acquire()`, or it becomes a queued waiter competing with requests. | yes | open |
| O-3 | 1 | A dead or SIGSTOPped idle child keeps its slot until poll/timer. New exposure: an escaped formula can `tgkill` idle UID-65534 siblings (`_SECCOMP_ALLOW` `sandbox.py:144`), producing cross-tenant timeouts or queueing. Detect EOF/exit on the loop and retire; check for a stopped state before hand-off, or record the residual. | yes | open |
| O-4 | 1 | A child that dies between take and hand-off yields `runtime_error` where cold would succeed (209 @AC-4). Rule: no H1 and no status line → the formula never ran → discard and run cold in the same slot; test with a SIGKILL between take and hand-off. | yes | open |
| O-5 | 1 | Bounded ready target: one-for-one replacement per hand-off, initial fill 1, so the pool grows only to demand; lower idle children's OOM priority relative to running ones, or record why not; measure ready-child RSS. 300 @AC-9, FR-5. | yes | open |
| O-6 | 1 | At most one pre-start in flight (serial refill), to bound boot / FR-7 retirement bursts on 1 vCPU. | no | open |
| O-7 | 1 | The OQ asked for an in-child timing split measured **on DO**; recon M2 is local. Measure on DO or get an explicit operator acceptance. fails.md:3723-3727. | no | open |
| O-8 | 1 | Phase-A failure → respawn storm with no requests. Back off after a pre-ready death (no refill until the next request), WARN once. | no | open |
| O-9 | 1 | The 300 s max age has no failure it prevents (config staleness is covered by the retirement key) and costs a full re-import churn every 5 min plus per-child timers; review warning "promote to FR/AC or drop" still open. C-18. Shutdown drain is best-effort (children exit on stdin EOF anyway). | no | open |
| O-10 | 1 | Use a slot adapter (`acquire` no-op, `release` → `lim.release`) for `run_bounded`, and extract one `_effective_timeout` helper for both clamp sites (`servicer.py:321-328`). C-18. | no | open |
| O-11 | 1 | `_CountingLimiter` must wrap `acquire` (count around `super().acquire()`), not replace it, with a test pinning behavioural equivalence. | no | open |
| O-12 | 1 | Existing servicer tests use a `MagicMock` cfg → truthy kill switch → real pre-starts; `call_soon` in `__init__` needs a running loop. Fixed by D-7's `is True`, `_cfg` updated to False, and a lazy first kick (first request / on_change). | yes | closed @ round 1 (D-7 `is True` + lazy first kick adopted) |
| O-13 | 1 | `tests/test_sandbox_telemetry.py:19-35` uses exact attribute-dict equality and 2-arg `record_sandbox_execution` call sites exist; update them and add a test that duration points carry exactly `{exit_reason}`. | no | closed @ round 1 (D-5 no-default `path` + test obligation) |
| O-14 | 1 | `_expire`/`_terminate` can also hit a detached proxy (connection_lost and the backstop timer due in one iteration), logging "terminate failed" and replacing the original error by `DbBudgetExceeded` against FR-9. One-line guard in `_terminate`. | no | open |
| O-15 | 1 | (informational) AC-10 exception class resolved | no | closed @ round 1 (D-4) |
| O-16 | 1 | A pre-start completing after a `max_concurrent` shrink must retire itself when `ready > limit − running`, not only on switch/key change (295 @AC-6). | no | open |

## Reopen Petitions

| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
