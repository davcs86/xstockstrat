"""Feature 375 — GetIndicatorSeries resolves per-sector overrides for the symbol's current sector.
Stored rsi.period 20, override default 14, TECHNOLOGY 10; the echo stub returns the period used."""

from unittest.mock import AsyncMock, MagicMock

import pytest
from gen.analysis.v1 import analysis_pb2
from gen.common.v1 import common_pb2
from gen.indicators.v1 import indicators_pb2
from gen.marketdata.v1 import marketdata_pb2

from .test_analysis_servicer import _owned_ctx, _row_for, make_servicer
from .test_sector_params import TECH, _echo_stub, _rsi_definition, _Unavailable

ENERGY = common_pb2.Sector.SECTOR_ENERGY


def _definition():
    d = _rsi_definition({TECH: 10.0}, default=14.0)
    d.strategy_id = "s1"
    d.components[0].params["period"] = 20.0
    return d


def _svc(definition, sector=None, sector_exc=None):
    svc = make_servicer()
    svc._strategies_repo = AsyncMock()
    svc._strategies_repo.get_by_owner_and_id = AsyncMock(return_value=_row_for(definition))
    svc._indicators = _echo_stub()
    svc._marketdata = MagicMock()
    if sector_exc is not None:
        svc._marketdata.GetCurrentSector = AsyncMock(side_effect=sector_exc)
    else:
        svc._marketdata.GetCurrentSector = AsyncMock(
            return_value=marketdata_pb2.GetCurrentSectorResponse(
                sectors=[marketdata_pb2.SymbolSector(symbol="XYZ", sector=sector)]
            )
        )
    return svc


async def _series(svc, symbol="XYZ"):
    req = analysis_pb2.GetIndicatorSeriesRequest(
        strategy_id="s1", symbol=symbol, closes=[100.0] * 30
    )
    resp = await svc.GetIndicatorSeries(req, _owned_ctx())
    return {c.ref_name: c for c in resp.components}


def _periods(component):
    (value,) = [s for s in component.series if s.name == "value"]
    return {p.value for p in value.values if p.HasField("value")}


@pytest.mark.asyncio
async def test_ac1_technology_uses_the_sector_value():
    comps = await _series(_svc(_definition(), sector=TECH))
    assert _periods(comps["rsi"]) == {10.0}


@pytest.mark.asyncio
async def test_ac2_sector_without_entry_uses_default():
    comps = await _series(_svc(_definition(), sector=ENERGY), symbol="OILCO")
    assert _periods(comps["rsi"]) == {14.0}


@pytest.mark.asyncio
async def test_ac3_lookup_failure_uses_default_without_error():
    comps = await _series(_svc(_definition(), sector_exc=_Unavailable()))
    assert comps["rsi"].error == ""
    assert _periods(comps["rsi"]) == {14.0}


@pytest.mark.asyncio
async def test_ac4_no_overrides_unchanged_and_no_sector_rpc():
    d = _definition()
    del d.sector_param_overrides[:]
    svc = _svc(d, sector=TECH)
    comps = await _series(svc)
    assert _periods(comps["rsi"]) == {20.0}
    assert svc._marketdata.GetCurrentSector.await_count == 0


@pytest.mark.asyncio
async def test_ac5_first_value_bars_follows_resolved_params():
    comps = await _series(_svc(_definition(), sector=TECH))
    assert comps["rsi"].first_value_bars == 11


@pytest.mark.asyncio
async def test_ac6_failing_component_does_not_affect_override():
    d = _definition()
    d.components.add(
        ref_name="bad", kind=analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA, formula_id="f-bad"
    )
    svc = _svc(d, sector=TECH)
    svc._indicators.GetFormula = AsyncMock(
        return_value=indicators_pb2.FormulaDefinition(formula_id="f-bad", name="bad")
    )
    svc._indicators.ExecuteFormula = AsyncMock(side_effect=RuntimeError("formula boom"))
    comps = await _series(svc)
    assert comps["bad"].error != ""
    assert _periods(comps["rsi"]) == {10.0}
