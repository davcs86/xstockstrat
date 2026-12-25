"""Warm sandbox pool (feature 386): ordering and race tests first, then rows and acceptance."""

import asyncio
import logging
import os
import select
import signal
import subprocess
import threading
import time
from types import SimpleNamespace
from unittest.mock import MagicMock

import pytest

from app.config.live_limits import run_bounded
from app.services import sandbox, warm_pool
from app.services.warm_pool import (
    CLAIMER,
    POOL,
    READY,
    RETIRED,
    CountingLimiter,
    HeldSlot,
    WarmPool,
)
from tests.conftest import drain_warm_pool, live_session_leaders, pid_gone, until

_MIB = 1024 * 1024


def _cfg(**overrides):
    cfg = MagicMock()
    cfg.sandbox_warm_pool_enabled.return_value = True
    cfg.sandbox_allowed_imports = ["math"]
    cfg.sandbox_memory_bytes = 128 * _MIB
    cfg.sandbox_startup_grace_ms.return_value = 5000
    for name, value in overrides.items():
        setattr(cfg, name, value)
    return cfg


class _Harness:
    def __init__(self, limit=4, cfg=None):
        self.limit = [limit]
        self.cfg = cfg or _cfg()
        self.lim = CountingLimiter(lambda: self.limit[0])
        self.pool = WarmPool(self.lim, self.cfg)
        self.releases = []
        real = self.lim.release

        def spy():
            self.releases.append(time.monotonic())
            real()

        self.lim.release = spy

    def only(self):
        assert len(self.pool._pool) == 1, self.pool._pool
        return next(iter(self.pool._pool))

    async def start(self):
        self.pool.on_request()
        self.pool.maybe_refill()
        return self.only()

    async def ready(self):
        child = await self.start()
        await until(lambda: child.state == READY)
        return child


def _proc_state(pid):
    with open(f"/proc/{pid}/stat") as fh:
        return sandbox._parse_stat(fh.read())[0]


@pytest.fixture
async def h():
    harness = _Harness()
    yield harness
    await drain_warm_pool(harness.pool)


# ── P-5 ordering (written first) ────────────────────────────────────────────────────────────────
async def test_retire_releases_only_after_the_child_is_gone(h):
    child = await h.ready()
    pid = child.sandbox.proc.pid
    seen = []
    real = h.lim.release
    h.lim.release = lambda: (seen.append(pid_gone(pid)), real())
    h.cfg.sandbox_warm_pool_enabled.return_value = False
    h.pool.on_change()
    await until(lambda: seen)
    assert seen == [True]
    assert h.lim.in_use == 0


async def test_keep_slot_cold_popen_only_after_the_retiree_is_reaped(h, monkeypatch):
    child = await h.start()
    assert h.pool.claim_pending() is child
    retiree = h.pool.expire(child)
    order = []
    real_popen = sandbox.subprocess.Popen

    def popen(*args, **kwargs):
        order.append(retiree.sandbox.proc.returncode)
        return real_popen(*args, **kwargs)

    monkeypatch.setattr(sandbox.subprocess, "Popen", popen)

    def cold_job():
        h.pool.reap_retiree(retiree, 5000)
        return sandbox.execute_formula("result = {'v': 1}", {}, ["math"], timeout_ms=5000)

    res = await asyncio.get_running_loop().run_in_executor(None, cold_job)
    assert res.success, res.error
    assert order and order[0] is not None
    h.pool.on_request()


@pytest.mark.parametrize("keep_slot", [False, True])
async def test_a_stopped_retiree_is_reaped_on_both_paths(h, keep_slot):
    child = await h.ready()
    pid = child.sandbox.proc.pid
    os.kill(pid, signal.SIGSTOP)
    await until(lambda: _proc_state(pid) in ("T", "t"))
    if keep_slot:
        h.pool.take_ready()
        h.cfg.sandbox_warm_pool_enabled.return_value = False
        retiree = h.pool._retire(child, keep_slot=True)
        await asyncio.get_running_loop().run_in_executor(None, h.pool.reap_retiree, retiree, 5000)
        assert retiree.sandbox.proc.returncode is not None
        h.pool.abandon(retiree)
    else:
        h.cfg.sandbox_warm_pool_enabled.return_value = False
        h.pool._retire(child, keep_slot=False)
    await until(lambda: pid_gone(pid) and h.lim.in_use == 0)


