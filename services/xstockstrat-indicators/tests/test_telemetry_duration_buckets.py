"""Seconds-unit histograms export second-scale buckets (feature 380)."""

from app import telemetry
from tests import test_telemetry

metric_reader = test_telemetry.metric_reader


def _metric(reader, name):
    data = reader.get_metrics_data()
    for rm in data.resource_metrics if data else []:
        for sm in rm.scope_metrics:
            for m in sm.metrics:
                if m.name == name:
                    return m
    raise AssertionError(f"{name} was not exported")


def _upper_edge(point, value):
    """Upper edge of the bucket holding the single observation `value` (None for +Inf)."""
    bounds = list(point.explicit_bounds)
    for i, count in enumerate(point.bucket_counts):
        if count:
            return bounds[i] if i < len(bounds) else None
    raise AssertionError(f"no bucket counted {value}")


def _point_for(reader, name, exit_reason):
    for p in _metric(reader, name).data.data_points:
        if p.attributes.get(telemetry.KEY_EXIT_REASON) == exit_reason:
            return p
    raise AssertionError(f"no {name} point for exit_reason {exit_reason}")


def test_ac1_sub_second_run_lands_below_one_second(metric_reader):
    telemetry.record_sandbox_execution("success", 0.3, "cold")
    point = _point_for(metric_reader, "indicators.sandbox.duration", "success")
    assert _upper_edge(point, 0.3) <= 1


def test_ac2_four_seconds_is_separated_and_within_two_and_a_half_to_five(metric_reader):
    telemetry.record_sandbox_execution("success", 0.3, "cold")
    telemetry.record_sandbox_execution("timeout", 4, "cold")
    fast = _upper_edge(_point_for(metric_reader, "indicators.sandbox.duration", "success"), 0.3)
    slow = _upper_edge(_point_for(metric_reader, "indicators.sandbox.duration", "timeout"), 4)
    assert fast != slow
    assert 2.5 < slow <= 5


def test_ac3_default_timeout_plus_grace_has_a_finite_edge(metric_reader):
    telemetry.record_sandbox_execution("timeout", 10, "cold")
    edge = _upper_edge(_point_for(metric_reader, "indicators.sandbox.duration", "timeout"), 10)
    assert edge is not None


def test_ac4_name_unit_and_exit_reason_are_unchanged(metric_reader):
    telemetry.record_sandbox_execution("success", 0.3, "cold")
    metric = _metric(metric_reader, "indicators.sandbox.duration")
    assert metric.unit == "s"
    assert [p.attributes[telemetry.KEY_EXIT_REASON] for p in metric.data.data_points] == ["success"]


def test_ac6_sandbox_histograms_export_the_seconds_buckets(metric_reader):
    telemetry.record_sandbox_execution("success", 0.3, "cold")
    telemetry.record_sandbox_queue_wait(0.3)
    for name in ("indicators.sandbox.duration", "indicators.sandbox.queue_wait"):
        point = _metric(metric_reader, name).data.data_points[0]
        assert list(point.explicit_bounds) == telemetry.DURATION_BUCKETS_S
        assert _upper_edge(point, 0.3) <= 1


def test_every_seconds_histogram_has_explicit_buckets():
    seconds = [
        v
        for v in vars(telemetry).values()
        if isinstance(v, telemetry.Histogram) and v._kwargs.get("unit") == "s"
    ]
    assert seconds
    missing = [h._name for h in seconds if not h._kwargs.get("explicit_bucket_boundaries_advisory")]
    assert missing == [], f"seconds-unit histograms on the SDK default buckets: {missing}"
