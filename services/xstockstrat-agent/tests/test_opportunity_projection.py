"""feature 185 FR-6 — Opportunity descriptor-parity for the agent's list_opportunities projection.

There was no descriptor-parity test for ``_opportunity_to_dict`` before this feature, so the
projection had silently drifted (it omitted ``valid_until`` and ``signal_confidence``). Step 11
back-filled those two and added ``data_unavailable``, so EVERY non-deprecated ``Opportunity`` proto
field is projected. A field marked ``[deprecated = true]`` in the descriptor (``sparkline``, 17) is
excluded from both the projection and this guard — that is the only opt-out. This guard (mirroring
test_backtest_view.py::test_summary_key_set_covers_every_proto_field) fails the moment a new proto
field is added to the shared message without a matching projection.

AGENT-2: the ``gen.*`` proto import is in-function so the module stays import-pure.
"""

from datetime import UTC, datetime

from app.client import _opportunity_to_dict


def _full_opportunity(analysis_pb2):
    """An Opportunity with EVERY field (incl. all explicit-presence ones) populated, so the
    projected key set equals the union of keys ``_opportunity_to_dict`` can ever emit."""
    o = analysis_pb2.Opportunity(
        symbol="AAPL",
        action=analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER,
        conviction=0.5,
        passing_conditions=1,
        total_conditions=2,
        thesis="t",
        strategy_id="s",
        source="uw",
        opportunity_key="u1|AAPL|s",
        provenance=["watchlist"],
        muted=False,
        data_unavailable=True,
        live_price=1.0,
        change_pct=0.1,
        target_price=2.0,
        stop_price=0.5,
        signal_confidence=0.9,
        composite_score=0.512,  # feature 199
        symbol_score=1.20,  # feature 200
        fundamentals_unavailable=True,  # feature 215
        fundamentals_gap=analysis_pb2.FUNDAMENTALS_GAP_ETF,  # feature 215
        formula_unreadable=True,  # feature 289
        session_date="2026-12-15",  # feature 385
    )
    o.sparkline.append(analysis_pb2.SparklinePoint(close=1.0))
    o.conditions.append(analysis_pb2.ConditionEval(ref_name="c"))
    o.valid_until.FromDatetime(datetime(2999, 1, 1, tzinfo=UTC))
    return o


def _non_deprecated_fields(analysis_pb2) -> set[str]:
    return {
        name
        for name, f in analysis_pb2.Opportunity.DESCRIPTOR.fields_by_name.items()
        if not f.GetOptions().deprecated
    }


def test_opportunity_projection_covers_every_proto_field():
    from gen.analysis.v1 import analysis_pb2  # in-function per AGENT-2 — the module stays pure

    emitted = set(_opportunity_to_dict(_full_opportunity(analysis_pb2), analysis_pb2))
    assert emitted == _non_deprecated_fields(analysis_pb2)


def test_guard_has_teeth():
    from gen.analysis.v1 import analysis_pb2

    emitted = set(_opportunity_to_dict(_full_opportunity(analysis_pb2), analysis_pb2))
    # Dropping any projected field must break parity — proving a newly-added proto field would too.
    assert (emitted - {"data_unavailable"}) != _non_deprecated_fields(analysis_pb2)


def test_deprecated_sparkline_is_never_projected():
    """@AC-2 (feature 322) — sparkline (field 17) is deprecated and, even when populated, never
    reaches the projection."""
    from gen.analysis.v1 import analysis_pb2

    assert analysis_pb2.Opportunity.DESCRIPTOR.fields_by_name["sparkline"].GetOptions().deprecated
    o = _full_opportunity(analysis_pb2)
    assert len(o.sparkline) == 1
    assert "sparkline" not in _opportunity_to_dict(o, analysis_pb2)


def test_composite_score_projected_with_value_and_omitted_when_unset():
    """@AC-9 (feature 199) — composite_score reaches the projection with its value, and an
    opportunity with no composite_score (NULL) omits the key entirely (never a fabricated 0.0)."""
    from gen.analysis.v1 import analysis_pb2

    present = _opportunity_to_dict(_full_opportunity(analysis_pb2), analysis_pb2)
    assert present["composite_score"] == 0.512

    bare = analysis_pb2.Opportunity(symbol="X", opportunity_key="u1|X|s")
    projected = _opportunity_to_dict(bare, analysis_pb2)
    assert "composite_score" not in projected


def test_symbol_score_projected_with_value_and_omitted_when_unset():
    """@AC-9 (feature 200) — symbol_score reaches the projection with its value (so the agent can
    compare symbols), and an opportunity with no symbol_score (NULL) omits the key entirely (never a
    fabricated 0.0)."""
    from gen.analysis.v1 import analysis_pb2

    present = _opportunity_to_dict(_full_opportunity(analysis_pb2), analysis_pb2)
    assert present["symbol_score"] == 1.20

    bare = analysis_pb2.Opportunity(symbol="X", opportunity_key="u1|X|s")
    projected = _opportunity_to_dict(bare, analysis_pb2)
    assert "symbol_score" not in projected


def test_fundamentals_skip_row_projection():
    """@AC-4 (feature 215) — a non-actionable skip row projects its marker and gap label by name,
    keeps action UNSPECIFIED, and omits composite_score (never a fabricated 0.0)."""
    from gen.analysis.v1 import analysis_pb2

    skip = analysis_pb2.Opportunity(
        symbol="SCHD",
        action=analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED,
        strategy_id="s",
        opportunity_key="u1|SCHD|s",
        fundamentals_unavailable=True,
        fundamentals_gap=analysis_pb2.FUNDAMENTALS_GAP_ETF,
    )
    d = _opportunity_to_dict(skip, analysis_pb2)
    assert d["fundamentals_unavailable"] is True
    assert d["fundamentals_gap"] == "FUNDAMENTALS_GAP_ETF"
    assert d["action"] == "OPPORTUNITY_ACTION_TAG_UNSPECIFIED"
    assert "composite_score" not in d


def test_formula_unreadable_projected_true_and_false():
    """@AC-6 (feature 289) — the formula_unreadable marker is projected as True on a marked row and
    False on a default one, independently of data_unavailable and fundamentals_unavailable."""
    from gen.analysis.v1 import analysis_pb2

    marked = analysis_pb2.Opportunity(
        symbol="MYSZ",
        action=analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED,
        strategy_id="s-1",
        opportunity_key="u1|MYSZ|s-1",
        formula_unreadable=True,
    )
    d = _opportunity_to_dict(marked, analysis_pb2)
    assert d["formula_unreadable"] is True
    assert d["data_unavailable"] is False
    assert d["fundamentals_unavailable"] is False

    bare = _opportunity_to_dict(analysis_pb2.Opportunity(symbol="X"), analysis_pb2)
    assert bare["formula_unreadable"] is False

    unavailable = _opportunity_to_dict(
        analysis_pb2.Opportunity(symbol="GME", data_unavailable=True), analysis_pb2
    )
    assert unavailable["data_unavailable"] is True
    assert unavailable["formula_unreadable"] is False


def test_session_date_is_projected_verbatim():
    # feature 385 (AC-16, AC-68): a mechanical projection, empty until 381 maps the projection rows.
    from gen.analysis.v1 import analysis_pb2  # in-function per AGENT-2 — the module stays pure

    d = _opportunity_to_dict(_full_opportunity(analysis_pb2), analysis_pb2)
    assert d["session_date"] == "2026-12-15"
    bare = _opportunity_to_dict(analysis_pb2.Opportunity(symbol="X"), analysis_pb2)
    assert bare["session_date"] == ""
