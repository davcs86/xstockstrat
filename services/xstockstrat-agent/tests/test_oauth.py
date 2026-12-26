"""Tests for the agent OAuth 2.1 HTTP facade (feature 049 Part B).

Exercises the discovery metadata, the removed-transport 404s, the surviving Streamable HTTP
401+WWW-Authenticate, DCR, authorize validation, and the token endpoint via Starlette's TestClient
against build_http_app(). All identity gRPC calls are mocked at the app.client / app.auth boundary.
"""

import logging
from unittest.mock import AsyncMock, MagicMock, patch

import grpc
import pytest
from grpc.aio import AioRpcError, Metadata
from starlette.testclient import TestClient

from app import client, oauth_server
from app.config import watcher
from app.config.watcher import get_watcher
from tests.test_config_watcher import install_watcher
from tests.test_tool_metrics import all_attribute_values, counter_values


def _app():
    from app.main import build_http_app  # noqa: PLC0415

    return build_http_app()


# ── discovery metadata (AC-B1) ──────────────────────────────────────────────


def test_protected_resource_metadata():
    with TestClient(_app()) as tc:
        r = tc.get("/.well-known/oauth-protected-resource")
    assert r.status_code == 200
    body = r.json()
    assert "resource" in body
    assert isinstance(body["authorization_servers"], list)


def test_authorization_server_metadata():
    with TestClient(_app()) as tc:
        r = tc.get("/.well-known/oauth-authorization-server")
    assert r.status_code == 200
    body = r.json()
    assert body["code_challenge_methods_supported"] == ["S256"]
    assert "authorization_code" in body["grant_types_supported"]
    assert "refresh_token" in body["grant_types_supported"]
    assert body["token_endpoint"].endswith("/oauth/token")


# ── removed HTTP+SSE transport boundary (feature 079, AC-1/AC-3) ────────────
#
# The legacy transport's two paths must 404 before the auth gate. Asserting the status code
# alone would be weak -- a misconfigured app also 404s. Each case therefore also asserts the
# body names the replacement URL, and the unauthenticated case asserts the ABSENCE of the
# www-authenticate header: a fall-through to _authorized would carry it, so its absence is what
# proves the 404 branch exists and precedes the gate.


def test_sse_path_404_names_replacement_url():
    import app.main as main_mod

    with TestClient(_app()) as tc:
        r = tc.get("/sse")
    assert r.status_code == 404
    assert main_mod.AGENT_PUBLIC_URL in r.text
    assert "removed" in r.text
    assert "www-authenticate" not in r.headers


def test_messages_path_404_even_with_credential():
    """404 with a Bearer header and no claims mock — proving the branch precedes the gate.

    If the 404 sat *after* _authorized, an unmocked validator would reject this request with a
    401 instead. Together with the case above this is AC-1's "with or without an Authorization
    header", and with AC-3 it shows no tools/call can reach a tool through a removed path.
    """
    import app.main as main_mod

    with TestClient(_app()) as tc:
        r = tc.post("/messages", headers={"Authorization": "Bearer good.jwt"})
    assert r.status_code == 404
    assert main_mod.AGENT_PUBLIC_URL in r.text
    assert r.headers["content-type"].startswith("text/plain")


def test_messages_trailing_slash_and_query_404():
    """Pins the rstrip("/") normalization and that the query string is not part of scope path."""
    import app.main as main_mod

    with TestClient(_app()) as tc:
        r = tc.post("/messages/?session_id=abc")
    assert r.status_code == 404
    assert main_mod.AGENT_PUBLIC_URL in r.text


# ── Streamable HTTP transport at root (Claude.ai remote connector) ──────────


def test_streamable_root_unauthenticated_401_with_www_authenticate():
    """Claude.ai POSTs the connector URL (→ `/`) with Streamable HTTP; unauthenticated → 401."""
    with TestClient(_app()) as tc:
        r = tc.post("/", json={"jsonrpc": "2.0", "id": 1, "method": "initialize"})
    assert r.status_code == 401
    assert "resource_metadata=" in r.headers.get("www-authenticate", "")