# ── races (written first) ───────────────────────────────────────────────────────────────────────
@pytest.mark.parametrize("queued", [0, 1])
async def test_row_11e_cancel_and_ready_in_one_iteration_release_once(h, queued):
    child = await h.start()
    assert h.pool.claim_pending() is child
    fd = child.sandbox.ready_r
    await asyncio.get_running_loop().run_in_executor(None, select.select, [fd], [], [], 10)

    async def claimer():
        try:
            await asyncio.wait({child.ready_fut})
        except asyncio.CancelledError:
            h.pool.abandon(child)
            raise

    waiter = None
    if queued:
        h.limit[0] = 1
        waiter = asyncio.create_task(h.lim.acquire())
        await asyncio.sleep(0)
        assert h.lim._queued == 1
    task = asyncio.create_task(claimer())
    loop = asyncio.get_running_loop()
    loop.call_soon(task.cancel)
    await asyncio.sleep(0)
    with pytest.raises(asyncio.CancelledError):
        await task
    if queued:
        await asyncio.wait_for(waiter, 10)
        assert len(h.releases) == 1
        h.lim.release()
        h.pool.on_request()
    else:
        await until(lambda: child.state == READY)
        assert child.slot_owner == POOL and h.releases == []
        assert h.lim.in_use == 1


async def test_row_11f_cancel_during_the_run_releases_once(h):
    await h.lim.acquire()
    done = threading.Event()

    def fn():
        time.sleep(0.2)
        done.set()
        return 1

    task = asyncio.create_task(run_bounded(HeldSlot(h.lim), None, fn))
    await asyncio.sleep(0.05)
    task.cancel()
    with pytest.raises(asyncio.CancelledError):
        await task
    await until(lambda: done.is_set() and h.lim.in_use == 0)
    assert len(h.releases) == 1


# ── state rows ──────────────────────────────────────────────────────────────────────────────────
async def test_row_4_a_stopped_prestarting_child_is_retired_when_the_switch_goes_off(h):
    child = await h.start()
    os.kill(child.sandbox.proc.pid, signal.SIGSTOP)
    h.cfg.sandbox_warm_pool_enabled.return_value = False
    h.pool.on_change()
    assert child.state == RETIRED
    await until(lambda: pid_gone(child.sandbox.proc.pid) and h.lim.in_use == 0)
    assert not h.pool._pool


async def test_row_4_a_ready_child_is_retired_on_key_change(h):
    child = await h.ready()
    h.cfg.sandbox_allowed_imports = ["math", "statistics"]
    h.pool.on_change()
    assert child.state == RETIRED
    await until(lambda: pid_gone(child.sandbox.proc.pid))
    await until(lambda: h.pool._pool)
    assert h.only().key == (frozenset({"math", "statistics"}), 128 * _MIB)


async def test_row_5_death_after_ready_retires_without_backoff(h):
    child = await h.ready()
    os.kill(child.sandbox.proc.pid, signal.SIGKILL)
    await until(lambda: child.state == RETIRED)
    assert h.pool._backoff is False
    await until(lambda: h.pool._pool and h.only() is not child)


async def test_row_5_death_before_ready_sets_backoff(h, monkeypatch, caplog):
    monkeypatch.setattr(sandbox, "_DROP_UID", "os._exit(3)")
    with caplog.at_level(logging.WARNING, logger="app.services.warm_pool"):
        child = await h.start()
        await until(lambda: child.state == RETIRED)
    assert h.pool._backoff is True
    await until(lambda: h.lim.in_use == 0)
    assert not h.pool._pool
    assert [r for r in caplog.records if "exited before ready" in r.getMessage()]


