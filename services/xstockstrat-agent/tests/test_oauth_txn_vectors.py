"""Shared OAuth txn vectors (feature 407): the agent's format and literals match the file."""

import json
from pathlib import Path
from unittest.mock import AsyncMock, patch

import pytest
from starlette.testclient import TestClient

from app import client, oauth_server
from tests.conftest import session_token

VECTORS = json.loads(
    (
        Path(__file__).resolve().parents[3] / "scripts" / "testdata" / "oauth-txn-vectors.json"
    ).read_text(encoding="utf-8")
)
CASES = {c["name"]: c for c in VECTORS["cases"]}


def _app():
    from app.main import build_http_app  # noqa: PLC0415

    return build_http_app()


@pytest.fixture(autouse=True)
def vector_key_and_clock(monkeypatch):
    monkeypatch.setattr(oauth_server, "JWT_SECRET", VECTORS["key"])
    monkeypatch.setattr(oauth_server, "_now", lambda: VECTORS["now"])


@pytest.mark.parametrize("case", VECTORS["cases"], ids=lambda c: c["name"])
def test_each_case_reads_as_the_file_says(case):
    data = oauth_server._verify_txn(case["txn"])
    if case["expected"] == "invalid":
        assert data is None
        return
    assert oauth_server._sign_txn(data) == case["txn"]
    assert (VECTORS["now"] >= data["exp"]) is (case["expected"] == "expired")
    if case["expected"] == "ok":
        assert data["client_name"] == case["client_name"]


def test_literals_match_the_file():
    assert oauth_server.TXN_MAX_LEN == VECTORS["max_txn_length"]
    routes = [r for r in _app().routes if getattr(r, "path", None) == VECTORS["approve_path"]]
    assert len(routes) == 1 and "POST" in routes[0].methods
    page = oauth_server._approval_page_url("x")
    assert f"{VECTORS['page_path']}?{VECTORS['txn_param']}=" in page


def _post(tc, case, decision):
    bind = oauth_server._verify_txn(CASES["valid"]["txn"])["bind"]
    tc.cookies.set("oauth_txn_" + bind[:16], VECTORS["binding_value"])
    tc.cookies.set("access_token", session_token())
    return tc.post(
        VECTORS["approve_path"],
        data={VECTORS["txn_param"]: CASES[case]["txn"], VECTORS["decision_field"]: decision},
        headers={"Origin": "http://localhost:3000"},
        follow_redirects=False,
    )


def test_the_cases_through_the_route():
    validate = AsyncMock(return_value={"user_id": "u-1", "email": "", "roles": [], "aud": ""})
    with (
        patch.object(client, "validate_token", validate),
        patch.object(client, "issue_auth_code", AsyncMock(return_value="code-1")),
    ):
        with TestClient(_app()) as tc:
            allowed = _post(tc, "valid", VECTORS["allow"])
            denied = _post(tc, "valid", VECTORS["deny"])
            expired = _post(tc, "expired", VECTORS["allow"])
            forged = _post(tc, "bad_signature", VECTORS["allow"])
    assert allowed.status_code == 303 and "code=code-1" in allowed.headers["location"]
    assert denied.status_code == 303 and "error=access_denied" in denied.headers["location"]
    assert expired.headers["location"] == oauth_server._approval_page_url(CASES["expired"]["txn"])
    assert forged.status_code == 400
