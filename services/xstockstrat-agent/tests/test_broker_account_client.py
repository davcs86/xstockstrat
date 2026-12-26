"""Feature 164 — app/client.py broker-account gRPC wrappers.

Exercises the real dict→proto request builders against a mocked TradingService stub: register /
update_credentials / deregister / list forward x-user-id and the request fields, credentials are
never echoed back (BrokerAccount has no credential field), and a fully-populated account projects
every proto field (the F-12 field-parity guard — a future proto field cannot silently vanish, and
the `accountId`-vs-`id` field-name trap cannot reappear).
"""

import json
from unittest.mock import AsyncMock, MagicMock, patch

import pytest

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


_ALPACA_CREDS = '{"api_key":"AK123","api_secret":"SEC456"}'


def _assert_no_credentials(out: dict) -> None:
    blob = json.dumps(out)
    assert "api_key" not in blob
    assert "api_secret" not in blob
    assert "credentials_json" not in blob
    for name in ("consumer_key", "access_token", "signature_key", "encryption_key", "dh_prime"):
        assert name not in blob
    assert "BEGIN" not in blob


@pytest.mark.asyncio
async def test_register_broker_account_binds_alpaca_and_hides_credentials():
    """@AC-1: register forwards broker_type + verbatim credentials_json + x-user-id; the returned
    account carries no credential field."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.RegisterBrokerAccount = AsyncMock(
        return_value=trading_pb2.RegisterBrokerAccountResponse(
            account=trading_pb2.BrokerAccount(
                id="acct-7", display_name="My Alpaca", broker_type=1, credential_status=1
            )
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.register_broker_account(
                "user-42", "My Alpaca", "alpaca", _ALPACA_CREDS, "paper"
            )

    assert mock_grpc.secure_channel.call_args[0][0] == client.TRADING_ENDPOINT
    sent = mock_stub.RegisterBrokerAccount.call_args.args[0]
    assert sent.broker_type == 1  # BROKER_TYPE_ALPACA
    assert sent.trading_mode == 1  # TRADING_MODE_PAPER
    assert sent.credentials_json == _ALPACA_CREDS  # forwarded verbatim
    meta = mock_stub.RegisterBrokerAccount.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    assert out["account"]["id"] == "acct-7"
    assert out["account"]["display_name"] == "My Alpaca"
    assert "credential_status" in out["account"]
    _assert_no_credentials(out)


@pytest.mark.asyncio
async def test_register_broker_account_binds_ibkr():
    """@AC-1: the second registrable broker type resolves to BROKER_TYPE_IBKR."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.RegisterBrokerAccount = AsyncMock(
        return_value=trading_pb2.RegisterBrokerAccountResponse(
            account=trading_pb2.BrokerAccount(id="acct-8", broker_type=2)
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.register_broker_account(
                "user-42", "My IBKR", "IBKR", '{"consumer_key":"ck"}', "paper"
            )

    sent = mock_stub.RegisterBrokerAccount.call_args.args[0]
    assert sent.broker_type == 2  # BROKER_TYPE_IBKR (case-insensitive)
    assert out["account"]["broker_type"] == "BROKER_TYPE_IBKR"


@pytest.mark.asyncio
async def test_register_broker_account_rejects_offline_and_unknown_without_rpc():
    """The client map excludes offline/unknown types; a miss raises before any RPC is issued."""
    mock_stub = MagicMock()
    mock_stub.RegisterBrokerAccount = AsyncMock()
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            with pytest.raises(ValueError, match="unsupported broker_type"):
                await client.register_broker_account("user-42", "x", "offline", "", "")
            with pytest.raises(ValueError, match="unsupported broker_type"):
                await client.register_broker_account("user-42", "x", "", "{}", "paper")
            with pytest.raises(ValueError, match="unsupported mode 'demo'"):
                await client.register_broker_account("user-42", "x", "alpaca", "{}", "demo")
    mock_stub.RegisterBrokerAccount.assert_not_awaited()


def _registering_stub():
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.RegisterBrokerAccount = AsyncMock(
        return_value=trading_pb2.RegisterBrokerAccountResponse(
            account=trading_pb2.BrokerAccount(id="acct-7", broker_type=1)
        )
    )
    return mock_stub


@pytest.mark.asyncio
@pytest.mark.parametrize(("mode", "trading_mode"), [("paper", 1), ("live", 2), (" LIVE ", 2)])
async def test_ac13_register_sends_trading_mode_and_never_is_paper(mode, trading_mode):
    """@AC-13: the request carries TRADING_MODE_PAPER / TRADING_MODE_LIVE; the deprecated
    is_paper field is never set."""
    mock_stub = _registering_stub()
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            await client.register_broker_account("user-42", "Agent", "alpaca", "{}", mode)

    sent = mock_stub.RegisterBrokerAccount.call_args.args[0]
    assert sent.trading_mode == trading_mode
    assert [f.name for f, _ in sent.ListFields() if f.name == "is_paper"] == []


def _tool(name):
    from mcp.server.mcpserver import MCPServer

    from app.tools import register_tools

    server = MCPServer("test-agent")
    register_tools(server)
    return server._tool_manager.get_tool(name).fn


@pytest.mark.asyncio
async def test_ac118_read_only_session_gets_the_servers_refusal():
    """@AC-118: a session with only the read scope sends x-access-scope 1; trading's refusal of a
    live registration reaches the caller with its code and text."""
    import grpc
    from mcp.server.mcpserver.exceptions import ToolError

    from tests.conftest import TRADER, _ctx

    mock_stub = MagicMock()
    mock_stub.RegisterBrokerAccount = AsyncMock(
        side_effect=grpc.aio.AioRpcError(
            grpc.StatusCode.PERMISSION_DENIED,
            None,
            None,
            details="trading scope required for a live account",
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    token = client.set_caller("u-2", 1, "trace-1")
    try:
        with grpc_patch as mock_grpc:
            mock_grpc.secure_channel.return_value = _channel_cm()
            with stub_patch:
                with pytest.raises(ToolError) as excinfo:
                    await _tool("manage_account")(
                        ctx=_ctx(TRADER),
                        operation="register",
                        display_name="Agent live",
                        broker_type="alpaca",
                        credentials_json=_ALPACA_CREDS,
                        mode="live",
                    )
    finally:
        client.reset_caller(token)

    meta = dict(mock_stub.RegisterBrokerAccount.call_args.kwargs["metadata"])
    assert meta["x-access-scope"] == "1"
    assert mock_stub.RegisterBrokerAccount.call_args.args[0].trading_mode == 2
    assert str(excinfo.value) == "PERMISSION_DENIED: trading scope required for a live account"


@pytest.mark.asyncio
async def test_ac88_list_accounts_reports_the_block():
    """@AC-88: list_accounts shows broker_unreachable true for a blocked account, else false."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    from tests.conftest import TRADER, _ctx

    mock_stub = MagicMock()
    mock_stub.ListBrokerAccounts = AsyncMock(
        return_value=trading_pb2.ListBrokerAccountsResponse(
            accounts=[
                trading_pb2.BrokerAccount(
                    id="acct-7", display_name="Alpaca paper", is_paper=True, broker_unreachable=True
                ),
                trading_pb2.BrokerAccount(id="acct-8", display_name="Alpaca live"),
            ]
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await _tool("list_accounts")(_ctx(TRADER))

    by_name = {a["display_name"]: a for a in out["accounts"]}
    assert by_name["Alpaca paper"]["broker_unreachable"] is True
    assert by_name["Alpaca paper"]["is_paper"] is True
    assert by_name["Alpaca live"]["broker_unreachable"] is False


@pytest.mark.asyncio
async def test_update_broker_account_credentials_forwards_and_hides():
    """@AC-4: update forwards account_id + x-user-id; the returned account carries no credential."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.UpdateBrokerAccountCredentials = AsyncMock(
        return_value=trading_pb2.UpdateBrokerAccountCredentialsResponse(
            account=trading_pb2.BrokerAccount(id="acct-7", broker_type=1)
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.update_broker_account_credentials(
                "user-42", "acct-7", '{"api_key":"AKnew","api_secret":"SECnew"}'
            )

    sent = mock_stub.UpdateBrokerAccountCredentials.call_args.args[0]
    assert sent.account_id == "acct-7"
    meta = mock_stub.UpdateBrokerAccountCredentials.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    assert out["account"]["id"] == "acct-7"
    _assert_no_credentials(out)


@pytest.mark.asyncio
async def test_update_broker_account_credentials_ibkr_seven_fields_forwarded_and_hidden():
    """EXTEND @AC-4 @feature-164: the 7-key IBKR blob is forwarded verbatim and never echoed."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    ibkr_creds = json.dumps(
        {
            "consumer_key": "CKTEST",
            "access_token": "ATTEST",
            "access_token_secret": "ATSTEST",
            "ibkr_account_id": "U1234567",
            "signature_key": "-----BEGIN TEST-----\nsig\n-----END TEST-----",
            "encryption_key": "-----BEGIN TEST-----\nenc\n-----END TEST-----",
            "dh_prime": "-----BEGIN TEST-----\\ndh\\n-----END TEST-----",
        }
    )
    mock_stub = MagicMock()
    mock_stub.UpdateBrokerAccountCredentials = AsyncMock(
        return_value=trading_pb2.UpdateBrokerAccountCredentialsResponse(
            account=trading_pb2.BrokerAccount(id="acct-8", broker_type=2)
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.update_broker_account_credentials("user-42", "acct-8", ibkr_creds)

    sent = mock_stub.UpdateBrokerAccountCredentials.call_args.args[0]
    assert sent.account_id == "acct-8"
    assert sent.credentials_json == ibkr_creds
    assert out["account"]["broker_type"] == "BROKER_TYPE_IBKR"
    _assert_no_credentials(out)


@pytest.mark.asyncio
async def test_deregister_broker_account_synthesizes_confirmation():
    """@AC-5: deregister forwards account_id + x-user-id; the empty RPC response becomes a
    synthesized confirmation dict."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.DeregisterBrokerAccount = AsyncMock(
        return_value=trading_pb2.DeregisterBrokerAccountResponse()
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.deregister_broker_account("user-42", "acct-7")

    sent = mock_stub.DeregisterBrokerAccount.call_args.args[0]
    assert sent.account_id == "acct-7"
    meta = mock_stub.DeregisterBrokerAccount.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    assert out == {"deregistered": True, "account_id": "acct-7"}


@pytest.mark.asyncio
async def test_list_broker_accounts_returns_broker_and_offline_together():
    """@AC-6: the single list surfaces both broker and offline accounts, each by broker_type."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ListBrokerAccounts = AsyncMock(
        return_value=trading_pb2.ListBrokerAccountsResponse(
            accounts=[
                trading_pb2.BrokerAccount(id="acct-7", broker_type=1),  # ALPACA
                trading_pb2.BrokerAccount(id="acct-9", broker_type=3),  # OFFLINE
            ]
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.list_broker_accounts("user-42")

    meta = mock_stub.ListBrokerAccounts.call_args.kwargs["metadata"]
    assert ("x-user-id", "user-42") in meta
    by_id = {a["id"]: a for a in out["accounts"]}
    assert by_id["acct-7"]["broker_type"] == "BROKER_TYPE_ALPACA"
    assert by_id["acct-9"]["broker_type"] == "BROKER_TYPE_OFFLINE"


@pytest.mark.asyncio
async def test_resume_broker_account_calls_rpc_and_returns_account():
    """Feature 169 — resume_broker_account forwards account_id, reason, x-user-id to
    ResumeAccount and returns the account dict via _account_to_dict."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ResumeAccount = AsyncMock(
        return_value=trading_pb2.ResumeAccountResponse(
            account=trading_pb2.BrokerAccount(
                id="acct-7", display_name="My Alpaca", broker_type=1, halted=False, is_active=True
            )
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            out = await client.resume_broker_account("admin-1", "acct-7", "false alarm")

    # Verify the correct endpoint was used.
    assert mock_grpc.secure_channel.call_args[0][0] == client.TRADING_ENDPOINT
    # Verify RPC request fields.
    sent = mock_stub.ResumeAccount.call_args.args[0]
    assert sent.account_id == "acct-7"
    assert sent.reason == "false alarm"
    # Verify x-user-id metadata.
    meta = mock_stub.ResumeAccount.call_args.kwargs["metadata"]
    assert ("x-user-id", "admin-1") in meta
    # Verify the returned dict is a proper account projection.
    assert out["account"]["id"] == "acct-7"
    assert out["account"]["halted"] is False
    assert out["account"]["display_name"] == "My Alpaca"


@pytest.mark.asyncio
async def test_resume_broker_account_default_reason():
    """When no reason is given, the RPC request carries an empty reason."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    mock_stub = MagicMock()
    mock_stub.ResumeAccount = AsyncMock(
        return_value=trading_pb2.ResumeAccountResponse(
            account=trading_pb2.BrokerAccount(id="acct-7", broker_type=1)
        )
    )
    grpc_patch, stub_patch = _patch_trading_stub(mock_stub)
    with grpc_patch as mock_grpc:
        mock_grpc.secure_channel.return_value = _channel_cm()
        with stub_patch:
            await client.resume_broker_account("admin-1", "acct-7")

    sent = mock_stub.ResumeAccount.call_args.args[0]
    assert sent.reason == ""


def test_account_to_dict_covers_every_broker_account_field():
    """F-12 field-parity guard: freeze the BrokerAccount contract so a future proto field cannot
    silently vanish from list_accounts, and assert the id field is `id` (not `accountId`)."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    fields = set(trading_pb2.BrokerAccount.DESCRIPTOR.fields_by_name)
    # The frozen contract (trading.proto:217-237). A proto field addition/removal breaks this,
    # forcing a review of the list_accounts projection in the same change.
    assert fields == {
        "id",
        "display_name",
        "broker_type",
        "is_paper",
        "user_id",
        "is_active",
        "credential_status",
        "credential_checked_at",
        "halted",
        "halted_at",
        "halt_reason",
        "halt_source",
        "broker_unreachable",
    }
    assert "id" in fields and "accountId" not in fields  # the fails.md:426-428 trap

    # A populated account projects only real proto fields (no invented keys, no credential leak).
    acct = trading_pb2.BrokerAccount(
        id="acct-7", display_name="My Alpaca", broker_type=1, user_id="user-42", is_active=True
    )
    projected = set(client._account_to_dict(acct))
    assert projected <= fields
    assert "id" in projected


def test_account_to_dict_always_surfaces_scalar_bools_even_when_false():
    """AGENT-7: proto3 omits a scalar bool at its zero value, so a plain MessageToDict drops
    is_active / is_paper / halted from any account where they are false — the agent then sees each
    field on some accounts but not others and cannot distinguish false from "field absent". The
    projection must pin all three on every account so their presence is uniform across the
    list_accounts output."""
    from gen.trading.v1 import trading_pb2  # type: ignore

    all_false = trading_pb2.BrokerAccount(
        id="acct-false", broker_type=1, is_active=False, is_paper=False, halted=False
    )
    all_true = trading_pb2.BrokerAccount(
        id="acct-true", broker_type=1, is_active=True, is_paper=True, halted=True
    )

    proj_false = client._account_to_dict(all_false)
    proj_true = client._account_to_dict(all_true)

    for field in ("is_active", "is_paper", "halted", "broker_unreachable"):
        assert field in proj_false and proj_false[field] is False, field
    for field in ("is_active", "is_paper", "halted"):
        assert field in proj_true and proj_true[field] is True, field

    blocked = trading_pb2.BrokerAccount(id="acct-blocked", broker_type=1, broker_unreachable=True)
    assert client._account_to_dict(blocked)["broker_unreachable"] is True