def test_streamable_root_accepts_valid_credential_reaching_transport():
    """A credential that passes the auth gate proceeds to the Streamable HTTP session manager."""

    class _Sentinel(Exception):
        pass

    def _boom(*_a, **_k):
        raise _Sentinel()

    with (
        patch(
            "app.auth.validate_bearer_claims",
            AsyncMock(return_value={"user_id": "u-1", "roles": ["admin"], "aud": "x"}),
        ),
        patch(
            "mcp.server.streamable_http_manager.StreamableHTTPSessionManager.handle_request",
            _boom,
        ),
    ):
        app = _app()
        with pytest.raises(_Sentinel):
            with TestClient(app) as tc:
                tc.post(
                    "/",
                    json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
                    headers={"Authorization": "Bearer good.jwt"},
                )


# ── DCR /oauth/register (AC-B3 surface) ─────────────────────────────────────


def _allow(uris: str) -> None:
    get_watcher("agent")._snapshot.values["oauth.allowed_redirect_uris"].string_val = uris


def test_register_returns_client_id():
    _allow("https://a/cb")
    with patch.object(
        client,
        "register_oauth_client",
        AsyncMock(return_value={"client_id": "oauthc_x", "redirect_uris": ["https://a/cb"]}),
    ):
        with TestClient(_app()) as tc:
            r = tc.post(
                "/oauth/register",
                json={"redirect_uris": ["https://a/cb"], "client_name": "x"},
            )
    assert r.status_code == 201
    assert r.json()["client_id"] == "oauthc_x"


def test_ac7_register_refused_while_no_redirect_uri_is_allowed():
    """@AC-7: with an empty allow-list no application registers."""
    register = AsyncMock()
    with patch.object(client, "register_oauth_client", register):
        with TestClient(_app()) as tc:
            r = tc.post(
                "/oauth/register",
                json={"redirect_uris": ["https://app.example/cb"], "client_name": "Example App"},
            )
    assert r.status_code == 400
    assert r.json()["error"] == "invalid_redirect_uri"
    register.assert_not_awaited()


def test_register_refuses_a_uri_missing_from_the_list():
    _allow("https://a/cb, https://b/cb")
    register = AsyncMock(return_value={"client_id": "oauthc_b", "redirect_uris": ["https://b/cb"]})
    with patch.object(client, "register_oauth_client", register):
        with TestClient(_app()) as tc:
            refused = tc.post(
                "/oauth/register", json={"redirect_uris": ["https://a/cb", "https://c/cb"]}
            )
            assert refused.status_code == 400
            assert refused.json()["error_description"] == "redirect_uri not in allowlist"
            register.assert_not_awaited()
            listed = tc.post("/oauth/register", json={"redirect_uris": ["https://b/cb"]})
    assert listed.status_code == 201


def test_register_rejects_non_https():
    with TestClient(_app()) as tc:
        r = tc.post("/oauth/register", json={"redirect_uris": ["http://a/cb"]})
    assert r.status_code == 400
    assert r.json()["error_description"] == "redirect_uri not in allowlist"


def test_register_503_checks_come_before_the_list_check():
    """@AC-3 (319), @AC-4 (247): an unreadable policy answers 503 before the list is consulted."""
    register = AsyncMock()
    with (
        patch.object(oauth_server, "read_config_value", MagicMock(side_effect=RuntimeError("x"))),
        patch.object(client, "register_oauth_client", register),
    ):
        with TestClient(_app()) as tc:
            r = tc.post("/oauth/register", json={"redirect_uris": ["https://not-listed/cb"]})
    _assert_refused_503(r, register)


def test_register_disabled_returns_403():
    # Edit the conftest snapshot in place: the lifespan waits on that watcher's snapshot event.
    get_watcher("agent")._snapshot.values["oauth.registration_enabled"].bool_val = False
    with TestClient(_app()) as tc:
        r = tc.post("/oauth/register", json={"redirect_uris": ["https://a/cb"]})
    assert r.status_code == 403


def _assert_refused_503(r, register):
    assert r.status_code == 503
    assert r.json() == {"error": "server_error"}
    assert "client_id" not in r.json()
    register.assert_not_awaited()


def test_register_fails_closed_on_config_read_failure():
    """feature 319: an unreadable registration policy refuses DCR with 503 and issues no client."""
    register = AsyncMock(return_value={"client_id": "oauthc_y", "redirect_uris": ["https://a/cb"]})
    with (
        patch.object(oauth_server, "read_config_value", MagicMock(side_effect=RuntimeError("x"))),
        patch.object(client, "register_oauth_client", register),
    ):
        with TestClient(_app()) as tc:
            r = tc.post("/oauth/register", json={"redirect_uris": ["https://a/cb"]})
    _assert_refused_503(r, register)