@pytest.mark.parametrize("cause", ["eof", "switch_off", "key_change"])
async def test_row_9_a_claimed_child_is_retired_into_the_claimers_slot(h, monkeypatch, cause):
    if cause == "eof":
        monkeypatch.setattr(sandbox, "_DROP_UID", "os._exit(3)")
    child = await h.start()
    assert h.pool.claim_pending() is child
    if cause == "switch_off":
        h.cfg.sandbox_warm_pool_enabled.return_value = False
        h.pool.on_change()
    elif cause == "key_change":
        h.cfg.sandbox_memory_bytes = 64 * _MIB
        h.pool.on_change()
    await asyncio.wait({child.ready_fut}, timeout=10)
    assert child.ready_fut.result() == RETIRED
    assert child.state == RETIRED and child.slot_owner == CLAIMER
    assert h.lim.in_use == (2 if cause == "key_change" else 1) and h.releases == []
    h.pool.abandon(child)
    await until(lambda: h.releases)
    await asyncio.sleep(0.1)
    assert len(h.releases) == 1


async def test_row_9_shrink_never_retires_a_claimed_child(h):
    child = await h.ready()
    assert h.pool.take_ready() is child
    h.limit[0] = 0
    h.pool.on_change()
    assert child.state != RETIRED
    assert h.pool.hand_off(child)
    res = await asyncio.get_running_loop().run_in_executor(
        None,
        lambda: sandbox.execute_formula(
            "result = {'v': 1}", {}, ["math"], timeout_ms=5000, child=child.sandbox
        ),
    )
    assert res.success
    h.lim.release()


async def test_row_10_grace_expiry_keeps_the_slot_and_backs_off(h):
    child = await h.start()
    h.pool.claim_pending()
    retiree = h.pool.expire(child)
    assert retiree is child and child.slot_owner == CLAIMER
    assert h.pool._backoff is True
    await asyncio.get_running_loop().run_in_executor(None, h.pool.reap_retiree, retiree, 5000)
    h.pool.abandon(retiree)
    await until(lambda: h.lim.in_use == 0)
    h.pool.maybe_refill()
    assert not h.pool._pool
    h.pool.on_request()
    h.pool.maybe_refill()
    assert h.pool._pool


async def test_row_11c_cancel_after_a_keep_slot_retire_releases_once_after_reap(h):
    child = await h.start()
    h.pool.claim_pending()
    retiree = h.pool.expire(child)
    pid = retiree.sandbox.proc.pid
    seen = []
    real = h.lim.release
    h.lim.release = lambda: (seen.append(pid_gone(pid)), real())
    h.pool.abandon(retiree)
    await until(lambda: seen)
    await asyncio.sleep(0.1)
    assert seen == [True]


async def test_row_11d_cancel_in_acquire():
    lim = CountingLimiter(lambda: 1)
    await lim.acquire()
    task = asyncio.create_task(lim.acquire())
    await asyncio.sleep(0)
    assert lim._queued == 1
    task.cancel()
    with pytest.raises(asyncio.CancelledError):
        await task
    assert lim._queued == 0 and lim.in_use == 1
    lim.release()
    assert lim.in_use == 0


@pytest.mark.parametrize("queued", [0, 1])
async def test_row_13a_refusal_with_a_claimed_child(h, queued):
    child = await h.ready()
    assert h.pool.take_ready() is child
    if queued:
        h.limit[0] = 1
        waiter = asyncio.create_task(h.lim.acquire())
        await asyncio.sleep(0)
    h.pool.abandon(child)
    if queued:
        assert child.state == RETIRED
        await asyncio.wait_for(waiter, 10)
        assert len(h.releases) == 1
        h.lim.release()
        h.pool.on_request()
    else:
        assert child.state == READY and child.slot_owner == POOL


