"""POST /oauth/approve (feature 407): the one place the agent issues an authorization code."""

from unittest.mock import AsyncMock, patch

import grpc
import pytest
from starlette.testclient import TestClient

from app import client, oauth_server
from app.config.watcher import get_watcher
from tests.conftest import (
    EXAMPLE_OAUTH_CLIENT,
    _rpc_error,
    session_token,
    start_authorization,
)
from tests.test_tool_metrics import all_attribute_values, counter_values

ORIGIN = "http://localhost:3000"
REDIRECT = EXAMPLE_OAUTH_CLIENT["redirect_uris"][0]
IDENTITY_USER = {"user_id": "u-identity", "email": "", "roles": [], "aud": ""}
REJECTED = "oauth.txn.rejected"


def _app():
    from app.main import build_http_app  # noqa: PLC0415

    return build_http_app()


def _post(tc, txn, decision="allow", *, origin=ORIGIN, files=None):
    data = {k: v for k, v in (("txn", txn), ("decision", decision)) if v is not None}
    headers = {"Origin": origin} if origin is not None else {}
    return tc.post(
        "/oauth/approve", data=data, files=files, headers=headers, follow_redirects=False
    )


def _binding_cookie(response) -> str:
    return next(
        (c for c in response.headers.get_list("set-cookie") if c.startswith("oauth_txn_")), ""
    )


def _reasons(metric_reader) -> dict:
    return {k[0][1]: v for k, v in counter_values(metric_reader, REJECTED).items()}


@pytest.fixture
def identity():
    """validate_token and issue_auth_code mocked; a session answers IDENTITY_USER and code-1."""
    validate = AsyncMock(return_value=dict(IDENTITY_USER))
    issue = AsyncMock(return_value="code-1")
    with (
        patch.object(client, "validate_token", validate),
        patch.object(client, "issue_auth_code", issue),
    ):
        yield type("Identity", (), {"validate": validate, "issue": issue})


def _signed_in(tc, token=None):
    tc.cookies.set("access_token", session_token() if token is None else token)


# ── @AC-2 allow ──────────────────────────────────────────────────────────────


def test_ac2_allowing_issues_the_code(identity, metric_reader):
    """@AC-2: allow with a session sends the browser back with a code and the state."""
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        _signed_in(tc, session_token(user_id="u-in-the-token"))
        r = _post(tc, started.txn)
    assert r.status_code == 303
    assert r.headers["location"] == f"{REDIRECT}?code=code-1&state=s-1"
    identity.issue.assert_awaited_once_with(
        "u-identity",
        "oauthc_example",
        REDIRECT,
        started.data["code_challenge"],
        started.data["resource"],
    )
    cleared = _binding_cookie(r).lower()
    assert cleared.startswith("oauth_txn_" + started.data["bind"][:16] + "=")
    assert "max-age=0" in cleared and "path=/oauth/approve" in cleared
    assert _reasons(metric_reader) == {}


def test_allow_without_state_sends_no_state(identity):
    with TestClient(_app()) as tc:
        started = start_authorization(tc, state="")
        _signed_in(tc)
        r = _post(tc, started.txn)
    assert r.headers["location"] == f"{REDIRECT}?code=code-1"


def test_allow_joins_a_redirect_uri_that_has_a_query(identity):
    with_query = {**EXAMPLE_OAUTH_CLIENT, "redirect_uris": ["https://app.example/cb?x=1"]}
    with TestClient(_app()) as tc:
        started = start_authorization(tc, client=with_query)
        _signed_in(tc)
        r = _post(tc, started.txn)
    assert r.headers["location"] == "https://app.example/cb?x=1&code=code-1&state=s-1"


# ── @AC-3 deny ───────────────────────────────────────────────────────────────


