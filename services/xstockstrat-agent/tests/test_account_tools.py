"""Feature 164 — broker-account MCP tools (tool layer).

Drives the registered `manage_account` / `list_accounts` `.fn`s: verb dispatch + argument
validation, the offline-creation steer, gRPC error mapping, ownership forwarding, and catalog
registration. Mirrors the test_watchlist_tools harness (patch module-level client coroutines).
"""

import re
import uuid
from unittest.mock import AsyncMock, patch

import grpc
import pytest
from mcp.server.mcpserver import MCPServer
from mcp.server.mcpserver.exceptions import ToolError

from app import client
from app.tools import register_tools
from tests.conftest import ADMIN, TRADER, _ctx, catalog_tools

_ACCOUNT_TOOLS = ["manage_account", "list_accounts"]


def _make_server() -> MCPServer:
    server = MCPServer("test-agent")
    register_tools(server)
    return server


def _tool_fn(server: MCPServer, name: str):
    return server._tool_manager.get_tool(name).fn


# ── registration + inventory ─────────────────────────────────────────────────


def test_both_account_tools_registered():
    server = _make_server()
    for name in _ACCOUNT_TOOLS:
        assert server._tool_manager.get_tool(name) is not None, f"{name} not registered"


def test_endpoint_catalog_lists_the_new_tools():
    names = {t["name"] for t in catalog_tools()}
    assert set(_ACCOUNT_TOOLS) <= names


# ── manage_account register (AC-1 dispatch, AC-2, AC-3) ──────────────────────


@pytest.mark.asyncio
async def test_register_dispatches_to_client():
    mock = AsyncMock(return_value={"account": {"id": "acct-7"}})
    with patch.object(client, "register_broker_account", mock):
        server = _make_server()
        out = await _tool_fn(server, "manage_account")(
            ctx=_ctx(TRADER),
            operation="register",
            display_name="My Alpaca",
            broker_type="alpaca",
            credentials_json='{"api_key":"AK"}',
            mode="paper",
        )
    assert out["account"]["id"] == "acct-7"
    mock.assert_awaited_once_with("u-2", "My Alpaca", "alpaca", '{"api_key":"AK"}', "paper")


_REGISTER = {
    "operation": "register",
    "display_name": "Agent account",
    "broker_type": "alpaca",
    "credentials_json": '{"api_key":"AK"}',
}
_MODE_ERROR = re.escape("requires mode: 'paper' or 'live'")


@pytest.mark.asyncio
@pytest.mark.parametrize("mode", ["paper", "live", " Live "])
async def test_ac13_register_forwards_the_mode(mode):
    """@AC-13: the mode the caller names reaches the client, last."""
    mock = AsyncMock(return_value={"account": {"id": "acct-7"}})
    with patch.object(client, "register_broker_account", mock):
        await _tool_fn(_make_server(), "manage_account")(ctx=_ctx(TRADER), mode=mode, **_REGISTER)
    assert mock.await_args.args[-1] == mode


@pytest.mark.asyncio
@pytest.mark.parametrize("mode", ["", "  ", "demo"])
async def test_ac23_register_without_a_valid_mode_makes_no_call(mode):
    """@AC-23: a missing or unknown mode is a tool error naming the two values; no RPC."""
    mock = AsyncMock()
    with patch.object(client, "register_broker_account", mock):
        with pytest.raises(ToolError, match="register " + _MODE_ERROR):
            await _tool_fn(_make_server(), "manage_account")(
                ctx=_ctx(TRADER), mode=mode, **_REGISTER
            )
    mock.assert_not_awaited()