async def test_row_13b_refusal_with_a_pending_retiree_releases_once(h):
    child = await h.start()
    h.pool.claim_pending()
    retiree = h.pool.expire(child)
    h.pool.abandon(retiree)
    await until(lambda: h.lim.in_use == 0)
    await asyncio.sleep(0.1)
    assert len(h.releases) == 1
    assert pid_gone(retiree.sandbox.proc.pid)


@pytest.mark.parametrize("sig", [signal.SIGSTOP, signal.SIGKILL], ids=["T", "Z"])
async def test_row_14_hand_off_refuses_a_stopped_or_dead_child(h, sig):
    child = await h.ready()
    assert h.pool.take_ready() is child
    pid = child.sandbox.proc.pid
    os.kill(pid, sig)
    await until(lambda: _proc_state(pid) in ("T", "t", "Z"))
    assert h.pool.hand_off(child) is False
    assert child.state == RETIRED and child.slot_owner == CLAIMER
    await asyncio.get_running_loop().run_in_executor(None, h.pool.reap_retiree, child, 5000)
    assert child.sandbox.proc.returncode is not None
    h.cfg.sandbox_warm_pool_enabled.return_value = False
    h.pool.abandon(child)
    await until(lambda: h.lim.in_use == 0)


# ── infrastructure ──────────────────────────────────────────────────────────────────────────────
async def test_counting_limiter_behaves_like_the_base():
    limit = [2]
    lim = CountingLimiter(lambda: limit[0])
    peak = []

    async def hold():
        await lim.acquire()
        peak.append(lim.in_use)
        await asyncio.sleep(0.02)
        lim.release()

    await asyncio.gather(*(hold() for _ in range(6)))
    assert max(peak) <= 2 and lim.in_use == 0
    await lim.acquire()
    await lim.acquire()
    limit[0] = 1
    lim.wake()
    assert lim.in_use == 2
    lim.release()
    lim.release()
    assert lim.in_use == 0 and lim._queued == 0


async def test_try_take_yields_to_a_queued_acquirer():
    lim = CountingLimiter(lambda: 1)
    await lim.acquire()
    task = asyncio.create_task(lim.acquire())
    await asyncio.sleep(0)
    lim.in_use -= 1  # free the slot without waking, as a release mid-iteration would
    assert lim.try_take() is False
    lim.in_use += 1
    lim.release()
    await task
    assert lim.in_use == 1


async def test_a_spawn_failure_inside_on_release_is_contained(h, monkeypatch, caplog):
    def boom(*_a, **_k):
        raise OSError("no fork")

    monkeypatch.setattr(sandbox, "prestart", boom)
    h.pool.on_request()
    handler_calls = []
    asyncio.get_running_loop().set_exception_handler(lambda _l, ctx: handler_calls.append(ctx))
    with caplog.at_level(logging.WARNING, logger="app.services.warm_pool"):
        assert await run_bounded(h.lim, None, lambda: 7) == 7
        await until(lambda: h.lim.in_use == 0 and h.pool._backoff)
    assert h.lim.in_use == 0 and h.lim._in_hook is False
    assert len([r for r in caplog.records if "prestart failed" in r.getMessage()]) == 1
    assert handler_calls == []


async def test_reaps_run_serially_on_the_single_reaper_thread(h):
    names, active, peak = [], [0], [0]
    h.pool.on_request()
    h.cfg.sandbox_warm_pool_enabled.return_value = False
    loop = asyncio.get_running_loop()
    for _ in range(2):
        await h.lim.acquire()
        sb = sandbox.prestart(["math"], 0, pooled=False)
        real = sb.proc.communicate

        def slow(real=real):
            names.append(threading.current_thread().name)
            active[0] += 1
            peak[0] = max(peak[0], active[0])
            time.sleep(0.1)
            active[0] -= 1
            return real()

        sb.proc.communicate = slow
        sandbox._killpg(sb.proc)
        h.pool._reap_then_release(warm_pool._Child(sb, (), loop.create_future(), time.monotonic()))
    await until(lambda: len(names) == 2 and h.lim.in_use == 0)
    assert all(n.startswith("warm-reaper") for n in names)
    assert peak[0] == 1


