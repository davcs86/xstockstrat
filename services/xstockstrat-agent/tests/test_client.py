"""Tests for app/client.py — gRPC client helpers."""

import asyncio
import json
import logging
import time
from pathlib import Path
from unittest.mock import AsyncMock, MagicMock, patch

import grpc
import pytest

from app import client
from tests.conftest import HANG_GUARD_S

_ROLE_WIRE_PATH = (
    Path(__file__).resolve().parents[3] / "scripts" / "testdata" / "identity-role-wire-vectors.json"
)
ROLE_WIRE = json.loads(_ROLE_WIRE_PATH.read_text(encoding="utf-8"))


def test_metadata_never_includes_secret():
    """_metadata() never attaches a header (feature 097; MCP_AGENT_SECRET gone in 147)."""
    assert client._metadata() == []


def test_client_module_has_no_mcp_agent_secret():
    """Feature 147: MCP_AGENT_SECRET is fully removed from the client module."""
    assert not hasattr(client, "MCP_AGENT_SECRET")


def test_iso_to_timestamp_utc():
    """ISO Z string converts to Timestamp with correct seconds."""
    ts = client._iso_to_timestamp("2026-05-01T00:00:00Z")
    assert ts.seconds == 1777593600


def test_iso_to_timestamp_offset():
    """ISO string with offset converts correctly."""
    ts = client._iso_to_timestamp("2026-05-01T01:00:00+01:00")
    assert ts.seconds == 1777593600


def test_severity_map_coverage():
    """All expected severity levels are mapped to non-zero ints."""
    for level in ("info", "warning", "error", "critical"):
        assert client._SEVERITY_MAP[level] > 0


@pytest.mark.asyncio
async def test_emit_alert_sends_grpc_call():
    """emit_alert calls EmitAlert on the NotifyService stub."""
    mock_resp = MagicMock()
    mock_resp.alert_id = "alert-123"

    mock_stub = MagicMock()
    mock_stub.EmitAlert = AsyncMock(return_value=mock_resp)

    channel_cm = MagicMock()
    channel_cm.__aenter__ = AsyncMock(return_value=MagicMock())
    channel_cm.__aexit__ = AsyncMock(return_value=False)

    with patch("app.client.mtls") as mock_grpc:
        mock_grpc.secure_channel.return_value = channel_cm

        from gen.notify.v1 import notify_pb2_grpc  # type: ignore

        with patch.object(notify_pb2_grpc, "NotifyServiceStub", return_value=mock_stub):
            await client.emit_alert(
                severity="info",
                category="signal",
                title="Test Alert",
                body="Test body",
            )

    assert mock_stub.EmitAlert.called


# ── management client helpers (feature 047) ────────────────────────────────


def _channel_cm():
    cm = MagicMock()
    cm.__aenter__ = AsyncMock(return_value=MagicMock())
    cm.__aexit__ = AsyncMock(return_value=False)
    return cm


class TestManageStrategyClient:
    @pytest.mark.asyncio
    async def test_uses_analysis_endpoint_and_admin_scope(self):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        resp = analysis_pb2.StrategyDefinition(strategy_id="x", display_name="X")
        mock_stub = MagicMock()
        mock_stub.ManageStrategy = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.manage_strategy(
                    user_id="u-owner",
                    operation="register",
                    definition={
                        "strategy_id": "x",
                        "display_name": "X",
                        "components": [],
                        "entry_rule": "",
                        "exit_rule": "",
                    },
                    access_scope=15,
                )
        assert mock_grpc.secure_channel.call_args[0][0] == client.ANALYSIS_ENDPOINT
        meta = mock_stub.ManageStrategy.call_args.kwargs["metadata"]
        assert not any(k == "x-mcp-secret" for k, _ in meta)
        # feature 092: forwards the caller's derived scope (was a hardcoded 7).
        assert ("x-access-scope", "15") in meta
        # feature 133: forwards the caller's own user id so analysis resolves ownership from the
        # header (never the request body).
        assert ("x-user-id", "u-owner") in meta
        assert not any(k == "authorization" for k, _ in meta)
        assert result["strategyId"] == "x"

    @pytest.mark.asyncio
    async def test_cooldown_days_round_trips_presence(self):
        """FR-10: the client sets proto presence for 14 and 0, and leaves it unset when absent."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        async def _constructed_definition(defn: dict):
            resp = analysis_pb2.StrategyDefinition(strategy_id="x")
            mock_stub = MagicMock()
            mock_stub.ManageStrategy = AsyncMock(return_value=resp)
            with patch("app.client.mtls") as mock_grpc:
                mock_grpc.secure_channel.return_value = _channel_cm()
                with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                    await client.manage_strategy(
                        user_id="u-1", operation="register", definition=defn
                    )
            return mock_stub.ManageStrategy.call_args.args[0].definition

        base = {"strategy_id": "x", "display_name": "X", "components": []}

        d14 = await _constructed_definition({**base, "cooldown_days": 14})
        assert d14.HasField("cooldown_days") and d14.cooldown_days == 14

        d0 = await _constructed_definition({**base, "cooldown_days": 0})
        assert d0.HasField("cooldown_days") and d0.cooldown_days == 0

        d_unset = await _constructed_definition(base)
        assert not d_unset.HasField("cooldown_days")

    @pytest.mark.asyncio
    async def test_exit_cooldown_days_round_trips_presence(self):
        """feature 116: mirrors test_cooldown_days_round_trips_presence for the sibling
        exit-side field."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        async def _constructed_definition(defn: dict):
            resp = analysis_pb2.StrategyDefinition(strategy_id="x")
            mock_stub = MagicMock()
            mock_stub.ManageStrategy = AsyncMock(return_value=resp)
            with patch("app.client.mtls") as mock_grpc:
                mock_grpc.secure_channel.return_value = _channel_cm()
                with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                    await client.manage_strategy(
                        user_id="u-1", operation="register", definition=defn
                    )
            return mock_stub.ManageStrategy.call_args.args[0].definition

        base = {"strategy_id": "x", "display_name": "X", "components": []}

        d5 = await _constructed_definition({**base, "exit_cooldown_days": 5})
        assert d5.HasField("exit_cooldown_days") and d5.exit_cooldown_days == 5

        d0 = await _constructed_definition({**base, "exit_cooldown_days": 0})
        assert d0.HasField("exit_cooldown_days") and d0.exit_cooldown_days == 0

        d_unset = await _constructed_definition(base)
        assert not d_unset.HasField("exit_cooldown_days")

    @pytest.mark.asyncio
    async def test_unknown_operation_raises(self):
        with pytest.raises(ValueError, match="'score' is routed to ScoreStrategy"):
            await client.manage_strategy(user_id="u-1", operation="bogus", definition={})

    @pytest.mark.asyncio
    async def test_reactivate_maps_to_enum(self):
        # Feature 089: reactivate is an honest verb mapped to STRATEGY_OPERATION_REACTIVATE.
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        resp = analysis_pb2.StrategyDefinition(strategy_id="s1", display_name="S1", active=True)
        mock_stub = MagicMock()
        mock_stub.ManageStrategy = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                await client.manage_strategy(
                    user_id="u-1",
                    operation="reactivate",
                    definition={"strategy_id": "s1", "display_name": "S1"},
                )
        sent = mock_stub.ManageStrategy.call_args[0][0]
        assert sent.operation == analysis_pb2.STRATEGY_OPERATION_REACTIVATE


class TestScoreStrategyClient:
    """Feature 283: client.score_strategy reads the excluded-symbols trailer off the call object."""

    class _FakeCall:
        def __init__(self, resp, trailing):
            self._resp = resp
            self._trailing = trailing

        def __await__(self):
            async def _resp():
                return self._resp

            return _resp().__await__()

        async def trailing_metadata(self):
            return self._trailing

    async def _score(self, trailing):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        resp = analysis_pb2.StrategyScore(
            strategy_id="s", overall_score=0.7, rating="B", evidence_symbols=2, evidence_days=756
        )
        mock_stub = MagicMock()
        mock_stub.ScoreStrategy = MagicMock(return_value=self._FakeCall(resp, trailing))
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.score_strategy(user_id="u-owner", strategy_id="s")
        return result, mock_stub.ScoreStrategy

    @pytest.mark.asyncio
    async def test_trailer_present_yields_excluded_symbols(self):
        result, _ = await self._score(grpc.aio.Metadata(("x-score-excluded-symbols", '["SCHD"]')))
        assert result["excluded_symbols"] == ["SCHD"]
        assert result["evidence_symbols"] == 2

    @pytest.mark.asyncio
    async def test_no_trailing_metadata_yields_none_and_one_warning(self, caplog):
        """AC-11 (unit half): a wrapper that swallows trailers must surface null, not []."""
        import logging  # noqa: PLC0415

        with caplog.at_level(logging.WARNING, logger="app.client"):
            result, _ = await self._score(None)
        assert result["excluded_symbols"] is None
        assert len([r for r in caplog.records if r.name == "app.client"]) == 1

    @pytest.mark.asyncio
    async def test_request_shape_metadata_and_long_deadline(self):
        _, rpc = await self._score(grpc.aio.Metadata(("x-score-excluded-symbols", "[]")))
        sent = rpc.call_args[0][0]
        assert sent.strategy_id == "s"
        assert not sent.HasField("range")
        assert ("x-user-id", "u-owner") in rpc.call_args.kwargs["metadata"]
        assert rpc.call_args.kwargs["timeout"] == client._LONG_RPC_TIMEOUT_S