@pytest.mark.asyncio
@pytest.mark.parametrize(
    ("wrong", "error"),
    [
        ({"broker_type": "offline"}, "manage_offline_account"),
        ({"broker_type": ""}, re.escape("broker_type ('alpaca' or 'ibkr')")),
        ({"credentials_json": ""}, "register requires display_name"),
    ],
)
async def test_ac23_existing_register_errors_win_over_a_missing_mode(wrong, error):
    """@AC-23, @AC-2/@AC-3 (feature 164): with no mode either, the older error text still stands."""
    with patch.object(client, "register_broker_account", AsyncMock()) as mock:
        with pytest.raises(ToolError, match=error):
            await _tool_fn(_make_server(), "manage_account")(
                ctx=_ctx(TRADER), **(_REGISTER | wrong)
            )
    mock.assert_not_awaited()


@pytest.mark.asyncio
async def test_other_operations_ignore_the_mode():
    mock = AsyncMock(return_value={"deregistered": True, "account_id": "acct-7"})
    with patch.object(client, "deregister_broker_account", mock):
        await _tool_fn(_make_server(), "manage_account")(
            ctx=_ctx(TRADER), operation="deregister", account_id="acct-7", mode="demo"
        )
    mock.assert_awaited_once_with("u-2", "acct-7")


@pytest.mark.asyncio
@pytest.mark.parametrize("mode", ["paper", "live"])
async def test_ac33_create_account_forwards_the_mode(mode):
    """@AC-33: an offline account is created in the mode the caller names."""
    mock = AsyncMock(return_value={"account": {"id": "off-1"}})
    with patch.object(client, "register_offline_account", mock):
        await _tool_fn(_make_server(), "manage_offline_account")(
            _ctx(TRADER), operation="create_account", display_name="Agent offline", mode=mode
        )
    mock.assert_awaited_once_with("u-2", "Agent offline", mode)


@pytest.mark.asyncio
@pytest.mark.parametrize(
    ("args", "error"),
    [
        ({"display_name": "Agent offline"}, "create_account " + _MODE_ERROR),
        ({"display_name": "Agent offline", "mode": "demo"}, "create_account " + _MODE_ERROR),
        ({"display_name": ""}, "create_account requires a display_name"),
    ],
)
async def test_ac33_create_account_without_a_valid_mode_makes_no_call(args, error):
    with patch.object(client, "register_offline_account", AsyncMock()) as mock:
        with pytest.raises(ToolError, match=error):
            await _tool_fn(_make_server(), "manage_offline_account")(
                _ctx(TRADER), operation="create_account", **args
            )
    mock.assert_not_awaited()


@pytest.mark.asyncio
async def test_register_requires_broker_type():
    """@AC-2: a missing broker_type is rejected naming the expected values; no RPC is made."""
    mock = AsyncMock()
    with patch.object(client, "register_broker_account", mock):
        server = _make_server()
        with pytest.raises(ToolError, match=re.escape("broker_type ('alpaca' or 'ibkr')")):
            await _tool_fn(server, "manage_account")(
                ctx=_ctx(TRADER),
                operation="register",
                display_name="My Alpaca",
                broker_type="",
                credentials_json="{}",
            )
    mock.assert_not_awaited()


@pytest.mark.asyncio
async def test_register_rejects_offline_broker_type():
    """@AC-3: broker_type=offline is steered to manage_offline_account; no register RPC is made."""
    mock = AsyncMock()
    with patch.object(client, "register_broker_account", mock):
        server = _make_server()
        with pytest.raises(ToolError, match="manage_offline_account"):
            await _tool_fn(server, "manage_account")(
                ctx=_ctx(TRADER),
                operation="register",
                display_name="Manual book",
                broker_type="offline",
                credentials_json="",
            )
    mock.assert_not_awaited()


# ── manage_account update_credentials / deregister ───────────────────────────


@pytest.mark.asyncio
async def test_update_credentials_dispatches():
    mock = AsyncMock(return_value={"account": {"id": "acct-7"}})
    with patch.object(client, "update_broker_account_credentials", mock):
        server = _make_server()
        await _tool_fn(server, "manage_account")(
            ctx=_ctx(TRADER),
            operation="update_credentials",
            account_id="acct-7",
            credentials_json='{"api_key":"AKnew"}',
        )
    mock.assert_awaited_once_with("u-2", "acct-7", '{"api_key":"AKnew"}')


