"""Feature 369 — evaluation instruments: closed label sets, no identity key, host.provider."""

import pytest

from app import telemetry
from tests import test_telemetry
from tests.test_data_stage_telemetry import _combos, _points
from tests.test_telemetry_allowlist import FORBIDDEN_KEYS, _keys_by_instrument

metric_reader = test_telemetry.metric_reader

# (counter, helper name, {label key: closed values})
_COUNTERS = [
    (
        "analysis.evaluation.strategies",
        "record_evaluation_strategy",
        {
            "outcome": [
                "ok",
                "formula_unreadable",
                "evaluation_failed",
                "defect",
                "data_unavailable",
                "deferred",
                "unrun",
            ]
        },
    ),
    (
        "analysis.evaluation.symbols",
        "record_evaluation_symbol",
        {
            "outcome": [
                "complete",
                "incomplete",
                "superseded",
                "over_budget",
                "yielded",
                "disabled",
            ]
        },
    ),
    (
        "analysis.evaluation.indicator_calls",
        "record_evaluation_indicator_call",
        {"kind": ["builtin", "builtin_memo_hit", "formula", "formula_memo_hit", "get_formula"]},
    ),
    (
        "analysis.evaluation.outbox",
        "record_evaluation_outbox",
        {"state": ["pending", "suppressed"]},
    ),
    (
        "analysis.evaluation.parity",
        "record_evaluation_parity",
        {
            "aspect": ["transition", "readiness"],
            "result": [
                "match",
                "mismatch",
                "carried",
                "reconverged",
                "new_only",
                "not_comparable",
            ],
        },
    ),
]
# (instrument, call) for the label-free ones
_UNLABELLED = [
    (
        "analysis.evaluation.sector_unconfigured",
        lambda: telemetry.record_evaluation_sector_unconfigured(),
    ),
    (
        "analysis.evaluation.formula_call.duration",
        lambda: telemetry.record_evaluation_formula_duration(0.2),
    ),
    ("analysis.evaluation.run_drain", lambda: telemetry.record_evaluation_run_drain(600.0)),
]
_INSTRUMENTS = {name for name, _, _ in _COUNTERS} | {name for name, _ in _UNLABELLED}


def _drive_all():
    for _, helper, labels in _COUNTERS:
        for combo in _combos(labels):
            getattr(telemetry, helper)(*combo.values())
    for _, call in _UNLABELLED:
        call()


@pytest.mark.parametrize(("name", "helper", "labels"), _COUNTERS, ids=[c[0] for c in _COUNTERS])
def test_each_counter_adds_one_per_closed_value(metric_reader, name, helper, labels):
    for combo in _combos(labels):
        getattr(telemetry, helper)(*combo.values())
    points = {
        tuple(sorted(dict(p.attributes).items())): p.value for p in _points(metric_reader, name)
    }
    assert points == {tuple(sorted(c.items())): 1 for c in _combos(labels)}


def test_the_outbox_and_parity_counters_take_a_count(metric_reader):
    telemetry.record_evaluation_outbox("pending", n=3)
    telemetry.record_evaluation_parity("transition", "match", n=4)
    assert [p.value for p in _points(metric_reader, "analysis.evaluation.outbox")] == [3]
    assert [p.value for p in _points(metric_reader, "analysis.evaluation.parity")] == [4]


@pytest.mark.parametrize(("name", "call"), _UNLABELLED, ids=[u[0] for u in _UNLABELLED])
def test_each_unlabelled_instrument_records_one_point(metric_reader, name, call):
    call()
    (point,) = _points(metric_reader, name)
    assert dict(point.attributes) == {}
    assert getattr(point, "count", getattr(point, "value", None)) == 1


def test_no_forbidden_or_identity_key(metric_reader):
    _drive_all()
    collected = _keys_by_instrument(metric_reader)
    assert _INSTRUMENTS <= set(collected)
    identity = {"symbol", "user_id", "strategy_id", "run_id"}
    for name in _INSTRUMENTS:
        assert not collected[name] & (FORBIDDEN_KEYS | identity), name


def test_evaluation_instruments_carry_host_provider(otel_reset, monkeypatch):
    from opentelemetry.proto.collector.metrics.v1 import metrics_service_pb2

    from app.telemetry import init_telemetry

    monkeypatch.setenv("HOST_PROVIDER", "homelab")
    srv, seen = test_telemetry._start_body_receiver()
    try:
        test_telemetry._enable(monkeypatch, srv)
        init_telemetry()
        _drive_all()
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
                    if m.name.startswith("analysis.evaluation."):
                        found.setdefault(m.name, []).extend(
                            m.sum.data_points or m.histogram.data_points
                        )
    assert set(found) == _INSTRUMENTS
    for name, dps in found.items():
        assert dps, name
        for dp in dps:
            assert "host.provider" in {a.key for a in dp.attributes}, name