class TestManageFormulaClient:
    @pytest.mark.asyncio
    async def test_register_uses_indicators_endpoint(self):
        from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # type: ignore

        resp = indicators_pb2.RegisterFormulaResponse(formula_id="f-9")
        mock_stub = MagicMock()
        mock_stub.RegisterFormula = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(indicators_pb2_grpc, "IndicatorsServiceStub", return_value=mock_stub):
                result = await client.manage_formula(
                    operation="register",
                    formula={"name": "rsi2", "source": "x=1"},
                )
        assert mock_grpc.secure_channel.call_args[0][0] == client.INDICATORS_ENDPOINT
        assert result == {"formula_id": "f-9"}


# ── screen_symbols client (feature 061) ────────────────────────────────────


class TestScreenSymbolsClient:
    @pytest.mark.asyncio
    async def test_screen_symbols_sends_grpc_call(self):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore
        from gen.common.v1 import common_pb2  # type: ignore

        resp = analysis_pb2.ScreenSymbolsResponse(
            results=[
                analysis_pb2.ScreenResult(
                    symbol="NVDA",
                    score=0.91,
                    criterion_scores={"pe": 1.0},
                    passed=True,
                    status=analysis_pb2.SCREEN_RESULT_STATUS_OK,
                ),
                analysis_pb2.ScreenResult(
                    symbol="BAD",
                    passed=False,
                    status=analysis_pb2.SCREEN_RESULT_STATUS_OK,
                    score_unavailable=True,
                ),
            ],
            coverage_gaps=[
                analysis_pb2.CoverageGap(
                    symbol="TSLA",
                    timeframe=common_pb2.Timeframe.TIMEFRAME_1DAY,
                    bars_have=5,
                    bars_need=50,
                )
            ],
        )
        mock_stub = MagicMock()
        mock_stub.ScreenSymbols = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.screen_symbols(
                    symbols=["NVDA"],
                    criteria=[
                        {
                            "ref_name": "pe",
                            "kind": "SCREEN_KIND_FUNDAMENTAL",
                            "metric_name": "pe_ratio",
                            "op": "COMPARATOR_LTE",
                            "threshold": 25.0,
                            "hard_filter": True,
                        },
                        {
                            "ref_name": "rsi",
                            "kind": "SCREEN_KIND_TECHNICAL_INDICATOR",
                            "op": "COMPARATOR_LT",
                            "threshold": 30.0,
                            "component": {
                                "kind": "builtin",
                                "ref_name": "rsi",
                                "indicator": "RSI",
                                "params": {"period": 14},
                            },
                        },
                    ],
                )
        # Channel opened against the (test-patched) analysis endpoint symbol.
        assert mock_grpc.secure_channel.call_args[0][0] == client.ANALYSIS_ENDPOINT
        # Read-only: carries no security metadata (no shared secret, no admin x-access-scope).
        meta = mock_stub.ScreenSymbols.call_args.kwargs["metadata"]
        assert not any(k == "x-mcp-secret" for k, _ in meta)
        assert not any(k == "x-access-scope" for k, _ in meta)
        # Response is shaped into a JSON-serializable dict.
        assert result["results"][0] == {
            "symbol": "NVDA",
            "score": pytest.approx(0.91),
            "criterion_scores": {"pe": 1.0},
            "passed": True,
            "status": "SCREEN_RESULT_STATUS_OK",
            "score_unavailable": False,
        }
        # feature 245 (AC-5): an un-evaluated row reaches the agent with score_unavailable set.
        assert result["results"][1]["symbol"] == "BAD"
        assert result["results"][1]["passed"] is False
        assert result["results"][1]["score_unavailable"] is True
        assert all(isinstance(r["score_unavailable"], bool) for r in result["results"])
        # feature 090: gap detail is projected (timeframe enum name; int64 bars as JSON strings).
        assert result["coverage_gaps"] == [
            {
                "symbol": "TSLA",
                "timeframe": "TIMEFRAME_1DAY",
                "bars_have": "5",
                "bars_need": "50",
            }
        ]
        # Enum-name criterion mapping reached the request unmodified.
        sent_req = mock_stub.ScreenSymbols.call_args[0][0]
        assert sent_req.criteria[0].kind == analysis_pb2.SCREEN_KIND_FUNDAMENTAL
        assert sent_req.criteria[0].op == analysis_pb2.COMPARATOR_LTE
        assert sent_req.criteria[0].hard_filter is True
        # feature 090: technical criterion's component dict is mapped into the ScreenCriterion.
        tech = sent_req.criteria[1]
        assert tech.kind == analysis_pb2.SCREEN_KIND_TECHNICAL_INDICATOR
        assert tech.component.kind == analysis_pb2.COMPONENT_KIND_BUILTIN_INDICATOR
        assert tech.component.indicator == "RSI"
        assert tech.component.params["period"] == pytest.approx(14.0)
        # Fundamental criterion carries no component.
        assert not sent_req.criteria[0].HasField("component")

    @pytest.mark.asyncio
    async def test_register_maps_parameter_definitions(self):
        from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # type: ignore

        resp = indicators_pb2.RegisterFormulaResponse(formula_id="f-10")
        mock_stub = MagicMock()
        mock_stub.RegisterFormula = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(indicators_pb2_grpc, "IndicatorsServiceStub", return_value=mock_stub):
                await client.manage_formula(
                    operation="register",
                    formula={
                        "name": "rsi3",
                        "source": "result = params['period']",
                        "parameters": [
                            {
                                "name": "period",
                                "type": "int",
                                "default": 14,
                                "required": True,
                                "min": 1,
                                "max": 200,
                            }
                        ],
                    },
                )
        req = mock_stub.RegisterFormula.call_args.args[0]
        assert len(req.parameters) == 1
        p = req.parameters[0]
        assert p.name == "period"
        assert p.type == indicators_pb2.PARAMETER_TYPE_INT
        assert p.required is True
        assert p.default_value.number_value == 14
        assert p.min == 1
        assert p.max == 200