@pytest.mark.parametrize("signed_in", [True, False])
def test_ac3_denying_issues_no_code(identity, signed_in):
    """@AC-3: deny returns access_denied to the application, with or without a session."""
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        if signed_in:
            _signed_in(tc)
        r = _post(tc, started.txn, "deny")
    assert r.status_code == 303
    assert r.headers["location"] == f"{REDIRECT}?error=access_denied&state=s-1"
    identity.validate.assert_not_awaited()
    identity.issue.assert_not_awaited()
    assert "max-age=0" in _binding_cookie(r).lower()


# ── @AC-4 browser binding ────────────────────────────────────────────────────


def test_ac4_a_request_started_in_another_browser_is_refused(identity, metric_reader):
    """@AC-4: without the cookie of the browser that started it the approval is refused."""
    with TestClient(_app()) as first:
        started = start_authorization(first)
    with TestClient(_app()) as other:
        _signed_in(other)
        r = _post(other, started.txn)
    assert r.status_code == 403
    assert r.json() == {"error": "access_denied"}
    assert _reasons(metric_reader) == {"browser_mismatch": 1}
    identity.issue.assert_not_awaited()


def test_ac4_the_cookie_of_another_request_does_not_count(identity, metric_reader):
    with TestClient(_app()) as tc:
        first = start_authorization(tc)
        start_authorization(tc, state="s-2")
        tc.cookies.delete("oauth_txn_" + first.data["bind"][:16])
        _signed_in(tc)
        r = _post(tc, first.txn)
    assert r.status_code == 403
    assert _reasons(metric_reader) == {"browser_mismatch": 1}
    identity.issue.assert_not_awaited()


# ── @AC-5 lifetime ───────────────────────────────────────────────────────────


@pytest.mark.parametrize("late_by", [0, 1])
def test_ac5_a_request_past_its_lifetime_is_refused(identity, metric_reader, monkeypatch, late_by):
    """@AC-5: at or after exp the browser goes back to the page; nothing is issued."""
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        _signed_in(tc)
        monkeypatch.setattr(oauth_server, "_now", lambda: started.data["exp"] + late_by)
        r = _post(tc, started.txn)
    assert r.status_code == 303
    assert r.headers["location"] == oauth_server._approval_page_url(started.txn)
    assert _reasons(metric_reader) == {"expired": 1}
    assert not _binding_cookie(r)
    identity.validate.assert_not_awaited()
    identity.issue.assert_not_awaited()


def test_a_request_signed_without_a_lifetime_counts_as_expired(identity, metric_reader):
    txn = oauth_server._sign_txn({"client_id": "c", "redirect_uri": REDIRECT, "state": "s"})
    with TestClient(_app()) as tc:
        _signed_in(tc)
        r = _post(tc, txn)
    assert r.status_code == 303
    assert r.headers["location"] == oauth_server._approval_page_url(txn)
    assert _reasons(metric_reader) == {"expired": 1}
    identity.issue.assert_not_awaited()


# ── @AC-6 origin ─────────────────────────────────────────────────────────────


@pytest.mark.parametrize(
    "origin",
    [None, "null", "https://other.example", "https://localhost:3000", "http://localhost:3001"],
)
def test_ac6_an_approval_from_another_origin_is_refused(identity, metric_reader, origin):
    """@AC-6: only the UI's own origin may post the approval."""
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        _signed_in(tc)
        r = _post(tc, started.txn, origin=origin)
    assert r.status_code == 403
    assert r.json() == {"error": "access_denied"}
    assert _reasons(metric_reader) == {"bad_origin": 1}
    assert not _binding_cookie(r)
    identity.issue.assert_not_awaited()


# ── row 1: the txn itself ────────────────────────────────────────────────────


def _forged(txn: str) -> str:
    payload, sig = txn.rsplit(".", 1)
    return f"{payload}.{'0' if sig[0] != '0' else '1'}{sig[1:]}"


def _signed_text(text: str) -> str:
    import hashlib  # noqa: PLC0415
    import hmac  # noqa: PLC0415

    return f"{text}.{hmac.new(oauth_server._txn_key(), text.encode(), hashlib.sha256).hexdigest()}"


