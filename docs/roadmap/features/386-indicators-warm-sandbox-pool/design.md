# Design: indicators-warm-sandbox-pool

**Created**: 2026-12-09
**Rounds**: 5 (full; termination: approved)
**Approved by**: user @ 2026-12-09
**Grounded in**: recon.md
**Debate register**: debate.md (D-1..D-22, R-1..R-9; all O closed; P-1..P-8 accepted)

---

## Chosen Approach

Internal-only change: no consumer surface (C-14). It reaches callers through the existing
`ExecuteFormula` gRPC latency (analysis opportunity stage, trading, agent `test_formula`) and through
the `xstockstrat_indicators_sandbox_executions_total{path}` counter. The pool is opt-in via config
key `indicators.sandbox.warm_pool_enabled` (namespace `indicators`), seeded `false` by config migration **065**.

**Child.** Single-use, two-phase (D-1).
- Phase A runs everything that does not depend on the request, through the UID drop and the `pyseccomp` import, then blocks on stdin as UID 65534.
- Phase B reads a header plus payload, then runs the existing lockdown and exec.
- The wrapper split is at sandbox.py:549-685; Popen is at :773-782.
- The cold path is prestart followed by an immediate hand-off, through `execute_formula(child=None)` (D-2).
- Every live child holds one ResizableLimiter slot (D-3).

**Pool.**
- At most one child, only while the switch `is True`.
- Lazy start; serial refill via `try_take`.
- Ownership: `child.slot_owner ∈ {POOL, CLAIMER}`.
- Stale when: the switch is off, the key `(frozenset(allowed_imports), cfg memory_bytes)` changed, or (unclaimed only) `in_use > limit`.

### State table
| # | Transition | Trigger | Owner after | Slot releaser |
|---|---|---|---|---|
| 1 | ∅ → PRESTARTING | maybe_refill: pool empty, switch on, no backoff, try_take ok | POOL | pool `_retire` |
| 2 | Popen raises (incl. inside on_release) | spawn failure | — | maybe_refill releases the try_take slot; backoff; one WARN |
| 3 | PRESTARTING → READY | 1 byte on ready fd; remove_reader, close | unchanged | — (`ready_fut` resolved if not done) |
| 4 | READY stale, unclaimed | at READY / on_change / take | — | `_retire(release)`; `_reap_then_release` (sole releaser) [P-5] |
| 5 | unclaimed dead | ready-fd EOF before READY, or stdout readable after READY | — | `_reap_then_release` (sole releaser); backoff if pre-ready |
| 6 | READY → TAKEN | take_ready | CLAIMER | HeldSlot.release after the thread |
| 7 | PRESTARTING → CLAIMED | claim_pending in the clamp tick | CLAIMER | claimer |
| 8 | CLAIMED, ready_fut resolves READY | callback | CLAIMER | → row 12 |
| 9 | CLAIMED: pre-ready EOF, switch off or key change | callback / on_change | CLAIMER | `_retire(keep_slot)`; claimer runs cold in that slot (not on shrink, P-3) |
| 10 | CLAIMED: startup_grace_ms elapsed since spawned_at | asyncio.wait timeout | CLAIMER | `_retire(keep_slot)`; cold run; backoff |
| 11a | claimer cancelled, `_queued==0` | CancelledError | POOL (unclaim) | pool |
| 11b | claimer cancelled, `_queued>0` | CancelledError | — | `_reap_then_release` (sole releaser) → waiter |
| 11c | cancel while slot_owner==CLAIMER after a keep_slot retire | CancelledError | — | `_reap_then_release(retiree)` (sole releaser) [P-6] |
| 11d | cancel during AWAIT A | CancelledError | — | lim.release if admitted, else nothing |
| 11e | cancel and READY/EOF in the same iteration | R-9 race | decided by slot_owner only | single releaser; in_use returns to baseline |
| 12 | TAKEN / CLAIMED-ready → HANDED | tick 2: re-clamp; /proc stat ∉ {T,t,Z,X}; remove_reader(stdout); pool removes the child before submit | CLAIMER | HeldSlot |
| 13a | tick-2 refusal, child-sourced | _effective_timeout < 100 ms | per D-16 | `_queued==0` → unclaim; `_queued>0` → retire + release |
| 13b | tick-2 refusal, acquire-sourced or bare claimer slot | same | — | `lim.release`; `_reap_then_release(retiree)` (sole releaser) if a keep_slot retiree is pending [P-6] |
| 13c | tick-1 refusal | clamp before take | — | nothing claimed; no queue_wait |
| 14 | stat check fails | D-11 | CLAIMER | `_retire(keep_slot)` → cold |
| 15 | PooledChildLost | `_ABSENT` ∧ status None ∧ rc≠0 | CLAIMER | same slot; one cold retry; path=cold |
| 16 | HANDED → reaped | communicate() | — | HeldSlot |

