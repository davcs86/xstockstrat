"""
OAuth 2.1 Authorization-Server HTTP facade for the MCP agent (feature 049 Part B).

The agent is a stateless AS/RS facade: all durable OAuth state (clients, auth codes, refresh
tokens) lives in xstockstrat-identity and is reached over gRPC via app.client. Cross-request
authorization state is carried in an HMAC-signed `txn` blob in URLs (no in-memory store), so the
agent is multi-instance-safe (FR-B13).

Endpoints:
  POST /oauth/register   — RFC 7591 Dynamic Client Registration (public client, no secret;
                           every redirect URI must be on the allow-list)
  GET  /oauth/authorize  — start the authorization-code + PKCE flow: sign the request, bind it
                           to this browser and send the browser to the UI's approval page
  GET  /oauth/callback   — sends a signed request to the approval page; issues nothing
  POST /oauth/approve    — the person's allow or deny, posted by the UI's approval page; the only
                           place an authorization code is issued
  POST /oauth/token      — authorization_code + refresh_token grants
"""

import base64
import hashlib
import hmac
import json
import logging
import os
import secrets
import time
from urllib.parse import quote, urlsplit

import grpc
import jwt
from starlette.responses import JSONResponse, RedirectResponse

from app import client, tool_metrics
from app.config.watcher import has_snapshot as has_config_snapshot
from app.config.watcher import read_value as read_config_value

log = logging.getLogger(__name__)

UI_BASE_URL = os.environ.get("UI_BASE_URL", "http://localhost:3000")
AGENT_PUBLIC_URL = os.environ.get("AGENT_PUBLIC_URL", "http://localhost:9000")
# JWT_SECRET must be a shared platform key: a txn signed by one agent instance is verified on
# another instance's callback, so a per-instance key would break the stateless flow.
JWT_SECRET = os.environ.get("JWT_SECRET", "")

# Protocol bounds, not operator settings. TXN_MAX_LEN keeps the UI's sealed return address,
# which carries the txn through an SSO sign-in, inside one cookie.
TXN_TTL_S = 600
TXN_MAX_LEN = 2048

_OUTAGE_CODES = (grpc.StatusCode.UNAVAILABLE, grpc.StatusCode.DEADLINE_EXCEEDED)


def _now() -> int:
    return int(time.time())


def _txn_key() -> bytes:
    """The HMAC key for the OAuth txn blob. Fail closed rather than sign/verify with an empty key
    (which would make the stateless flow forgeable) — the agent has no settings module, so an
    unset JWT_SECRET is caught here at first use."""
    if not JWT_SECRET:
        raise RuntimeError("JWT_SECRET is required to sign/verify OAuth txn blobs (feature 147)")
    return JWT_SECRET.encode()


def _sign_txn(data: dict) -> str:
    """Encode + HMAC-sign an authorization-request transaction blob (keeps the agent stateless).

    Format: base64url(json).hex(hmac_sha256(payload)). Signed with JWT_SECRET.
    """
    payload = base64.urlsafe_b64encode(json.dumps(data, separators=(",", ":")).encode()).decode()
    sig = hmac.new(_txn_key(), payload.encode(), hashlib.sha256).hexdigest()
    return f"{payload}.{sig}"


def _verify_txn(txn: object) -> dict | None:
    """Verify a `txn` blob's HMAC and return the decoded dict, or None if invalid."""
    if not isinstance(txn, str) or not txn.isascii() or "." not in txn:
        tool_metrics.record_oauth_txn_rejected("malformed")
        return None
    payload, sig = txn.rsplit(".", 1)
    expected = hmac.new(_txn_key(), payload.encode(), hashlib.sha256).hexdigest()
    if not hmac.compare_digest(sig, expected):
        tool_metrics.record_oauth_txn_rejected("bad_sig")
        return None
    try:
        return json.loads(base64.urlsafe_b64decode(payload.encode()).decode())
    except Exception:
        tool_metrics.record_oauth_txn_rejected("decode")
        return None


