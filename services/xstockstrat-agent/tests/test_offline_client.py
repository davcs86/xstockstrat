"""Feature 157 — app/client.py offline-account gRPC wrappers.

Exercises the real dict→proto request builders against a mocked TradingService stub: the confirm
path (@AC-6) forwards x-user-id + the fill fields and returns the server-DERIVED status (not an
echo of the request), and the register/record builders bind BROKER_TYPE_OFFLINE / signed side.
"""

from unittest.mock import AsyncMock, MagicMock, patch

import pytest
from mcp.server.mcpserver.exceptions import ToolError

from app import client


def _channel_cm():
    cm = MagicMock()
    cm.__aenter__ = AsyncMock(return_value=MagicMock())
    cm.__aexit__ = AsyncMock(return_value=False)
    return cm


def _patch_trading_stub(mock_stub):
    from gen.trading.v1 import trading_pb2_grpc  # type: ignore

    grpc_patch = patch("app.client.mtls")
    stub_patch = patch.object(trading_pb2_grpc, "TradingServiceStub", return_value=mock_stub)
    return grpc_patch, stub_patch


@pytest.mark.asyncio
async def test_confirm_offline_order_forwards_user_and_returns_derived_status():
    """@AC-6: confirm forwards x-user-id + fill fields; the returned status is the server's
    (FILLED here), proving the tool surfaces the derived status rather than echoing the request."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    # The stub returns a genuinely server-derived FILLED order (status 3), not a request echo.
    server_order = trading_pb2.Order(
        order_id="ord-1",
        status=3,  # ORDER_STATUS_FILLED — derived by the service from filled_qty == qty
        filled_qty=10,
        filled_avg_price=190.25,
        broker_type=3,  # BROKER_TYPE_OFFLINE
    )
    mock_stub = MagicMock()
    mock_stub.ConfirmOrder = AsyncMock(return_value=server_order)

    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.confirm_offline_order(
                "user-42", "ord-1", filled_qty=10, filled_avg_price=190.25
            )

    assert mock_grpc.secure_channel.call_args[0][0] == client.TRADING_ENDPOINT
    sent = mock_stub.ConfirmOrder.call_args.args[0]
    # The request carries the fill fields...
    assert sent.order_id == "ord-1"
    assert sent.filled_qty == 10
    assert sent.filled_avg_price == 190.25
    # The deprecated request-body user_id is no longer sent — ownership is resolved server-side
    # from the x-user-id metadata the edge injects, never from the body.
    assert sent.user_id == ""
    meta = mock_stub.ConfirmOrder.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    # The returned status is the SERVER's derived value (3 = FILLED), surfaced verbatim.
    assert out["order"]["status"] == "ORDER_STATUS_FILLED"
    assert out["order"]["filled_qty"] == 10


@pytest.mark.asyncio
@pytest.mark.parametrize(("mode", "trading_mode"), [("paper", 1), ("live", 2)])
async def test_register_offline_account_binds_offline_broker_type(mode, trading_mode):
    """@AC-33 (feature 390): the request carries the named mode, never the deprecated is_paper."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.RegisterBrokerAccount = AsyncMock(
        return_value=trading_pb2.RegisterBrokerAccountResponse(
            account=trading_pb2.BrokerAccount(id="off-1", broker_type=3, is_active=True)
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.register_offline_account("user-42", "Manual Book", mode)

    sent = mock_stub.RegisterBrokerAccount.call_args.args[0]
    assert sent.broker_type == 3  # BROKER_TYPE_OFFLINE
    assert sent.trading_mode == trading_mode
    assert [f.name for f, _ in sent.ListFields() if f.name == "is_paper"] == []
    assert sent.credentials_json == ""  # offline accounts carry no credentials
    meta = mock_stub.RegisterBrokerAccount.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    assert out["account"]["broker_type"] == "BROKER_TYPE_OFFLINE"


@pytest.mark.asyncio
async def test_register_offline_account_rejects_an_unknown_mode_without_rpc():
    mock_stub = MagicMock()
    mock_stub.RegisterBrokerAccount = AsyncMock()
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            with pytest.raises(ValueError, match="unsupported mode ''"):
                await client.register_offline_account("user-42", "Manual Book", "")
    mock_stub.RegisterBrokerAccount.assert_not_awaited()


@pytest.mark.asyncio
async def test_record_offline_order_signs_side_and_forwards_user():
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.PlaceOrder = AsyncMock(
        return_value=trading_pb2.Order(order_id="ord-9", status=1, broker_type=3)
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.record_offline_order(
                "user-42", "off-1", "AAPL", "sell", "market", 5, "nonce-1"
            )

    sent = mock_stub.PlaceOrder.call_args.args[0]
    assert sent.symbol == "AAPL"
    assert sent.side == 2  # OrderSide SELL
    assert sent.order_type == 1  # MARKET
    assert sent.qty == 5
    assert sent.account_id == "off-1"
    assert sent.client_order_id == "nonce-1"
    assert out["order"]["order_id"] == "ord-9"


@pytest.mark.asyncio
async def test_record_offline_order_rejects_bad_side():
    with pytest.raises(ValueError, match="invalid side"):
        await client.record_offline_order("u", "off-1", "AAPL", "hodl", "market", 5, "n")


def _patch_portfolio_stub(mock_stub):
    from gen.portfolio.v1 import portfolio_pb2_grpc  # type: ignore

    grpc_patch = patch("app.client.mtls")
    stub_patch = patch.object(portfolio_pb2_grpc, "PortfolioServiceStub", return_value=mock_stub)
    return grpc_patch, stub_patch


@pytest.mark.asyncio
async def test_list_account_positions_forwards_user_id_via_header():
    """Regression: list_positions once failed with "user_id required" because the wrapper sent
    no user_id at all. The portfolio ListPositions handler now resolves the caller from the
    x-user-id header, so the wrapper forwards identity as metadata only and leaves the deprecated
    request-body user_id unset."""
    from gen.portfolio.v1 import portfolio_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ListPositions = AsyncMock(
        return_value=portfolio_pb2.ListPositionsResponse(positions=[])
    )
    grpc_patch, stub_patch = _patch_portfolio_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_positions("user-42", "off-1")

    sent = mock_stub.ListPositions.call_args.args[0]
    # user_id is resolved server-side from the x-user-id header, so the deprecated request-body
    # field is left unset and the identity travels only as metadata.
    assert sent.user_id == ""
    assert sent.account_id == "off-1"
    meta = mock_stub.ListPositions.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    assert out == {"positions": [], "next_page_token": ""}


@pytest.mark.asyncio
async def test_list_account_orders_forwards_user_id_in_request_body():
    """The known-good reference path: list_account_orders already carries user_id in the body.
    Pinned alongside positions so the two reconciliation reads stay symmetric."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ListOrders = AsyncMock(return_value=trading_pb2.ListOrdersResponse(orders=[]))
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_account_orders("user-42", "off-1")

    sent = mock_stub.ListOrders.call_args.args[0]
    assert sent.user_id == "user-42"
    assert sent.account_id == "off-1"
    meta = mock_stub.ListOrders.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    assert out == {"orders": []}


# ── Feature 163 — snapshot_offline_positions client + provenance passthrough ──


@pytest.mark.asyncio
async def test_snapshot_offline_positions_forwards_baseline_and_user():
    """Step 13 @AC-13: snapshot_offline_positions parses the positions_json array, builds
    PositionBaseline messages, and forwards them with account_id, client_snapshot_id, as_of,
    and the x-user-id header to the SnapshotOfflinePositions RPC."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_resp = trading_pb2.SnapshotOfflinePositionsResponse(
        account_id="off-1",
        committed_count=2,
        warnings=["advisory: unconfirmed NEW orders"],
    )
    mock_stub = MagicMock()
    mock_stub.SnapshotOfflinePositions = AsyncMock(return_value=mock_resp)

    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.snapshot_offline_positions(
                "user-42",
                "off-1",
                "2026-01-15T16:00:00Z",
                "snap-nonce-1",
                '[{"symbol":"AAPL","qty":100,"avg_cost_per_share":150.00},'
                '{"symbol":"NVDA","qty":50,"avg_cost_per_share":200.00}]',
            )

    # Verify the gRPC call target.
    assert mock_grpc.secure_channel.call_args[0][0] == client.TRADING_ENDPOINT

    sent = mock_stub.SnapshotOfflinePositions.call_args.args[0]
    assert sent.account_id == "off-1"
    assert sent.user_id == "user-42"
    assert sent.client_snapshot_id == "snap-nonce-1"
    assert len(sent.positions) == 2
    assert sent.positions[0].symbol == "AAPL"
    assert sent.positions[0].qty == 100.0
    assert sent.positions[0].avg_cost_per_share == 150.0
    assert sent.positions[1].symbol == "NVDA"
    assert sent.positions[1].qty == 50.0
    assert sent.as_of.seconds > 0  # as_of was set from the ISO string

    meta = mock_stub.SnapshotOfflinePositions.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta

    # Return shape matches the proto response.
    assert out["account_id"] == "off-1"
    assert out["committed_count"] == 2
    assert out["warnings"] == ["advisory: unconfirmed NEW orders"]


@pytest.mark.asyncio
async def test_snapshot_offline_positions_no_as_of():
    """When as_of is None the request omits the timestamp (server defaults to now)."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_resp = trading_pb2.SnapshotOfflinePositionsResponse(account_id="off-1", committed_count=1)
    mock_stub = MagicMock()
    mock_stub.SnapshotOfflinePositions = AsyncMock(return_value=mock_resp)

    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.snapshot_offline_positions(
                "user-42",
                "off-1",
                None,  # no as_of
                "snap-2",
                '[{"symbol":"AAPL","qty":10,"avg_cost_per_share":100}]',
            )

    sent = mock_stub.SnapshotOfflinePositions.call_args.args[0]
    assert sent.as_of.seconds == 0  # unset timestamp
    assert out["committed_count"] == 1


@pytest.mark.asyncio
async def test_snapshot_offline_positions_bad_json_raises():
    """Unparseable positions_json raises ValueError before any gRPC call."""
    with pytest.raises(ValueError, match="not valid JSON"):
        await client.snapshot_offline_positions("u", "off-1", None, "n", "not json{")


@pytest.mark.asyncio
async def test_snapshot_offline_positions_non_array_raises():
    """positions_json that parses but is not an array raises ValueError."""
    with pytest.raises(ValueError, match="JSON array"):
        await client.snapshot_offline_positions("u", "off-1", None, "n", '{"a":1}')


@pytest.mark.asyncio
async def test_list_positions_provenance_passthrough():
    """Step 13 @AC-13: list_account_positions passes through source and as_of provenance
    fields when the backend returns a Position carrying them (feature 163)."""
    from gen.portfolio.v1 import portfolio_pb2  # type: ignore
    from google.protobuf.timestamp_pb2 import Timestamp as PbTimestamp  # type: ignore

    as_of_ts = PbTimestamp()
    as_of_ts.FromJsonString("2026-01-15T16:00:00Z")
    pos = portfolio_pb2.Position(
        symbol="AAPL",
        qty=100,
        avg_entry_price=150.0,
        source=2,  # POSITION_SOURCE_BASELINE
        as_of=as_of_ts,
        account_id="off-1",
    )
    mock_stub = MagicMock()
    mock_stub.ListPositions = AsyncMock(
        return_value=portfolio_pb2.ListPositionsResponse(positions=[pos])
    )

    grpc_patch, stub_patch = _patch_portfolio_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_positions("user-42", "off-1")

    assert len(out["positions"]) == 1
    p = out["positions"][0]
    assert p["source"] == "POSITION_SOURCE_BASELINE"
    assert "as_of" in p  # timestamp is present
    assert p["symbol"] == "AAPL"
    assert "next_page_token" in out


@pytest.mark.asyncio
async def test_list_positions_pagination_passthrough():
    """Feature 169: pagination params are forwarded to the backend and next_page_token returned."""
    from gen.common.v1 import common_pb2  # type: ignore
    from gen.portfolio.v1 import portfolio_pb2  # type: ignore

    pos = portfolio_pb2.Position(symbol="AAPL", qty=10, account_id="off-1")
    mock_stub = MagicMock()
    mock_stub.ListPositions = AsyncMock(
        return_value=portfolio_pb2.ListPositionsResponse(
            positions=[pos],
            page=common_pb2.PageResponse(next_page_token="tok-2"),
        )
    )
    grpc_patch, stub_patch = _patch_portfolio_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_positions(
                "user-42", account_id="off-1", limit=10, page_token="tok-1"
            )

    sent = mock_stub.ListPositions.call_args.args[0]
    assert sent.page.page_size == 10
    assert sent.page.page_token == "tok-1"
    assert out["next_page_token"] == "tok-2"
    assert len(out["positions"]) == 1


@pytest.mark.asyncio
async def test_list_positions_all_accounts():
    """Feature 169: omitting account_id returns positions across all user accounts."""
    from gen.portfolio.v1 import portfolio_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ListPositions = AsyncMock(
        return_value=portfolio_pb2.ListPositionsResponse(positions=[])
    )
    grpc_patch, stub_patch = _patch_portfolio_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_positions("user-42")

    sent = mock_stub.ListPositions.call_args.args[0]
    assert sent.account_id == ""
    assert out == {"positions": [], "next_page_token": ""}


@pytest.mark.asyncio
@pytest.mark.parametrize("fees", [None, 0.0, 1.25])
async def test_confirm_offline_order_fees_presence(fees):
    """Feature 240 @AC-17: fees is sent only when given; omitted keeps the stored value."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ConfirmOrder = AsyncMock(return_value=trading_pb2.Order(order_id="ord-3"))
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            await client.confirm_offline_order(
                "user-42", "ord-3", filled_qty=10, filled_avg_price=100.0, fees=fees
            )

    sent = mock_stub.ConfirmOrder.call_args.args[0]
    assert sent.HasField("fees") is (fees is not None)
    if fees is not None:
        assert sent.fees == fees


def test_get_order_and_list_orders_echo_fees():
    """Feature 240 @AC-17/@AC-33: an order's fees surface in the tool dict."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    out = client._order_to_dict(trading_pb2.Order(order_id="ord-3", fees=1.25))
    assert out["fees"] == 1.25


@pytest.mark.asyncio
async def test_list_positions_prints_new_fields():
    """Feature 240 @AC-33: day_pnl, day_pnl_pct, unrealized_pnl_pct, mark_source and mark_as_of are
    all present, including zero values."""
    from gen.portfolio.v1 import portfolio_pb2  # type: ignore
    from google.protobuf.timestamp_pb2 import Timestamp as PbTimestamp  # type: ignore

    mark_as_of = PbTimestamp()
    mark_as_of.FromJsonString("2026-10-19T14:00:00Z")
    pos = portfolio_pb2.Position(
        symbol="MSFT",
        qty=10,
        account_id="acc-1",
        mark_source=portfolio_pb2.MARK_SOURCE_QUOTE,
        mark_as_of=mark_as_of,
    )
    mock_stub = MagicMock()
    mock_stub.ListPositions = AsyncMock(
        return_value=portfolio_pb2.ListPositionsResponse(positions=[pos])
    )
    grpc_patch, stub_patch = _patch_portfolio_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_positions("user-42", "acc-1")

    p = out["positions"][0]
    assert p["day_pnl"] == 0
    assert p["day_pnl_pct"] == 0
    assert p["unrealized_pnl_pct"] == 0
    assert p["mark_source"] == "MARK_SOURCE_QUOTE"
    assert p["mark_as_of"] == "2026-10-19T14:00:00Z"


@pytest.mark.asyncio
async def test_list_positions_passes_offline_state_unavailable():
    """@AC-3: the degraded marker and the zeroed day_pnl both reach the MCP dict, and a healthy
    position carries an explicit False (always_print_fields_with_no_presence)."""
    from gen.portfolio.v1 import portfolio_pb2  # type: ignore

    degraded = portfolio_pb2.Position(
        symbol="AAPL", qty=10, account_id="off-1", offline_state_unavailable=True, day_pnl=0
    )
    healthy = portfolio_pb2.Position(symbol="MSFT", qty=5, account_id="off-1", day_pnl=12.5)
    mock_stub = MagicMock()
    mock_stub.ListPositions = AsyncMock(
        return_value=portfolio_pb2.ListPositionsResponse(positions=[degraded, healthy])
    )

    grpc_patch, stub_patch = _patch_portfolio_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_positions("user-42", "off-1")

    by_symbol = {p["symbol"]: p for p in out["positions"]}
    assert by_symbol["AAPL"]["offline_state_unavailable"] is True
    assert by_symbol["AAPL"]["day_pnl"] == 0
    assert by_symbol["MSFT"]["offline_state_unavailable"] is False
    assert by_symbol["MSFT"]["day_pnl"] == 12.5


@pytest.mark.asyncio
@pytest.mark.parametrize(
    ("code", "details"),
    [
        ("INVALID_ARGUMENT", "filled_qty must be a finite number >= 0"),
        ("UNAVAILABLE", "positions not published; re-confirm to retry"),
    ],
)
async def test_manage_offline_account_confirm_order_surfaces_error_details(code, details):
    """@AC-4 @AC-5: a ConfirmOrder rejection or publish-failure reaches the caller with the
    backend's exact details, via the real client wrapper and the tool's error mapping."""
    import grpc
    from mcp.server.mcpserver import MCPServer

    from app.tools import register_tools
    from tests.conftest import TRADER, _ctx

    err = grpc.aio.AioRpcError(getattr(grpc.StatusCode, code), None, None, details=details)
    mock_stub = MagicMock()
    mock_stub.ConfirmOrder = AsyncMock(side_effect=err)
    server = MCPServer("test-agent")
    register_tools(server)
    fn = server._tool_manager.get_tool("manage_offline_account").fn

    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            with pytest.raises(ToolError) as excinfo:
                await fn(
                    _ctx(TRADER),
                    operation="confirm_order",
                    order_id="ord-1",
                    filled_qty=10,
                    filled_avg_price=190.25,
                )

    assert str(excinfo.value) == f"{code}: {details}"


# ── feature 390: record_order refuses anything it cannot prove is an offline account ──────────


def _record_order_stub(accounts=None, lookup_error=None):
    """A trading stub whose ListBrokerAccounts returns ``accounts`` (or raises) and whose
    PlaceOrder answers a NEW order."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ListBrokerAccounts = AsyncMock(
        return_value=trading_pb2.ListBrokerAccountsResponse(accounts=accounts or []),
        side_effect=lookup_error,
    )
    mock_stub.PlaceOrder = AsyncMock(return_value=trading_pb2.Order(order_id="ord-9", status=1))
    return mock_stub


