"""ExecuteFormula on the warm pool (feature 386): AC-1..AC-9, AC-11 and the 310 self-test trap."""

import asyncio
import logging
import os
import threading
import time
from unittest.mock import MagicMock

import pytest
from gen.indicators.v1 import indicators_pb2
from google.protobuf.json_format import MessageToDict, ParseDict
from google.protobuf.struct_pb2 import Struct

from app import telemetry
from app.formulas import fundamentals_value_quality as fvq
from app.handlers.servicer import IndicatorsServicer
from app.services import sandbox, sandbox_probe
from app.services.sandbox import SandboxResult
from app.services.warm_pool import CLAIMER, READY, RETIRED
from tests import test_telemetry
from tests.conftest import (
    OTHER_HEADERS,
    OWNER_HEADERS,
    ctx_with,
    drain_warm_pool,
    live_session_leaders,
    pid_gone,
    proc_uids,
    snapshot_watcher,
    until,
)
from tests.test_telemetry_instruments import _data_points

metric_reader = test_telemetry.metric_reader

_REASON = indicators_pb2.SANDBOX_EXIT_REASON_RUNTIME_ERROR


def _watcher(**values):
    return snapshot_watcher(
        **{"sandbox.warm_pool_enabled": True, "sandbox.max_concurrent": 4, **values}
    )


@pytest.fixture
async def servicers():
    made = []

    def make(watcher):
        svc = IndicatorsServicer(config_watcher=watcher)
        made.append(svc)
        return svc

    yield make
    for svc in made:
        await drain_warm_pool(svc._warm_pool)


def _pooled(svc):
    return next(iter(svc._warm_pool._pool), None)


async def _ready(svc):
    svc._warm_pool.on_request()
    svc._warm_pool.maybe_refill()
    await until(lambda: _pooled(svc) is not None and _pooled(svc).state == READY)
    return _pooled(svc)


def _req(src, data=None, **kw):
    struct = Struct()
    if data is not None:
        ParseDict(data, struct)
    return indicators_pb2.ExecuteFormulaRequest(formula_source=src, input_data=struct, **kw)


def _count(reader, **attrs):
    points = _data_points(reader, "indicators.sandbox.executions")
    return sum(p.value for p in points if dict(p.attributes) == attrs)


def _paths(reader):
    out = {}
    for p in _data_points(reader, "indicators.sandbox.executions"):
        out[p.attributes["path"]] = out.get(p.attributes["path"], 0) + p.value
    return out


def _flip(svc, **values):
    snap = svc._cfg._snapshot
    for key, val in values.items():
        if isinstance(val, bool):
            snap.values[key].bool_val = val
        else:
            snap.values[key].string_val = val
    svc._warm_pool.on_change()


_FUNDAMENTALS = {
    "close": [100.0 + 0.1 * i for i in range(252)],
    "pe_ratio": 14.0,
    "pb_ratio": 1.8,
    "dividend_yield": 0.025,
    "roe": 0.17,
    "debt_to_equity": 0.6,
    "eps": 4.2,
}


# ── AC-1 ────────────────────────────────────────────────────────────────────────────────────────
async def test_ready_child_serves_formula_with_cold_equal_result(servicers, metric_reader):
    cold = servicers(snapshot_watcher(**{"sandbox.allowed_imports": "math"}))
    expected = await cold.ExecuteFormula(_req(fvq.SOURCE, _FUNDAMENTALS), ctx_with(OWNER_HEADERS))
    assert expected.success, expected.error
    metric_reader.get_metrics_data()  # drain the cold sample (delta-free reader: count below)
    warm = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    await _ready(warm)
    before = _count(metric_reader, exit_reason="success", path="warm")
    resp = await warm.ExecuteFormula(_req(fvq.SOURCE, _FUNDAMENTALS), ctx_with(OWNER_HEADERS))
    assert resp.success, resp.error
    assert MessageToDict(resp.output) == MessageToDict(expected.output)
    assert _count(metric_reader, exit_reason="success", path="warm") == before + 1
    durations = _data_points(metric_reader, "indicators.sandbox.duration")
    assert all(set(p.attributes) == {"exit_reason"} for p in durations)
    assert max(p.max for p in durations) < 1.0
    assert sum(p.count for p in _data_points(metric_reader, "indicators.sandbox.queue_wait")) == 2


async def test_claimed_child_logs_claimed_wait_ms(servicers, metric_reader, caplog):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    svc._warm_pool.on_request()
    svc._warm_pool.maybe_refill()
    with caplog.at_level(logging.DEBUG, logger="app.handlers.servicer"):
        resp = await svc.ExecuteFormula(_req("result = {'v': 1}"), ctx_with(OWNER_HEADERS))
    assert resp.success, resp.error
    assert [r for r in caplog.records if hasattr(r, "claimed_wait_ms")]
    assert _count(metric_reader, exit_reason="success", path="warm") == 1


