"""Feature 368 — data-stage counters: closed label sets, no forbidden key, host.provider."""

import pytest

from app import telemetry
from tests import test_telemetry
from tests.test_telemetry_allowlist import FORBIDDEN_KEYS, _keys_by_instrument

metric_reader = test_telemetry.metric_reader

# (instrument, helper name, {label key: closed values})
_CASES = [
    (
        "analysis.data_stage.symbols",
        "record_data_stage_symbol",
        {"verdict": ["covered", "no_vendor_data", "fetch_failed"]},
    ),
    (
        "analysis.data_stage.fundamentals",
        "record_data_stage_fundamentals",
        {"state": ["fresh", "stale", "unavailable"]},
    ),
    (
        "analysis.data_stage.backfills",
        "record_data_stage_backfill",
        {"kind": ["history", "final"], "outcome": ["written", "empty", "skipped", "failed"]},
    ),
    (
        "analysis.data_stage.filings",
        "record_data_stage_filings",
        {"outcome": ["written", "empty", "skipped", "failed", "disabled", "error"]},
    ),
    (
        "analysis.data_stage.snapshot_users",
        "record_data_stage_snapshot_user",
        {"outcome": ["ok", "failed"]},
    ),
    ("analysis.data_stage.holes_confirmed", "record_data_stage_hole", {"kind": ["short", "long"]}),
    (
        "analysis.data_stage.fetch_deferred",
        "record_data_stage_fetch_deferred",
        {"reason": ["rpc", "symbol", "budget"]},
    ),
    (
        "analysis.data_stage.finality",
        "record_data_stage_finality",
        {"result": ["match", "drift", "adjusted", "unavailable"]},
    ),
]
_INSTRUMENTS = {name for name, _, _ in _CASES}


def _combos(labels):
    keys = list(labels)
    if len(keys) == 1:
        return [{keys[0]: v} for v in labels[keys[0]]]
    return [{keys[0]: a, keys[1]: b} for a in labels[keys[0]] for b in labels[keys[1]]]


def _points(reader, name):
    data = reader.get_metrics_data()
    return [
        p
        for rm in (data.resource_metrics if data else [])
        for sm in rm.scope_metrics
        for m in sm.metrics
        if m.name == name
        for p in m.data.data_points
    ]


@pytest.mark.parametrize(("name", "helper", "labels"), _CASES, ids=[c[0] for c in _CASES])
def test_each_helper_adds_one_per_closed_value(metric_reader, name, helper, labels):
    for combo in _combos(labels):
        getattr(telemetry, helper)(*combo.values())
    points = {
        tuple(sorted(dict(p.attributes).items())): p.value for p in _points(metric_reader, name)
    }
    assert points == {tuple(sorted(c.items())): 1 for c in _combos(labels)}


def test_no_forbidden_or_identity_key(metric_reader):
    for _, helper, labels in _CASES:
        for combo in _combos(labels):
            getattr(telemetry, helper)(*combo.values())
    collected = _keys_by_instrument(metric_reader)
    assert _INSTRUMENTS <= set(collected)
    for name in _INSTRUMENTS:
        assert not collected[name] & (FORBIDDEN_KEYS | {"symbol", "user_id", "run_id"}), name


def test_data_stage_instruments_carry_host_provider(otel_reset, monkeypatch):
    from opentelemetry.proto.collector.metrics.v1 import metrics_service_pb2

    from app.telemetry import init_telemetry

    monkeypatch.setenv("HOST_PROVIDER", "homelab")
    srv, seen = test_telemetry._start_body_receiver()
    try:
        test_telemetry._enable(monkeypatch, srv)
        init_telemetry()
        for _, helper, labels in _CASES:
            getattr(telemetry, helper)(*_combos(labels)[0].values())
        test_telemetry._flush_all()
    finally:
        srv.shutdown()
        srv.server_close()
    found: dict[str, list] = {}
    for path, _auth, body in seen:
        if path != "/otlp/v1/metrics":
            continue
        req = metrics_service_pb2.ExportMetricsServiceRequest()
        req.ParseFromString(body)
        for rm in req.resource_metrics:
            for sm in rm.scope_metrics:
                for m in sm.metrics:
                    if m.name.startswith("analysis.data_stage."):
                        found.setdefault(m.name, []).extend(m.sum.data_points)
    assert set(found) == _INSTRUMENTS
    for name, dps in found.items():
        assert dps, name
        for dp in dps:
            assert "host.provider" in {a.key for a in dp.attributes}, name