def test_register_refused_without_policy_snapshot(monkeypatch):
    """@AC-3 (319): DCR is refused while the registration policy cannot be read."""
    register = AsyncMock(return_value={"client_id": "oauthc_z", "redirect_uris": []})
    with patch.object(client, "register_oauth_client", register):
        with TestClient(_app()) as tc:
            # Installed after the lifespan's snapshot wait: install_watcher sets no snapshot event.
            install_watcher(monkeypatch, "agent", **{"oauth.registration_enabled": False})
            monkeypatch.delitem(watcher._WATCHERS, "agent")
            r = tc.post("/oauth/register", json={"redirect_uris": ["https://attacker.example/cb"]})
    _assert_refused_503(r, register)


def test_register_refused_when_watcher_has_no_snapshot(monkeypatch):
    register = AsyncMock(return_value={"client_id": "oauthc_z", "redirect_uris": []})
    with patch.object(client, "register_oauth_client", register):
        with TestClient(_app()) as tc:
            bare = watcher.ConfigWatcher.__new__(watcher.ConfigWatcher)
            monkeypatch.setitem(watcher._WATCHERS, "agent", bare)
            r = tc.post("/oauth/register", json={"redirect_uris": ["https://a/cb"]})
    _assert_refused_503(r, register)


def test_register_readable_false_returns_403(monkeypatch):
    with TestClient(_app()) as tc:
        install_watcher(monkeypatch, "agent", **{"oauth.registration_enabled": False})
        r = tc.post("/oauth/register", json={"redirect_uris": ["https://a/cb"]})
    assert r.status_code == 403
    assert r.json()["error"] == "access_denied"


def test_register_snapshot_check_precedes_redirect_validation(monkeypatch):
    register = AsyncMock()
    with patch.object(client, "register_oauth_client", register):
        with TestClient(_app()) as tc:
            monkeypatch.delitem(watcher._WATCHERS, "agent")
            empty = tc.post("/oauth/register", json={"redirect_uris": []})
            bad_json = tc.post(
                "/oauth/register",
                content=b"{not json",
                headers={"content-type": "application/json"},
            )
    _assert_refused_503(empty, register)
    assert bad_json.status_code == 400
    assert bad_json.json()["error"] == "invalid_request"


# ── /oauth/authorize validation (AC-B3) ─────────────────────────────────────


def test_authorize_requires_s256():
    with TestClient(_app()) as tc:
        r = tc.get(
            "/oauth/authorize",
            params={
                "response_type": "code",
                "code_challenge_method": "plain",
                "client_id": "c",
                "redirect_uri": "https://a/cb",
                "code_challenge": "abc",
                "state": "s",
            },
            follow_redirects=False,
        )
    assert r.status_code == 400


def test_authorize_rejects_redirect_mismatch():
    with patch.object(
        client,
        "get_oauth_client",
        AsyncMock(return_value={"client_id": "c", "redirect_uris": ["https://a/other"]}),
    ):
        with TestClient(_app()) as tc:
            r = tc.get(
                "/oauth/authorize",
                params={
                    "response_type": "code",
                    "code_challenge_method": "S256",
                    "client_id": "c",
                    "redirect_uri": "https://a/cb",
                    "code_challenge": "abc",
                    "state": "s",
                },
                follow_redirects=False,
            )
    assert r.status_code == 400


# ── /oauth/token grants (AC-B2, AC-B5) ──────────────────────────────────────


def test_token_authorization_code_invalid_grant():
    with patch.object(client, "exchange_auth_code", AsyncMock(side_effect=Exception("bad pkce"))):
        with TestClient(_app()) as tc:
            r = tc.post(
                "/oauth/token",
                data={
                    "grant_type": "authorization_code",
                    "code": "c",
                    "code_verifier": "wrong",
                    "redirect_uri": "https://a/cb",
                    "client_id": "c",
                },
            )
    assert r.status_code == 400
    assert r.json()["error"] == "invalid_grant"


def test_token_refresh_returns_new_pair():
    returned = {
        "access_token": "new-at",
        "token_type": "Bearer",
        "expires_in": 900,
        "refresh_token": "new-rt",
    }
    with patch.object(client, "refresh_oauth_token", AsyncMock(return_value=returned)):
        with TestClient(_app()) as tc:
            r = tc.post(
                "/oauth/token",
                data={"grant_type": "refresh_token", "refresh_token": "old", "resource": "r"},
            )
    assert r.status_code == 200
    assert r.json()["access_token"] == "new-at"
    assert r.json()["refresh_token"] == "new-rt"