async def test_a_release_after_loop_close_is_a_no_op(h):
    closed = asyncio.new_event_loop()
    closed.close()
    h.pool._loop = closed
    proc = MagicMock()
    proc.communicate.return_value = ("", "")
    fake = MagicMock(sandbox=MagicMock(proc=proc))
    h.pool._reap_then_release(fake)
    h.pool._reaper.shutdown(wait=True)
    assert h.releases == []


async def test_d_state_timeout_warns_once_and_hands_the_reap_to_the_reaper(h, caplog):
    proc = MagicMock()
    proc.pid = 4242
    proc.communicate.side_effect = [subprocess.TimeoutExpired("x", 5), ("", "")]
    retiree = MagicMock(sandbox=MagicMock(proc=proc))
    with caplog.at_level(logging.WARNING, logger="app.services.warm_pool"):
        h.pool.reap_retiree(retiree, 5000)
    h.pool._reaper.shutdown(wait=True)
    assert len([r for r in caplog.records if "D-state residual" in r.getMessage()]) == 1
    assert proc.communicate.call_count == 2
    assert h.releases == [] and h.lim.in_use == 0


async def test_the_parent_holds_no_write_end_after_popen(h):
    child = await h.start()

    def pipe_fds(ino):
        return [
            n
            for n in os.listdir("/proc/self/fd")
            if _readlink(f"/proc/self/fd/{n}") == f"pipe:[{ino}]"
        ]

    assert pipe_fds(os.fstat(child.sandbox.handoff_r).st_ino) == [str(child.sandbox.handoff_r)]
    assert pipe_fds(os.fstat(child.sandbox.ready_r).st_ino) == [str(child.sandbox.ready_r)]


def _readlink(path):
    try:
        return os.readlink(path)
    except OSError:
        return ""


async def test_remove_reader_comes_before_close(h, monkeypatch):
    child = await h.start()
    events = []
    loop = asyncio.get_running_loop()
    real_remove, real_close = loop.remove_reader, os.close
    fd = child.sandbox.ready_r
    monkeypatch.setattr(
        loop, "remove_reader", lambda f: (events.append(("remove", f)), real_remove(f))[1]
    )
    monkeypatch.setattr(
        warm_pool.os, "close", lambda f: (events.append(("close", f)), real_close(f))[1]
    )
    h.cfg.sandbox_warm_pool_enabled.return_value = False
    h.pool._retire(child, keep_slot=False)
    assert events.index(("remove", fd)) < events.index(("close", fd))
    await until(lambda: h.lim.in_use == 0)


async def test_fd_count_returns_to_baseline_after_20_retires(h):
    h.pool.on_request()
    baseline = len(os.listdir("/proc/self/fd"))
    h.pool.maybe_refill()
    for i in range(20):
        if i == 19:
            h.cfg.sandbox_warm_pool_enabled.return_value = False
        h.pool._retire(h.only(), keep_slot=False)
        await until(lambda i=i: len(h.releases) == i + 1 and (i == 19 or h.pool._pool))
    await until(lambda: h.lim.in_use == 0)
    assert len(os.listdir("/proc/self/fd")) <= baseline


# ── acceptance (pool level) ─────────────────────────────────────────────────────────────────────
async def test_refill_after_hand_off_within_10s(h):
    child = await h.ready()
    assert h.pool.take_ready() is child and h.pool.hand_off(child)
    h.pool.maybe_refill()
    await until(lambda: h.pool._pool and h.only().state == READY, timeout=10)
    res = await asyncio.get_running_loop().run_in_executor(
        None,
        lambda: sandbox.execute_formula("result = {}", {}, ["math"], child=child.sandbox),
    )
    assert res.success
    h.lim.release()