def _display_name(raw: str, client_id: str) -> str:
    """The application's name as shown for approval: printable, 80 at most, never empty."""
    name = "".join(ch for ch in raw if ch.isprintable())[:80].strip()
    return name or client_id


def _approval_page_url(txn: str) -> str:
    return f"{UI_BASE_URL}/auth/oauth-approve?txn={quote(txn, safe='')}"


def _cookie_path() -> str:
    # The public path: the ingress strips AGENT_PUBLIC_URL's prefix before the app sees a request.
    return urlsplit(AGENT_PUBLIC_URL.rstrip("/")).path + "/oauth/approve"


def _cookie_name(bind: str) -> str:
    return "oauth_txn_" + bind[:16]


async def register(request):
    """POST /oauth/register — RFC 7591 DCR. Public client, returns client_id (no secret)."""
    try:
        body = await request.json()
    except Exception:
        return JSONResponse(
            {"error": "invalid_request", "error_description": "invalid JSON body"}, 400
        )

    # Defensive: boot blocks on the snapshot, so this is unreachable after a correct start. Do not
    # remove it as dead code — an unreadable registration policy must never register a client.
    if not has_config_snapshot("agent"):
        log.warning("DCR refused: no readable agent config snapshot")
        return JSONResponse({"error": "server_error"}, 503)
    try:
        reg_enabled = read_config_value("agent", "oauth.registration_enabled")
    except Exception as e:
        log.warning("DCR refused: oauth.registration_enabled read failed: %s", e)
        return JSONResponse({"error": "server_error"}, 503)
    if reg_enabled is not None and reg_enabled.strip().lower() in ("false", "0", "no"):
        return JSONResponse(
            {"error": "access_denied", "error_description": "registration disabled"}, 403
        )

    redirect_uris = body.get("redirect_uris") or []
    client_name = body.get("client_name", "")
    if not isinstance(redirect_uris, list) or not redirect_uris:
        return JSONResponse(
            {"error": "invalid_redirect_uri", "error_description": "redirect_uris required"}, 400
        )

    # Pre-check only: identity enforces https:// alone, not this allowlist.
    try:
        allowed_raw = read_config_value("agent", "oauth.allowed_redirect_uris")
    except Exception as e:
        log.warning("DCR refused: oauth.allowed_redirect_uris read failed: %s", e)
        return JSONResponse({"error": "server_error"}, 503)
    allowlist = [u.strip() for u in allowed_raw.split(",")] if allowed_raw else []
    allowlist = [u for u in allowlist if u]
    for uri in redirect_uris:
        if not isinstance(uri, str):
            return JSONResponse(
                {"error": "invalid_redirect_uri", "error_description": "invalid redirect_uri"}, 400
            )
        if uri not in allowlist:
            return JSONResponse(
                {
                    "error": "invalid_redirect_uri",
                    "error_description": "redirect_uri not in allowlist",
                },
                400,
            )

    try:
        result = await client.register_oauth_client(redirect_uris, client_name)
    except Exception as e:
        log.error("DCR failed: %s", e)
        return JSONResponse({"error": "server_error"}, 500)

    return JSONResponse(
        {"client_id": result["client_id"], "redirect_uris": result["redirect_uris"]}, 201
    )