@pytest.mark.parametrize(
    ("case", "reason"),
    [
        ("missing", "malformed"),
        ("no_dot", "malformed"),
        ("non_ascii", "malformed"),
        ("file", "malformed"),
        ("forged", "bad_sig"),
        ("undecodable", "decode"),
    ],
)
def test_a_bad_txn_answers_400(identity, metric_reader, case, reason):
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        _signed_in(tc)
        txn = {
            "missing": None,
            "no_dot": "nodot",
            "non_ascii": "žluť.abc",
            "file": None,
            "forged": _forged(started.txn),
            "undecodable": _signed_text("@@@"),
        }[case]
        files = {"txn": ("t.txt", b"x.y")} if case == "file" else None
        r = _post(tc, txn, files=files)
    assert r.status_code == 400
    assert r.json()["error"] == "invalid_request"
    assert _reasons(metric_reader) == {reason: 1}
    identity.issue.assert_not_awaited()


# ── row 5: the decision ──────────────────────────────────────────────────────


@pytest.mark.parametrize("case", ["missing", "other", "file"])
def test_a_bad_decision_answers_400(identity, metric_reader, case):
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        _signed_in(tc)
        decision = {"missing": None, "other": "maybe", "file": None}[case]
        files = {"decision": ("d.txt", b"allow")} if case == "file" else None
        r = _post(tc, started.txn, decision, files=files)
    assert r.status_code == 400
    assert r.json()["error"] == "invalid_request"
    assert _reasons(metric_reader) == {}
    assert not _binding_cookie(r)
    identity.issue.assert_not_awaited()


# ── row order ────────────────────────────────────────────────────────────────


def test_origin_is_checked_before_expiry(identity, metric_reader, monkeypatch):
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        monkeypatch.setattr(oauth_server, "_now", lambda: started.data["exp"] + 1)
        r = _post(tc, started.txn, origin=None)
    assert r.status_code == 403
    assert _reasons(metric_reader) == {"bad_origin": 1}


def test_binding_is_checked_before_the_decision(identity, metric_reader):
    with TestClient(_app()) as first:
        started = start_authorization(first)
    with TestClient(_app()) as other:
        r = _post(other, started.txn, "maybe")
    assert r.status_code == 403
    assert _reasons(metric_reader) == {"browser_mismatch": 1}


def test_expiry_is_checked_before_deny(identity, monkeypatch):
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        monkeypatch.setattr(oauth_server, "_now", lambda: started.data["exp"])
        r = _post(tc, started.txn, "deny")
    assert r.headers["location"] == oauth_server._approval_page_url(started.txn)


# ── row 7a: what counts as a session ─────────────────────────────────────────


@pytest.mark.parametrize(
    "case",
    [
        "no_cookie",
        "empty_cookie",
        "unauthenticated",
        "no_user",
        "not_a_jwt",
        "aud_empty",
        "aud_agent",
        "aud_null",
    ],
)
def test_without_a_session_the_browser_returns_to_the_page(identity, case):
    """D-13, D-19: no cookie, a refused token, or a token that carries aud is not a session."""
    token = {
        "no_cookie": None,
        "empty_cookie": "",
        "not_a_jwt": "not-a-jwt",
        "aud_empty": session_token(aud=""),
        "aud_agent": session_token(aud="http://localhost:9000"),
        "aud_null": session_token(aud=None),
    }.get(case, session_token())
    if case == "unauthenticated":
        identity.validate.side_effect = _rpc_error(grpc.StatusCode.UNAUTHENTICATED)
    if case == "no_user":
        identity.validate.return_value = {**IDENTITY_USER, "user_id": ""}
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        if token is not None:
            tc.cookies.set("access_token", token)
        r = _post(tc, started.txn)
    assert r.status_code == 303
    assert r.headers["location"] == oauth_server._approval_page_url(started.txn)
    assert not _binding_cookie(r)
    identity.issue.assert_not_awaited()


# ── rows 7b, 7c, 8a, 8b: identity failures ───────────────────────────────────


