"""Warm sandbox pool (feature 386): at most one prestarted single-use child, one limiter slot each.

Invariant: a slot is released only after its child's ``communicate()`` has returned, so live
children never exceed slot holders. ``communicate()`` is the only reaper (no poll/wait).
"""

import asyncio
import logging
import os
import subprocess
import time
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field

from app.config.live_limits import ResizableLimiter
from app.services import sandbox

log = logging.getLogger(__name__)

POOL, CLAIMER = "pool", "claimer"
PRESTARTING, READY, CLAIMED, HANDED, RETIRED = (
    "prestarting",
    "ready",
    "claimed",
    "handed",
    "retired",
)
_STOPPED_OR_DEAD = ("T", "t", "Z", "X")


class CountingLimiter(ResizableLimiter):
    """ResizableLimiter that counts queued acquirers and runs ``on_release`` after each release."""

    def __init__(self, limit_fn):
        super().__init__(limit_fn)
        self._queued = 0
        self._in_hook = False
        self.on_release = lambda: None

    async def acquire(self) -> None:
        self._queued += 1
        try:
            await super().acquire()
        finally:
            self._queued -= 1
            if self._queued == 0:
                self._hook()

    def try_take(self) -> bool:
        if self.in_use < self.limit and self._queued == 0:
            self.in_use += 1
            return True
        return False

    def release(self) -> None:
        super().release()
        self._hook()

    def _hook(self) -> None:
        if self._in_hook:
            return
        self._in_hook = True
        try:
            self.on_release()
        finally:
            self._in_hook = False


class HeldSlot:
    """A slot the caller already holds: run_bounded must not acquire it again."""

    def __init__(self, lim: ResizableLimiter) -> None:
        self._lim = lim

    async def acquire(self) -> None:
        return None

    def release(self) -> None:
        self._lim.release()


@dataclass(eq=False)
class _Child:
    sandbox: sandbox.SandboxChild
    key: tuple
    ready_fut: asyncio.Future
    spawned_at: float
    state: str = PRESTARTING
    slot_owner: str = POOL
    stdout_watched: bool = field(default=False)