@pytest.mark.asyncio
async def test_update_credentials_requires_account_id():
    server = _make_server()
    with pytest.raises(ToolError, match="update_credentials requires"):
        await _tool_fn(server, "manage_account")(
            ctx=_ctx(TRADER), operation="update_credentials", credentials_json="{}"
        )


@pytest.mark.asyncio
async def test_deregister_dispatches():
    mock = AsyncMock(return_value={"deregistered": True, "account_id": "acct-7"})
    with patch.object(client, "deregister_broker_account", mock):
        server = _make_server()
        out = await _tool_fn(server, "manage_account")(
            ctx=_ctx(TRADER), operation="deregister", account_id="acct-7"
        )
    assert out == {"deregistered": True, "account_id": "acct-7"}
    mock.assert_awaited_once_with("u-2", "acct-7")


@pytest.mark.asyncio
async def test_deregister_permission_denied_maps_to_toolerror():
    """@AC-7: a non-owner's PERMISSION_DENIED from the backend surfaces as a ToolError."""
    err = grpc.aio.AioRpcError(
        grpc.StatusCode.PERMISSION_DENIED, None, None, details="account does not belong to caller"
    )
    with patch.object(client, "deregister_broker_account", AsyncMock(side_effect=err)):
        server = _make_server()
        with pytest.raises(
            ToolError, match=r"PERMISSION_DENIED: account does not belong to caller"
        ):
            await _tool_fn(server, "manage_account")(
                ctx=_ctx({"user_id": "user-99", "roles": ["trader"], "aud": "http://x"}),
                operation="deregister",
                account_id="acct-7",
            )


@pytest.mark.asyncio
async def test_update_credentials_ibkr_incomplete_maps_invalid_argument():
    """@AC-7: trading's INVALID_ARGUMENT for an incomplete IBKR blob surfaces as a ToolError."""
    err = grpc.aio.AioRpcError(
        grpc.StatusCode.INVALID_ARGUMENT,
        None,
        None,
        details="IBKR credentials_json missing required field(s): dh_prime",
    )
    with patch.object(client, "update_broker_account_credentials", AsyncMock(side_effect=err)):
        server = _make_server()
        with pytest.raises(ToolError, match="dh_prime"):
            await _tool_fn(server, "manage_account")(
                ctx=_ctx(TRADER),
                operation="update_credentials",
                account_id="acct-8",
                credentials_json='{"consumer_key":"ck"}',
            )


def test_manage_account_docstring_lists_ibkr_key_material():
    description = _make_server()._tool_manager.get_tool("manage_account").description
    for key in ("signature_key", "encryption_key", "dh_prime"):
        assert key in description


@pytest.mark.asyncio
async def test_unknown_operation_rejected():
    """@AC-8: an unknown operation is rejected listing the expected verbs."""
    server = _make_server()
    with pytest.raises(ToolError, match="register/update_credentials/deregister/resume"):
        await _tool_fn(server, "manage_account")(ctx=_ctx(TRADER), operation="delete_everything")


# ── manage_account resume (feature 169: AC-1/AC-2/AC-5) ─────────────────────


@pytest.mark.asyncio
async def test_resume_dispatches_to_client():
    """@AC-1/AC-5: resume with admin scope calls resume_broker_account and returns the account."""
    mock = AsyncMock(return_value={"account": {"id": "acct-7", "halted": False}})
    with patch.object(client, "resume_broker_account", mock):
        server = _make_server()
        out = await _tool_fn(server, "manage_account")(
            ctx=_ctx(ADMIN), operation="resume", account_id="acct-7", reason="false alarm"
        )
    assert out["account"]["id"] == "acct-7"
    assert out["account"]["halted"] is False
    mock.assert_awaited_once_with(user_id="u-1", account_id="acct-7", reason="false alarm")