### ExecuteFormula sequence
1. Tick 1:
   - setup (servicer.py:292-316);
   - `_effective_timeout`, which may refuse (:351-360);
   - `on_request`, which clears backoff;
   - then take, else claim, else AWAIT A.
2. Awaits:
   - AWAIT A: `lim.acquire`.
   - AWAIT B: `asyncio.wait({ready_fut}, timeout=grace-(now-spawned_at))`. Never `wait_for` (R-9).
3. Tick 2: re-clamp → hand_off → maybe_refill → `run_bounded(HeldSlot)`. The submit happens in the same tick.
4. AWAIT C: shield.
5. In the thread:
   - one queue_wait sample;
   - on PooledChildLost: re-clamp, reset run_start, retry cold.
6. `record_sandbox_execution(exit_reason, run_seconds, path)`, with `path=warm` only if the formula ran in a pooled child.

### Symbols
- **warm_pool.py (new)**
  - CountingLimiter, HeldSlot.
  - WarmPool: on_request, take_ready, claim_pending, unclaim, hand_off, maybe_refill, `_retire(keep_slot)`, `_stale`, on_change.
  - Child record: slot_owner, ready_fut, spawned_at, key.
  - PooledChildLost.
- **sandbox.py**
  - Wrapper split at :549-685.
  - `execute_formula` (:719-916) gets `child=`; the start/oom anchors move (:770-771, :787).
  - Popen (:773-785) uses `-c` plus the ready fd.
  - Drain after communicate: :795-805.
  - Reused as-is: `_parse_stat` :205, `_first_time` :223, `_HandoffReader` :272, `_set_oom_score_adj` :476, `_split_status` :692, `_killpg` :705-716.
- **servicer.py**
  - :116-117 → CountingLimiter + `pool.on_change`.
  - :310-350 → the sequence above.
  - :384 → path.
  - `_effective_timeout` extracted from :321-328.