class WarmPool:
    def __init__(self, lim: CountingLimiter, cfg) -> None:
        self._lim = lim
        self._cfg = cfg
        self._loop: asyncio.AbstractEventLoop | None = None
        self._pool: set[_Child] = set()
        self._backoff = False
        self._reaper = ThreadPoolExecutor(max_workers=1, thread_name_prefix="warm-reaper")
        lim.on_release = self.maybe_refill

    def _enabled(self) -> bool:
        return self._cfg.sandbox_warm_pool_enabled() is True

    def _key(self) -> tuple:
        return (frozenset(self._cfg.sandbox_allowed_imports), self._cfg.sandbox_memory_bytes)

    def _stale(self, child: _Child) -> bool:
        if not self._enabled() or child.key != self._key():
            return True
        return child.slot_owner == POOL and self._lim.in_use > self._lim.limit

    def on_request(self) -> None:
        if self._loop is None:
            self._loop = asyncio.get_running_loop()
        self._backoff = False

    def take_ready(self) -> _Child | None:
        return self._claim(READY)

    def claim_pending(self) -> _Child | None:
        return self._claim(PRESTARTING)

    def _claim(self, state: str) -> _Child | None:
        for child in list(self._pool):
            if child.state != state or child.slot_owner != POOL:
                continue
            if self._stale(child):
                self._retire(child, keep_slot=False)
                return None
            child.slot_owner = CLAIMER
            child.state = CLAIMED
            return child
        return None

    def unclaim(self, child: _Child) -> None:
        if child.state == RETIRED:
            return
        child.slot_owner = POOL
        child.state = READY if child.ready_fut.done() else PRESTARTING
        if self._stale(child):
            self._retire(child, keep_slot=False)

    def abandon(self, child: _Child) -> None:
        """The claimer gives back a child it will not run: rows 11a-11c and 13a-13b."""
        if child.state == RETIRED:
            self._reap_then_release(child)
        elif self._lim._queued == 0:
            self.unclaim(child)
        else:
            self._retire(child, keep_slot=False)

    def expire(self, child: _Child) -> _Child | None:
        """Row 10: the claimed child missed startup_grace_ms; retire it into the claimer's slot."""
        self._backoff = True
        return self._retire(child, keep_slot=True)

    def hand_off(self, child: _Child) -> bool:
        if child.state == RETIRED:
            return False
        try:
            with open(f"{sandbox._PROC}/{child.sandbox.proc.pid}/stat") as fh:
                proc_state = sandbox._parse_stat(fh.read())[0]
        except (OSError, ValueError, IndexError):
            proc_state = "X"
        if proc_state in _STOPPED_OR_DEAD:
            self._retire(child, keep_slot=True)
            return False
        if child.stdout_watched:
            self._loop.remove_reader(child.sandbox.proc.stdout.fileno())
            child.stdout_watched = False
        child.state = HANDED
        self._pool.discard(child)
        return True

    def maybe_refill(self) -> None:
        loop = self._loop
        if loop is None or loop.is_closed() or self._pool or self._backoff:
            return
        if not self._enabled() or not self._lim.try_take():
            return
        key = self._key()
        allowed, memory_bytes = sorted(key[0]), key[1]
        try:
            child_sb = sandbox.prestart(allowed, memory_bytes, pooled=True)
        except Exception as exc:  # noqa: BLE001 - a spawn failure falls back to cold runs
            self._backoff = True
            log.warning("warm_pool: prestart failed: %s", exc)
            self._lim.release()
            return
        child = _Child(child_sb, key, loop.create_future(), time.monotonic())
        self._pool.add(child)
        loop.add_reader(child_sb.ready_r, self._on_ready_fd, child)

    def _on_ready_fd(self, child: _Child) -> None:
        fd = child.sandbox.ready_r
        try:
            byte = os.read(fd, 1)
        except BlockingIOError:
            return
        except OSError:
            byte = b""
        self._loop.remove_reader(fd)
        os.close(fd)
        child.sandbox.ready_r = -1
        if not byte:
            self._backoff = True
            log.warning("warm_pool: child pid=%d exited before ready", child.sandbox.proc.pid)
            self._retire(child, keep_slot=child.slot_owner == CLAIMER)
            return
        self._log_ready(child)
        if child.state == PRESTARTING:
            child.state = READY
        if not child.ready_fut.done():
            child.ready_fut.set_result(READY)
        if child.slot_owner == POOL and self._stale(child):
            self._retire(child, keep_slot=False)
            return
        self._loop.add_reader(child.sandbox.proc.stdout.fileno(), self._on_stdout, child)
        child.stdout_watched = True

    def _on_stdout(self, child: _Child) -> None:
        self._retire(child, keep_slot=child.slot_owner == CLAIMER)

    def _log_ready(self, child: _Child) -> None:
        pid = child.sandbox.proc.pid
        prestart_ms = int((time.monotonic() - child.spawned_at) * 1000)
        try:
            with open(f"{sandbox._PROC}/{pid}/status") as fh:
                fields = sandbox._parse_status(fh.read())
        except OSError:
            fields = {}
        # gVisor (DO App Platform) writes VmRSS but no RssAnon/RssShmem;
        # VmRSS also counts file-backed pages, so it is not comparable across runtimes.
        if "RssAnon" in fields or "RssShmem" in fields:
            rss, source = fields.get("RssAnon", 0) + fields.get("RssShmem", 0), "RssAnon+RssShmem"
        elif "VmRSS" in fields:
            rss, source = fields["VmRSS"], "VmRSS"
        else:
            rss, source = 0, "unavailable"
        level = logging.INFO if sandbox._first_time("warm_pool_prestart") else logging.DEBUG
        log.log(
            level,
            "warm_pool: child ready pid=%d prestart_ms=%d rss_bytes=%d rss_source=%s",
            pid,
            prestart_ms,
            rss,
            source,
            extra={"prestart_ms": prestart_ms, "rss_bytes": rss, "rss_source": source},
        )

    def on_change(self, *_args) -> None:
        for child in list(self._pool):
            if child.state in (PRESTARTING, READY, CLAIMED) and self._stale(child):
                self._retire(child, keep_slot=child.slot_owner == CLAIMER)
        self.maybe_refill()

    def _detach(self, child: _Child) -> None:
        sb = child.sandbox
        if sb.ready_r >= 0:
            self._loop.remove_reader(sb.ready_r)
            os.close(sb.ready_r)
            sb.ready_r = -1
        if child.stdout_watched:
            self._loop.remove_reader(sb.proc.stdout.fileno())
            child.stdout_watched = False
        if sb.handoff_r >= 0:
            os.close(sb.handoff_r)
            sb.handoff_r = -1
        sandbox._killpg(sb.proc)

    def _retire(self, child: _Child, keep_slot: bool) -> _Child | None:
        if child.state == RETIRED:
            return None
        child.state = RETIRED
        self._pool.discard(child)
        if not child.ready_fut.done():
            child.ready_fut.set_result(RETIRED)
        self._detach(child)
        if keep_slot:
            child.slot_owner = CLAIMER
            return child
        self._reap_then_release(child)
        return None

    def _reap_then_release(self, child: _Child) -> None:
        loop, lim, proc = self._loop, self._lim, child.sandbox.proc
        grace_s = self._cfg.sandbox_startup_grace_ms() / 1000

        def _reap() -> None:
            started = time.monotonic()
            try:
                proc.communicate()
            except Exception:
                log.exception("warm_pool: reap failed pid=%d", proc.pid)
            finally:
                if time.monotonic() - started > grace_s:
                    log.warning("warm_pool: reap of pid=%d exceeded startup_grace_ms", proc.pid)
                loop.is_closed() or loop.call_soon_threadsafe(lim.release)

        self._reaper.submit(_reap)

    def reap_retiree(self, retiree: _Child, grace_ms: int) -> None:
        """Executor thread: reap a keep_slot retiree before its claimer's cold run (no release)."""
        proc = retiree.sandbox.proc
        try:
            proc.communicate(timeout=grace_ms / 1000)
        except subprocess.TimeoutExpired:
            log.warning(
                "warm_pool: retired child pid=%d not reaped within startup_grace_ms; "
                "running cold (D-state residual)",
                proc.pid,
            )
            self._reaper.submit(proc.communicate)