async def test_tick_one_refusal_records_no_queue_wait(servicers, metric_reader):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    ctx = ctx_with(OWNER_HEADERS)
    ctx.time_remaining = MagicMock(return_value=5.55)
    resp = await svc.ExecuteFormula(_req("result = {'v': 1}"), ctx)
    assert resp.success is False
    assert resp.exit_reason == indicators_pb2.SANDBOX_EXIT_REASON_TIMEOUT
    assert not _data_points(metric_reader, "indicators.sandbox.queue_wait")
    assert svc._sandbox_sem.in_use == 0 and _pooled(svc) is None


# ── AC-2 ────────────────────────────────────────────────────────────────────────────────────────
async def test_warm_child_is_single_use_across_users(servicers, metric_reader):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    first_pid = (await _ready(svc)).sandbox.proc.pid
    r1 = await svc.ExecuteFormula(_req("LEAK = 42\nresult = {'v': 1}"), ctx_with(OWNER_HEADERS))
    assert r1.success, r1.error
    await _ready(svc)
    assert pid_gone(first_pid)
    r2 = await svc.ExecuteFormula(_req("result = {'v': LEAK}"), ctx_with(OTHER_HEADERS))
    assert r2.success is False and r2.exit_reason == _REASON
    assert "LEAK" in r2.stderr
    assert _paths(metric_reader) == {"warm": 2}


# ── AC-3 ────────────────────────────────────────────────────────────────────────────────────────
@pytest.mark.parametrize(
    ("src", "kw", "reason"),
    [
        (
            "import numpy\n_os = numpy.lib._datasource.os\n"
            "fd = _os.open('/proc/1/environ', _os.O_RDONLY)\nresult = {'v': 1}",
            {},
            indicators_pb2.SANDBOX_EXIT_REASON_RUNTIME_ERROR,
        ),
        ("import socket\nresult = {'v': 1}", {}, indicators_pb2.SANDBOX_EXIT_REASON_IMPORT_BLOCKED),
        (
            "import numpy as np\na = np.ones(64 * 1024 * 1024)\nresult = {'v': 1}",
            {},
            indicators_pb2.SANDBOX_EXIT_REASON_MEMORY_EXCEEDED,
        ),
        (
            "while True:\n    pass",
            {"timeout_ms_override": 1000},
            indicators_pb2.SANDBOX_EXIT_REASON_TIMEOUT,
        ),
    ],
    ids=["proc-environ", "socket", "alloc-512mib", "infinite-loop"],
)
async def test_warm_attack_matrix(servicers, metric_reader, src, kw, reason):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "numpy,math"}))
    await _ready(svc)
    resp = await svc.ExecuteFormula(_req(src, **kw), ctx_with(OWNER_HEADERS))
    assert resp.success is False
    assert resp.exit_reason == reason, (resp.error, resp.stderr[-300:])
    assert _paths(metric_reader) == {"warm": 1}


# ── AC-4 ────────────────────────────────────────────────────────────────────────────────────────
@pytest.mark.skipif(os.geteuid() != 0, reason="distinct-UID drop needs root (AC-4)")
async def test_ready_child_uid_is_65534(servicers):
    svc = servicers(_watcher())
    child = await _ready(svc)
    assert proc_uids(child.sandbox.proc.pid) == [str(sandbox._SANDBOX_UID)] * 2


# ── AC-5 ────────────────────────────────────────────────────────────────────────────────────────
async def test_fifth_request_waits_and_runs_cold(servicers, monkeypatch):
    calls, lock = [], threading.Lock()

    def double(**kwargs):
        child = kwargs.get("child")
        with lock:
            calls.append(child is not None)
        if child is not None:
            sandbox._killpg(child.proc)
            child.proc.communicate()
        time.sleep(0.4)
        return SandboxResult(True, {"v": 1}, "", "", 400, 0, "", "success")

    monkeypatch.setattr(sandbox, "execute_formula", double)
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    queued = []
    tasks = [
        asyncio.create_task(svc.ExecuteFormula(_req("result = 1"), ctx_with(OWNER_HEADERS)))
        for _ in range(5)
    ]
    await asyncio.sleep(0.05)
    queued.append(svc._sandbox_sem._queued)
    assert svc._sandbox_sem.in_use == 4
    results = await asyncio.gather(*tasks)
    assert all(r.success for r in results)
    assert queued == [1]
    assert calls[-1] is False


# ── AC-6 ────────────────────────────────────────────────────────────────────────────────────────
async def test_replacement_ready_within_10s(servicers):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    first = await _ready(svc)
    resp = await svc.ExecuteFormula(_req("result = {'v': 1}"), ctx_with(OWNER_HEADERS))
    assert resp.success
    await until(
        lambda: (
            _pooled(svc) is not None and _pooled(svc) is not first and _pooled(svc).state == READY
        ),
        timeout=10,
    )