- **telemetry.py:472-476** — path is an attribute of the counter only.
- **watcher.py** — `sandbox_warm_pool_enabled()`.
- **live_limits.py** — byte-identical.
- **Config migration 065** — modelled on 063:1-19. Orchestrator verified that 065 is free on origin/main-dev and on every origin/feature/*; 064 is taken by marketdata-warm-set-ttl-prune.
- **read_budget.py**
  - `_terminate` :170-182 and `_expire` :184-187 get detached guards.
  - Error path :239-251: if detached ∧ ¬terminated ∧ not CancelledError → WARN "bounded_txn: connection lost (%s: %s)", `abort()`, re-raise.


### Reap ownership (D-20/D-21/D-22): the state table's extra column "Child reaped by / when"
New column "Child reaped by / when".

| Row | Change |
|---|---|
| 4 | READY or PRESTARTING, unclaimed, stale. Reaped on the reaper executor before release. |
| 5 | Reaper executor. |
| 9/10 | The cold-run job does `communicate(timeout=grace)` before its Popen. |
| 11a | POOL; `unclaim` runs `_stale`, and if stale → `_retire(release)`. |
| 11b | Reaper, before release. |
| 11c | Claimer. If a retiree is pending → `_reap_then_release` (sole releaser) [P-6]; else → `lim.release`. |
| 11f (new) | Cancel during AWAIT C. The thread keeps running; `run_bounded._done` → `call_soon_threadsafe(lim.release)` (live_limits.py:67-70). Reaped by `communicate` in execute_formula before `_done`. |
| 13a | unclaim + stale check, or `_retire(release)`. |
| 13b | `lim.release`, or `_reap_then_release` if a keep_slot retiree is pending [P-6]. |
| 14 | T/Z → keep_slot → cold. SIGKILL also ends a stopped child; a zombie is reaped at once. |
| 15 | The failed run's `communicate` happens before the retry Popen. |
| 16 | execute_formula, before release. |


Invariant: a slot is released only after its child's `communicate()` has returned, so live
children ≤ slot holders (FR-5, AC-7). `communicate()` is the only reaper; there is no
`poll()`/`wait()` (insight 4258).

```python
class WarmPool:
    def __init__(self, lim, cfg, loop):
        self._reaper = ThreadPoolExecutor(max_workers=1, thread_name_prefix="warm-reaper")
    def _detach(self, child):
        if child.ready_fd >= 0:
            self._loop.remove_reader(child.ready_fd); os.close(child.ready_fd); child.ready_fd = -1
        if child.stdout_watched:
            self._loop.remove_reader(child.proc.stdout.fileno()); child.stdout_watched = False
        _killpg(child.proc)
    def _retire(self, child, keep_slot):
        if child.state is RETIRED: return None
        child.state = RETIRED; self._pool.discard(child)
        if not child.ready_fut.done(): child.ready_fut.set_result(_RETIRED)
        self._detach(child)
        if keep_slot: child.slot_owner = CLAIMER; return child
        self._reap_then_release(child); return None
    def _reap_then_release(self, child):
        loop, lim = self._loop, self._lim
        def _reap():
            try: child.proc.communicate()
            except Exception: log.exception("warm_pool: reap failed pid=%d", child.proc.pid)
            finally: loop.is_closed() or loop.call_soon_threadsafe(lim.release)
        self._reaper.submit(_reap)

def _cold_job(retiree, grace_ms, ...):
    if retiree is not None:
        try: retiree.proc.communicate(timeout=grace_ms/1000)
        except subprocess.TimeoutExpired:
            log.warning("warm_pool: retired child pid=%d not reaped within startup_grace_ms; running cold (D-state residual)", retiree.proc.pid)
            pool._reaper.submit(retiree.proc.communicate)  # [P-8] reap only, no release
    _effective_timeout(...)  # [P-7] re-clamp after the reap; refusal → D-12 in-thread path
    return execute_formula(..., child=None)
```

### FR-9: analysis `bounded_txn` peer-closed connection
In `services/xstockstrat-analysis/app/read_budget.py`, `_detached(con)` =
`isinstance(con, PoolConnectionProxy) and con._con is None`:
- `_terminate` and `_expire` no-op on a detached proxy.
- The error path (non-`CancelledError`, detached, not self-terminated) logs one WARN
  `"bounded_txn: connection lost (%s: %s)"`, calls `abort()` and re-raises.
- Pool-acquire behaviour is unchanged (analysis 227 @AC-4).

### Tests → AC
- AC-1:
  - warm == cold; path=warm; one queue_wait; < 1.0 s.
  - Telemetry duration attrs are exactly `{exit_reason}`.
  - `claimed_wait_ms` is logged.
  - A tick-1 refusal records no queue_wait.
- AC-2: no LEAK; F1's pid is gone.
- AC-3: the 4-row outline, run both warm and cold.
- AC-4: uid is 65534 while in phase A.
- AC-5: with 4 running, the 5th request goes through AWAIT A with path=cold.
- AC-6: refill completes within 10 s.
- AC-7: 50 requests; in_use and live children stay ≤ 4.
- AC-8/9: ready and pre-starting variants, plus the claimed variants running cold in the same slot.
- AC-10: real PG, wait for active, then `pg_terminate_backend`.
- AC-11: a MagicMock config produces no child.

Also:
- Race 11e: `call_soon` both the cancel and the EOF, then one iteration. Run with `_queued==0` and with `>0`. Release happens exactly once and in_use returns to baseline.
- Popen fails inside on_release: the decrement still happens, the nested hook is suppressed, backoff is set, one WARN, and no exception reaches `_done`.
- P-2 hang: the claimer goes cold, backoff is set, and nothing spawns until `on_request`.
- Shrink: an unclaimed child is retired; a claimed child is not retired and runs warm.
- 13a/13b behave as in the table.
- SIGKILL between take and hand-off: one cold retry, path=cold.
- CountingLimiter is equivalent to the base limiter.
- The probe/self-test does not latch.
- Re-point existing tests:
  - test_sandbox_isolation.py:392-401, :441-447
  - test_sandbox_primitives.py:128-155
  - test_sandbox_watchdog.py:132-143 and :177-180 (assert "no H1 fd", not "no pass_fds")
  - test_sandbox_telemetry.py:19-35
  - the servicer `_cfg` must return False.


Added in the new file `tests/test_warm_pool.py` (rounds 4–5):
- **Row 4:**
  - A SIGSTOPped PRESTARTING child, then switch off → retired, reaped, released.
  - A READY child on key change.
- **Row 5:**
  - stdout output after READY → retire, no backoff.
  - pre-ready EOF → backoff.
- **Row 9:** one test per cause (keep_slot, cold in the same slot, `in_use` unchanged, path=cold). Shrink while claimed → no retire.
- **11c:** exactly one release, after `/proc/<pid>` is gone.
- **11d:** admitted → one release. Not admitted → no release, and `_queued` back to 0.
- **11f:** the formula completes; `_done` releases once.
- **Row 14:** T and Z cases.
- **fd hygiene:**
  - no write end held after Popen
  - `remove_reader` before close
  - fd count back to baseline after 20 retires
  - the pooled child has no H1 fd
- **P-5 ordering:**
  - (a) release observed only after `/proc` is gone
  - (b) cold Popen only after the retiree's returncode is set
  - (c) a SIGSTOPped retiree is reaped on both paths
- **D-state WARN:** a `TimeoutExpired` stub → one WARN, then a cold run.
- **Reaper executor:**
  - jobs run serially on its single worker and never on the default executor
  - a release after `loop.close()` is a no-op


- AC-7 counts session leaders whose PPid is the server pid, state Z included (D-21).
- P-6: 11c and 13b release exactly once, after the retiree is gone.
- P-7: a D-state reap expiry re-clamps; a clamp under 100 ms takes the D-12 refusal path.
- P-8: on expiry the retiree is submitted to the reaper, `in_use` is unchanged and there is no double release.

### Acceptance gate (O-17, user ruling)
The local M2 measurement is the basis for go. Before enabling the pool on production, run a DO soak:
end-to-end `queue_wait + duration`, 24 h before and after on staging, read from Grafana.
If p50 does not improve, it goes back to the operator. Revisit pool size after the soak, using RSS and the warm share (O-19).

## Rejected Alternatives

- `R-1` Zygote / fork-server: breaks the parent=server reaping and killpg contract (insight 4258), and all children share one ASLR layout.
- `R-2` Any edit to `live_limits.py` (`try_acquire`): the file is guarded byte-identical across 3 services.
- `R-3` Ready children that hold no limiter slot: FR-5 would need a second count.
- `R-4` Readiness marker on the child's stdout: it shares the formula output stream and adds a new edge to the INDICATORS-14 classifier contract.
- `R-5` Detect FR-9 by exception class: the class does not prove the proxy is detached; the state check is exact.
- `R-6` Ready target = every free slot, refilled in parallel: risk of RSS/OOM misattribution on homelab (768 MiB) and CPU contention on DO's 1 vCPU.
- `R-7` Hand-off by release then re-acquire: it relies on no loop yield between the two and wakes every waiter.
- `R-8` Hand a ready child straight to a parked waiter: it needs guarded base internals.
- `R-9` Await `ready_fut` with a bare `await` or `wait_for`: cancelling the outer task cancels the inner future, which races the reader callback (InvalidStateError or a double retire). Use `asyncio.wait` plus a guarded `set_result`.

## Open Risks

- [ ] P-5 reap window and the reap-ownership table: covered by the pool step's ordering tests (a)–(c), written first.
- [ ] R-9-class races (11e/11f): the race tests are written first in the pool step.
- [ ] Ready-child RSS on DO is unmeasured, and so is OOM ordering: DO soak (O-19).
- [ ] The M2 basis is local only: DO staging soak gate (O-17), in the rollout step.
- [ ] SIGSTOP residual (a stopped child is killed by SIGKILL): record it as an INDICATORS constitution entry in the docs step.
- [ ] FR-4 residual (worst case ≈ grace + cold): docs, plus a WARN on expiry, in the pool step.
- [ ] Config migration 065 collision: re-check at `/sdd-spec` and again before merge.
- [ ] The FR-9 root cause is unknown (recon R9): watch the WARN after deploy.
- [ ] D-state residual (live = holders + 1 until the process exits): INDICATORS constitution entry.
- [ ] Single-reaper head-of-line blocking: a stuck D-state child delays every later release. Consider a WARN when a reap is pending longer than grace (pool step).
- [ ] Reaper shutdown: the worker is non-daemon and joined at exit, so a D-state child can stall shutdown. There is a tiny check-then-call `RuntimeError` window, mirrored from `live_limits.py:70` (pool step).

## Constitution Rules Touched

- `C-11`: honored. Full 5-round debate with recorded user rulings.
- `C-14`: honored. Internal-only; the surface is unchanged.
- `C-15`: honored. AC-7/8/9 amended in place; every FR has a covering `@AC`.
- `C-16`: honored. See below.
- `C-18`: honored. The config key is seeded by migration 065 and read only through the watcher getter.
- `C-01`/`F-04`: honored. Every symbol is cited to recon; nothing invented.
- `C-05`: honored. Minimal surface: one new module, with `live_limits.py` untouched (R-2).
- `P-01`/`P-02`: honored. The orchestrator was the sole writer and mediated every exchange.
- `INDICATORS-1/2/4/6/7/9/10/11/14`: honored. The isolation, seccomp-before-exec, handoff-fd scoping, classifier and `_killpg` contracts are preserved; the child stays single-use.
- `PLAT-N1`: honored. Best-effort telemetry and backoff mean a pool failure falls back to a cold run, never an error.
- Floor breaches: none.

## Business Rules Touched (C-16)

- PRESERVE 209 `@AC-1..6` sandbox isolation (`I/indicators-sandbox-os-isolation.feature`): the lockdown and exec stay in phase B, and the stale key retires children so a config change binds the next run.
- PRESERVE 300 `@AC-1..8,11..14` memory watchdog (`I/fix-sandbox-memory-cap.feature`): the pooled child holds no H1 fd (@AC-12 tests). 300 `@AC-9` homelab mem_limit is honored by the pool size of 1.
- PRESERVE 228 `@AC-1..5` per-child baseline: the baseline is still measured per child in phase B.
- PRESERVE 310 `@AC-1..4` result contract: one execute_formula path, `child=` only.
- PRESERVE 173 `@AC-4`: the `allowed_imports` key retires the child.
- PRESERVE 176 `@AC-5`, 295 `@AC-6/18/38`: every live child holds a slot (D-3); unclaimed children only on shrink (P-3); re-clamp after each await (P-1/P-7).
- PRESERVE 380 `@AC-1..4`: `path` goes on the counter only, never on `duration`.
- PRESERVE 274 `@AC-22`: deadline and cancel status codes are unchanged.
- PRESERVE analysis 227 `@AC-4` and the 185/176/367/259/369 rules: FR-9 only changes error-path cleanup.
- EXTEND 294 `@AC-37`: the executions counter gains a `path` label (`warm`|`cold`).
- EXTEND 243 `@AC-2`, 304 `@AC-2`, 244 `@AC-1`: the stored-value-wins getter is used for the new key.
