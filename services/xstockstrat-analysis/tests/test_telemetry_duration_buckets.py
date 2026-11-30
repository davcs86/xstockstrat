"""Seconds-unit histograms export second-scale buckets (feature 380)."""

import pytest

from app import telemetry
from tests import test_telemetry

metric_reader = test_telemetry.metric_reader


def _point(reader, name):
    data = reader.get_metrics_data()
    for rm in data.resource_metrics if data else []:
        for sm in rm.scope_metrics:
            for m in sm.metrics:
                if m.name == name:
                    return m.data.data_points[0]
    raise AssertionError(f"{name} was not exported")


def _upper_edge(point):
    bounds = list(point.explicit_bounds)
    for i, count in enumerate(point.bucket_counts):
        if count:
            return bounds[i] if i < len(bounds) else None
    raise AssertionError("no bucket counted the observation")


@pytest.mark.parametrize(
    "record, name",
    [
        (telemetry.record_live_loop_cycle_duration, "analysis.live_loop.cycle.duration"),
        (
            telemetry.record_evaluation_formula_duration,
            "analysis.evaluation.formula_call.duration",
        ),
    ],
)
def test_ac6_seconds_histograms_export_the_seconds_buckets(metric_reader, record, name):
    record(0.3)
    point = _point(metric_reader, name)
    assert list(point.explicit_bounds) == telemetry.DURATION_BUCKETS_S
    assert _upper_edge(point) <= 1


def test_every_seconds_histogram_has_explicit_buckets():
    seconds = [
        v
        for v in vars(telemetry).values()
        if isinstance(v, telemetry.Histogram) and v._kwargs.get("unit") == "s"
    ]
    assert seconds
    missing = [h._name for h in seconds if not h._kwargs.get("explicit_bucket_boundaries_advisory")]
    assert missing == [], f"seconds-unit histograms on the SDK default buckets: {missing}"