async def authorize(request):
    """GET /oauth/authorize — validate the request, then hand it to the UI's approval page.

    Enforces response_type=code, PKCE S256, a registered client, and an exact redirect-URI
    match (no wildcard). On success it signs the request (with the application's name, an expiry
    and the hash of a value held in a cookie of this browser) and 302-redirects to the approval
    page. Validation failures return 400 (never redirect to an unvalidated redirect_uri).
    """
    p = request.query_params
    if p.get("response_type") != "code":
        return JSONResponse({"error": "unsupported_response_type"}, 400)
    if p.get("code_challenge_method") != "S256":
        return JSONResponse({"error": "invalid_request", "error_description": "S256 required"}, 400)
    client_id = p.get("client_id", "")
    redirect_uri = p.get("redirect_uri", "")
    code_challenge = p.get("code_challenge", "")
    state = p.get("state", "")
    resource = p.get("resource", "")
    if not client_id or not redirect_uri or not code_challenge:
        return JSONResponse(
            {"error": "invalid_request", "error_description": "missing required parameter"}, 400
        )
    try:
        oauth_client = await client.get_oauth_client(client_id)
    except Exception:
        return JSONResponse({"error": "invalid_client"}, 400)
    if redirect_uri not in oauth_client["redirect_uris"]:
        return JSONResponse(
            {"error": "invalid_request", "error_description": "redirect_uri mismatch"}, 400
        )

    value = secrets.token_urlsafe(32)
    bind = hashlib.sha256(value.encode()).hexdigest()
    txn = _sign_txn(
        {
            "client_id": client_id,
            "redirect_uri": redirect_uri,
            "code_challenge": code_challenge,
            "resource": resource,
            "state": state,
            "client_name": _display_name(oauth_client.get("client_name", ""), client_id),
            "exp": _now() + TXN_TTL_S,
            "bind": bind,
        }
    )
    if len(txn) > TXN_MAX_LEN:
        return JSONResponse(
            {"error": "invalid_request", "error_description": "request too long"}, 400
        )
    response = RedirectResponse(_approval_page_url(txn), status_code=302)
    response.set_cookie(
        _cookie_name(bind),
        value,
        max_age=TXN_TTL_S,
        path=_cookie_path(),
        secure=AGENT_PUBLIC_URL.startswith("https://"),
        httponly=True,
        samesite="strict",
    )
    return response


async def callback(request):
    """GET /oauth/callback — send a signed request to the approval page. Issues nothing."""
    txn = request.query_params.get("txn")
    if _verify_txn(txn) is None:
        return JSONResponse({"error": "invalid_request", "error_description": "bad txn"}, 400)
    return RedirectResponse(_approval_page_url(txn), status_code=302)


def _ui_origin() -> str:
    parts = urlsplit(UI_BASE_URL)
    return f"{parts.scheme}://{parts.netloc}"


def _client_redirect(redirect_uri: str, **params: str) -> str:
    """The application's redirect URI with ``params`` appended; an empty value is left out."""
    pairs = "&".join(f"{k}={quote(v, safe='')}" for k, v in params.items() if v)
    return f"{redirect_uri}{'&' if '?' in redirect_uri else '?'}{pairs}"


def _is_session_token(token: str) -> bool:
    """Only for a token identity has just validated: the signature is not checked here."""
    try:
        payload = jwt.decode(token, options={"verify_signature": False})
    except (jwt.InvalidTokenError, ValueError, TypeError):
        return False
    return "aud" not in payload


def _identity_failure(step: str, e: Exception) -> JSONResponse:
    """503 for an identity outage, else 500. Logs the code name or exception class only."""
    code = e.code() if isinstance(e, grpc.aio.AioRpcError) else None
    if code in _OUTAGE_CODES:
        return JSONResponse({"error": "server_error"}, 503)
    reason = code.name if isinstance(code, grpc.StatusCode) else type(e).__name__
    log.error("oauth approve: %s failed: %s", step, reason)
    return JSONResponse({"error": "server_error"}, 500)