def test_token_unsupported_grant():
    with TestClient(_app()) as tc:
        r = tc.post("/oauth/token", data={"grant_type": "client_credentials"})
    assert r.status_code == 400
    assert r.json()["error"] == "unsupported_grant_type"


# ── Feature 147: OAuth txn signed with JWT_SECRET, MCP_AGENT_SECRET removed ──


def test_txn_roundtrips_under_jwt_secret():
    """AC-9: a txn signed with JWT_SECRET verifies back to the same payload."""
    from app.oauth_server import _sign_txn, _verify_txn

    data = {"client_id": "c-1", "redirect_uri": "https://app.example/cb", "scope": "read"}
    txn = _sign_txn(data)
    assert _verify_txn(txn) == data


def test_txn_tampered_one_byte_is_rejected():
    """AC-9: flipping a single character of the signed payload fails verification."""
    from app.oauth_server import _sign_txn, _verify_txn

    txn = _sign_txn({"client_id": "c-1"})
    payload, sig = txn.rsplit(".", 1)
    tampered_payload = ("A" if payload[0] != "A" else "B") + payload[1:]
    assert _verify_txn(f"{tampered_payload}.{sig}") is None


def test_txn_signed_with_a_different_key_is_rejected(monkeypatch):
    """AC-9: a txn signed under one key does not verify under another (shared-key requirement)."""
    from app import oauth_server

    txn = oauth_server._sign_txn({"client_id": "c-1"})
    monkeypatch.setattr(oauth_server, "JWT_SECRET", "a-different-secret")
    assert oauth_server._verify_txn(txn) is None


def test_no_operative_mcp_agent_secret_in_app_code():
    """AC-8: no app/ module reads or assigns MCP_AGENT_SECRET (a naming comment is allowed)."""
    import pathlib

    app_dir = pathlib.Path(__file__).resolve().parent.parent / "app"
    offenders = []
    for py in app_dir.rglob("*.py"):
        for i, line in enumerate(py.read_text().splitlines(), 1):
            if "MCP_AGENT_SECRET" in line and not line.lstrip().startswith("#"):
                offenders.append(f"{py.name}:{i}: {line.strip()}")
    assert offenders == [], f"MCP_AGENT_SECRET still used operatively: {offenders}"


# ── feature 294: OAuth signals (@AC-20, @AC-47 bad_sig) ─────────────────────


def test_refresh_upstream_unavailable_is_counted_without_the_token(metric_reader, caplog):
    """@AC-20: identity UNAVAILABLE on refresh → upstream_error, a WARN with the code only."""
    secret = "rt-secret-1"
    err = AioRpcError(grpc.StatusCode.UNAVAILABLE, Metadata(), Metadata())
    with patch.object(client, "refresh_oauth_token", AsyncMock(side_effect=err)) as mock_refresh:
        with caplog.at_level(logging.DEBUG):
            with TestClient(_app()) as tc:
                r = tc.post(
                    "/oauth/token",
                    data={"grant_type": "refresh_token", "refresh_token": secret, "resource": "r"},
                )
    assert mock_refresh.await_args.args[0] == secret
    assert r.status_code == 400
    assert r.json() == {"error": "invalid_grant"}
    assert counter_values(metric_reader, "oauth.requests") == {
        (("grant_type", "refresh_token"), ("outcome", "upstream_error")): 1
    }
    warnings = [rec for rec in caplog.records if rec.levelno == logging.WARNING]
    assert any("UNAVAILABLE" in rec.getMessage() for rec in warnings)
    assert not [rec for rec in caplog.records if secret in rec.getMessage()]
    assert not [v for v in all_attribute_values(metric_reader) if secret in v]


def test_callback_with_mismatched_hmac_counts_bad_sig(metric_reader):
    """@AC-47: a well-formed txn blob whose HMAC does not match → oauth.txn.rejected{bad_sig}."""
    from app.oauth_server import _sign_txn

    payload, sig = _sign_txn({"client_id": "c-1", "state": "s-1"}).rsplit(".", 1)
    forged = ("0" if sig[0] != "0" else "1") + sig[1:]
    with TestClient(_app()) as tc:
        r = tc.get("/oauth/callback", params={"txn": f"{payload}.{forged}", "state": "s-1"})
    assert r.status_code == 400
    assert counter_values(metric_reader, "oauth.txn.rejected") == {(("reason", "bad_sig"),): 1}
