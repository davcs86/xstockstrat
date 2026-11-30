"""Feature 369: `resolve_cooldown_days`, the live loop's re-entry and exit cooldowns."""

from gen.analysis.v1 import analysis_pb2

from app.services.cooldown import resolve_cooldown_days


def test_unset_fields_take_the_defaults():
    assert resolve_cooldown_days(analysis_pb2.StrategyDefinition(), 31, 3) == (31, 3)


def test_an_explicit_zero_is_never_replaced_by_the_default():
    d = analysis_pb2.StrategyDefinition(cooldown_days=0, exit_cooldown_days=0)
    assert resolve_cooldown_days(d, 31, 3) == (0, 0)


def test_explicit_values_are_returned():
    d = analysis_pb2.StrategyDefinition(cooldown_days=5, exit_cooldown_days=2)
    assert resolve_cooldown_days(d, 31, 3) == (5, 2)
