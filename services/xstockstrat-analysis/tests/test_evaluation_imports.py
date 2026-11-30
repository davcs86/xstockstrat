"""Feature 369: the names the job modules import across module seams exist and are callable."""

import pytest

from app.engine import live_loop
from app.handlers import servicer
from app.services import evaluator


@pytest.mark.parametrize(
    "module,name",
    [
        (servicer, "_definition_fingerprint"),
        (servicer, "_formula_digest"),
        (servicer, "_evidence_fingerprint"),
        (servicer, "_fetch_historical_fundamentals_paged"),
        (servicer, "_row_to_strategy_definition"),
        (servicer, "default_cooldown_days"),
        (servicer, "blend_strategy_id"),
        (live_loop, "_apply_transition"),
        (live_loop, "_replay_state"),
        (live_loop, "strategy_symbols"),
        (evaluator, "_is_transient_formula_error"),
        (evaluator, "FormulaExecutionError"),
        (evaluator, "trace_rule"),
    ],
)
def test_the_seam_name_exists_and_is_callable(module, name):
    assert callable(getattr(module, name))


def test_the_unreadable_codes_are_a_tuple_of_status_codes():
    codes = evaluator.UNREADABLE_FORMULA_CODES
    assert isinstance(codes, tuple) and codes