class TestManageSignalSourceClient:
    @pytest.mark.asyncio
    async def test_uses_ingest_endpoint_and_omits_credentials_ref(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.ManageSignalSourceResponse(
            source=ingest_pb2.SignalSource(slug="uw", display_name="UW")
        )
        mock_stub = MagicMock()
        mock_stub.ManageSignalSource = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.manage_signal_source(
                    operation="register",
                    source={"slug": "uw", "display_name": "UW"},
                    credentials_ref="secret",
                )
        assert mock_grpc.secure_channel.call_args[0][0] == client.INGEST_ENDPOINT
        assert "credentials_ref" not in result  # FR-12
        assert result["slug"] == "uw"


class TestIngestSignalClient:
    """feature 111 — client.ingest_signal maps IngestSignalResponse.deduplicated through."""

    @pytest.mark.asyncio
    async def test_ingest_signal_maps_deduplicated_field(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.IngestSignalResponse(signal_id=7, deduplicated=True)
        mock_stub = MagicMock()
        mock_stub.IngestSignal = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.ingest_signal(
                    source="unusual_whales",
                    symbol="AAPL",
                    direction="buy",
                    valid_from="2026-05-01T00:00:00Z",
                )
        assert result == {"signal_id": 7, "deduplicated": True}

    @pytest.mark.asyncio
    async def test_explicit_zero_conviction_sets_presence(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.IngestSignalResponse(signal_id=8, deduplicated=False)
        mock_stub = MagicMock()
        mock_stub.IngestSignal = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                await client.ingest_signal(
                    source="unusual_whales",
                    symbol="AAPL",
                    direction="buy",
                    valid_from="2026-05-01T00:00:00Z",
                    conviction=0.0,
                )
        sent = mock_stub.IngestSignal.await_args.args[0].signal
        assert sent.conviction == 0.0
        assert sent.conviction_provided is True

    @pytest.mark.asyncio
    async def test_omitted_conviction_leaves_presence_unset(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.IngestSignalResponse(signal_id=9, deduplicated=False)
        mock_stub = MagicMock()
        mock_stub.IngestSignal = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                await client.ingest_signal(
                    source="unusual_whales",
                    symbol="AAPL",
                    direction="buy",
                    valid_from="2026-05-01T00:00:00Z",
                )
        sent = mock_stub.IngestSignal.await_args.args[0].signal
        assert sent.conviction_provided is False


class TestSetStrategyLiveClient:
    @pytest.mark.asyncio
    async def test_uses_analysis_endpoint_and_admin_scope(self):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        resp = analysis_pb2.SetStrategyLiveResponse(
            definition=analysis_pb2.StrategyDefinition(
                strategy_id="s1", display_name="S1", live_enabled=True
            )
        )
        mock_stub = MagicMock()
        mock_stub.SetStrategyLive = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.set_strategy_live(
                    user_id="u-owner", strategy_id="s1", live_enabled=True, access_scope=15
                )
        assert mock_grpc.secure_channel.call_args[0][0] == client.ANALYSIS_ENDPOINT
        meta = mock_stub.SetStrategyLive.call_args.kwargs["metadata"]
        assert ("x-access-scope", "15") in meta  # feature 092: caller-derived scope
        # feature 133: forwards the caller's own user id so analysis resolves ownership.
        assert ("x-user-id", "u-owner") in meta
        assert not any(k == "authorization" for k, _ in meta)
        assert result["live_enabled"] is True


# ── backfill client (feature 066) ──────────────────────────────────────────


class TestTriggerBackfillClient:
    def _run(self, mock_stub, **kwargs):
        from gen.ingest.v1 import ingest_pb2_grpc  # type: ignore

        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                return mock_grpc, client.trigger_backfill(**kwargs)

    @pytest.mark.asyncio
    async def test_trigger_sends_admin_scope_and_returns_envelope(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.TriggerBackfillResponse(
            job_id="j-1", status=ingest_pb2.BACKFILL_STATUS_QUEUED
        )
        mock_stub = MagicMock()
        mock_stub.TriggerBackfill = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.trigger_backfill(
                    symbols=["AAPL"], timeframe="1d", access_scope=15
                )
        assert mock_grpc.secure_channel.call_args[0][0] == client.INGEST_ENDPOINT
        meta = mock_stub.TriggerBackfill.call_args.kwargs["metadata"]
        assert not any(k == "x-mcp-secret" for k, _ in meta)
        assert ("x-access-scope", "15") in meta  # feature 092: caller-derived scope
        assert result == {"job_id": "j-1", "status": "BACKFILL_STATUS_QUEUED"}

    @pytest.mark.asyncio
    async def test_trigger_request_field_mapping_dual_field_and_alias(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.TriggerBackfill = AsyncMock(
            return_value=ingest_pb2.TriggerBackfillResponse(job_id="j")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                await client.trigger_backfill(
                    symbols=["AAPL", "MSFT"], timeframe="1Day", overwrite=True
                )
        sent_req = mock_stub.TriggerBackfill.call_args[0][0]
        assert list(sent_req.symbols) == ["AAPL", "MSFT"]
        # Alias canonicalized + dual-field send (deprecated string AND enum, FR-2).
        assert sent_req.timeframe == "1d"
        assert sent_req.timeframe_enum == 4  # TIMEFRAME_1DAY
        assert sent_req.overwrite is True
        assert sent_req.fill_mode == 0  # omitted → UNSPECIFIED (server FULL)

    @pytest.mark.asyncio
    async def test_trigger_fill_mode_gaps_only(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.TriggerBackfill = AsyncMock(
            return_value=ingest_pb2.TriggerBackfillResponse(job_id="j")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                await client.trigger_backfill(symbols=["AAPL"], fill_mode="gaps_only")
        assert mock_stub.TriggerBackfill.call_args[0][0].fill_mode == 2

    @pytest.mark.asyncio
    async def test_trigger_defaults_to_bars_data_kind(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.TriggerBackfill = AsyncMock(
            return_value=ingest_pb2.TriggerBackfillResponse(job_id="j")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                await client.trigger_backfill(symbols=["AAPL"])
        # feature 198: default data_kind is BARS (=1); the bars path is byte-for-byte unchanged.
        assert mock_stub.TriggerBackfill.call_args[0][0].data_kind == 1

    @pytest.mark.asyncio
    async def test_trigger_fundamentals_kind_skips_timeframe(self):
        """feature 198: data_kind='fundamentals' sends BACKFILL_DATA_KIND_FUNDAMENTALS (=2) and no
        timeframe (empty string + enum 0) — the 1d-only timeframe gate is bypassed."""
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.TriggerBackfill = AsyncMock(
            return_value=ingest_pb2.TriggerBackfillResponse(job_id="j")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                # A junk timeframe would raise for bars, but is ignored for fundamentals.
                await client.trigger_backfill(
                    symbols=["AAPL"], timeframe="15m", data_kind="fundamentals"
                )
        sent = mock_stub.TriggerBackfill.call_args[0][0]
        assert sent.data_kind == 2
        assert sent.timeframe == ""
        assert sent.timeframe_enum == 0

    @pytest.mark.asyncio
    async def test_trigger_range_omitted_one_sided_and_both(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.TriggerBackfill = AsyncMock(
            return_value=ingest_pb2.TriggerBackfillResponse(job_id="j")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                await client.trigger_backfill(symbols=["AAPL"])
                no_range = mock_stub.TriggerBackfill.call_args[0][0]
                await client.trigger_backfill(symbols=["AAPL"], start="2025-01-01T00:00:00Z")
                start_only = mock_stub.TriggerBackfill.call_args[0][0]
                await client.trigger_backfill(
                    symbols=["AAPL"],
                    start="2025-01-01T00:00:00Z",
                    end="2025-06-30T00:00:00Z",
                )
                both = mock_stub.TriggerBackfill.call_args[0][0]
        assert no_range.HasField("range") is False
        assert start_only.range.start.seconds > 0
        assert start_only.range.end.seconds == 0
        assert both.range.start.seconds > 0
        assert both.range.end.seconds > both.range.start.seconds

    @pytest.mark.asyncio
    async def test_trigger_callback_url_sets_field_only_when_given(self):
        """feature 334 AC-2: callback_url reaches the request; without it the field is empty."""
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.TriggerBackfill = AsyncMock(
            return_value=ingest_pb2.TriggerBackfillResponse(
                job_id="j-cb", status=ingest_pb2.BACKFILL_STATUS_QUEUED
            )
        )
        url = "https://webhooks.example.net/hooks/backfill-done"
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.trigger_backfill(symbols=["AAPL"], callback_url=url)
                with_url = mock_stub.TriggerBackfill.call_args[0][0]
                await client.trigger_backfill(symbols=["AAPL"])
                without = mock_stub.TriggerBackfill.call_args[0][0]
        assert with_url.callback_url == url
        assert without.callback_url == ""
        assert result == {"job_id": "j-cb", "status": "BACKFILL_STATUS_QUEUED"}

    @pytest.mark.asyncio
    async def test_trigger_validation_valueerrors(self):
        with pytest.raises(ValueError, match="non-empty"):
            await client.trigger_backfill(symbols=[])
        with pytest.raises(ValueError, match="max 50"):
            await client.trigger_backfill(symbols=[f"S{i}" for i in range(51)])
        # Feature 143: only 1d/1Day accepted — 15m/1h are no longer valid timeframes.
        with pytest.raises(ValueError, match="1d/1Day"):
            await client.trigger_backfill(symbols=["AAPL"], timeframe="15m")
        with pytest.raises(ValueError, match="1d/1Day"):
            await client.trigger_backfill(symbols=["AAPL"], timeframe="1h")
        with pytest.raises(ValueError, match="full/gaps_only"):
            await client.trigger_backfill(symbols=["AAPL"], fill_mode="everything")
        # feature 198: an unknown data_kind is rejected before the RPC.
        with pytest.raises(ValueError, match="bars/fundamentals"):
            await client.trigger_backfill(symbols=["AAPL"], data_kind="options")
        with pytest.raises(ValueError, match="start"):
            await client.trigger_backfill(
                symbols=["AAPL"],
                start="2025-06-30T00:00:00Z",
                end="2025-01-01T00:00:00Z",
            )


class TestGetBackfillStatusClient:
    @pytest.mark.asyncio
    async def test_single_job_branch_read_only_metadata_and_envelope(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        job = ingest_pb2.BackfillJob(
            job_id="j-1",
            symbols=["AAPL"],
            status=ingest_pb2.BACKFILL_STATUS_RUNNING,
            bars_processed=0,
            bars_total=500,
        )
        mock_stub = MagicMock()
        mock_stub.GetBackfillStatus = AsyncMock(return_value=job)
        mock_stub.ListBackfillJobs = AsyncMock()
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.get_backfill_status(job_id="j-1")
        assert mock_stub.GetBackfillStatus.called
        assert not mock_stub.ListBackfillJobs.called
        meta = mock_stub.GetBackfillStatus.call_args.kwargs["metadata"]
        assert not any(k == "x-mcp-secret" for k, _ in meta)
        assert not any(k == "x-access-scope" for k, _ in meta)
        # {"job": ...} envelope, snake_case keys, zero-valued fields visible while polling.
        # (int64 proto fields serialize as strings — same as run_backtest's output.)
        assert result["job"]["job_id"] == "j-1"
        assert result["job"]["status"] == "BACKFILL_STATUS_RUNNING"
        assert result["job"]["bars_processed"] == "0"

    @pytest.mark.asyncio
    async def test_not_found_propagates_as_aio_rpc_error(self):
        import grpc  # noqa: PLC0415
        from gen.ingest.v1 import ingest_pb2_grpc  # type: ignore
        from grpc.aio import AioRpcError, Metadata  # noqa: PLC0415

        err = AioRpcError(grpc.StatusCode.NOT_FOUND, Metadata(), Metadata(), details="nope")
        mock_stub = MagicMock()
        mock_stub.GetBackfillStatus = AsyncMock(side_effect=err)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                with pytest.raises(AioRpcError):
                    await client.get_backfill_status(job_id="missing")

    @pytest.mark.asyncio
    async def test_list_branch_filters_pagination_and_envelope(self):
        from gen.common.v1 import common_pb2  # type: ignore
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.ListBackfillJobsResponse(
            jobs=[ingest_pb2.BackfillJob(job_id="j-2", status=3)],
            page=common_pb2.PageResponse(next_page_token="20"),
        )
        mock_stub = MagicMock()
        mock_stub.ListBackfillJobs = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.get_backfill_status(
                    status_filter="completed", symbol="AAPL", limit=5, page_token="10"
                )
        sent_req = mock_stub.ListBackfillJobs.call_args[0][0]
        assert sent_req.status_filter == 3  # BACKFILL_STATUS_COMPLETED
        assert sent_req.symbol == "AAPL"
        assert sent_req.page.page_size == 5
        assert sent_req.page.page_token == "10"
        assert result["jobs"][0]["job_id"] == "j-2"
        assert result["next_page_token"] == "20"

    @pytest.mark.asyncio
    async def test_list_branch_unspecified_filter_and_bad_filter(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.ListBackfillJobs = AsyncMock(return_value=ingest_pb2.ListBackfillJobsResponse())
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                await client.get_backfill_status(status_filter="unspecified")
        assert mock_stub.ListBackfillJobs.call_args[0][0].status_filter == 0
        with pytest.raises(ValueError, match="queued/running/completed/failed/partial/canceled"):
            await client.get_backfill_status(status_filter="bogus")

    @staticmethod
    def _symbol_results_job(job_id="j-9"):
        from gen.common.v1 import common_pb2  # type: ignore
        from gen.ingest.v1 import ingest_pb2  # type: ignore

        return ingest_pb2.BackfillJob(
            job_id=job_id,
            symbols=["AAPL", "PSKY", "AXIA", "NEWCO"],
            status=ingest_pb2.BACKFILL_STATUS_PARTIAL,
            failed_symbols=["AXIA"],
            symbol_results=[
                common_pb2.BackfillSymbolResult(
                    symbol="PSKY",
                    outcome=common_pb2.BACKFILL_SYMBOL_OUTCOME_SKIPPED,
                    reason="asset not found",
                ),
                common_pb2.BackfillSymbolResult(
                    symbol="AXIA",
                    outcome=common_pb2.BACKFILL_SYMBOL_OUTCOME_FAILED,
                    reason="upstream 500",
                ),
                common_pb2.BackfillSymbolResult(
                    symbol="NEWCO", outcome=common_pb2.BACKFILL_SYMBOL_OUTCOME_EMPTY
                ),
            ],
        )

    _SYMBOL_RESULTS = [
        {"symbol": "PSKY", "outcome": "skipped", "reason": "asset not found"},
        {"symbol": "AXIA", "outcome": "failed", "reason": "upstream 500"},
        {"symbol": "NEWCO", "outcome": "empty"},
    ]

    @pytest.mark.asyncio
    async def test_single_job_symbol_results_outcomes_and_reasons(self):
        from gen.ingest.v1 import ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.GetBackfillStatus = AsyncMock(return_value=self._symbol_results_job())
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.get_backfill_status(job_id="j-9")
        assert result["job"]["symbol_results"] == self._SYMBOL_RESULTS
        assert result["job"]["failed_symbols"] == ["AXIA"]

    @pytest.mark.asyncio
    async def test_incomplete_outcome_projects_with_its_ranges(self):
        from gen.common.v1 import common_pb2  # type: ignore
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        reason = "missing sessions 2026-04-01..2026-09-25"
        job = ingest_pb2.BackfillJob(
            job_id="j-10",
            symbols=["IDXX"],
            status=ingest_pb2.BACKFILL_STATUS_PARTIAL,
            failed_symbols=[],
            symbol_results=[
                common_pb2.BackfillSymbolResult(
                    symbol="IDXX",
                    outcome=common_pb2.BACKFILL_SYMBOL_OUTCOME_INCOMPLETE,
                    reason=reason,
                ),
            ],
        )
        mock_stub = MagicMock()
        mock_stub.GetBackfillStatus = AsyncMock(return_value=job)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.get_backfill_status(job_id="j-10")
        assert result["job"]["symbol_results"] == [
            {"symbol": "IDXX", "outcome": "incomplete", "reason": reason}
        ]
        assert "IDXX" not in result["job"]["failed_symbols"]

    @pytest.mark.asyncio
    async def test_single_job_without_symbol_results_returns_empty_list(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.GetBackfillStatus = AsyncMock(return_value=ingest_pb2.BackfillJob(job_id="j-0"))
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.get_backfill_status(job_id="j-0")
        assert result["job"]["symbol_results"] == []

    @pytest.mark.asyncio
    async def test_list_branch_symbol_results_post_processed(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.ListBackfillJobsResponse(
            jobs=[self._symbol_results_job(), ingest_pb2.BackfillJob(job_id="j-0")]
        )
        mock_stub = MagicMock()
        mock_stub.ListBackfillJobs = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.get_backfill_status()
        assert result["jobs"][0]["symbol_results"] == self._SYMBOL_RESULTS
        assert result["jobs"][1]["symbol_results"] == []

    def test_symbol_results_projection_matches_proto_fields(self):
        from gen.common.v1 import common_pb2  # type: ignore

        fields = common_pb2.BackfillSymbolResult.DESCRIPTOR.fields_by_name
        assert set(fields) == {"symbol", "outcome", "reason"}
        assert fields["outcome"].enum_type is common_pb2.BackfillSymbolOutcome.DESCRIPTOR


class TestManageStrategyUpdateMask:
    """feature 070 — the mask must reach the wire, and `active` must not."""

    @pytest.mark.asyncio
    async def test_mask_is_attached_and_absent_when_not_given(self):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.ManageStrategy = AsyncMock(
            return_value=analysis_pb2.StrategyDefinition(strategy_id="x")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                await client.manage_strategy(
                    user_id="u-1",
                    operation="update",
                    definition={"strategy_id": "x", "cooldown_days": 45},
                    update_mask=["cooldown_days"],
                )
                masked = mock_stub.ManageStrategy.call_args[0][0]
                await client.manage_strategy(
                    user_id="u-1",
                    operation="update",
                    definition={"strategy_id": "x", "display_name": "X"},
                )
                maskless = mock_stub.ManageStrategy.call_args[0][0]

        assert masked.HasField("update_mask") is True
        assert list(masked.update_mask.paths) == ["cooldown_days"]
        assert masked.definition.cooldown_days == 45
        # Absent mask => full replace, the pre-070 contract.
        assert maskless.HasField("update_mask") is False

    @pytest.mark.asyncio
    async def test_exit_cooldown_days_reaches_the_wire_under_its_own_mask(self):
        """feature 116 — mirrors test_mask_is_attached_and_absent_when_not_given for the
        sibling exit-side field."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.ManageStrategy = AsyncMock(
            return_value=analysis_pb2.StrategyDefinition(strategy_id="x")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                await client.manage_strategy(
                    user_id="u-1",
                    operation="update",
                    definition={"strategy_id": "x", "exit_cooldown_days": 7},
                    update_mask=["exit_cooldown_days"],
                )
                masked = mock_stub.ManageStrategy.call_args[0][0]

        assert masked.HasField("update_mask") is True
        assert list(masked.update_mask.paths) == ["exit_cooldown_days"]
        assert masked.definition.exit_cooldown_days == 7

    @pytest.mark.asyncio
    async def test_denied_symbols_and_signal_eligible_reach_the_wire(self):
        """feature 132 — denied_symbols/signal_eligible are constructed onto the outbound
        StrategyDefinition and reach the wire under their own mask (round-trip is automatic via
        MessageToDict(preserving_proto_field_name=True))."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.ManageStrategy = AsyncMock(
            return_value=analysis_pb2.StrategyDefinition(
                strategy_id="x", denied_symbols=["TSLA"], signal_eligible=True
            )
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.manage_strategy(
                    user_id="u-1",
                    operation="update",
                    definition={
                        "strategy_id": "x",
                        "denied_symbols": ["TSLA"],
                        "signal_eligible": True,
                    },
                    update_mask=["denied_symbols", "signal_eligible"],
                )
                masked = mock_stub.ManageStrategy.call_args[0][0]

        assert list(masked.update_mask.paths) == ["denied_symbols", "signal_eligible"]
        assert list(masked.definition.denied_symbols) == ["TSLA"]
        assert masked.definition.signal_eligible is True
        # manage_strategy echoes the response in camelCase (its documented casing); the snake_case
        # AC-4 round-trip lives on get_strategy (preserving_proto_field_name=True), below.
        assert result["deniedSymbols"] == ["TSLA"]
        assert result["signalEligible"] is True

    @pytest.mark.asyncio
    async def test_get_strategy_round_trips_denied_symbols_snake_case(self):
        """feature 132 AC-4: a get_strategy read reflects a set denied_symbols/signal_eligible in
        snake_case (automatic via MessageToDict(preserving_proto_field_name=True))."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.GetStrategy = AsyncMock(
            return_value=analysis_pb2.StrategyDefinition(
                strategy_id="x", denied_symbols=["TSLA", "NVDA"], signal_eligible=True
            )
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.get_strategy(user_id="u-1", strategy_id="x")

        assert result["denied_symbols"] == ["TSLA", "NVDA"]
        assert result["signal_eligible"] is True

    @pytest.mark.asyncio
    async def test_active_is_no_longer_injected(self):
        """`active` is column-authoritative — the server overlays it and never writes it from
        the definition, so sending it only polluted the stored definition_json."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.ManageStrategy = AsyncMock(
            return_value=analysis_pb2.StrategyDefinition(strategy_id="x")
        )
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                await client.manage_strategy(
                    user_id="u-1",
                    operation="register",
                    definition={"strategy_id": "x", "display_name": "X"},
                )
                sent = mock_stub.ManageStrategy.call_args[0][0]

        from google.protobuf import json_format  # noqa: PLC0415

        as_dict = json_format.MessageToDict(sent.definition, preserving_proto_field_name=True)
        assert "active" not in as_dict


# ── get_config_value (feature 093) ──────────────────────────────────────────


class TestGetConfigValueClient:
    """Feature 093: env-scoped, typed-oneof-projecting, non-swallowing config read."""

    @staticmethod
    def _resp(values: dict):
        from gen.config.v1 import config_pb2  # type: ignore

        return config_pb2.ConfigSnapshot(namespace="agent", version="1", values=values)

    @pytest.mark.asyncio
    async def test_float_val_key_is_projected_as_string(self):
        """O1 (ledger RC-1): a float_val key must stringify to '0.7', NOT return None. The old
        string_val-only projection returned None for the float-typed signal.alert_threshold."""
        from gen.config.v1 import config_pb2, config_pb2_grpc  # type: ignore

        resp = self._resp({"signal.alert_threshold": config_pb2.ConfigValue(float_val=0.7)})
        mock_stub = MagicMock()
        mock_stub.GetConfig = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(config_pb2_grpc, "ConfigServiceStub", return_value=mock_stub):
                out = await client.get_config_value(
                    "signal.alert_threshold", namespace="agent", environment="production"
                )
        assert out == "0.7"

    @pytest.mark.asyncio
    async def test_scope_and_metadata_reach_the_request(self):
        from gen.common.v1 import common_pb2  # type: ignore
        from gen.config.v1 import config_pb2, config_pb2_grpc  # type: ignore

        resp = self._resp({"k": config_pb2.ConfigValue(string_val="v")})
        mock_stub = MagicMock()
        mock_stub.GetConfig = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(config_pb2_grpc, "ConfigServiceStub", return_value=mock_stub):
                out = await client.get_config_value(
                    "k", namespace="marketdata", environment="production", user_id="u-9"
                )
        assert out == "v"
        req = mock_stub.GetConfig.call_args.args[0]
        assert req.namespace == "marketdata"
        assert req.environment == common_pb2.ENVIRONMENT_PRODUCTION  # not the staging default
        assert req.user_id == "u-9"
        assert not any(
            k == "x-mcp-secret" for k, _ in mock_stub.GetConfig.call_args.kwargs["metadata"]
        )

    @pytest.mark.asyncio
    async def test_absent_key_returns_none(self):
        from gen.config.v1 import config_pb2_grpc  # type: ignore

        resp = self._resp({})
        mock_stub = MagicMock()
        mock_stub.GetConfig = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(config_pb2_grpc, "ConfigServiceStub", return_value=mock_stub):
                out = await client.get_config_value("missing", namespace="agent", environment="dev")
        assert out is None

    @pytest.mark.asyncio
    async def test_transport_error_is_surfaced_not_swallowed(self):
        """AC-2: a transport error propagates, not swallowed to None (old behavior removed)."""
        import grpc as _grpc
        from gen.config.v1 import config_pb2_grpc  # type: ignore

        err = _grpc.aio.AioRpcError(_grpc.StatusCode.UNAVAILABLE, None, None, details="config down")
        mock_stub = MagicMock()
        mock_stub.GetConfig = AsyncMock(side_effect=err)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            mock_grpc.aio.AioRpcError = _grpc.aio.AioRpcError
            with patch.object(config_pb2_grpc, "ConfigServiceStub", return_value=mock_stub):
                with pytest.raises(_grpc.aio.AioRpcError):
                    await client.get_config_value("k", namespace="agent", environment="dev")

    @staticmethod
    async def _mocked_get_config_call():
        from gen.config.v1 import config_pb2, config_pb2_grpc  # type: ignore

        resp = config_pb2.ConfigSnapshot(
            namespace="agent", version="1", values={"k": config_pb2.ConfigValue(string_val="v")}
        )
        mock_stub = MagicMock()
        mock_stub.GetConfig = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(config_pb2_grpc, "ConfigServiceStub", return_value=mock_stub):
                await client.get_config_value("k", namespace="agent", environment="dev")
        return mock_stub.GetConfig.call_args

    @pytest.mark.asyncio
    async def test_getconfig_carries_default_deadline(self):
        call_args = await self._mocked_get_config_call()
        assert "timeout" in call_args.kwargs
        assert call_args.kwargs["timeout"] == client._CONFIG_READ_TIMEOUT_S
        assert client._CONFIG_READ_TIMEOUT_S == 3.0

    @pytest.mark.asyncio
    async def test_deadline_constant_is_read_at_call_time(self, monkeypatch):
        monkeypatch.setattr(client, "_CONFIG_READ_TIMEOUT_S", 0.3, raising=False)
        call_args = await self._mocked_get_config_call()
        assert call_args.kwargs["timeout"] == 0.3

    @pytest.mark.asyncio
    async def test_deadline_exceeded_is_surfaced_and_logged_by_code(self, caplog):
        from gen.config.v1 import config_pb2_grpc  # type: ignore

        err = grpc.aio.AioRpcError(
            grpc.StatusCode.DEADLINE_EXCEEDED, None, None, details="detail-sentinel-247"
        )
        mock_stub = MagicMock()
        mock_stub.GetConfig = AsyncMock(side_effect=err)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(config_pb2_grpc, "ConfigServiceStub", return_value=mock_stub):
                with caplog.at_level("WARNING", logger=client.log.name):
                    with pytest.raises(grpc.aio.AioRpcError):
                        await client.get_config_value("k", namespace="agent", environment="dev")
        assert "DEADLINE_EXCEEDED" in caplog.text
        assert "agent.k" in caplog.text
        assert "detail-sentinel-247" not in caplog.text


# ── get_config_value deadline against a live in-process server (feature 247) ──


@pytest.mark.asyncio
async def test_ac1_stalled_config_read_raises_deadline_exceeded_within_bound(hung_config_server):
    """@AC-1: a stalled GetConfig fails with DEADLINE_EXCEEDED at the production deadline."""
    handle = hung_config_server()
    started = time.monotonic()
    with pytest.raises(grpc.aio.AioRpcError) as exc_info:
        await asyncio.wait_for(
            client.get_config_value(
                "signal.alert_threshold", namespace="agent", environment="staging"
            ),
            HANG_GUARD_S,
        )
    elapsed = time.monotonic() - started
    assert exc_info.value.code() == grpc.StatusCode.DEADLINE_EXCEEDED
    assert elapsed < 3.0 + 0.5
    assert handle.entered == 1


@pytest.mark.asyncio
async def test_ac5_healthy_slow_config_read_is_unchanged(hung_config_server):
    """@AC-5: a healthy config service answering within the deadline returns its value."""
    from gen.config.v1 import config_pb2  # type: ignore

    handle = hung_config_server(
        answer_after_s=0.5,
        values={"signal.alert_threshold": config_pb2.ConfigValue(float_val=0.8)},
    )
    out = await asyncio.wait_for(
        client.get_config_value("signal.alert_threshold", namespace="agent", environment="staging"),
        HANG_GUARD_S,
    )
    assert out == "0.8"
    assert handle.entered == 1


# ── feature 087 additive client fns ────────────────────────────────────────


class TestAdditiveClientFns:
    @pytest.mark.asyncio
    async def test_execute_formula_projects_result(self):
        from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # type: ignore

        resp = indicators_pb2.ExecuteFormulaResponse(success=True)
        resp.output.update({"value": 1.5})
        mock_stub = MagicMock()
        mock_stub.ExecuteFormula = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(indicators_pb2_grpc, "IndicatorsServiceStub", return_value=mock_stub):
                result = await client.execute_formula(
                    formula_source="result = {'value': 1.5}",
                    input_data={"close": [1, 2, 3]},
                )
        assert result["success"] is True
        assert result["output"]["value"] == 1.5
        # read-only: no admin scope
        meta = dict(mock_stub.ExecuteFormula.call_args.kwargs["metadata"])
        assert "x-access-scope" not in meta

    @pytest.mark.asyncio
    async def test_execute_formula_scrubs_nonfinite_output(self):
        # A dry-run of unvalidated source commonly emits NaN — must not raise (ledger 2026-07-21).
        from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # type: ignore

        resp = indicators_pb2.ExecuteFormulaResponse(success=True)
        resp.output.update({"value": float("nan"), "ok": 2.0})
        mock_stub = MagicMock()
        mock_stub.ExecuteFormula = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(indicators_pb2_grpc, "IndicatorsServiceStub", return_value=mock_stub):
                result = await client.execute_formula(formula_source="x")
        assert result["output"]["value"] is None  # NaN scrubbed
        assert result["output"]["ok"] == 2.0

    @pytest.mark.asyncio
    async def test_cancel_backfill_admin_scope(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        resp = ingest_pb2.BackfillJob(job_id="j-1")
        mock_stub = MagicMock()
        mock_stub.CancelBackfill = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.cancel_backfill("j-1", access_scope=15)
        assert result["job"]["job_id"] == "j-1"
        meta = dict(mock_stub.CancelBackfill.call_args.kwargs["metadata"])
        # feature 092: forwards the caller's derived scope, no longer a hardcoded "7"
        assert meta.get("x-access-scope") == "15"

    @pytest.mark.asyncio
    async def test_list_strategy_definitions_snake_case(self):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        resp = analysis_pb2.ListStrategyDefinitionsResponse(
            definitions=[analysis_pb2.StrategyDefinition(strategy_id="s1", live_enabled=True)]
        )
        mock_stub = MagicMock()
        mock_stub.ListStrategyDefinitions = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.list_strategy_definitions(user_id="u-owner")
        assert result[0]["strategy_id"] == "s1"  # snake_case, not strategyId
        assert result[0]["live_enabled"] is True
        # feature 133: forwards the caller's own user id so analysis filters to the caller's own
        # strategies from the header.
        meta = mock_stub.ListStrategyDefinitions.call_args.kwargs["metadata"]
        assert ("x-user-id", "u-owner") in meta

    @pytest.mark.asyncio
    async def test_list_signal_sources_health_fields(self):
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # type: ignore

        src = ingest_pb2.SignalSource(
            slug="s",
            display_name="S",
            source_type="mediated_simple_email",
            active=True,
            health=1,
            last_error="",
            signals_fed=42,
        )  # last_seen_at intentionally unset
        resp = ingest_pb2.ListSignalSourcesResponse(sources=[src])
        mock_stub = MagicMock()
        mock_stub.ListSignalSources = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(ingest_pb2_grpc, "IngestServiceStub", return_value=mock_stub):
                result = await client.list_signal_sources()
        row = result[0]
        assert row["active"] is True
        assert row["signals_fed"] == 42
        assert "health" in row and "last_error" in row
        assert row["last_seen_at"] is None  # unset → None, not the epoch

    @pytest.mark.asyncio
    async def test_emit_alert_sends_extra_fields(self):
        from gen.notify.v1 import notify_pb2, notify_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.EmitAlert = AsyncMock(return_value=notify_pb2.EmitAlertResponse(alert_id="a1"))
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(notify_pb2_grpc, "NotifyServiceStub", return_value=mock_stub):
                await client.emit_alert(
                    severity="warning",
                    category="system",
                    title="t",
                    body="b",
                    context={"k": "v"},
                    tags=["a", "b"],
                    correlation_id="corr-1",
                )
        req = mock_stub.EmitAlert.call_args.args[0]
        assert req.correlation_id == "corr-1"
        assert list(req.tags) == ["a", "b"]
        assert req.context["k"] == "v"


# ── run_backtest sizing_mode (feature 150) ──────────────────────────────────


class TestRunBacktestSizingMode:
    async def _built_request(self, **kwargs):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        resp = analysis_pb2.BacktestResult(backtest_id="bt-1")
        mock_stub = MagicMock()
        mock_stub.RunBacktest = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                await client.run_backtest(
                    user_id="u1", strategy_id="s1", symbols=["AAPL"], **kwargs
                )
        return mock_stub.RunBacktest.call_args.args[0]

    @pytest.mark.asyncio
    async def test_portfolio_sets_enum(self):
        from gen.analysis.v1 import analysis_pb2  # type: ignore

        req = await self._built_request(sizing_mode="portfolio")
        assert req.sizing_mode == analysis_pb2.SIZING_MODE_PORTFOLIO

    @pytest.mark.asyncio
    async def test_legacy_sets_enum(self):
        from gen.analysis.v1 import analysis_pb2  # type: ignore

        req = await self._built_request(sizing_mode="legacy")
        assert req.sizing_mode == analysis_pb2.SIZING_MODE_LEGACY

    @pytest.mark.asyncio
    async def test_omitted_leaves_field_unset(self):
        from gen.analysis.v1 import analysis_pb2  # type: ignore

        req = await self._built_request()
        # Unset → server defaults to legacy; the wire value is the 0 sentinel.
        assert req.sizing_mode == analysis_pb2.SIZING_MODE_UNSPECIFIED

    @pytest.mark.asyncio
    async def test_fill_model_next_bar_sets_enum(self):
        from gen.analysis.v1 import analysis_pb2  # type: ignore

        req = await self._built_request(fill_model="next_bar_open")
        assert req.fill_model == analysis_pb2.FILL_MODEL_NEXT_BAR_OPEN

    @pytest.mark.asyncio
    async def test_fill_model_legacy_sets_enum(self):
        from gen.analysis.v1 import analysis_pb2  # type: ignore

        req = await self._built_request(fill_model="same_bar_close")
        assert req.fill_model == analysis_pb2.FILL_MODEL_SAME_BAR_CLOSE

    @pytest.mark.asyncio
    async def test_fill_model_omitted_leaves_field_unset(self):
        from gen.analysis.v1 import analysis_pb2  # type: ignore

        req = await self._built_request()
        assert req.fill_model == analysis_pb2.FILL_MODEL_UNSPECIFIED


class TestRunFundamentalsScanClient:
    """feature 156: the run_fundamentals_scan wrapper dials analysis, forwards the caller's
    derived scope (admin never fabricated), and projects FundamentalsScanSummary to a flat dict."""

    @pytest.mark.asyncio
    async def test_uses_analysis_endpoint_and_forwards_scope(self):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore
        from google.protobuf.timestamp_pb2 import Timestamp

        ts = Timestamp()
        ts.FromSeconds(1_700_000_000)
        resp = analysis_pb2.FundamentalsScanSummary(
            run_id="r1",
            symbols_processed=3,
            signals_emitted=1,
            calls_spent=2,
            deferred_count=0,
            status="completed",
            finished_at=ts,
        )
        mock_stub = MagicMock()
        mock_stub.RunFundamentalsScan = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.run_fundamentals_scan(
                    force=True, dry_run=False, symbols=["AAPL"], access_scope=15
                )
        assert mock_grpc.secure_channel.call_args[0][0] == client.ANALYSIS_ENDPOINT
        req = mock_stub.RunFundamentalsScan.call_args[0][0]
        assert req.force is True
        assert req.dry_run is False
        assert list(req.symbols) == ["AAPL"]
        meta = mock_stub.RunFundamentalsScan.call_args.kwargs["metadata"]
        assert ("x-access-scope", "15") in meta
        assert not any(k == "authorization" for k, _ in meta)
        assert set(result) == {
            "run_id",
            "symbols_processed",
            "signals_emitted",
            "calls_spent",
            "deferred_count",
            "status",
            "finished_at",
        }
        assert result["symbols_processed"] == 3
        assert result["status"] == "completed"
        assert result["finished_at"].startswith("2023-11-14")


# ── list_opportunities projection (feature 095) ────────────────────────────


class TestListOpportunitiesClient:
    @pytest.mark.asyncio
    async def test_projection_omit_not_fabricate_and_caller_scoped(self):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        # An enriched row: live_price set, NO target/stop (AC-15/AC-8), a populated deprecated
        # sparkline that must not be projected (feature 322), and traced conditions (AC-5).
        enriched = analysis_pb2.Opportunity(
            symbol="CAPR",
            action=analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER,
            conviction=0.7,
            thesis="Quality dip",
            strategy_id="quality-dip-buy",
            source="watchlist",
            opportunity_key="u1|CAPR|quality-dip-buy",
            provenance=["watchlist"],
            live_price=12.34,
            change_pct=0.02,
            conditions=[
                analysis_pb2.ConditionEval(
                    ref_name="close",
                    lhs_value=12.34,
                    threshold=12.0,
                    fn=">",
                    state=analysis_pb2.CONDITION_STATE_PASS,
                    distance_to_threshold=0.028,
                )
            ],
        )
        enriched.sparkline.append(analysis_pb2.SparklinePoint(close=12.0))
        enriched.sparkline.append(analysis_pb2.SparklinePoint())  # gap → null
        # A bare row: no live_price (AC-11 → omit), no conditions.
        bare = analysis_pb2.Opportunity(
            symbol="AAPL",
            action=analysis_pb2.OPPORTUNITY_ACTION_TAG_ADD,
            conviction=0.5,
            opportunity_key="u1|AAPL|s",
        )
        resp = analysis_pb2.ListOpportunitiesResponse(opportunities=[enriched, bare])

        mock_stub = MagicMock()
        mock_stub.ListOpportunities = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.list_opportunities(user_id="u1", min_conviction=0.0)

        assert mock_grpc.secure_channel.call_args[0][0] == client.ANALYSIS_ENDPOINT
        opps = result["opportunities"]
        o0, o1 = opps[0], opps[1]

        # Enriched row: live_price present; target/stop OMITTED (never a fabricated 0); no sparkline
        # key (deprecated field 17); conditions carry the emitted leaves with the enum NAME.
        assert o0["live_price"] == pytest.approx(12.34)
        assert "target_price" not in o0 and "stop_price" not in o0
        assert "sparkline" not in o0
        assert o0["conditions"][0]["ref_name"] == "close"
        assert o0["conditions"][0]["state"] == "CONDITION_STATE_PASS"
        assert o0["action"] == "OPPORTUNITY_ACTION_TAG_ENTER"

        # Bare row: live_price omitted (AC-11), no conditions key.
        assert "live_price" not in o1
        assert "conditions" not in o1

        # Caller-scoped: forwards x-user-id, carries NO admin x-access-scope.
        meta = mock_stub.ListOpportunities.call_args.kwargs["metadata"]
        assert ("x-user-id", "u1") in meta
        assert not any(k == "x-access-scope" for k, _ in meta)

    @pytest.mark.asyncio
    async def test_projects_data_unavailable_and_response_pending_flags(self):
        """feature 185 FR-6/@AC-10: a data_unavailable row is projected with the flag (an evaluated
        row with False), and the response-level computing/compute_failed flags are surfaced at the
        top level so a cold/failed queue is not reported as a silently-empty list."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        unavailable = analysis_pb2.Opportunity(
            symbol="GME",
            action=analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER,
            conviction=0.0,
            opportunity_key="u1|GME|s",
            provenance=["watchlist", "unavailable"],
            data_unavailable=True,
        )
        evaluated = analysis_pb2.Opportunity(
            symbol="AAPL",
            action=analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER,
            conviction=0.4,
            opportunity_key="u1|AAPL|s",
            provenance=["watchlist"],
        )
        resp = analysis_pb2.ListOpportunitiesResponse(
            opportunities=[unavailable, evaluated], computing=True, compute_failed=False
        )
        mock_stub = MagicMock()
        mock_stub.ListOpportunities = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.list_opportunities(user_id="u1", min_conviction=0.0)

        assert result["opportunities"][0]["data_unavailable"] is True
        assert (
            result["opportunities"][1]["data_unavailable"] is False
        )  # evaluated → not unavailable
        assert result["computing"] is True
        assert result["compute_failed"] is False

    @pytest.mark.asyncio
    async def test_projects_formula_unreadable_row(self):
        """feature 289 @AC-6: the marked MYSZ/s-1 row surfaces formula_unreadable True (and is not
        also data_unavailable); an evaluated row carries False."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        marked = analysis_pb2.Opportunity(
            symbol="MYSZ",
            action=analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED,
            conviction=0.0,
            strategy_id="s-1",
            opportunity_key="u1|MYSZ|s-1",
            provenance=["watchlist", "formula_unreadable"],
            formula_unreadable=True,
        )
        evaluated = analysis_pb2.Opportunity(
            symbol="AAPL",
            action=analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER,
            conviction=0.4,
            strategy_id="s-2",
            opportunity_key="u1|AAPL|s-2",
            provenance=["watchlist"],
        )
        resp = analysis_pb2.ListOpportunitiesResponse(opportunities=[marked, evaluated])
        mock_stub = MagicMock()
        mock_stub.ListOpportunities = AsyncMock(return_value=resp)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result = await client.list_opportunities(user_id="u1", min_conviction=0.0)

        row = result["opportunities"][0]
        assert (row["symbol"], row["strategy_id"]) == ("MYSZ", "s-1")
        assert row["formula_unreadable"] is True
        assert row["data_unavailable"] is False
        assert row["action"] == "OPPORTUNITY_ACTION_TAG_UNSPECIFIED"
        assert result["opportunities"][1]["formula_unreadable"] is False

    @pytest.mark.asyncio
    async def test_pagination_pass_through(self):
        """feature 187 AC-4: page_size/page_token forwarded, next_page_token surfaced."""
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore
        from gen.common.v1 import common_pb2  # type: ignore

        # Page 1: has a next_page_token.
        resp1 = analysis_pb2.ListOpportunitiesResponse(
            opportunities=[
                analysis_pb2.Opportunity(symbol="AAPL", conviction=0.6, opportunity_key="u1|AAPL|s")
            ],
            page=common_pb2.PageResponse(next_page_token="50"),
        )
        mock_stub = MagicMock()
        mock_stub.ListOpportunities = AsyncMock(return_value=resp1)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                result1 = await client.list_opportunities(
                    user_id="u1", min_conviction=0.0, page_size=50, page_token=""
                )

        sent1 = mock_stub.ListOpportunities.call_args.args[0]
        assert sent1.page.page_size == 50
        assert sent1.page.page_token == ""
        assert result1["next_page_token"] == "50"

        # Page 2: terminal (empty next_page_token).
        resp2 = analysis_pb2.ListOpportunitiesResponse(
            opportunities=[
                analysis_pb2.Opportunity(symbol="TSLA", conviction=0.4, opportunity_key="u1|TSLA|s")
            ],
            page=common_pb2.PageResponse(next_page_token=""),
        )
        mock_stub2 = MagicMock()
        mock_stub2.ListOpportunities = AsyncMock(return_value=resp2)
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub2):
                result2 = await client.list_opportunities(
                    user_id="u1", min_conviction=0.0, page_size=50, page_token="50"
                )

        sent2 = mock_stub2.ListOpportunities.call_args.args[0]
        assert sent2.page.page_size == 50
        assert sent2.page.page_token == "50"
        assert result2["next_page_token"] == ""


# ── Admin user management + cross-user profile client helpers (feature 183) ──


def _identity_stub_cm(mock_stub):
    """Patch grpc + IdentityServiceStub; returns the patch context managers to enter."""
    from gen.identity.v1 import identity_pb2_grpc  # type: ignore

    grpc_patch = patch("app.client.mtls")
    stub_patch = patch.object(identity_pb2_grpc, "IdentityServiceStub", return_value=mock_stub)
    return grpc_patch, stub_patch


def _make_user_metadata(um_cls, ts_cls, struct_cls):
    um = um_cls(user_id="target-1", email="target@example.com", phone="+1-555-0100")
    um.display_name = "Jane Q"
    s = struct_cls()
    s.update({"team": "quant"})
    um.metadata.CopyFrom(s)
    ts = ts_cls()
    ts.FromJsonString("2026-02-02T00:00:00Z")
    um.metadata_updated_at.CopyFrom(ts)
    return um


@pytest.mark.asyncio
async def test_admin_get_user_metadata_projection_parity():
    """admin_get_user_metadata projects the real UserMetadata proto to the 6 camelCase keys."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # type: ignore  # noqa: F401
    from google.protobuf.struct_pb2 import Struct
    from google.protobuf.timestamp_pb2 import Timestamp

    um = _make_user_metadata(identity_pb2.UserMetadata, Timestamp, Struct)
    resp = identity_pb2.GetUserMetadataResponse(user_metadata=um)
    mock_stub = MagicMock()
    mock_stub.AdminGetUserMetadata = AsyncMock(return_value=resp)

    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        result = await client.admin_get_user_metadata("target-1")

    assert set(result.keys()) == {
        "userId",
        "email",
        "phone",
        "displayName",
        "metadata",
        "metadataUpdatedAt",
    }
    assert result["userId"] == "target-1"
    assert result["displayName"] == "Jane Q"
    assert result["phone"] == "+1-555-0100"
    assert result["metadata"] == {"team": "quant"}


@pytest.mark.asyncio
async def test_admin_update_user_metadata_sends_only_provided_fields():
    """admin_update_user_metadata sets only display_name and targets the request-body user_id."""
    from gen.identity.v1 import identity_pb2  # type: ignore
    from google.protobuf.struct_pb2 import Struct
    from google.protobuf.timestamp_pb2 import Timestamp

    um = _make_user_metadata(identity_pb2.UserMetadata, Timestamp, Struct)
    resp = identity_pb2.UpdateUserMetadataResponse(user_metadata=um)
    mock_stub = MagicMock()
    mock_stub.AdminUpdateUserMetadata = AsyncMock(return_value=resp)

    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        await client.admin_update_user_metadata("target-1", display_name="Jane Quant")

    req = mock_stub.AdminUpdateUserMetadata.call_args.args[0]
    assert req.user_id == "target-1"
    assert req.HasField("display_name") and req.display_name == "Jane Quant"
    assert not req.HasField("phone")
    assert not req.HasField("metadata")


@pytest.mark.asyncio
async def test_create_user_maps_role_strings_to_enums_and_hides_password(caplog):
    """create_user maps role strings to Role enum ints; the plaintext password never leaks."""
    from gen.identity.v1 import identity_pb2  # type: ignore

    resp = identity_pb2.CreateUserResponse(
        user=identity_pb2.User(user_id="new-1", email="q@example.com", roles=[2], is_active=True)
    )
    mock_stub = MagicMock()
    mock_stub.CreateUser = AsyncMock(return_value=resp)

    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with caplog.at_level("DEBUG"), grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        result = await client.create_user("q@example.com", "Str0ng-P4ss!", ["trader", "admin"])

    req = mock_stub.CreateUser.call_args.args[0]
    assert list(req.roles) == [2, 1]  # trader=2, admin=1
    assert result == {
        "userId": "new-1",
        "email": "q@example.com",
        "roles": ["trader"],
        "isActive": True,
        "createdAt": None,
    }
    assert "password" not in result
    assert "Str0ng-P4ss!" not in caplog.text


@pytest.mark.asyncio
async def test_reset_password_never_echoes_or_logs_plaintext(caplog):
    """reset_password returns a success dict without the password and logs no plaintext (AC-4)."""
    from gen.identity.v1 import identity_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.UpdatePassword = AsyncMock(return_value=identity_pb2.UpdatePasswordResponse())

    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with caplog.at_level("DEBUG"), grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        result = await client.reset_password("target-1", "N3w-P4ssw0rd!")

    assert result == {"success": True, "userId": "target-1"}
    assert "N3w-P4ssw0rd!" not in caplog.text
    assert "N3w-P4ssw0rd!" not in str(result)


@pytest.mark.asyncio
async def test_admin_helpers_forward_derived_scope_and_caller_not_target():
    """Admin helpers forward the caller's derived scope + own x-user-id; target rides the body."""
    from gen.identity.v1 import identity_pb2  # type: ignore
    from google.protobuf.struct_pb2 import Struct
    from google.protobuf.timestamp_pb2 import Timestamp

    um = _make_user_metadata(identity_pb2.UserMetadata, Timestamp, Struct)
    resp = identity_pb2.GetUserMetadataResponse(user_metadata=um)
    mock_stub = MagicMock()
    mock_stub.AdminGetUserMetadata = AsyncMock(return_value=resp)

    token = client.set_caller("caller-admin", 15, "trace-1")  # 15 carries the ADMIN bit
    try:
        grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
        with grpc_patch as mock_grpc, stub_patch:
            mock_grpc.secure_channel.return_value = _channel_cm()
            await client.admin_get_user_metadata("target-9")
    finally:
        client.reset_caller(token)

    meta = dict(mock_stub.AdminGetUserMetadata.call_args.kwargs["metadata"])
    assert meta.get("x-access-scope") == "15"
    assert meta.get("x-user-id") == "caller-admin"  # caller, NOT the target
    req = mock_stub.AdminGetUserMetadata.call_args.args[0]
    assert req.user_id == "target-9"  # target selected by request body


@pytest.mark.asyncio
async def test_list_users_projects_password_free_views():
    """list_users returns password-free camelCase user views."""
    from gen.identity.v1 import identity_pb2  # type: ignore

    resp = identity_pb2.ListUsersResponse(
        users=[identity_pb2.User(user_id="u1", email="a@b.c", roles=[1, 2], is_active=True)]
    )
    mock_stub = MagicMock()
    mock_stub.ListUsers = AsyncMock(return_value=resp)

    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        result = await client.list_users()

    assert result == [
        {
            "userId": "u1",
            "email": "a@b.c",
            "roles": ["admin", "trader"],
            "isActive": True,
            "createdAt": None,
        }
    ]
    assert all("password" not in u and "passwordHash" not in u for u in result)


class TestManageStrategySectorOverrides:
    """Feature 217 — per-sector override list maps onto StrategyDefinition field 15."""

    async def _sent(self, defn: dict):
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # type: ignore

        mock_stub = MagicMock()
        mock_stub.ManageStrategy = AsyncMock(return_value=analysis_pb2.StrategyDefinition())
        with patch("app.client.mtls") as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with patch.object(analysis_pb2_grpc, "AnalysisServiceStub", return_value=mock_stub):
                await client.manage_strategy(user_id="u-1", operation="register", definition=defn)
        return mock_stub.ManageStrategy.call_args.args[0].definition

    @pytest.mark.asyncio
    async def test_maps_overrides_with_sector_enum(self):
        from gen.common.v1 import common_pb2  # type: ignore

        sent = await self._sent(
            {
                "strategy_id": "x",
                "sector_param_overrides": [
                    {
                        "component_ref": "fscore",
                        "param_name": "de_bad",
                        "default_value": 2.0,
                        "by_sector": {"financials": 12.0, "SECTOR_TECHNOLOGY": 1.5},
                    }
                ],
            }
        )
        (ov,) = sent.sector_param_overrides
        assert (ov.component_ref, ov.param_name, ov.default_value) == ("fscore", "de_bad", 2.0)
        assert {(sv.sector, sv.value) for sv in ov.by_sector} == {
            (common_pb2.Sector.SECTOR_FINANCIALS, 12.0),
            (common_pb2.Sector.SECTOR_TECHNOLOGY, 1.5),
        }

    @pytest.mark.asyncio
    async def test_unknown_sector_rejected(self):
        with pytest.raises(ValueError, match="unknown sector"):
            await self._sent(
                {
                    "strategy_id": "x",
                    "sector_param_overrides": [
                        {
                            "component_ref": "c",
                            "param_name": "p",
                            "default_value": 1,
                            "by_sector": {"TECH": 2},
                        }
                    ],
                }
            )

    @pytest.mark.asyncio
    async def test_absent_overrides_send_none(self):
        sent = await self._sent({"strategy_id": "x"})
        assert len(sent.sector_param_overrides) == 0


# ── ResolveExternalIdentity role decoding (feature 371) ─────────────────────


async def _resolve_with(reply):
    mock_stub = MagicMock()
    mock_stub.ResolveExternalIdentity = AsyncMock(return_value=reply)
    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        return await client.resolve_external_identity(
            "https://auth.example.test", "sso-subject-1", trace_id="t", timeout_s=1.0
        )


@pytest.mark.asyncio
async def test_resolve_external_identity_decodes_the_wire_golden():
    """@AC-1: identity's encoded {admin,trader} decodes to the role strings."""
    from gen.identity.v1 import identity_pb2  # type: ignore

    raw = bytes.fromhex(ROLE_WIRE["resolve_external_identity_response"]["hex"])
    got = await _resolve_with(identity_pb2.ResolveExternalIdentityResponse.FromString(raw))
    assert got == {"user_id": "u1", "roles": ["admin", "trader"], "is_active": True}


@pytest.mark.asyncio
@pytest.mark.parametrize(("wire", "roles"), [([-1], []), ([1, 99], ["admin"])])
async def test_resolve_external_identity_drops_unknown_role_numbers(caplog, wire, roles):
    """@AC-5: an unknown role number is dropped (fail closed) and warned once per value."""
    from gen.identity.v1 import identity_pb2  # type: ignore

    reply = identity_pb2.ResolveExternalIdentityResponse(user_id="u1", roles=wire, is_active=True)
    with caplog.at_level(logging.WARNING, logger="app.sso_mode"):
        first = await _resolve_with(reply)
        second = await _resolve_with(reply)

    assert first["roles"] == roles and second["roles"] == roles
    unknown = [r for r in wire if r not in (1, 2, 3)]
    warns = [r for r in caplog.records if r.name == "app.sso_mode" and r.levelno == logging.WARNING]
    assert [r.getMessage() for r in warns] == [
        f"Dropped unknown role number {r} from ResolveExternalIdentity" for r in unknown
    ]
    assert [r.role for r in warns] == unknown
    assert "sso-subject-1" not in caplog.text and "https://auth.example.test" not in caplog.text


@pytest.mark.asyncio
async def test_admin_tools_read_identity_wire_roles():
    """@AC-8: get_user and list_users project identity's encoded {trader,viewer}."""
    from gen.identity.v1 import identity_pb2  # type: ignore

    raw = bytes.fromhex(ROLE_WIRE["get_user_response"]["hex"])
    mock_stub = MagicMock()
    mock_stub.GetUser = AsyncMock(return_value=identity_pb2.GetUserResponse.FromString(raw))
    mock_stub.ListUsers = AsyncMock(return_value=identity_pb2.ListUsersResponse.FromString(raw))
    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        assert (await client.get_user("u1"))["roles"] == ["trader", "viewer"]
        assert (await client.list_users())[0]["roles"] == ["trader", "viewer"]


@pytest.mark.asyncio
async def test_manage_user_set_roles_encodes_identity_wire_bytes():
    """@AC-8: set_user_roles sends the bytes identity stores as {trader,viewer}."""
    from gen.identity.v1 import identity_pb2  # type: ignore

    golden = ROLE_WIRE["set_user_roles_request"]
    mock_stub = MagicMock()
    mock_stub.SetUserRoles = AsyncMock(return_value=identity_pb2.SetUserRolesResponse())
    grpc_patch, stub_patch = _identity_stub_cm(mock_stub)
    with grpc_patch as mock_grpc, stub_patch:
        mock_grpc.secure_channel.return_value = _channel_cm()
        await client.set_user_roles(golden["user_id"], ["trader", "viewer"])
    assert mock_stub.SetUserRoles.call_args.args[0].SerializeToString().hex() == golden["hex"]