async def _record_order(mock_stub, account_id):
    from mcp.server.mcpserver import MCPServer

    from app.tools import register_tools
    from tests.conftest import TRADER, _ctx

    server = MCPServer("test-agent")
    register_tools(server)
    fn = server._tool_manager.get_tool("manage_offline_account").fn
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            return await fn(
                _ctx(TRADER),
                operation="record_order",
                account_id=account_id,
                symbol="AAPL",
                side="buy",
                qty=1,
            )


def _owned_accounts():
    from gen.trading.v1 import trading_pb2  # type: ignore

    return [
        trading_pb2.BrokerAccount(id="acct-7", broker_type=1),  # a live Alpaca account
        trading_pb2.BrokerAccount(id="acct-9", broker_type=3, is_paper=True),  # offline
    ]


@pytest.mark.asyncio
async def test_ac110_record_order_refuses_a_broker_account():
    """@AC-110: a broker account id is refused and no PlaceOrder is made; the offline account's
    order is sent exactly once."""
    mock_stub = _record_order_stub(_owned_accounts())

    with pytest.raises(ToolError) as excinfo:
        await _record_order(mock_stub, "acct-7")
    assert "acct-7" in str(excinfo.value) and "offline" in str(excinfo.value)
    mock_stub.PlaceOrder.assert_not_awaited()

    out = await _record_order(mock_stub, "acct-9")
    assert out["order"]["order_id"] == "ord-9"
    assert mock_stub.PlaceOrder.await_count == 1
    assert mock_stub.PlaceOrder.call_args.args[0].account_id == "acct-9"
    for call in mock_stub.ListBrokerAccounts.call_args_list:
        assert ("x-user-id", "u-2") in call.kwargs["metadata"]


def _lookup_unavailable():
    import grpc

    return grpc.aio.AioRpcError(grpc.StatusCode.UNAVAILABLE, None, None, details="trading down")


@pytest.mark.asyncio
@pytest.mark.parametrize(
    "stub_args",
    [
        {"lookup_error": _lookup_unavailable()},
        {"accounts": _owned_accounts()},
        {"accounts": []},
    ],
    ids=["the lookup fails", "the id is not in the list", "the list is empty"],
)
async def test_ac141_record_order_fails_closed(stub_args):
    """@AC-141: when the account cannot be proven offline the tool errors and sends no order."""
    mock_stub = _record_order_stub(**stub_args)
    with pytest.raises(ToolError, match="acct-x.*no order was recorded"):
        await _record_order(mock_stub, "acct-x")
    mock_stub.PlaceOrder.assert_not_awaited()