@pytest.mark.parametrize("call", ["validate", "issue"])
@pytest.mark.parametrize(
    ("error", "status"),
    [
        (_rpc_error(grpc.StatusCode.UNAVAILABLE), 503),
        (_rpc_error(grpc.StatusCode.DEADLINE_EXCEEDED), 503),
        (_rpc_error(grpc.StatusCode.PERMISSION_DENIED), 500),
        (RuntimeError("x"), 500),
    ],
)
def test_identity_failures_answer_without_a_redirect(identity, call, error, status):
    getattr(identity, call).side_effect = error
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        _signed_in(tc)
        r = _post(tc, started.txn)
    assert r.status_code == status
    assert r.json() == {"error": "server_error"}
    assert "location" not in r.headers
    assert not _binding_cookie(r)


# ── several requests, reuse ──────────────────────────────────────────────────


def test_two_requests_in_one_browser_complete_independently(identity):
    with TestClient(_app()) as tc:
        first = start_authorization(tc)
        second = start_authorization(tc, state="s-2")
        _signed_in(tc)
        answers = [_post(tc, second.txn), _post(tc, first.txn)]
    assert first.data["bind"] != second.data["bind"]
    assert [a.status_code for a in answers] == [303, 303]
    assert all("code=code-1" in a.headers["location"] for a in answers)


def test_a_request_is_usable_until_it_is_decided(identity, metric_reader):
    with TestClient(_app()) as tc:
        started = start_authorization(tc)
        signed_out = _post(tc, started.txn)
        _signed_in(tc)
        allowed = _post(tc, started.txn)
        again = _post(tc, started.txn)
    assert signed_out.headers["location"] == oauth_server._approval_page_url(started.txn)
    assert "code=code-1" in allowed.headers["location"]
    assert again.status_code == 403
    assert _reasons(metric_reader) == {"browser_mismatch": 1}
    assert identity.issue.await_count == 1


# ── the whole flow (@AC-32 / @AC-42 of feature 345, as changed by feature 407) ─


@pytest.mark.parametrize("mode", ["local", "both"])
def test_register_authorize_approve_token(identity, mode):
    get_watcher("identity")._snapshot.values["auth.mode"].string_val = mode
    get_watcher("agent")._snapshot.values["oauth.allowed_redirect_uris"].string_val = REDIRECT
    tokens = {
        "access_token": "at",
        "token_type": "Bearer",
        "expires_in": 900,
        "refresh_token": "rt",
    }
    with (
        patch.object(client, "register_oauth_client", AsyncMock(return_value=EXAMPLE_OAUTH_CLIENT)),
        patch.object(client, "exchange_auth_code", AsyncMock(return_value=tokens)),
    ):
        with TestClient(_app()) as tc:
            registered = tc.post(
                "/oauth/register", json={"redirect_uris": [REDIRECT], "client_name": "Example App"}
            )
            started = start_authorization(tc)
            _signed_in(tc)
            approved = _post(tc, started.txn)
            token = tc.post(
                "/oauth/token",
                data={
                    "grant_type": "authorization_code",
                    "code": "code-1",
                    "code_verifier": "v",
                    "redirect_uri": REDIRECT,
                    "client_id": "oauthc_example",
                },
            )
    assert registered.status_code == 201
    assert started.response.status_code == 302
    assert approved.status_code == 303 and "code=code-1" in approved.headers["location"]
    assert token.status_code == 200 and token.json()["access_token"] == "at"


def test_reject_reasons_carry_no_identifier(identity, metric_reader):
    """@AC-41 (294): the reason label is a closed word, never a txn, a state or a client id."""
    with TestClient(_app()) as tc:
        started = start_authorization(tc, state="state-secret-1")
        _post(tc, started.txn, origin=None)
        _post(tc, _forged(started.txn))
    values = all_attribute_values(metric_reader)
    assert set(_reasons(metric_reader)) == {"bad_origin", "bad_sig"}
    assert not [v for v in values if started.txn in v or "state-secret-1" in v or "oauthc_" in v]