async def test_live_children_never_exceed_limit(h):
    stop, peak, before = threading.Event(), [0], live_session_leaders()

    def sample():
        while not stop.is_set():
            peak[0] = max(peak[0], live_session_leaders())
            time.sleep(0.005)

    sampler = threading.Thread(target=sample)
    sampler.start()
    try:
        h.pool.on_request()
        held = []
        for i in range(12):
            h.pool.maybe_refill()
            child = h.pool.take_ready() or h.pool.claim_pending()
            if child is not None and i % 2:
                h.pool.abandon(h.pool._retire(child, keep_slot=True))
            elif child is not None:
                h.pool.abandon(child)
                h.pool._retire(child, keep_slot=False)
            elif h.lim.in_use < h.lim.limit:
                await h.lim.acquire()
                held.append(1)
            assert h.lim.in_use <= 4
            await asyncio.sleep(0.02)
        for _ in held:
            h.lim.release()
        h.cfg.sandbox_warm_pool_enabled.return_value = False
        h.pool.on_change()
        await until(lambda: h.lim.in_use == 0)
    finally:
        stop.set()
        sampler.join()
    assert peak[0] - before <= 4


@pytest.mark.parametrize("wait_ready", [True, False], ids=["ready", "prestarting"])
async def test_switch_off_retires_ready_and_prestarting(h, wait_ready):
    child = await (h.ready() if wait_ready else h.start())
    outputs = []
    real = child.sandbox.proc.communicate
    child.sandbox.proc.communicate = lambda: outputs.append(real()) or outputs[-1]
    h.cfg.sandbox_warm_pool_enabled.return_value = False
    h.pool.on_change()
    await until(lambda: outputs and h.lim.in_use == 0)
    assert "__STATUS__" not in outputs[0][0] and "__OUTPUT__" not in outputs[0][0]
    assert not h.pool._pool


async def test_allowed_imports_change_retires_old_child(h):
    h.cfg.sandbox_allowed_imports = ["numpy", "pandas", "math", "statistics"]
    old = await h.start()
    h.cfg.sandbox_allowed_imports = ["numpy", "math"]
    h.pool.on_change()
    await until(lambda: pid_gone(old.sandbox.proc.pid))
    await until(lambda: h.pool._pool)
    assert h.only().key[0] == frozenset({"numpy", "math"})


# ── fix-warm-pool-logs (389): the ready line's RSS source ───────────────────────────────────────
_GVISOR_STATUS = (
    "Name:\tpython\nVmSize:\t409600 kB\nVmHWM:\t51200 kB\nVmRSS:\t51200 kB\nVmData:\t204800 kB\n"
)
_LINUX_STATUS = _GVISOR_STATUS + "RssAnon:\t40960 kB\nRssShmem:\t1024 kB\n"


@pytest.mark.parametrize(
    "status, rss, source",
    [
        (_GVISOR_STATUS, 51200 * 1024, "VmRSS"),  # @AC-1
        (_LINUX_STATUS, (40960 + 1024) * 1024, "RssAnon+RssShmem"),  # @AC-2
    ],
    ids=["gvisor", "linux"],
)
def test_ready_line_reports_rss_and_its_source(tmp_path, monkeypatch, caplog, status, rss, source):
    (tmp_path / "4242").mkdir()
    (tmp_path / "4242" / "status").write_text(status)
    monkeypatch.setattr(sandbox, "_PROC", str(tmp_path))
    proc = SimpleNamespace(proc=SimpleNamespace(pid=4242))
    child = SimpleNamespace(sandbox=proc, spawned_at=time.monotonic())
    caplog.set_level(logging.DEBUG, logger=warm_pool.log.name)
    WarmPool(CountingLimiter(lambda: 4), _cfg())._log_ready(child)
    (rec,) = [r for r in caplog.records if "child ready" in r.getMessage()]
    assert rec.rss_bytes == rss
    assert rec.rss_source == source
    assert f"rss_bytes={rss} rss_source={source}" in rec.getMessage()