@pytest.mark.asyncio
async def test_resume_requires_admin_scope():
    """@AC-2: resume with non-admin (trader) scope raises PermissionError."""
    mock = AsyncMock()
    with patch.object(client, "resume_broker_account", mock):
        server = _make_server()
        with pytest.raises(ToolError, match="admin scope"):
            await _tool_fn(server, "manage_account")(
                ctx=_ctx(TRADER), operation="resume", account_id="acct-7"
            )
    mock.assert_not_awaited()


@pytest.mark.asyncio
async def test_resume_requires_account_id():
    """Resume without account_id raises ValueError."""
    server = _make_server()
    with pytest.raises(ToolError, match="resume requires"):
        await _tool_fn(server, "manage_account")(ctx=_ctx(ADMIN), operation="resume", account_id="")


@pytest.mark.asyncio
async def test_resume_forwards_reason():
    """The optional reason parameter is forwarded verbatim to the client."""
    mock = AsyncMock(return_value={"account": {"id": "acct-7"}})
    with patch.object(client, "resume_broker_account", mock):
        server = _make_server()
        await _tool_fn(server, "manage_account")(
            ctx=_ctx(ADMIN), operation="resume", account_id="acct-7", reason="test reason"
        )
    mock.assert_awaited_once_with(user_id="u-1", account_id="acct-7", reason="test reason")


# ── list_accounts (AC-6) ─────────────────────────────────────────────────────


@pytest.mark.asyncio
async def test_list_accounts_returns_broker_and_offline():
    """@AC-6: list_accounts forwards the caller and returns broker + offline accounts by type."""
    mock = AsyncMock(
        return_value={
            "accounts": [
                {"id": "acct-7", "broker_type": "BROKER_TYPE_ALPACA"},
                {"id": "acct-9", "broker_type": "BROKER_TYPE_OFFLINE"},
            ]
        }
    )
    with patch.object(client, "list_broker_accounts", mock):
        server = _make_server()
        out = await _tool_fn(server, "list_accounts")(ctx=_ctx(TRADER))
    mock.assert_awaited_once_with("u-2")
    by_id = {a["id"]: a for a in out["accounts"]}
    assert by_id["acct-7"]["broker_type"] == "BROKER_TYPE_ALPACA"
    assert by_id["acct-9"]["broker_type"] == "BROKER_TYPE_OFFLINE"


@pytest.mark.asyncio
async def test_record_order_default_nonce_is_a_bare_uuid():
    """trading keys the order intent by client_order_id (a UUID column): the default must be one."""
    mock = AsyncMock(return_value={"order": {}})
    accounts = {"accounts": [{"id": "off-1", "broker_type": "BROKER_TYPE_OFFLINE"}]}
    with (
        patch.object(client, "record_offline_order", mock),
        patch.object(client, "list_broker_accounts", AsyncMock(return_value=accounts)),
    ):
        await _tool_fn(_make_server(), "manage_offline_account")(
            _ctx(TRADER),
            operation="record_order",
            account_id="off-1",
            symbol="AAPL",
            side="buy",
            qty=1,
        )
    nonce = mock.await_args.args[-1]
    assert str(uuid.UUID(nonce)) == nonce


@pytest.mark.asyncio
async def test_record_order_rejects_non_uuid_nonce_before_any_rpc():
    mock = AsyncMock()
    with (
        patch.object(client, "record_offline_order", mock),
        patch.object(client, "list_broker_accounts", mock),
    ):
        with pytest.raises(ToolError, match="client_order_id must be a UUID"):
            await _tool_fn(_make_server(), "manage_offline_account")(
                _ctx(TRADER),
                operation="record_order",
                account_id="off-1",
                symbol="AAPL",
                side="buy",
                qty=1,
                client_order_id="smoke-1",
            )
    mock.assert_not_awaited()