# ── AC-7 ────────────────────────────────────────────────────────────────────────────────────────
async def test_50_requests_never_exceed_four_live_children(servicers):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    lim = svc._sandbox_sem
    before = live_session_leaders()
    stop, peak, in_use_peak = threading.Event(), [0], [0]

    def sample():
        while not stop.is_set():
            peak[0] = max(peak[0], live_session_leaders() - before)
            time.sleep(0.002)

    sampler = threading.Thread(target=sample)
    sampler.start()

    async def one(i):
        await asyncio.sleep(i * 0.02)
        resp = await svc.ExecuteFormula(_req("result = {'v': 1}"), ctx_with(OWNER_HEADERS))
        in_use_peak[0] = max(in_use_peak[0], lim.in_use)
        return resp

    try:
        results = await asyncio.gather(*(one(i) for i in range(50)))
    finally:
        stop.set()
        sampler.join()
    assert all(r.success for r in results)
    assert peak[0] <= 4 and in_use_peak[0] <= 4


# ── AC-8 ────────────────────────────────────────────────────────────────────────────────────────
@pytest.mark.parametrize("wait_ready", [True, False], ids=["ready", "prestarting"])
async def test_switch_off_returns_to_cold_without_restart(servicers, metric_reader, wait_ready):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    if wait_ready:
        child = await _ready(svc)
    else:
        svc._warm_pool.on_request()
        svc._warm_pool.maybe_refill()
        child = _pooled(svc)
    _flip(svc, **{"sandbox.warm_pool_enabled": False})
    assert child.state == RETIRED
    await until(lambda: pid_gone(child.sandbox.proc.pid))
    for _ in range(10):
        resp = await svc.ExecuteFormula(_req("result = {'v': 1}"), ctx_with(OWNER_HEADERS))
        assert resp.success
        assert _pooled(svc) is None
    assert _paths(metric_reader) == {"cold": 10}


async def test_switch_off_while_claimed_runs_cold_in_the_same_slot(servicers, metric_reader):
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    svc._warm_pool.on_request()
    svc._warm_pool.maybe_refill()
    child = _pooled(svc)
    task = asyncio.create_task(
        svc.ExecuteFormula(_req("result = {'v': 1}"), ctx_with(OWNER_HEADERS))
    )
    await asyncio.sleep(0)
    assert child.slot_owner == CLAIMER
    _flip(svc, **{"sandbox.warm_pool_enabled": False})
    resp = await task
    assert resp.success, resp.error
    assert _paths(metric_reader) == {"cold": 1}
    await until(lambda: svc._sandbox_sem.in_use == 0)


# ── AC-9 ────────────────────────────────────────────────────────────────────────────────────────
async def test_allowed_imports_change_retires_and_binds_next_run(servicers):
    svc = servicers(_watcher())
    old = await _ready(svc)
    _flip(svc, **{"sandbox.allowed_imports": "numpy,math"})
    await until(lambda: pid_gone(old.sandbox.proc.pid))
    new = await _ready(svc)
    assert new.key[0] == frozenset({"numpy", "math"})
    resp = await svc.ExecuteFormula(
        _req("import pandas\nresult = {'v': 1}"), ctx_with(OWNER_HEADERS)
    )
    assert resp.exit_reason == indicators_pb2.SANDBOX_EXIT_REASON_IMPORT_BLOCKED


# ── AC-11 ───────────────────────────────────────────────────────────────────────────────────────
async def test_default_switch_starts_no_child(servicers, metric_reader):
    svc = servicers(snapshot_watcher(**{"sandbox.allowed_imports": "math"}))
    before = live_session_leaders()
    for _ in range(5):
        resp = await svc.ExecuteFormula(_req("result = {'v': 1}"), ctx_with(OWNER_HEADERS))
        assert resp.success
        assert live_session_leaders() <= before and _pooled(svc) is None
    assert _paths(metric_reader) == {"cold": 5}


# ── 310 trap: the startup probe and self-test stay cold and latch nothing ───────────────────────
async def test_startup_probe_stays_cold_and_latches_nothing_with_pool_on(servicers, monkeypatch):
    loop = asyncio.get_running_loop()
    monkeypatch.setattr(telemetry, "_memory_watchdog_observable", None)
    await loop.run_in_executor(None, sandbox_probe.run_startup_probe)
    without_pool = telemetry._memory_watchdog_observable
    monkeypatch.setattr(telemetry, "_memory_watchdog_observable", None)
    svc = servicers(_watcher(**{"sandbox.allowed_imports": "math"}))
    child = await _ready(svc)
    seen_before = set(sandbox._ONCE_SEEN)
    await loop.run_in_executor(None, sandbox_probe.run_startup_probe)
    assert telemetry._memory_watchdog_observable == without_pool
    assert {k for k in sandbox._ONCE_SEEN if k.startswith("warm_pool")} == {
        k for k in seen_before if k.startswith("warm_pool")
    }
    assert _pooled(svc) is child and child.state == READY