async def approve(request):
    """POST /oauth/approve — the person's decision on a signed authorization request.

    A code is issued only for an unexpired request, posted from the UI's origin, in the browser
    that started it, with decision=allow and a UI session. Nothing before the session check
    calls identity.
    """
    form = await request.form()
    txn = form.get("txn")
    data = _verify_txn(txn)
    if data is None:
        return JSONResponse({"error": "invalid_request"}, 400)
    page = RedirectResponse(_approval_page_url(txn), status_code=303)

    if request.headers.get("origin") != _ui_origin():
        tool_metrics.record_oauth_txn_rejected("bad_origin")
        return JSONResponse({"error": "access_denied"}, 403)

    exp = data.get("exp")
    if type(exp) is not int or _now() >= exp:
        tool_metrics.record_oauth_txn_rejected("expired")
        return page

    bind = data.get("bind")
    held = request.cookies.get(_cookie_name(bind)) if isinstance(bind, str) else None
    held_hash = hashlib.sha256(held.encode()).hexdigest() if held else ""
    if not held or not hmac.compare_digest(held_hash.encode(), bind.encode()):
        tool_metrics.record_oauth_txn_rejected("browser_mismatch")
        return JSONResponse({"error": "access_denied"}, 403)

    decision = form.get("decision")
    if decision not in ("allow", "deny"):
        return JSONResponse({"error": "invalid_request"}, 400)

    redirect_uri = data.get("redirect_uri", "")
    state = data.get("state", "")

    def decided(**params: str) -> RedirectResponse:
        response = RedirectResponse(_client_redirect(redirect_uri, **params), status_code=303)
        response.set_cookie(
            _cookie_name(bind),
            "",
            max_age=0,
            path=_cookie_path(),
            secure=AGENT_PUBLIC_URL.startswith("https://"),
            httponly=True,
            samesite="strict",
        )
        return response

    if decision == "deny":
        return decided(error="access_denied", state=state)

    access_token = request.cookies.get("access_token")
    if not access_token:
        return page
    try:
        claims = await client.validate_token(access_token)
    except grpc.aio.AioRpcError as e:
        if e.code() == grpc.StatusCode.UNAUTHENTICATED:
            return page
        return _identity_failure("validate_token", e)
    except Exception as e:
        return _identity_failure("validate_token", e)
    user_id = claims.get("user_id")
    # A token issued to an application carries `aud`; only a UI session may approve.
    if not user_id or not _is_session_token(access_token):
        return page

    try:
        code = await client.issue_auth_code(
            user_id,
            data.get("client_id", ""),
            redirect_uri,
            data.get("code_challenge", ""),
            data.get("resource", ""),
        )
    except Exception as e:
        return _identity_failure("issue_auth_code", e)
    return decided(code=code, state=state)


def _record_grant_failure(grant_type: str, e: Exception) -> None:
    """Logs the gRPC code name or exception class only, never the code, token or state."""
    if isinstance(e, grpc.aio.AioRpcError):
        code = e.code()
        retryable = code in _OUTAGE_CODES
        outcome = "upstream_error" if retryable else "invalid_grant"
        reason = code.name if isinstance(code, grpc.StatusCode) else "UNKNOWN"
    else:
        outcome = "error"
        reason = type(e).__name__
    log.warning("oauth token grant failed: grant_type=%s %s", grant_type, reason)
    tool_metrics.record_oauth_request(grant_type, outcome)


async def token(request):
    """POST /oauth/token — authorization_code and refresh_token grants.

    Tokens are returned only in the JSON body (never in a query string — FR-B7).
    """
    form = await request.form()
    grant_type = form.get("grant_type", "")

    if grant_type == "authorization_code":
        try:
            result = await client.exchange_auth_code(
                form.get("code", ""),
                form.get("code_verifier", ""),
                form.get("redirect_uri", ""),
                form.get("client_id", ""),
                form.get("resource", ""),
            )
        except Exception as e:
            _record_grant_failure(grant_type, e)
            return JSONResponse({"error": "invalid_grant"}, 400)
        tool_metrics.record_oauth_request(grant_type, "ok")
        return JSONResponse(result)

    if grant_type == "refresh_token":
        try:
            result = await client.refresh_oauth_token(
                form.get("refresh_token", ""), form.get("resource", "")
            )
        except Exception as e:
            _record_grant_failure(grant_type, e)
            return JSONResponse({"error": "invalid_grant"}, 400)
        tool_metrics.record_oauth_request(grant_type, "ok")
        return JSONResponse(result)

    tool_metrics.record_oauth_request(grant_type, "unsupported_grant_type")
    return JSONResponse({"error": "unsupported_grant_type"}, 400)
