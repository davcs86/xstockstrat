"""
MCP tool definitions for xstockstrat-agent.

Forty-five tools:
  list_signal_sources  — lists active sources from ingest, enriched with extractor_tool and,
                         for a mediated source, its extraction_instructions
  extract_email_content — extracts raw text from email attachments or gated URLs
  extract_website_content — fetches a registered website source and returns its whole body
  ingest_signal        — ingests a trading signal via gRPC IngestSignal
  emit_alert           — emits an alert via gRPC EmitAlert
  run_backtest         — triggers a backtest via gRPC RunBacktest
  screen_symbols       — scans a symbol universe via gRPC ScreenSymbols (read-only)
  manage_strategy     — register/update/deactivate/reactivate stored strategies;
                        score = manual headline-grade refresh (update = merge)
  get_strategy        — reads a stored strategy's full definition (read-only)
  manage_formula      — registers/updates(partial merge)/soft-deletes custom formulas in indicators
  get_formula         — reads one stored formula's full definition incl. `deleted` (read-only)
  list_formulas       — lists formula definitions, soft-deleted excluded (read-only)
  manage_signal_source — registers/updates/reactivates/deactivates the caller's own signal sources
  set_strategy_live   — enables/disables live alert evaluation for a strategy
  run_fundamentals_scan — manually triggers the fundamentals signal producer (admin-scoped)
  trigger_backfill    — triggers an OHLCV history backfill via gRPC TriggerBackfill (admin: any
                        request; other callers: the self-serve envelope only)
  get_backfill_status — checks a backfill job / lists recent jobs (read-only)
  cancel_backfill     — cancels a queued/running backfill job (admin-scoped)
  test_formula        — dry-runs inline formula source in the sandbox, registers nothing (read-only)
  list_strategies     — lists stored strategy definitions (read-only)
  list_opportunities  — lists the caller's ranked Decide-queue with live enrichment (read-only)
  get_config          — reads a namespace's current config values, secrets redacted (read-only)
  list_config_keys    — lists a namespace's registered config keys, metadata only (read-only)
  set_config          — writes one config value incl. secrets (encrypted at rest; admin-scoped)
  get_user_metadata   — fetches the calling user's own profile metadata (read-only)
  set_user_metadata   — partial-updates the calling user's own profile metadata
  list_watchlists     — lists the caller's own watchlists, paginated; idempotently ensures Signals
  get_watchlist       — reads one of the caller's watchlists incl. its stocks (read-only)
  manage_watchlist    — create/update(read-modify-write merge)/delete a caller-owned watchlist
  manage_watchlist_symbols — add/remove stocks on a caller-owned watchlist (add = MANUAL source)
  manage_offline_account — offline-account create/record/confirm + read orders/positions
  manage_account       — register/update_credentials/deregister a broker account (ownership-gated)
  list_accounts        — lists the caller's broker + offline accounts together (read-only)
  get_positions        — lists the caller's positions across all accounts (read-only)
  get_positions_by_account_id — lists the caller's positions for one account (read-only)
  manage_user          — admin: create/set_roles/set_active/reset_password a user (admin-gated)
  list_users           — admin: lists all users, password-free views (read-only, admin-gated)
  get_user             — admin: reads one user by id (read-only, admin-gated)
  admin_get_user_metadata — admin: reads ANY user's profile metadata by user_id (read-only)
  admin_set_user_metadata — admin: partial-updates ANY user's profile metadata by user_id
  query_bars          — query stored daily OHLCV bars (paginated; json/csv) (read-only, feature 204)
  query_fundamentals  — query snapshot/historical fundamentals (paginated; json/csv) (read-only)
  list_fundamental_metrics — list the fundamental-metrics catalog for formula authoring (read-only)
  list_templates      — lists the admin-curated formula/strategy/signal-source templates (read-only)
  instantiate_template — copies a template into a private instance owned by the caller

Also registers one MCP prompt (feature 197), via register_prompts():
  list_correlation_guide — how to join list_accounts/get_positions/get_positions_by_account_id/
    list_opportunities/list_strategies on account_id/strategy_id/symbol. A prompt is not a tool;
    the tool count stays forty-five.
"""

import asyncio
import base64
import csv
import io
import ipaddress
import json
import logging
import math
import uuid
from pathlib import Path
from typing import Literal
from urllib.parse import quote, urljoin, urlparse

import grpc
import httpx
from mcp.server.mcpserver import Context, MCPServer
from mcp.server.mcpserver.exceptions import ToolError
from mcp.types import EmbeddedResource, TextContent, TextResourceContents

from app import backtest_view, client, egress, tool_metrics
from app.config.watcher import read_value as read_config_value
from app.scopes import MCP_CLAIMS_SCOPE_KEY, effective_access_scope, resolve_scope

_ALERT_THRESHOLD_DEFAULT = 0.6
_ALERT_THRESHOLD_CONFIG_KEY = "signal.alert_threshold"

# The MCP prompts surface (feature 197). The list-correlation guide teaches a connected agent how to
# join list_accounts/get_positions/list_opportunities/list_strategies; its canonical body is the
# module-relative .md (never CWD-relative — stdio launches from an arbitrary CWD).
_LIST_CORRELATION_PROMPT_NAME = "list_correlation_guide"
_LIST_CORRELATION_PROMPT_PATH = Path(__file__).parent / "prompts" / "list_correlation.md"

# Secure per-source extract credentials are not supported yet: a source requiring credentials
# raises loudly instead of fetching unauthenticated (plaintext creds would bypass secret redaction).
_CREDENTIALS_UNSUPPORTED = (
    "secure per-source credential resolution is not supported yet: source '{slug}' is registered "
    "with credentials (has_credentials=true), but the platform's secret store is not wired to the "
    "extract tools. This is a tracked follow-up (feature 093 AC-3); the tool refuses rather than "
    "fetch unauthenticated content."
)

log = logging.getLogger(__name__)


def _claims_from_context(ctx: Context) -> dict | None:
    """The verified caller claims app/main.py's `_authorized` put on this request's ASGI scope.

    Returns None whenever they are absent. Feature 079 removed the legacy SSE transport, whose
    `POST /messages` returned before `_authorized` ever ran, so on the surviving Streamable HTTP
    transport the claims are always present and this check is defence in depth. Keep it shaped
    this way: back when both transports existed, a check for a Starlette Request or an
    Authorization header would NOT have told them apart -- both carried both.
    """
    try:
        request = ctx.request_context.request
    except (ValueError, AttributeError):
        return None
    scope = getattr(request, "scope", None) or {}
    claims = (scope.get("state") or {}).get(MCP_CLAIMS_SCOPE_KEY)
    return claims if isinstance(claims, dict) else None


def _require_claims(ctx: Context, tool: str) -> dict:
    """Materialize and validate the caller's claims, raising if absent.

    Single choke point for "no verified claims on this request" — both
    ``_caller_access_scope`` (role-derived ``x-access-scope``) and ``_caller_user_id``
    (identity for ``emit_alert``/``manage_formula``) go through this so the raise condition
    and message live in exactly one place."""
    claims = _claims_from_context(ctx)
    if claims is None:
        raise ToolError(
            f"{tool} requires the Streamable HTTP transport, where the tool call itself "
            "is authenticated. No verified caller claims are present on this request, so the "
            "caller's role cannot be established. (The legacy SSE transport, which never "
            "authenticated individual tool calls, was removed by feature 079.)"
        )
    return claims


def _caller_access_scope(ctx: Context, tool: str) -> int:
    """Derive the REAL caller's ``x-access-scope`` from their verified claims.

    Feature 073 introduced this for ``set_config``; feature 092 generalized it to every management
    write tool (``manage_strategy``, ``manage_signal_source``, ``set_strategy_live``,
    ``trigger_backfill``) so admin is *verified by the backend gate*, not asserted via a hardcoded
    scope. Raises when no verified claims are present (the Streamable HTTP transport authenticates
    the tool call itself; the legacy SSE transport that didn't was removed by feature 079)."""
    claims = _require_claims(ctx, tool)
    return effective_access_scope(claims)


def _require_admin(ctx: Context, tool: str) -> None:
    """Reject a non-admin caller before any backend call (feature 183 user-admin tools).

    A friendly early check mirroring `manage_account resume`; identity's `adminGate` remains the
    authoritative server-side gate (the derived scope is forwarded via `client._metadata()`)."""
    if not (_caller_access_scope(ctx, tool) & 0x04):
        raise ToolError(f"{tool} requires admin scope")


def _caller_user_id(ctx: Context, tool: str) -> str:
    """Derive the REAL caller's own user id from their verified claims, raising if empty.

    A thin wrapper over ``_require_claims`` for tools (``emit_alert``, ``manage_formula``)
    that need the caller's own identity rather than their access scope. Raises rather than
    returning "" on a falsy claims user_id: notify's EmitAlertRequest.target_user_id == ""
    means BROADCAST (packages/proto/notify/v1/notify.proto:34), so silently returning "" here
    would make a caller who explicitly chose not to broadcast broadcast anyway."""
    claims = _require_claims(ctx, tool)
    user_id = claims.get("user_id")
    if not user_id:
        raise ToolError(
            f"{tool} requires the caller's verified claims to carry a non-empty user_id, "
            "but none was present. Refusing rather than deriving an empty identity."
        )
    return user_id


def _new_trace_id() -> str:
    """A fresh request trace id, minted at the agent edge when the caller carried none."""
    return uuid.uuid4().hex


def _claims_from_scope_state(request) -> dict | None:
    """The verified caller claims app/main.py's `_authorized` stamped on the ASGI request scope.

    Reads the same `scope["state"][MCP_CLAIMS_SCOPE_KEY]` that `_claims_from_context` reads, but
    from the raw transport request the middleware receives (``ServerRequestContext.request``) rather
    than a tool's `Context`. Returns None when absent (stdio has no request; an unauthenticated
    message never set it)."""
    scope = getattr(request, "scope", None) or {}
    claims = (scope.get("state") or {}).get(MCP_CLAIMS_SCOPE_KEY)
    return claims if isinstance(claims, dict) else None


class CallerPropagationMiddleware:
    """Forward ALL propagation headers on every backend gRPC a tool triggers (PR #994).

    The agent is a platform **edge**, so it forwards the full trio — ``x-user-id`` +
    ``x-access-scope`` + ``x-trace-id`` — on every outbound backend call (reversing the old AGENT-4
    "the agent originates, forwards nothing" stance). This one `ServerMiddleware` binds the caller's
    identity onto `client`'s per-request context for the duration of each `tools/call`, so every
    `client.*` helper the tool awaits picks it up via `client._metadata()` — no per-tool plumbing.

    Every header is sourced from the OAuth-verified claims (`app/main.py` `_authorized` stamped them
    on the request scope) — never a caller-supplied parameter, so the feature-111 anti-spoofing
    guarantees still hold — and a fresh ``x-trace-id`` is minted here when the claims carry none, so
    a trace spans the agent edge. The middleware runs in the handler's own task (the binding
    propagates via `contextvars`) and always resets in a `finally`, so nothing leaks across requests
    or onto a stdio call that carries no verified claims."""

    async def __call__(self, ctx, call_next):
        token = None
        if getattr(ctx, "method", None) == "tools/call":
            claims = _claims_from_scope_state(getattr(ctx, "request", None))
            if claims is not None:
                token = client.set_caller(
                    claims.get("user_id") or "",
                    effective_access_scope(claims),
                    claims.get("trace_id") or _new_trace_id(),
                )
        try:
            return await call_next(ctx)
        finally:
            if token is not None:
                client.reset_caller(token)


_PASS_THROUGH_CODES = frozenset(
    {
        grpc.StatusCode.FAILED_PRECONDITION,
        grpc.StatusCode.PERMISSION_DENIED,
        grpc.StatusCode.INVALID_ARGUMENT,
        grpc.StatusCode.ALREADY_EXISTS,
        grpc.StatusCode.OUT_OF_RANGE,
        grpc.StatusCode.UNAUTHENTICATED,
        grpc.StatusCode.RESOURCE_EXHAUSTED,
        grpc.StatusCode.ABORTED,
    }
)
# Exact backend strings a call site allow-lists for UNAVAILABLE; a cross-service contract pinned by
# tests/test_tool_errors.py::test_unavailable_pass_strings_match_backend_sources.
_SCORE_UNAVAILABLE_PASS = frozenset(
    {
        "fundamentals availability unknown — grade unchanged",
        "formula version unavailable — grade unchanged",
    }
)
_OFFLINE_UNAVAILABLE_PASS = frozenset({"positions not published; re-confirm to retry"})
_BACKFILL_UNAVAILABLE_PASS = frozenset({"callback_url could not be validated; no job was created"})
_RETRY_TAIL = "retry shortly"
_WRITE_TAIL = "outcome unknown, verify before retrying"
_WITHHELD_HINT = "upstream error, details withheld; report it"


def _grpc_error_message(
    exc: grpc.aio.AioRpcError,
    not_found: str = "not found",
    *,
    deadline_s: float | None = None,
    write: bool = False,
    pass_messages: frozenset[str] = frozenset(),
) -> str:
    """Map a gRPC error to `CODE: body` for an MCP tool caller."""
    code = exc.code()
    name = code.name
    details = exc.details() or ""
    tail = _WRITE_TAIL if write else _RETRY_TAIL
    if code == grpc.StatusCode.DEADLINE_EXCEEDED:
        # grpc's client-side sentinel is exactly this literal; other text came from the server.
        if details and details != "Deadline Exceeded":
            return f"{name}: {details}"
        head = "upstream did not respond"
        if deadline_s is not None:
            head += f" within {deadline_s:g}s"
        # A client deadline does not prove a write failed.
        return f"{name}: {head} (deadline exceeded); {tail}"
    if code == grpc.StatusCode.NOT_FOUND:
        if details and not_found in details:
            return f"{name}: {details}"
        return f"{name}: {not_found}: {details}" if details else f"{name}: {not_found}"
    if code in _PASS_THROUGH_CODES:
        return f"{name}: {details or name.replace('_', ' ').lower()}"
    if code == grpc.StatusCode.UNAVAILABLE and details in pass_messages:
        return f"{name}: {details}"
    log.warning("backend error withheld from tool caller: code=%s details=%r", name, details)
    if code == grpc.StatusCode.UNAVAILABLE:
        return f"{name}: upstream unavailable; {tail}"
    if code == grpc.StatusCode.CANCELLED:
        return f"{name}: upstream call cancelled; {tail}"
    return f"{name}: {_WITHHELD_HINT}" + (f"; {_WRITE_TAIL}" if write else "")


async def _score_strategy(ctx: Context, strategy_id: str) -> dict:
    user_id = _caller_user_id(ctx, "manage_strategy")
    try:
        return await client.score_strategy(user_id=user_id, strategy_id=strategy_id)
    except grpc.aio.AioRpcError as e:
        raise ToolError(
            _grpc_error_message(
                e,
                not_found=e.details() or "no eligible evidence",
                deadline_s=client._LONG_RPC_TIMEOUT_S,
                write=True,
                pass_messages=_SCORE_UNAVAILABLE_PASS,
            )
        ) from e


# source_type → extractor_tool (derived at the agent layer only).
_EXTRACTOR_TOOL_MAP: dict[str, str | None] = {
    "mediated_email_attachment": "extract_email_content",
    "mediated_linked_email": "extract_email_content",
    "mediated_simple_website": "extract_website_content",
    "mediated_authenticated_website": "extract_website_content",
    # All other types (mediated_simple_email and all non-mediated) → null
}


def _is_mediated(source_type: str) -> bool:
    # The only "mediated" test in the agent: a prefix, never a list of types.
    return source_type.startswith("mediated_")


# Returned to callers verbatim for a mediated source that stores no instructions.
_DEFAULT_EXTRACTION_INSTRUCTIONS = (
    "This source has no extraction instructions of its own, so follow this generic procedure."
    " Having no instructions never means there is nothing to extract.\n"
    "1. Get the content. The fields named below (extractor_tool, config_json) are on this"
    " source's entry in list_signal_sources.\n"
    "   - Email source (its source_type contains 'email'): first find the messages that match"
    " config_json.sender_patterns and config_json.subject_patterns in your mail tool. If you"
    " have no mail tool, ingest nothing and tell the operator.\n"
    "   - If extractor_tool is null, there is no extraction tool to call: read the content"
    " yourself (for an email source, the message body).\n"
    "   - If extractor_tool is extract_email_content, call it with this source's slug and the"
    " matching message's attachments (attachments_b64; config_json.attachment_mime_types says"
    " which) or the links in it (urls; config_json.url_patterns says which), and read the"
    " raw_text it returns.\n"
    "   - If extractor_tool is extract_website_content, call it with this source's slug. It"
    " returns the whole fetched page as raw_text; config_json.scrape_selector only tells you"
    " which elements of the page hold the content.\n"
    "   - If the extraction tool raises an error, ingest nothing and tell the operator what"
    " it said.\n"
    "2. Recency: use only content published within the last 24 hours. Take each item's own"
    " publication time (an email's sent time; for a page or feed, the time the item itself"
    " shows) and compare it with the current date and time. Skip an item that is older than"
    " 24 hours or whose publication time you cannot tell. If you cannot determine the current"
    " date and time of day (from your context, a clock tool, or by asking the operator; a"
    " date alone is not enough), ingest nothing and tell the operator.\n"
    "3. Extract only signals the content states clearly: a company with a US exchange ticker"
    " you are certain of, and a direction of buy, sell, hold or watchlist. Do not invent"
    " signals and never guess a ticker. Send at most one signal per ticker and direction per"
    " run, taken from the newest qualifying item.\n"
    "4. Call ingest_signal once per signal: source = this source's slug; symbol = the ticker;"
    " direction; conviction above 0 and at most 1, and only one of 0.3 (worth watching), 0.6"
    " (a clear, explicit call) or 0.9 (an emphatic call), so that a repeated run sends the"
    " same value; valid_from = the item's own publication time as ISO 8601 with its offset"
    " (for example 2026-05-01T14:30:00Z). Never use the current time for valid_from or"
    " valid_until. For a watchlist signal also set valid_until = valid_from + 7 days in the"
    " same format, so the watchlist entry expires. Add headline, raw_url and tags when known."
    " Because the times come from the content and the conviction is one of these fixed"
    " values, a repeated run sends identical values: re-sending an identical signal inside"
    " ingest's deduplication window is a no-op (the result says deduplicated: true); outside"
    " it a new signal is created.\n"
    "5. Tell the operator that this source has no extraction instructions"
    " (extraction_instructions_is_default is true) and that you used this generic procedure."
    " They can add instructions with manage_signal_source (operation 'update', this slug,"
    " extraction_instructions). If this source's origin names a template (origin.template_id"
    " in this list_signal_sources entry), that template's curated instructions are its"
    " payload.extractionInstructions in list_templates (kind 'signal_source'), and the"
    " operator can copy them onto this source with that update."
)


def _instruction_fields(src: dict) -> dict:
    """The two instruction keys of a mediated source: its stored text, else the default."""
    stored = src.get("extraction_instructions") or ""
    if stored.strip():
        return {"extraction_instructions": stored, "extraction_instructions_is_default": False}
    return {
        "extraction_instructions": _DEFAULT_EXTRACTION_INSTRUCTIONS,
        "extraction_instructions_is_default": True,
    }


def _shape_managed_source(src: dict) -> dict:
    """A manage/instantiate result: a mediated source trades extractor_module for instructions."""
    shaped = dict(src)
    stored = shaped.pop("extraction_instructions", None)
    if _is_mediated(shaped.get("source_type", "")):
        shaped.pop("extractor_module", None)
        shaped.update(_instruction_fields({"extraction_instructions": stored}))
    return shaped


# ── data-explorer query tools (feature 204) ──────────────────────────────────
_QUERY_BARS_MAX_LIMIT = 1000
_QUERY_FUNDAMENTALS_MAX_LIMIT = 50
_BARS_CSV_COLUMNS = ["time", "open", "high", "low", "close", "volume"]
# The 11 canonical numeric metrics shared by Fundamentals and HistoricalFundamentalsPeriod.
_FUNDAMENTALS_METRICS = [
    "market_cap",
    "pe_ratio",
    "pb_ratio",
    "dividend_yield",
    "eps",
    "beta",
    "roe",
    "debt_to_equity",
    "price",
    "year_high",
    "year_low",
]


def _max_key(items: list[dict], key: str) -> str | None:
    """Max of an ISO-8601 field across rows (RFC3339 sorts chronologically); None when empty."""
    vals = [i[key] for i in items if i.get(key)]
    return max(vals) if vals else None


def _csv_resource(path: str, text: str) -> EmbeddedResource:
    """Wrap a CSV string as an MCP text/csv EmbeddedResource. `path`'s symbol segment is
    percent-quoted by the caller so a crafted symbol can't traverse the `xstockstrat:///…` URI."""
    return EmbeddedResource(
        type="resource",
        resource=TextResourceContents(
            uri=f"xstockstrat:///data-explorer/{path}",
            mimeType="text/csv",
            text=text,
        ),
    )


def _bars_to_csv(bars: list[dict]) -> str:
    buf = io.StringIO()
    w = csv.writer(buf)
    w.writerow(_BARS_CSV_COLUMNS)
    for b in bars:
        w.writerow([b.get(c, "") for c in _BARS_CSV_COLUMNS])
    return buf.getvalue()


def _snapshot_to_csv(symbol: str, data: dict) -> str:
    # missing_metrics is authoritative (MARKETDATA-11) — a metric named there is an empty cell,
    # never inferred from a zero/absent value.
    missing = set(data.get("missing_metrics") or [])
    buf = io.StringIO()
    w = csv.writer(buf)
    w.writerow(["symbol", "as_of", *_FUNDAMENTALS_METRICS])
    row = [data.get("symbol") or symbol, data.get("as_of", "")]
    row.extend("" if m in missing else data.get(m, "") for m in _FUNDAMENTALS_METRICS)
    w.writerow(row)
    return buf.getvalue()


def _historical_to_csv(periods: list[dict]) -> str:
    buf = io.StringIO()
    w = csv.writer(buf)
    w.writerow(
        [
            "symbol",
            "fiscal_period",
            "period_type",
            "period_end",
            "filed_date",
            *_FUNDAMENTALS_METRICS,
        ]
    )
    for p in periods:
        missing = set(p.get("missing_metrics") or [])  # per-period, authoritative (MARKETDATA-11)
        row = [
            p.get("symbol", ""),
            p.get("fiscal_period", ""),
            p.get("period_type", ""),
            p.get("period_end", ""),
            p.get("filed_date", ""),
        ]
        row.extend("" if m in missing else p.get(m, "") for m in _FUNDAMENTALS_METRICS)
        w.writerow(row)
    return buf.getvalue()


async def _write_source_bearer(ctx: Context, tool: str, slug: str, bearer_token: str) -> str:
    """Write a source bearer as the caller's own encrypted secret; return the credentials_ref.

    Secret-first: a failed source write afterwards only orphans a redacted secret, reclaimed by the
    operator orphan sweep (docs/runbooks/config-rollout.md). The key is opaque (never the slug), so
    it cannot collide across owners or leak the source name."""
    secret_key = f"mcp_credential.{uuid.uuid4()}"
    try:
        await client.set_config(
            namespace="ingest",
            key=secret_key,
            value_type="string",
            value=bearer_token,
            environment=resolve_scope(""),
            reason=f"{tool}: bearer for signal source {slug}",
            access_scope=_caller_access_scope(ctx, tool),
            create_key=True,
            user_id=_caller_user_id(ctx, tool),
            is_secret=True,
        )
    except grpc.aio.AioRpcError as e:
        raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S, write=True)) from e
    return f"ingest.{secret_key}"


def _require_account_mode(mode: str, operation: str) -> None:
    """A new account's mode is the caller's explicit choice: a missing or unknown one is refused."""
    if mode.strip().lower() not in client._TRADING_MODE:
        raise ToolError(f"{operation} requires mode: 'paper' or 'live'")


async def _require_offline_account(user_id: str, account_id: str) -> None:
    """record_order sends PlaceOrder, which a broker account routes to its broker. Fails closed:
    refuses unless the caller's own account list shows ``account_id`` as OFFLINE."""
    try:
        accounts = (await client.list_broker_accounts(user_id))["accounts"]
    except grpc.aio.AioRpcError as e:
        raise ToolError(
            f"record_order could not confirm that account '{account_id}' is offline "
            f"({_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)}); no order was recorded"
        ) from e
    account = next((a for a in accounts if a.get("id") == account_id), None)
    if account is None:
        raise ToolError(
            f"record_order: account '{account_id}' is not one of your accounts, so it cannot be "
            "confirmed offline; no order was recorded"
        )
    if account.get("broker_type") != "BROKER_TYPE_OFFLINE":
        raise ToolError(
            f"record_order works on offline accounts only: account '{account_id}' is a broker "
            "account; no order was recorded"
        )


def register_tools(server: MCPServer) -> None:
    # Register the propagation middleware before the tools so it wraps every tools/call.
    server.middleware.append(CallerPropagationMiddleware())

    @server.tool()
    async def query_bars(
        symbol: str,
        timeframe: str = "1Day",
        start_date: str | None = None,
        end_date: str | None = None,
        limit: int = 500,
        page_token: str = "",
        format: Literal["json", "csv"] = "json",
    ) -> dict | list:
        """Query stored daily OHLCV bars for a symbol from xstockstrat-marketdata (feature 204).

        Daily is the only requestable interval — `timeframe` defaults to and normalizes to 1Day.
        `limit` is capped at 1000; omitting `start_date` returns the newest page, and `page_token`
        (from a prior `next_page_token`) walks older pages. `format="csv"` returns the page as an
        attached text/csv resource (columns time,open,high,low,close,volume); "json" (default)
        returns the bars inline with `next_page_token` and `last_refreshed` (newest bar time).
        """
        limit = min(limit, _QUERY_BARS_MAX_LIMIT)
        try:
            result = await client.get_bars(
                symbol, timeframe, start_date, end_date, limit, page_token
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e
        bars = result["bars"]
        if format == "csv":
            return [_csv_resource(f"bars/{quote(symbol, safe='')}", _bars_to_csv(bars))]
        return {
            "bars": bars,
            "next_page_token": result["next_page_token"],
            "last_refreshed": _max_key(bars, "time"),
        }

    @server.tool()
    async def query_fundamentals(
        symbol: str,
        mode: Literal["snapshot", "historical"] = "snapshot",
        period_types: list[str] | None = None,
        range_start: str | None = None,
        range_end: str | None = None,
        limit: int = 50,
        page_token: str = "",
        format: Literal["json", "csv"] = "json",
    ) -> dict | list:
        """Query a symbol's fundamentals from xstockstrat-marketdata (feature 204).

        `mode="snapshot"` (default) returns the latest cached metrics; `mode="historical"` returns
        point-in-time filing periods, paginated (`limit` capped at 50, `page_token` walks pages,
        `period_types` filters quarterly/annual). `missing_metrics` names the metrics the provider
        did not supply — always authoritative, never inferred from a zero value (MARKETDATA-11).
        `format="csv"` returns an attached text/csv resource (empty cells for missing metrics);
        "json" (default) returns the data inline with `last_refreshed` and `missing_metrics` (plus
        `next_page_token` in historical mode).
        """
        if mode == "snapshot":
            try:
                data = await client.get_fundamentals(symbol)
            except grpc.aio.AioRpcError as e:
                raise ToolError(
                    _grpc_error_message(
                        e, not_found="fundamentals not found", deadline_s=client._RPC_TIMEOUT_S
                    )
                ) from e
            if format == "csv":
                return [
                    _csv_resource(
                        f"fundamentals/{quote(symbol, safe='')}", _snapshot_to_csv(symbol, data)
                    )
                ]
            return {
                "fundamentals": data,
                "last_refreshed": data.get("as_of"),
                "missing_metrics": data.get("missing_metrics") or [],
            }
        if mode == "historical":
            try:
                result = await client.get_historical_fundamentals(
                    symbol,
                    period_types,
                    range_start,
                    range_end,
                    min(limit, _QUERY_FUNDAMENTALS_MAX_LIMIT),
                    page_token,
                )
            except grpc.aio.AioRpcError as e:
                raise ToolError(
                    _grpc_error_message(
                        e, not_found="fundamentals not found", deadline_s=client._RPC_TIMEOUT_S
                    )
                ) from e
            periods = result["periods"]
            if format == "csv":
                return [
                    _csv_resource(
                        f"fundamentals/{quote(symbol, safe='')}", _historical_to_csv(periods)
                    )
                ]
            return {
                "periods": periods,
                "next_page_token": result["next_page_token"],
                "last_refreshed": _max_key(periods, "filed_date"),
                # Union of the per-period missing_metrics — a caller-level summary; each period also
                # carries its own list for row-precise rendering.
                "missing_metrics": sorted(
                    {m for p in periods for m in (p.get("missing_metrics") or [])}
                ),
            }
        raise ToolError(f"unknown mode '{mode}' (expected snapshot/historical)")

    @server.tool()
    async def list_signal_sources(
        source_type: list[str] | None = None,
    ) -> dict:
        """List active signal sources from xstockstrat-ingest.
        Returns slug, display_name, source_type, config_json, extractor_tool, has_credentials and
        reliability_weight per source. A mediated_* source also carries extraction_instructions,
        extraction_instructions_is_default and origin.
        extractor_tool: 'extract_email_content' | 'extract_website_content' | null.
        Claude must follow extractor_tool exactly — do not infer routing from source_type. null
            means there is no extraction tool to call: read the content yourself (e.g. the email
            body) and follow extraction_instructions — never that there is nothing to extract.
        extraction_instructions: (mediated_* only, always non-empty) prose saying what to extract
            from this source's content and how to call ingest_signal. Follow it. It is the
            source's stored text, or the platform's generic procedure when none is stored.
        extraction_instructions_is_default: true when the generic procedure was substituted —
            tell the operator so they can add instructions with manage_signal_source.
        origin: (mediated_* only) the template this source was instantiated from, or null.
        reliability_weight: per-source ranking multiplier in [0, 1] (default 1.0); higher weights
            rank this source's signals higher, 0 effectively ignores the source (feature 134).
        source_type: optional filter list
            (e.g. ['mediated_simple_email', 'mediated_email_attachment'])."""
        try:
            sources = await client.list_signal_sources(include_inactive=False)
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e
        # has_credentials (boolean) is surfaced; the token / credentials_ref are never exposed
        # to Claude.
        enriched = []
        for src in sources:
            st = src["source_type"]
            entry = {
                "slug": src["slug"],
                "display_name": src["display_name"],
                "source_type": st,
                "config_json": src["config_json"],
                "extractor_tool": _EXTRACTOR_TOOL_MAP.get(st, None),
                "has_credentials": src["has_credentials"],
                "reliability_weight": src["reliability_weight"],
            }
            if _is_mediated(st):
                entry.update(_instruction_fields(src))
                entry["origin"] = src.get("origin")
            enriched.append(entry)
        if source_type:
            enriched = [s for s in enriched if s["source_type"] in source_type]
        return {"sources": enriched}

    @server.tool()
    async def extract_email_content(
        source_slug: str,
        attachments_b64: list[str] | None = None,
        urls: list[str] | None = None,
    ) -> dict:
        """Extract raw text from email attachments or gated URLs for a registered source.
        Called only when a source's extractor_tool equals 'extract_email_content'.
        source_slug: slug from list_signal_sources.
        attachments_b64: list of base64-encoded attachment bytes (PDF, etc.).
        urls: list of URLs to fetch (for mediated_linked_email sources).
        At least one of attachments_b64 or urls must be provided.
        Returns {raw_text: str} when every URL is fetched. Credentials are never exposed.
        URL fetches share one whole-call budget (agent extract.call_budget_seconds, default 35 s).
            A URL that times out or fails in transport, or is not reached before the budget expires,
            is skipped and the call returns {raw_text, error: "PARTIAL: N of M URLs not fetched
            (deadline: a, transport: b)", unfetched_urls: [the given URLs, in input order]};
            raw_text holds every text gathered (attachments included). An egress refusal or an
            HTTP error status still fails the whole call.
        CREDENTIAL CAVEAT (feature 093): a source that requires credentials (has_credentials=true)
            currently RAISES — secure per-source credential resolution is not yet supported, because
            the platform stores secrets as is_secret references that the config service redacts, so
            there is no safe way to resolve a password here. Only sources with has_credentials=false
            (no credentials needed) are extractable today. Secure resolution is a follow-up."""
        if not attachments_b64 and not urls:
            raise ToolError("At least one of attachments_b64 or urls must be provided")

        src = await _get_source(source_slug)

        if src.get("has_credentials"):
            raise ToolError(_CREDENTIALS_UNSUPPORTED.format(slug=source_slug))

        texts: list[str] = []

        if attachments_b64:
            for b64_data in attachments_b64:
                raw = base64.b64decode(b64_data)
                text = _extract_from_bytes(raw, password=None)
                texts.append(text)

        if not urls:
            return {"raw_text": "\n\n".join(texts)}

        budget = await _extract_call_budget_s()
        unfetched: list[str] = []
        failed_classes: set[str] = set()
        deadline_n = transport_n = 0
        next_i = 0
        scope = asyncio.timeout(budget)
        try:
            async with scope:
                for i, url in enumerate(urls):
                    try:
                        texts.append(await _fetch_url(url, password=None))
                    except httpx.TimeoutException as e:
                        deadline_n += 1
                        unfetched.append(url)
                        failed_classes.add(type(e).__name__)
                    except httpx.TransportError as e:
                        transport_n += 1
                        unfetched.append(url)
                        failed_classes.add(type(e).__name__)
                    next_i = i + 1
        except TimeoutError:
            if not scope.expired():
                raise
            remaining = urls[next_i:]
            deadline_n += len(remaining)
            unfetched.extend(remaining)
            failed_classes.add("TimeoutError")

        raw_text = "\n\n".join(texts)
        if not unfetched:
            return {"raw_text": raw_text}
        log.warning(
            "extract_email_content partial: %d of %d URLs not fetched "
            "(deadline=%d, transport=%d, errors=%s)",
            len(unfetched),
            len(urls),
            deadline_n,
            transport_n,
            ",".join(sorted(failed_classes)),
        )
        return {
            "raw_text": raw_text,
            "error": (
                f"PARTIAL: {len(unfetched)} of {len(urls)} URLs not fetched "
                f"(deadline: {deadline_n}, transport: {transport_n})"
            ),
            "unfetched_urls": unfetched,
        }

    @server.tool()
    async def extract_website_content(
        source_slug: str,
    ) -> dict:
        """Fetch a registered website source's URL and return the whole response body.
        Called only when a source's extractor_tool equals 'extract_website_content'.
        source_slug: slug from list_signal_sources.
        The URL is read from the source's config_json.url — Claude never constructs URLs.
        Returns {raw_text: str}: the complete, unparsed body (HTML, XML/Atom, JSON, ...).
            config_json.scrape_selector is NOT applied — it is only a hint naming the elements of
            raw_text that hold the content; read those and follow the source's
            extraction_instructions. Credentials are never exposed in the response.
        The fetch has a whole-call budget (agent extract.call_budget_seconds, default 35 s).
            Errors: "DEADLINE_EXCEEDED: content fetch did not complete within Ns" when the budget
            expires; "FETCH_FAILED: <ExceptionClass>" on a transport failure (a per-request
            connect/read timeout included). Neither message echoes the source URL.
        CREDENTIAL CAVEAT (feature 093): a source that requires credentials (has_credentials=true)
            currently RAISES — secure per-source credential resolution is not yet supported (the
            platform stores secrets as is_secret references the config service redacts). Only
            has_credentials=false sources work today; secure resolution is a follow-up."""
        src = await _get_source(source_slug)

        config_json = src.get("config_json") or {}
        url = config_json.get("url")
        if not url:
            raise ToolError(f"Source '{source_slug}' has no url in config_json")

        if src.get("has_credentials"):
            raise ToolError(_CREDENTIALS_UNSUPPORTED.format(slug=source_slug))

        # Optional per-source request headers (e.g. SEC EDGAR rejects requests
        # without a declared User-Agent identifying the caller).
        request_headers = config_json.get("request_headers")
        if not isinstance(request_headers, dict):
            request_headers = None

        budget = await _extract_call_budget_s()
        scope = asyncio.timeout(budget)
        try:
            async with scope:
                text = await _fetch_url(url, password=None, headers=request_headers)
        except TimeoutError:
            if not scope.expired():
                raise
            raise ToolError(
                f"DEADLINE_EXCEEDED: content fetch did not complete within {budget:g}s"
            ) from None
        except httpx.TransportError as e:
            raise ToolError(f"FETCH_FAILED: {type(e).__name__}") from None
        return {"raw_text": text}

    @server.tool()
    async def ingest_signal(
        ctx: Context,
        source: str,
        symbol: str,
        direction: str,
        valid_from: str,
        conviction: float | None = None,
        valid_until: str | None = None,
        headline: str | None = None,
        raw_url: str | None = None,
        tags: list[str] | None = None,
    ) -> dict:
        """Ingest a trading signal into xstockstrat-ingest.
        source: slug from list_signal_sources (required, validated by ingest).
        symbol: ticker symbol e.g. 'NVDA'.
        direction: one of 'buy', 'sell', 'hold', 'watchlist'.
        valid_from: ISO 8601 datetime string e.g. '2026-05-01T00:00:00Z'.
        conviction: float in [0.0, 1.0], optional. There is NO source default — an omitted
            conviction is stored as NULL ("not given"), not backfilled, so pass it explicitly
            whenever known. An explicit 0.0 is stored as 0 and scored as zero confidence. An
            out-of-range value (< 0.0 or > 1.0) or NaN is rejected INVALID_ARGUMENT at the ingest
            boundary.
        SIDE EFFECT: on success this tool AUTO-EMITS an alert when conviction is present and >= the
            agent.signal.alert_threshold config value (default 0.6); an alert failure does not fail
            the ingest. Do NOT also call emit_alert for the same signal, or you will double-alert.
        SIDE EFFECT: when direction='watchlist' and the signal is not deduplicated, the symbol is
            added to your system-managed signals watchlist in xstockstrat-portfolio (best-effort; a
            failure is logged and never fails the ingest). The added entry expires once every
            agent-recorded direction='watchlist' signal for that symbol has passed its
            valid_until (entries from open-ended signals never expire; failed or deduplicated adds
            do not renew). A symbol the platform cannot serve (OTC, or not an active tradable US
            equity) is refused and NOT added; the refusal is non-fatal — the ingest still succeeds
            and the result gains "watchlist_refused": [{"symbol": <ticker>, "reason":
            "UNSERVABLE_REASON_OTC" | "UNSERVABLE_REASON_NOT_TRADABLE"}] (present only when
            non-empty). A mistyped or newly listed ticker is refused until the next asset-set
            refresh (default 6h, max 24h).
        Returns {"signal_id": <int>, "deduplicated": <bool>} on success — deduplicated=true means
            this submission matched an existing signal within the dedup window and no new row was
            inserted (both the auto-alert and the watchlist auto-add above are suppressed in that
            case); raises on unknown source slug (INVALID_ARGUMENT)."""
        try:
            result = await client.ingest_signal(
                source=source,
                symbol=symbol,
                direction=direction,
                valid_from=valid_from,
                conviction=conviction,
                valid_until=valid_until,
                headline=headline,
                raw_url=raw_url,
                tags=tags,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S, write=True)
            ) from e
        # Post-commit best-effort: the signal is already persisted, so an alert-threshold read
        # failure must never fail ingest_signal — fall back to the default.
        try:
            threshold_str = read_config_value("agent", _ALERT_THRESHOLD_CONFIG_KEY)
            alert_threshold = (
                float(threshold_str) if threshold_str is not None else _ALERT_THRESHOLD_DEFAULT
            )
        except Exception as e:
            log.warning("alert-threshold read failed, using default: %s", e)
            tool_metrics.record_degraded("alert_threshold_default")
            alert_threshold = _ALERT_THRESHOLD_DEFAULT
        if (
            not result.get("deduplicated")
            and conviction is not None
            and conviction >= alert_threshold
        ):
            try:
                alert_title = headline if headline else f"{direction.upper()} {symbol} via {source}"
                alert_body = f"Signal ingested: {direction} {symbol} (conviction {conviction:.2f})"
                if valid_until:
                    alert_body += f", valid until {valid_until}"
                await client.emit_alert(
                    severity="info",
                    category="signal",
                    title=alert_title,
                    body=alert_body,
                    source_service="xstockstrat-agent",
                    target_user_id="",
                )
            except Exception as e:
                log.warning(
                    "Auto-alert failed after ingest_signal (signal already ingested): %s", e
                )
                tool_metrics.record_degraded("auto_alert")
        # Post-commit best-effort, gated on direction='watchlist' + non-dedup. _caller_user_id
        # raising on stdio is caught here → add skipped, signal still ingested.
        if direction == "watchlist" and not result.get("deduplicated"):
            try:
                user_id = _caller_user_id(ctx, "ingest_signal")
                wl_id = await client.ensure_signal_watchlist(user_id)
                refused = await client.add_watchlist_symbol(
                    user_id, wl_id, symbol, result.get("signal_id"), valid_until
                )
                if refused:
                    result = {**result, "watchlist_refused": refused}
            except Exception as e:
                log.warning(
                    "Watchlist auto-add failed after ingest_signal (signal already ingested): %s", e
                )
                tool_metrics.record_degraded("watchlist_add")
        return result

    @server.tool()
    async def emit_alert(
        ctx: Context,
        severity: str,
        category: str,
        title: str,
        body: str,
        broadcast: bool,
        source_service: str = "xstockstrat-agent",
        context: dict | None = None,
        tags: list[str] | None = None,
        correlation_id: str = "",
    ) -> dict:
        """Emit an alert via xstockstrat-notify.
        severity: one of 'info', 'warning', 'error', 'critical' (case-insensitive). Any
            unrecognized value is silently coerced to 'info' — it is not rejected.
        category: alert category e.g. 'signal', 'system'.
        title/body: required and non-blank — an empty or whitespace-only title or body is
            rejected INVALID_ARGUMENT by notify, so populate both.
        broadcast: REQUIRED, no default. True sends a system-wide broadcast (unchanged semantic —
            target_user_id="" on the wire). False addresses the alert to the OAuth-authenticated
            caller's own derived identity — you can no longer address another user.
            With broadcast=True the in-app stream/history reaches every user, but the
            Web Push device notification reaches admin-role users only (feature 242).
        context: optional structured JSON object stored and fanned out with the alert.
        tags: optional list of string tags for filtering/grouping.
        correlation_id: optional id to correlate related alerts.
        Use for system-level alerts or alerts not tied to a specific ingested signal (ingest_signal
            already auto-alerts high-conviction signals).
        Returns {"alert_id": <str>}."""
        target_user_id = "" if broadcast else _caller_user_id(ctx, "emit_alert")
        try:
            return await client.emit_alert(
                severity=severity,
                category=category,
                title=title,
                body=body,
                source_service=source_service,
                target_user_id=target_user_id,
                context=context,
                tags=tags,
                correlation_id=correlation_id,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S, write=True)
            ) from e

    # structured_output=False matters only if the `-> list` return is ever parameterized
    # (e.g. list[ContentBlock]), which the SDK would otherwise build an output schema for.
    @server.tool(structured_output=False)
    async def run_backtest(
        ctx: Context,
        strategy_id: str,
        symbols: list[str],
        initial_capital: float = 100000.0,
        start: str | None = None,
        end: str | None = None,
        sizing_mode: str | None = None,
        fill_model: str | None = None,
    ) -> list:
        """Trigger a backtest via xstockstrat-analysis.
        strategy_id: identifies the strategy (e.g. 'sma_crossover'). Must be a REGISTERED strategy
          definition — the run executes that definition and earns evidence toward its derived
          headline grade (feature 065). An unregistered id returns NOT_FOUND (the legacy ad-hoc
          SMA-crossback path is no longer reachable from the agent).
        symbols: list of ticker symbols e.g. ['NVDA', 'AAPL'].
        initial_capital: starting capital in USD (default 100000).
        start / end: optional ISO date or datetime bounds ('2024-01-01', '2024-06-30T00:00:00Z')
          for the evaluation window. Supply BOTH to get a reproducible result — a run over an
          explicit window returns the same numbers on any calendar day, so it is comparable across
          strategies and across days. Omitting them keeps the rolling default (a window ending
          today), whose results drift day to day. Either bound may be given alone; the other stays
          at its default. Indicators are warmed on bars fetched from before `start`, so the whole
          window is evaluated fully warm and no trade opens before `start`. If the stored history
          does not reach back far enough to warm the indicators, the run reports
          BACKTEST_STATUS_INSUFFICIENT_DATA with `coverage_gaps` — use trigger_backfill to fill
          them, then re-run.
        Returns TWO parts. First, a compact JSON summary as a text block: `backtest_id`, `status`,
        the headline metrics, any `coverage_gaps`, and per symbol its `no_trade_reason`,
        `bars_total` and `warmup_bars` — enough to explain why a strategy produced 0 trades and
        suggest changes **without opening the attachment**. Second, an attached
        `application/json` resource carrying the COMPLETE result: the full per-bar `diagnostics`
        (OHLCV, computed indicator values, warm-up flag, entry/exit/conviction decision) and the
        full `trades` list. Open it when you need bar-level detail.
        An INSUFFICIENT_DATA run has NO attachment; its coverage_gaps, warnings and per-symbol
        diagnostics are inline. An all-failed run has coverage_gaps: [] but non-empty diagnostics
        with NO_TRADE_REASON_EVALUATION_FAILED or NO_TRADE_REASON_FORMULA_ERROR.
        `summary["attachments"]` names each attached resource's `uri` and `mime_type`, so you can
        tell the user detail exists even if your client shows no attachment affordance.
        Note: 64-bit integer fields in the attached full result (e.g. per-bar `volume`, and
        `bars_have`/`bars_need` inside `coverage_gaps`) are serialized as JSON STRINGS, not
        numbers — parse them before arithmetic.
        sizing_mode: capital-allocation model (feature 150). 'portfolio' runs a real shared-capital
          portfolio — concurrent positions out of one pool, one order-independent equity curve, so
          the aggregate metrics are directly comparable and need no manual per-symbol aggregation
          (the summary shows the mode + a `capital_skips` count for entries the pool couldn't open).
          Omitted/'legacy' (default) keeps the legacy serial per-symbol compounding, whose
          multi-symbol aggregate is an ordering-dependent sequential parlay — the footgun.
        fill_model: fill timing (feature 151). 'next_bar_open' fills a bar-i signal at bar (i+1)'s
          open — the standard bias-free convention. Omitted/'same_bar_close'/'legacy' (default)
          fills at the signal bar's own close, an optimistically-biased fill. The effective model is
          echoed in the summary. Note (display-only): in next-bar mode a diagnostics row can show an
          ENTER/EXIT on a bar whose conviction reads hold — the action lands on the fill bar while
          conviction stays that bar's own value; the grade is unaffected.
        Fundamental operands (feature 198): if the stored strategy uses a kind='fundamental'
          component, its metric resolves point-in-time (as-of each bar, no look-ahead). The symbol's
          fundamentals history must be backfilled first (trigger_backfill data_kind='fundamentals')
          and 'analysis.backtest.fundamentals.enabled' must be ON. A strategy that requires
          fundamentals (a fundamental operand, or a custom formula declaring fundamental_inputs)
          REFUSES a symbol with no usable filing before each evaluated bar instead of evaluating
          it: that symbol gets no_trade_reason NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE plus
          fundamentals_gap (FUNDAMENTALS_GAP_ETF / _NOT_ETF / _UNSPECIFIED = label unknown), no
          trades and no evidence cell; a single refused symbol makes the run
          BACKTEST_STATUS_INSUFFICIENT_DATA. A fundamentals fetch OUTAGE is different: it adds a
          `warnings` entry ("fundamentals fetch failed … — rerun") and no reason.
        Evaluation failures (feature 275): a symbol that could not be evaluated (an upstream RPC
          error or an unexpected exception) gets no_trade_reason NO_TRADE_REASON_EVALUATION_FAILED
          and a `warnings` entry "backtest symbol <SYM> not evaluated: <CODE>". A formula that
          indicators refuses to run for the strategy owner is NO_TRADE_REASON_FORMULA_ERROR with the
          same warning, code PERMISSION_DENIED (admin caller, or another indicators refusal) or
          NOT_FOUND (owner). Either makes an otherwise trade-less run
          BACKTEST_STATUS_INSUFFICIENT_DATA. Discriminate by <CODE>: never backfill an
          INSUFFICIENT_DATA run whose coverage_gaps is empty; on UNAVAILABLE, DEADLINE_EXCEEDED or
          RESOURCE_EXHAUSTED rerun later; on PERMISSION_DENIED, NOT_FOUND or a Python exception
          name (e.g. ValueError) report it to the user."""
        # Forward the caller's own user id so analysis resolves ownership from the header; wrap the
        # RPC so a PERMISSION_DENIED surfaces as a tool-level error, not a raw AioRpcError.
        user_id = _caller_user_id(ctx, "run_backtest")
        try:
            result = await client.run_backtest(
                user_id=user_id,
                strategy_id=strategy_id,
                symbols=symbols,
                initial_capital=initial_capital,
                start=start,
                end=end,
                sizing_mode=sizing_mode,
                fill_model=fill_model,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="strategy not found", deadline_s=client._LONG_RPC_TIMEOUT_S
                )
            ) from e
        # summarize() is deliberately OUTSIDE the try: a projection bug is a real failure. Only
        # attachment construction degrades.
        summary = backtest_view.summarize(result)
        blocks: list = []
        try:
            blocks = backtest_view.build_blocks(result)
            summary["attachments"] = backtest_view.attachment_refs(blocks)
        except Exception as e:  # presentation-only failure must not fail a successful backtest
            # Fixed string, never str(e): a pydantic ValidationError repr can embed the offending
            # input — i.e. the whole payload this feature exists to keep out of the inline block.
            log.warning("Backtest attachment construction failed (result unaffected): %s", e)
            blocks = []
            summary["attachments"] = []
            summary["attachments_error"] = "attachment could not be built; see server logs"
        return [TextContent(type="text", text=json.dumps(summary, indent=2)), *blocks]

    @server.tool()
    async def screen_symbols(
        symbols: list[str],
        criteria: list[dict] | None = None,
        signal_sources: list[str] | None = None,
        signal_weight: float = 0.0,
        technical_weight: float = 1.0,
        min_conviction: float = 0.0,
        rank_limit: int = 0,
    ) -> dict:
        """Scan a universe of symbols via xstockstrat-analysis and return ranked candidates.
        symbols: explicit ticker list to screen e.g. ['NVDA', 'AAPL'] (no watchlist resolution).
        criteria: list of criterion dicts, each with keys: ref_name, kind
            ('SCREEN_KIND_FUNDAMENTAL' | 'SCREEN_KIND_SIGNAL' | 'SCREEN_KIND_TECHNICAL_FORMULA' |
            'SCREEN_KIND_TECHNICAL_INDICATOR'), metric_name, op (e.g. 'COMPARATOR_GTE'),
            threshold, threshold_high, weight, hard_filter.
            For technical kinds supply a `component` dict (same shape as a strategy component:
            ref_name / kind ('builtin'|'formula') / indicator / formula_id / params) — it is now
            mapped and sent, so technical criteria are scored (feature 090). An unknown fundamental
            metric_name (a typo, or an open metric no scanned symbol carries) is REJECTED with
            INVALID_ARGUMENT rather than silently skipped.
        signal_sources/signal_weight/technical_weight: optional signal-blend params.
        min_conviction: honored as a hard floor (feature 090) — candidates whose relative
            conviction score is below the entry threshold for this min_conviction are dropped from
            results (coverage_gaps are unaffected). Un-evaluated rows (score 0.0, see
            score_unavailable below) are also removed when min_conviction > 0.
        rank_limit: cap on returned results (0 = analysis default); un-evaluated rows rank last
            and may be cut. A dropped or cut row's only trace is then the server log.
            Read-only, no admin scope.
        Returns {"results": [{"symbol", "score", "criterion_scores" (per-ref_name map), "passed"
            (bool), "score_unavailable" (bool), "status"}], "coverage_gaps": [{"symbol",
            "timeframe", "bars_have",
            "bars_need"}]}. coverage_gaps now carries the full gap detail (bars_have/bars_need as
            JSON strings — int64) and is computed BEFORE rank truncation, so an under-covered
            symbol ranked below the cut still surfaces (bars gaps only — see next line for
            fundamentals). A result is "SCREEN_RESULT_STATUS_INSUFFICIENT_DATA" (passed=false, no
            score, its ref_name absent from criterion_scores) whenever a requested criterion
            couldn't be evaluated for lack of data — too few bars, or the fundamentals source
            (FMP) unavailable while a fundamental criterion was requested.
            score_unavailable=true means the row has no comparable score and is unranked. Three
            row kinds carry it: an evaluation fault (status OK, passed=false — the symbol was not
            evaluated, which is different from a failed screen; the rest of the scan completes);
            a data-less row with a hard filter (passed=false); a data-less soft-only row
            (feature 144, passed=true). Filter candidates on `passed`."""
        try:
            return await client.screen_symbols(
                symbols=symbols,
                criteria=criteria,
                signal_sources=signal_sources,
                signal_weight=signal_weight,
                technical_weight=technical_weight,
                min_conviction=min_conviction,
                rank_limit=rank_limit,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._LONG_RPC_TIMEOUT_S)) from e

    @server.tool()
    async def manage_strategy(
        ctx: Context,
        operation: str,
        strategy_id: str,
        display_name: str | None = None,
        components: list[dict] | None = None,
        entry_rule: str | dict | None = None,
        exit_rule: str | dict | None = None,
        signal_params: dict | None = None,
        cooldown_days: int | None = None,
        exit_cooldown_days: int | None = None,
        denied_symbols: list[str] | None = None,
        signal_eligible: bool | None = None,
        sector_param_overrides: list[dict] | None = None,
        clear_fields: list[str] | None = None,
    ) -> dict:
        """Register/update/deactivate/reactivate/score a stored strategy in xstockstrat-analysis.
        operation: 'register' | 'update' | 'deactivate' | 'reactivate' | 'score'.
        strategy_id: lowercase/underscore identifier (e.g. 'sma_crossover').
        display_name: human-readable name.
        components: list of {ref_name, kind ('builtin'|'formula'|'fundamental'), indicator,
            formula_id, params, source_symbol, fundamental_metric}.
            kind='builtin': indicator must be one of the built-in enum ATR, BB, EMA, MACD, RSI,
            SMA, STOCH, VWAP (case-insensitive). For an indicator outside this set (e.g. a
            z-score or efficiency-ratio calculation), register a custom formula first via
            manage_formula and reference it here as kind='formula', formula_id=<id>.
            kind='fundamental' (feature 198): a point-in-time fundamentals metric operand.
            fundamental_metric must be one of market_cap, pe_ratio, pb_ratio, dividend_yield,
            eps, beta, roe, debt_to_equity, price, year_high, year_low. The operand resolves to
            the latest filing available as-of each bar (strict filed_date < bar_date, T+1 — no
            look-ahead), carried forward until the next filing; before the first filing the leaf
            holds. Requires the symbol's fundamentals history to be backfilled first
            (trigger_backfill data_kind='fundamentals') and the analysis
            'analysis.backtest.fundamentals.enabled' key ON.
            source_symbol (optional, feature 152): a fixed benchmark/reference ticker (e.g.
            'VOO'). When set, the component is computed on THAT symbol's bars and its output is
            aligned onto the evaluated symbol's bar timeline — enabling cross-symbol
            'market-regime' gates like "buy only when VOO's 200-day is rising" (mkt > 0 where
            mkt is an SMA-slope on source_symbol='VOO'). Omitted/empty = computed on the
            evaluated symbol (unchanged). Normalized (uppercase/trim) server-side; a bar the
            benchmark lacks evaluates that leaf to hold/false (no forward-fill, no look-ahead).

        entry_rule / exit_rule: condition trees, accepted as EITHER a JSON string OR a JSON
            object (dict). A dict is serialized to the canonical JSON string (json.dumps) before
            forwarding, so both forms store the same value; a string is forwarded unchanged.
            Two node shapes, nestable to arbitrary depth:
              - Combinator node: {"op": "AND"|"OR", "conditions": [<node>, ...]}. There is no NOT.
              - Leaf/comparison node: {"fn": <op>, "lhs": <operand>, "rhs": <operand>}, where
                <op> is one of '>', '<', '>=', '<=', 'crosses_above', 'crosses_below'
                (no '==' or '!=').
            An <operand> is either a JSON number (a literal threshold, rhs only) or a string
            referencing a component: a bare ref_name (must match a components[].ref_name)
            resolves to that component's primary "value" series; the dotted form
            "<ref_name>.<series>" addresses a secondary output series of a multi-output
            component (e.g. 'bb.upper'/'bb.lower' for Bollinger Bands, 'macd.signal'/
            'macd.histogram', 'stoch.d'). Every ref referenced in a rule must resolve to a
            components[] entry or the strategy is rejected (INVALID_ARGUMENT) at write time.

            Worked example — entry when a z-score component 'z' is below -1.0 AND an
            efficiency-ratio component 'er' is below 0.25 (both registered as kind='formula'
            components, since neither is a built-in indicator):
                {
                  "op": "AND",
                  "conditions": [
                    {"fn": "<", "lhs": "z", "rhs": -1.0},
                    {"fn": "<", "lhs": "er", "rhs": 0.25}
                  ]
                }
            (pass this as the entry_rule directly as the dict, or as its json.dumps(...) string —
            both are accepted.)
        signal_params: optional signal-weighting params.
        cooldown_days: optional per-symbol re-entry cooldown in calendar days — omit → platform
            default (31); 0 → no cooldown; negative → rejected (INVALID_ARGUMENT).
        exit_cooldown_days: optional per-symbol minimum holding period in calendar days before
            exit_rule may fire a sell — omit → platform default (0, no minimum hold); 0 → no
            minimum hold (immediate exit permitted); negative → rejected (INVALID_ARGUMENT).
        denied_symbols: optional list of normalized-uppercase symbols this strategy must never
            evaluate FOR ENTRY (feature 132 — entry-only deny). A held position on a denied symbol
            keeps exit tracing, so an operator can always exit what they already hold; deny only
            suppresses new entries. Omit to leave unchanged; pass [] (or clear_fields) to clear.
        signal_eligible: optional bool gating whether the platform-wide active-signal term joins
            this strategy's evaluation universe (feature 132; default false). Setting it true while
            signal_params.symbols is a non-empty allowlist is rejected INVALID_ARGUMENT (the
            allowlist is already an explicit universe override).
        sector_param_overrides: optional per-sector component-param overrides (feature 217) — a
            list of {component_ref, param_name, default_value, by_sector: {"<SECTOR>": value}}.
            Overrides components[component_ref].params[param_name] by the evaluated symbol's
            GICS-style sector: ENERGY, MATERIALS, INDUSTRIALS, CONSUMER_DISCRETIONARY,
            CONSUMER_STAPLES, HEALTH_CARE, FINANCIALS, TECHNOLOGY, COMMUNICATION_SERVICES,
            UTILITIES, REAL_ESTATE. default_value is mandatory and applies to unclassified symbols.
            Backtests resolve the sector as-of each bar (no look-ahead); live readiness /
            opportunities / the live loop use the current sector. Works for fundamentals-input
            formulas too, e.g. {component_ref: 'fscore', param_name: 'de_bad', default_value: 2.0,
            by_sector: {'FINANCIALS': 12.0}}. Params only — rule thresholds are not overridable.
            Omit to leave unchanged; clear_fields=['sector_param_overrides'] to remove all.
        clear_fields: optional list of field names to ERASE, e.g. ['exit_rule']. Use this to
            blank a rule or to revert cooldown_days to the platform default — passing a field
            with no value cannot express "erase" on its own. If a field is BOTH supplied a value
            and named in clear_fields, the value wins and the clear is silently dropped — to erase,
            name it in clear_fields ALONE. (A supplied empty-object rule {} / "{}" is not a clear;
            the server rejects a contentless rule INVALID_ARGUMENT.)

        UPDATE IS A PARTIAL MERGE (feature 070). On operation='update' only the fields you
        actually pass are changed; everything else is preserved server-side. So updating one
        parameter is safe:
            manage_strategy(operation='update', strategy_id='x', cooldown_days=45)
        leaves components, entry_rule, exit_rule and display_name untouched. Previously this
        wiped them. Call get_strategy first if you want to see the current definition.

        Note: changing any scoring-relevant field (components, rules, cooldown_days,
        exit_cooldown_days, signal_params) changes the strategy's definition fingerprint, so its
        derived grade is cleared until a fresh backtest supplies new evidence. A rename does not.
        A dict rule is serialized with json.dumps default separators, so it is NOT byte-identical
        to the same rule hand-written as a differently-spaced JSON string; since the fingerprint is
        content-sensitive, encode a given rule the same way each time to avoid needlessly clearing
        its grade.

        LIFECYCLE (feature 089): 'deactivate' is reversible via 'reactivate' (sets active=true and
        re-validates the stored definition — a reactivate can fail INVALID_ARGUMENT if a referenced
        formula went missing). Re-registering an existing strategy_id (active or deactivated)
        returns ALREADY_EXISTS and DROPS the submitted definition — it does not overwrite; use
        'update' to revise, or 'reactivate' to bring back a deactivated strategy.

        SCORE (feature 283): operation='score' takes ONLY strategy_id — any other argument
        (including clear_fields) is rejected before any backend call. It recomputes AND persists
        the strategy's headline grade from its stored backtest evidence and emits an
        analysis.strategy.scored ledger event. Any time range is ignored: the whole eligible
        evidence base is used. Returns snake_case strategy_id, overall_score, component_scores,
        rating, evidence_symbols (an int count), evidence_days, provisional, origin (when set) and
        excluded_symbols. excluded_symbols lists the symbols left with no surviving evidence cell;
        it is [] when the strategy is not fundamentals-guarded or
        'analysis.backtest.fundamentals.enabled' is off (so [] does not mean "the guard ran and
        found nothing"), and null when analysis did not report it. Errors: PERMISSION_DENIED
        (strategy missing or not owned); NOT_FOUND (no eligible evidence — the stale grade is
        cleared; includes the "all evidence symbols excluded (fundamentals unavailable: …)"
        and "formula … is not readable" variants); UNAVAILABLE ('fundamentals availability
        unknown — grade unchanged' and 'formula version unavailable — grade unchanged' are passed
        through verbatim; a store outage surfaces as 'UNAVAILABLE: upstream unavailable; outcome
        unknown, verify before retrying'). A deadline means the outcome is unknown: verify with
        list_strategies rather than assuming the grade was or was not refreshed.

        RESPONSE CASING: this tool returns the definition with camelCase keys (e.g. `refName`,
        `entryRule`), UNLIKE get_strategy, which returns snake_case — except operation='score',
        which returns the snake_case grade above. To round-trip an edit, fetch with get_strategy
        (snake_case matches this tool's INPUT), not from this response."""
        if operation == "score":
            given = [
                name
                for name, value in (
                    ("display_name", display_name),
                    ("components", components),
                    ("entry_rule", entry_rule),
                    ("exit_rule", exit_rule),
                    ("signal_params", signal_params),
                    ("cooldown_days", cooldown_days),
                    ("exit_cooldown_days", exit_cooldown_days),
                    ("denied_symbols", denied_symbols),
                    ("signal_eligible", signal_eligible),
                    ("sector_param_overrides", sector_param_overrides),
                    ("clear_fields", clear_fields),
                )
                if value is not None
            ]
            if given:
                raise ToolError(
                    "manage_strategy(operation='score') accepts only strategy_id; "
                    f"got: {', '.join(given)}"
                )
            return await _score_strategy(ctx, strategy_id)
        # Send ONLY what the caller supplied (is not None) — shipping defaulted ""/[] on update
        # is what wiped stored strategies.
        #
        # A dict rule is serialized with bare json.dumps (NO sort_keys) so a string-passing caller's
        # bytes match; runs before the mask, so None drops out and {} → "{}" enters it.
        if isinstance(entry_rule, dict):
            entry_rule = json.dumps(entry_rule)
        if isinstance(exit_rule, dict):
            exit_rule = json.dumps(exit_rule)
        definition: dict = {"strategy_id": strategy_id}
        supplied = {
            "display_name": display_name,
            "components": components,
            "entry_rule": entry_rule,
            "exit_rule": exit_rule,
            "signal_params": signal_params,
            "cooldown_days": cooldown_days,
            "exit_cooldown_days": exit_cooldown_days,
            "denied_symbols": denied_symbols,
            "signal_eligible": signal_eligible,
            "sector_param_overrides": sector_param_overrides,
        }
        mask = [name for name, value in supplied.items() if value is not None]
        for name in mask:
            definition[name] = supplied[name]

        # clear_fields join the mask with no value — the server reads that as an explicit clear
        # (AIP-161); the only way to blank a rule or revert cooldown_days to default.
        for name in clear_fields or []:
            if name not in mask:
                mask.append(name)

        update_mask = None
        if operation == "update":
            if not mask:
                raise ToolError(
                    "manage_strategy(operation='update') needs at least one field to change. "
                    "Pass the fields you want to update, or use clear_fields=[...] to erase one. "
                    "Sending nothing would be a no-op; sending everything empty would wipe the "
                    "strategy."
                )
            update_mask = mask

        # ManageStrategy is ownership-gated, not admin-gated: analysis resolves the owner from
        # x-user-id (PERMISSION_DENIED for a non-owner); the scope is forwarded only for defence.
        access_scope = _caller_access_scope(ctx, "manage_strategy")
        user_id = _caller_user_id(ctx, "manage_strategy")
        try:
            return await client.manage_strategy(
                user_id=user_id,
                operation=operation,
                definition=definition,
                update_mask=update_mask,
                access_scope=access_scope,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="strategy not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e

    @server.tool()
    async def manage_formula(
        ctx: Context,
        operation: str,
        name: str | None = None,
        description: str | None = None,
        source: str | None = None,
        formula_id: str = "",
        parameters: list[dict] | None = None,
        outputs: list[dict] | None = None,
        warmup_period: int | None = None,
        fundamental_inputs: list[str] | None = None,
    ) -> dict:
        """Register/update/delete a custom formula in xstockstrat-indicators.
        operation: 'register' | 'update' | 'delete'.
        name/description/source: for register and update. On UPDATE these are
            presence-detected — pass a field only if you want to change it (see UPDATE below).
        formula_id: required for update/delete.
        Formulas are PRIVATE to their author — no other user can read or reference them.
        Ownership is always derived from the OAuth-authenticated caller's own verified identity —
            there is no author/formula_author_user_id parameter. On register, the caller becomes
            the formula's author. On update/delete, the caller's own identity is checked against
            the formula's stored author (PERMISSION_DENIED on mismatch) — you cannot assert
            someone else's ownership.
        parameters: typed parameter definitions — a list of
            {name, type, default, description, required, min, max} where type is one of
            'int'|'float'|'bool'|'string' and min/max apply to numeric params only. Values
            are read inside the formula via params["<name>"].
        outputs: declared secondary output series — a list of {name, description}. Declaring an
            output makes it addressable in strategy rules as "<ref>.<name>"; the implicit "value"
            series is always available and must NOT be declared here. A formula can therefore be
            genuinely multi-series (no more one-formula-per-series workaround).
        warmup_period: bars of warm-up before this formula's outputs are valid (int ≥ 0).
        fundamental_inputs: FundamentalMetric enum NAME-strings (e.g.
            ["FUNDAMENTAL_METRIC_PE_RATIO", "FUNDAMENTAL_METRIC_PB_RATIO"]) this formula reads. A
            non-empty list marks the formula fundamentals-only (the analysis evaluator feeds it
            these metrics, not OHLCV closes). Use list_fundamental_metrics for the valid catalog.

        UPDATE IS A PARTIAL MERGE (AIP-161): only the fields you actually pass are changed; every
            field you omit is preserved. `source` cannot be blanked. Use get_formula/list_formulas
            to read a formula back before editing. (At least one field must be supplied to update.)
        DELETE IS A SOFT DELETE: the formula is marked deleted (non-destructive), hidden from
            list_formulas, and can no longer be updated, but strategies that already reference it
            keep evaluating on its last-saved definition — and both their backtests
            (BacktestResult.warnings) and live status (get_strategy → warnings) flag the deletion
            to the user. You cannot bind a NEW strategy to a deleted formula.
        Returns per operation: register → {"formula_id": <str>}; update → the full stored formula
            in camelCase (incl. `deleted`); delete → {"success": <bool>}.

        source: plain Python, executed in a subprocess sandbox (no filesystem/network access).
            Two dicts are already in scope — data (series input, e.g. data["close"], a list of
            floats) and params (validated typed scalars, e.g. params["period"]) — and the
            formula must assign its output to a `result` dict with a "value" key (the primary
            series) plus one key per declared `outputs` entry.
            Only imports in the `indicators.sandbox.allowed_imports` config key are permitted
            (default: numpy, pandas, math, statistics). Within those, at least these functions
            are available for building custom indicators:
              - mean(), std(), diff(), shift() — pandas Series/DataFrame methods, e.g.
                pd.Series(data["close"]).rolling(20).mean() / .std() / .diff() / .shift(1)
                (or the numpy equivalents, e.g. np.mean(), np.std()).
              - sum(), abs() — plain Python builtins, no import needed.
            Example z-score formula body:
                import pandas as pd
                s = pd.Series(data["close"])
                mean = s.rolling(params["period"]).mean()
                std = s.rolling(params["period"]).std()
                result = {"value": ((s - mean) / std).tolist()}"""
        user_id = _caller_user_id(ctx, "manage_formula")
        formula: dict = {
            "formula_id": formula_id,
            "user_id": user_id,
            "author": user_id,
            "name": name or "",
            "description": description or "",
            "source": source or "",
            "parameters": parameters or [],
            "outputs": outputs or [],
            "warmup_period": warmup_period or 0,
            "fundamental_inputs": fundamental_inputs or [],
        }
        if operation == "update":
            # Derive the update_mask from supplied (non-None) fields so an omitted field is
            # preserved; never fall back to a maskless full replace.
            supplied = {
                "name": name,
                "description": description,
                "source": source,
                "parameters": parameters,
                "outputs": outputs,
                "warmup_period": warmup_period,
                "fundamental_inputs": fundamental_inputs,
            }
            mask = [field for field, val in supplied.items() if val is not None]
            if not mask:
                raise ToolError("update requires at least one field to change")
            formula["update_mask"] = mask
        try:
            return await client.manage_formula(operation=operation, formula=formula)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="formula not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e

    @server.tool()
    async def get_formula(formula_id: str) -> dict:
        """Fetch one custom formula's stored definition from xstockstrat-indicators.
        formula_id: required.
        Returns the formula in camelCase incl. name, description, source, parameters, outputs,
            warmupPeriod, `origin` (when instantiated from a template), and `deleted` (true when
            soft-deleted). Use this for safe
            read-modify-write: read the formula, change the fields you want, then call
            manage_formula(operation='update', ...) with only those fields."""
        try:
            return await client.get_formula(formula_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="formula not found", deadline_s=client._RPC_TIMEOUT_S
                )
            ) from e

    @server.tool()
    async def list_formulas(author_filter: str = "") -> dict:
        """List your own custom formula definitions from xstockstrat-indicators.
        Formulas are private to their author: a caller sees only the formulas they own.
        author_filter: admin-only owner selector — an admin may pass a user id to list that user's
            formulas; it is ignored for a non-admin caller.
        Soft-deleted formulas are excluded. Returns {"formulas": [<formula in camelCase>, ...]}."""
        try:
            return {"formulas": await client.list_formulas(author_filter)}
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    @server.tool()
    async def list_fundamental_metrics() -> dict:
        """List the available fundamental metrics for formula declarations (feature 205).

        Returns each metric's enum NAME (`metric`, for manage_formula's fundamental_inputs), its
        snake_case `dataKey` (the key a fundamentals formula reads via data["<dataKey>"] and the key
        test_formula's input_data uses), and a human-readable `meaning`.
        Returns {"metrics": [{"metric", "dataKey", "meaning"}, ...]}."""
        try:
            return {"metrics": await client.list_fundamental_metrics()}
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    @server.tool()
    async def list_templates(kind: Literal["formula", "strategy", "signal_source"]) -> dict:
        """List the admin-curated templates of one kind (read-only, feature 224).
        Templates are starting points: formulas, strategies and signal sources are private to
            their owner, so to use a curated one you copy it with instantiate_template.
        kind: 'formula' | 'strategy' | 'signal_source'.
        Returns {"templates": [{"meta": {templateId, kind, name, description, version, ...},
            "payload": <the formula/strategy/source definition>}, ...]} (camelCase); retired
            templates are excluded.
        meta.readOnly: present (true) only for platform-seeded system templates, which cannot be
            edited or retired; copy them with instantiate_template like any other template.
        payload.extractionInstructions: (signal_source) the curated prose a mediated_* instance
            inherits; payload.extractorModule has no meaning for a mediated source."""
        try:
            return {"templates": await client.list_templates(kind)}
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    @server.tool()
    async def instantiate_template(
        ctx: Context,
        kind: Literal["formula", "strategy", "signal_source"],
        template_id: str,
        strategy_id: str = "",
        slug: str = "",
        bearer_token: str = "",
    ) -> dict:
        """Copy a template into a new PRIVATE instance owned by you (feature 224).
        The copy is a snapshot: later template edits never change it (its `origin` reports
            template_version / latest_version / update_available).
        kind: 'formula' | 'strategy' | 'signal_source' (see list_templates for template_id).
        strategy_id: (strategy) optional id for the copy; empty = the template's own id, suffixed
            _N on collision. Instantiating a strategy also copies the formula templates it uses
            into your private formulas and rewires its components to them — run_backtest it next.
        slug: (signal_source) the new source's slug, unique among your sources.
        bearer_token: (signal_source) the credential for a credential-requiring type such as
            `mcp_client`; written FIRST to an encrypted per-user config secret under an opaque key
            and referenced by the source. Stored encrypted at rest and NEVER returned.
        Returns the new instance: formula → the formula in camelCase; strategy → the strategy
            definition in camelCase; signal_source → the manage_signal_source shape (never a
            credential): a mediated_* source returns {"slug", "display_name", "source_type",
            "extraction_instructions", "extraction_instructions_is_default", "active",
            "has_credentials", "reliability_weight", "user_id", "origin"} and inherits the
            template's extraction_instructions; a non-mediated source returns "extractor_module"
            in place of the two instruction keys."""
        credentials_ref = ""
        if kind == "signal_source" and bearer_token:
            credentials_ref = await _write_source_bearer(
                ctx, "instantiate_template", slug, bearer_token
            )
        try:
            result = await client.instantiate_template(
                kind,
                template_id,
                strategy_id=strategy_id,
                slug=slug,
                credentials_ref=credentials_ref,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="template not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e
        return _shape_managed_source(result) if kind == "signal_source" else result

    @server.tool()
    async def manage_signal_source(
        ctx: Context,
        operation: str,
        slug: str,
        display_name: str | None = None,
        source_type: str | None = None,
        config_json: dict | None = None,
        extractor_module: str | None = None,
        credentials_ref: str | None = None,
        reliability_weight: float | None = None,
        bearer_token: str | None = None,
        extraction_instructions: str | None = None,
    ) -> dict:
        """Register/update/reactivate/deactivate one of YOUR signal sources in xstockstrat-ingest.
        Sources are owned by the caller: any authenticated user manages their own sources, a slug
            is unique per owner, and platform `system` sources are read-only to everyone.
        operation: 'register' | 'update' | 'reactivate' | 'deactivate'. These are HONEST,
            distinct verbs (feature 088):
            - register: strict create — an existing slug returns ALREADY_EXISTS (no overwrite).
              Provide slug/display_name/source_type (+config_json/credentials_ref). A mediated_*
              source also requires extraction_instructions; a non-mediated source takes
              extractor_module instead.
            - update: PARTIAL MERGE — pass only the fields to change; every omitted field is
              PRESERVED. An unknown slug returns NOT_FOUND. (At least one field must be supplied.)
            - reactivate: set active=true; decoupled from update (update never changes active).
            - deactivate: set active=false.
        slug: always required (the source key).
        credentials_ref: reference forwarded to the backend; NEVER echoed back (FR-12). On update it
            is preserved when omitted; pass "" to explicitly clear it. A `authenticated_website` or
            `mediated_authenticated_website` source requires a credential (validated on the merged
            result). A `mcp_credential.*` secret that no source of yours references for longer than
            the sweep's grace window (24h by default) is deleted by the operator orphan sweep, so
            attach a staged credential within that window.
        reliability_weight: per-source ranking multiplier in [0, 1] (default 1.0 on register);
            higher weights rank this source's signals higher, 0 effectively ignores the source
            (feature 134). On update it is applied ONLY when supplied — omit it to preserve the
            stored weight (an omitted value must never reset it to 0).
        bearer_token: the MCP bearer token for a `mcp_client` source (feature 166). Supplied on
            register of a `mcp_client` source; it is written FIRST to an encrypted per-user config
            secret under an opaque key (`ingest.mcp_credential.<uuid>`, is_secret=true) and then
            the source is registered with `credentials_ref` pointing at it. It is stored encrypted
            at rest and NEVER returned.
        `mcp_client` source_type (feature 166): a server-side MCP query source. Its `config_json`
            carries `mcp_endpoint` (the Streamable-HTTP MCP URL) and `mcp_tool` (the tool name),
            plus optional `mcp_arguments`. bearer_token is mandatory (register is rejected without
            it).
        extraction_instructions: (mediated_* only) prose telling the consuming agent what to
            extract from the source and how to map it to ingest_signal; at most 16,000 characters.
            Required non-empty when registering a mediated_* source, and on an update that changes
            source_type to a mediated type. On update it is applied ONLY when supplied — omit it
            to preserve the stored text; "" or whitespace is rejected on a mediated source. Any
            non-empty value on another source type is rejected.
        Returns, for a mediated_* source: {"slug", "display_name", "source_type",
            "extraction_instructions", "extraction_instructions_is_default", "active",
            "has_credentials", "reliability_weight", "user_id", "origin"} —
            extraction_instructions_is_default=true means no instructions are stored and the text
            is the platform's generic procedure. A non-mediated source returns "extractor_module"
            in place of the two instruction keys. credentials_ref and bearer_token are never
            included."""
        source: dict = {"slug": slug}
        if display_name is not None:
            source["display_name"] = display_name
        if source_type is not None:
            source["source_type"] = source_type
        if extractor_module is not None:
            source["extractor_module"] = extractor_module
        if config_json is not None:
            source["config_json"] = config_json
        if reliability_weight is not None:
            source["reliability_weight"] = reliability_weight
        if extraction_instructions is not None:
            source["extraction_instructions"] = extraction_instructions
        update_mask: list[str] | None = None
        if operation == "update":
            supplied = {
                "display_name": display_name,
                "source_type": source_type,
                "extractor_module": extractor_module,
                "config_json": config_json,
                "credentials_ref": credentials_ref,
                # Mask reliability_weight ONLY when supplied, so a field-only update never resets
                # it to 0.0.
                "reliability_weight": reliability_weight,
                # "" is supplied: the clear reaches ingest, which rejects it on a mediated source.
                "extraction_instructions": extraction_instructions,
            }
            update_mask = [field for field, val in supplied.items() if val is not None]
            if not update_mask:
                raise ToolError("update requires at least one field to change")
        access_scope = _caller_access_scope(ctx, "manage_signal_source")
        if operation == "register" and source_type == "mcp_client" and bearer_token:
            credentials_ref = await _write_source_bearer(
                ctx, "manage_signal_source", slug, bearer_token
            )
        try:
            result = await client.manage_signal_source(
                operation=operation,
                source=source,
                credentials_ref=credentials_ref,
                update_mask=update_mask,
                access_scope=access_scope,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e,
                    not_found="signal source not found",
                    deadline_s=client._RPC_TIMEOUT_S,
                    write=True,
                )
            ) from e
        return _shape_managed_source(result)

    @server.tool()
    async def set_strategy_live(
        ctx: Context,
        strategy_id: str,
        live_enabled: bool,
    ) -> dict:
        """Enable or disable live alert evaluation for a strategy.
        strategy_id: ID of the strategy to toggle (from manage_strategy / get_strategy).
        live_enabled: true to enable continuous live evaluation + alerting; false to disable.
        Enabling is REJECTED (FAILED_PRECONDITION, feature 089) on a configuration that could never
            fire: an inactive strategy, or one whose signal_params has no `symbols`. So a successful
            enable now guarantees the strategy satisfies the live loop's firing contract
            (live_enabled AND active, with symbols). Disabling is ALWAYS allowed, even on an inert
            config, so you can always turn live off.
        Enabling is NOT checked against fundamentals availability (the live universe is dynamic).
            At evaluation time a strategy that requires fundamentals denies ENTRY on a symbol with
            no usable fundamentals (exits still fire), with one WARN log and one WARNING alert when
            the symbol becomes unavailable (feature 215).
        Returns a 4-field subset, NOT the full definition:
            {"strategy_id", "display_name", "live_enabled", "active"}."""
        access_scope = _caller_access_scope(ctx, "set_strategy_live")
        # Forward the caller's own user id — analysis resolves ownership from the header.
        user_id = _caller_user_id(ctx, "set_strategy_live")
        try:
            return await client.set_strategy_live(
                user_id=user_id,
                strategy_id=strategy_id,
                live_enabled=live_enabled,
                access_scope=access_scope,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="strategy not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e

    @server.tool()
    async def trigger_backfill(
        ctx: Context,
        symbols: list[str],
        timeframe: str = "1d",
        start: str | None = None,
        end: str | None = None,
        overwrite: bool = False,
        fill_mode: str | None = None,
        data_kind: str = "bars",
        callback_url: str = "",
    ) -> dict:
        """Trigger a historical backfill in xstockstrat-ingest (write; an admin may request
        anything, any other signed-in caller only the self-serve envelope below).
        Self-serve envelope (non-admin caller): exactly one symbol; data_kind='bars';
            fill_mode='gaps_only'; overwrite=False; both start and end given with start < end;
            a range no longer than the operator limit (backfill.self_serve_max_range_days in
            namespace ingest, default 730 days); no callback_url. A request outside it is refused
            PERMISSION_DENIED "self-serve backfill denied: <token>" naming the first failed rule,
            one of multi_symbol, data_kind, fill_mode, overwrite, range_unset, range_too_long
            (detail ends " (max N days)"), callback_url, no_user. A non-admin request for a symbol
            that already has a QUEUED or RUNNING backfill is refused ALREADY_EXISTS; retry after
            that job finishes (the other job's id is not returned).
        symbols: explicit ticker list, e.g. ["AAPL", "MSFT"]; max 50 per call.
        data_kind: 'bars' (daily OHLCV, default) or 'fundamentals' (point-in-time fundamentals
            filings history, feature 198 — needed before backtesting a strategy that uses a
            'fundamental' operand). 'fundamentals' is timeframe-independent (the timeframe arg is
            ignored).
        timeframe: '1d' or '1Day' (canonicalized; default '1d'). Only daily bars are supported;
            ignored when data_kind='fundamentals'.
        start / end: optional ISO 8601 datetimes bounding the range; one-sided allowed; both
            omitted = the service default, a 365-day lookback ending now (range_end − 365d).
        overwrite: true re-fetches bars that already exist.
        fill_mode: 'full' | 'gaps_only'; omitted = server default FULL. 'gaps_only'
            fetches only missing ranges (cheaper on provider quota); a non-admin must pass it.
        Client-side guards raise a ToolError BEFORE anything is queued: empty symbols, > 50
            symbols, an unknown data_kind/timeframe/fill_mode, or start after end.
        callback_url: optional https URL whose origin is on the operator allowlist (empty by
            default, so expect a rejection unless the operator allowlisted it). The job's terminal
            event is POSTed there at least once. It is validated BEFORE anything is queued: an
            invalid or non-allowlisted URL is an immediate INVALID_ARGUMENT, a validation outage
            an immediate UNAVAILABLE "no job was created" — in both cases no job exists; retry
            without callback_url and poll instead.
        Returns {"job_id", "status"}. The self-serve refusals and the callback_url check are
        synchronous and create no job; other bad input still surfaces as a terminal FAILED or
        PARTIAL job. Poll get_backfill_status with the returned job_id to observe the outcome
        (polling stays valid with a callback_url)."""
        access_scope = _caller_access_scope(ctx, "trigger_backfill")
        try:
            return await client.trigger_backfill(
                symbols=symbols,
                timeframe=timeframe,
                start=start,
                end=end,
                overwrite=overwrite,
                fill_mode=fill_mode,
                data_kind=data_kind,
                access_scope=access_scope,
                callback_url=callback_url,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e,
                    deadline_s=client._LONG_RPC_TIMEOUT_S,
                    write=True,
                    pass_messages=_BACKFILL_UNAVAILABLE_PASS,
                )
            ) from e

    @server.tool()
    async def run_fundamentals_scan(
        ctx: Context,
        force: bool = False,
        dry_run: bool = False,
        symbols: list[str] | None = None,
    ) -> dict:
        """Manually trigger the fundamentals signal producer scan (admin-scoped write, feature 156).
        force: re-emit today's signals even if already emitted (clears the day's idempotency rows).
        dry_run: report what WOULD be scanned (universe size) without scoring, emitting
        or spending cache calls.
        symbols: optional explicit universe override; omitted = the configured universe.
        Returns the FundamentalsScanSummary: {"run_id", "symbols_processed", "signals_emitted",
            "calls_spent", "deferred_count", "status", "finished_at"}. Admin-scoped — a non-admin
            caller is rejected PERMISSION_DENIED by the analysis backend gate."""
        access_scope = _caller_access_scope(ctx, "run_fundamentals_scan")
        try:
            return await client.run_fundamentals_scan(
                force=force, dry_run=dry_run, symbols=symbols, access_scope=access_scope
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(e, deadline_s=client._LONG_RPC_TIMEOUT_S, write=True)
            ) from e

    @server.tool()
    async def get_backfill_status(
        job_id: str = "",
        status_filter: str | None = None,
        symbol: str = "",
        limit: int = 0,
        page_token: str = "",
    ) -> dict:
        """Check one backfill job or list recent jobs (read-only — no admin scope).
        job_id: when set, returns {"job": {...}} with the BackfillJob fields (status,
            bars_processed, bars_total, chunks_completed, chunks_total, failed_symbols,
            symbol_results, error). When empty, lists recent jobs instead.
        status_filter: list mode only — queued/running/completed/failed/partial/canceled;
            omit or 'unspecified' = all statuses.
        symbol: list mode only — optional ticker filter.
        limit: list mode page size; 0 = server default (100).
        page_token: pass the previous response's next_page_token to fetch the next page.
        List mode returns {"jobs": [...], "next_page_token": "..."}.
        symbol_results (always present, possibly empty) lists the symbols that wrote nothing, as
            {"symbol", "outcome", "reason"} ("reason" omitted when empty). outcome is "empty"
            (nothing to write), "skipped" (a symbol flagged delisted that the data source could
            not serve — it is NOT in failed_symbols and does not make the job PARTIAL), "failed"
            or "incomplete" (a GAPS_ONLY bars job verified that sessions in the range are still
            missing; reason lists "missing sessions YYYY-MM-DD..YYYY-MM-DD[; …]", the symbol is
            NOT in failed_symbols, and the job ends PARTIAL).
        Note: bars_processed and bars_total are 64-bit integers serialized as JSON STRINGS, not
            numbers — parse before arithmetic."""
        try:
            return await client.get_backfill_status(
                job_id=job_id,
                status_filter=status_filter,
                symbol=symbol,
                limit=limit,
                page_token=page_token,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="backfill job not found", deadline_s=client._RPC_TIMEOUT_S
                )
            ) from e

    @server.tool()
    async def cancel_backfill(ctx: Context, job_id: str) -> dict:
        """Cancel a queued or running OHLCV backfill job in xstockstrat-ingest (admin-scoped).
        job_id: the job to cancel (from trigger_backfill or get_backfill_status).
        Use this to stop a paid backfill you started that is no longer wanted. A job that has
            already completed/failed cannot be canceled.
        Returns {"job": {...}} with the updated BackfillJob (status should be canceled)."""
        access_scope = _caller_access_scope(ctx, "cancel_backfill")
        try:
            return await client.cancel_backfill(job_id, access_scope=access_scope)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e,
                    not_found="backfill job not found",
                    deadline_s=client._RPC_TIMEOUT_S,
                    write=True,
                )
            ) from e

    @server.tool()
    async def test_formula(
        source: str,
        input_data: dict | None = None,
        input_params: dict | None = None,
        parameters: list[dict] | None = None,
        timeout_ms: int = 0,
    ) -> dict:
        """Dry-run inline formula source in the sandbox WITHOUT registering it (read-only).
        Use this to validate a formula's behavior before manage_formula(operation='register').
        source: plain Python; assign the result to a `result` dict with a 'value' key. `data`
            (series input, e.g. data['close']) and `params` (typed scalars) are in scope.
        input_data: JSON object passed to the formula as `data` (e.g. {'close': [1,2,3]}). A
            fundamentals-scoring formula reads snake_case data-keys matching its FundamentalMetric
            declarations (e.g. {'pe_ratio': 12.5, 'pb_ratio': 1.8}) — call list_fundamental_metrics
            for the valid key catalog.
        input_params: parameter VALUES exposed as `params` (e.g. {'period': 14}).
        parameters: optional typed parameter DEFINITIONS to validate input_params for this run.
        timeout_ms: 0 = use the configured sandbox timeout.
        Returns the full sandbox result: success, output (the result dict; NON-FINITE values such
            as NaN/Infinity are returned as null), stdout, stderr, error, exit_reason,
            parameter_errors, execution_ms and memory_used_bytes (int64 as JSON strings).
        memory_used_bytes: peak resident memory of the sandbox process in bytes, INCLUDING the
            interpreter and the imported modules, so it is not usage of the memory cap. "0"
            means not measured (timeout, kill, abort or os._exit; most memory_exceeded runs
            report "0")."""
        deadline_s = client.formula_deadline_s(timeout_ms)
        try:
            return await client.execute_formula(
                formula_source=source,
                input_data=input_data,
                input_params=input_params,
                parameters=parameters,
                timeout_ms_override=timeout_ms,
                deadline_s=deadline_s,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=deadline_s)) from e

    @server.tool()
    async def list_strategies(ctx: Context, include_inactive: bool = False) -> dict:
        """List stored strategy definitions from xstockstrat-analysis (read-only).
        include_inactive: also include deactivated strategies (default false).
        Returns {"strategies": [<definition>, ...]} — each definition is snake_case, matching
            get_strategy (so a list → get → manage_strategy edit loop stays consistent).
        Only the calling user's OWN strategies are returned.
        Correlation: a definition's `strategy_id` joins to list_opportunities[].strategy_id (the
            opportunities this strategy produced). Strategies carry NO `account_id`, and no position
            references a `strategy_id` — a holding cannot be joined back to a strategy directly. See
            the `list_correlation_guide` prompt."""
        # Forward the caller's own user id — analysis filters to the caller's strategies.
        user_id = _caller_user_id(ctx, "list_strategies")
        try:
            return {"strategies": await client.list_strategy_definitions(user_id, include_inactive)}
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    @server.tool()
    async def list_opportunities(
        ctx: Context,
        min_conviction: float = 0.0,
        page_size: int = 50,
        page_token: str = "",
    ) -> dict:
        """List the caller's ranked Decide-queue opportunities with live-market enrichment
        (xstockstrat-analysis ListOpportunities, feature 095, read-only).
        min_conviction: drop rows below this conviction floor (muted deny-list rows are exempt).
        page_size: max rows per page (default 50).
        page_token: opaque token from a prior response's next_page_token to fetch the next page.
        Returns {"opportunities": [...], "computing": bool, "compute_failed": bool,
            "next_page_token": str}.
            Each opportunity carries symbol, action, conviction, thesis, strategy_id, source,
            provenance, muted, data_unavailable (true = a terminal data-unavailable row, distinct
            from an evaluated 0/N), fundamentals_unavailable (true = a NON-ACTIONABLE row: action
            UNSPECIFIED, no composite_score — the strategy needs fundamentals the symbol lacks),
            fundamentals_gap (FUNDAMENTALS_GAP_ETF / _NOT_ETF / _UNSPECIFIED = label unknown),
            formula_unreadable (true = the row's strategy references a formula this account cannot
            read — missing, private to another user, or its author record needs repair; a
            NON-ACTIONABLE row for a non-held symbol: action UNSPECIFIED, conviction 0, no
            composite_score; a held row keeps its action; never also data_unavailable), and
            (when the backend has them) the live enrichment: live_price,
            change_pct, target_price, stop_price,
            valid_until, signal_confidence, and the traced conditions. Unavailable values are
            OMITTED, never fabricated. Top-level computing=true means a cold queue is still
            materializing (poll again); compute_failed=true means a persistently-failing compute
            (a terminal error, not an empty queue). Use next_page_token to page through manually;
            when it is empty, all rows have been returned. Only the calling user's OWN queue is
            returned.
            Correlation: an opportunity's `strategy_id` joins to list_strategies[].strategy_id (the
            strategy that produced it); its `symbol` joins to get_positions[].symbol (a matching
            holding), and `provenance` contains "position" when a holding seeded the row.
            Opportunities carry NO `account_id`. See the `list_correlation_guide` prompt."""
        # Caller-scoped via x-user-id (no admin scope) — analysis resolves the owner from headers.
        user_id = _caller_user_id(ctx, "list_opportunities")
        try:
            timeout_s = await asyncio.wait_for(
                _agent_policy("opportunities.read_timeout_seconds", 40.0, float),
                _POLICY_READ_TIMEOUT_S,
            )
        except TimeoutError:
            log.warning("agent policy read timed out; using safe default")
            timeout_s = 40.0
        if not math.isfinite(timeout_s) or timeout_s <= 0:
            timeout_s = 40.0
        try:
            return await client.list_opportunities(
                user_id, min_conviction, page_size, page_token, timeout=timeout_s
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=timeout_s)) from e

    @server.tool()
    async def get_strategy(ctx: Context, strategy_id: str) -> dict:
        """Fetch a stored strategy's full definition from xstockstrat-analysis (read-only).
        strategy_id: the strategy identifier, e.g. 'range_mean_reversion_v3'.
        Returns the complete stored definition — display_name, every component with its
        formula_id and params, entry_rule/exit_rule, signal_params, cooldown_days,
        exit_cooldown_days, and the active/live_enabled flags.
        Use this before editing a strategy to see what is actually stored, and after editing to
        verify the change landed. Keys are snake_case, matching manage_strategy's input, so a
        fetch → edit → resend round-trip works directly.
        Fetching a strategy the caller does not own is rejected PERMISSION_DENIED."""
        # Forward the caller's own user id — analysis resolves ownership from the header.
        user_id = _caller_user_id(ctx, "get_strategy")
        try:
            return await client.get_strategy(user_id=user_id, strategy_id=strategy_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="strategy not found", deadline_s=client._RPC_TIMEOUT_S
                )
            ) from e

    # ── xstockstrat-config tools (feature 073) ───────────────────────────────────────────────
    # `_resolve_scope` just forwards to app/scopes.py `resolve_scope` (shared with oauth_server.py).

    def _resolve_scope(environment: str) -> str:
        return resolve_scope(environment)

    @server.tool()
    async def get_config(namespace: str, user_id: str = "") -> dict:
        """Read the current config values for a namespace from xstockstrat-config (read-only).
        namespace: config namespace, e.g. 'marketdata', 'analysis', 'trading', 'platform'.
        user_id: optional per-user scope (empty = global values). A non-admin's other-user id is
        bound to their own id; admins may read any user's. Returned user_id = the scope read.
        The config environment is always this agent deployment's own environment
        (production/staging, from APPLICATION_ENV) — it is a deployment property, not a caller
        choice, so this tool cannot read another environment's rows.
        Returns {namespace, version, environment, user_id, values} where each value is
        {value, value_type, is_secret}. Keys are returned as stored (namespace-relative).
        Any key flagged is_secret has its value replaced with '[redacted]' — secret values are
        never returned by this tool (they are encrypted at rest and served only to allow-listed
        internal services via a separate resolver).
        Note: an unknown or empty namespace is NOT an error — it returns an empty `values` map, so
        an empty result does not confirm the namespace name. `version` is an opaque monotonic
        counter, not a timestamp."""
        env = _resolve_scope("")
        try:
            result = await client.get_config(namespace=namespace, environment=env, user_id=user_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="namespace not found", deadline_s=client._RPC_TIMEOUT_S
                )
            ) from e
        # Redact on the is_secret flag, not on the key name: a flagged key need not be prefixed.
        for entry in result.get("values", {}).values():
            if entry.get("is_secret"):
                entry["value"] = "[redacted]"
        return result

    @server.tool()
    async def list_config_keys(namespace: str, user_id: str = "") -> dict:
        """List the config keys registered for a namespace, with metadata only (read-only).
        namespace: config namespace, e.g. 'marketdata', 'analysis', 'trading', 'platform'.
        user_id: optional per-user scope (empty = global keys). A non-admin's other-user id is
        bound to their own id; admins may read any user's. Returned user_id = the scope read.
        The config environment is always this agent deployment's own environment
        (production/staging, from APPLICATION_ENV) — a deployment property, not a caller choice.
        Returns {namespace, environment, user_id, keys[]} where each key carries key, fqn,
        description, default_value, is_secret and consuming_service. `key` is the
        namespace-relative stored key — pass it to set_config; `fqn` is `<namespace>.<key>`,
        for display only.
        No values are returned by this RPC at all, so nothing here can leak a secret. Use it to
        discover what exists and which keys are secret before calling set_config.
        Note: an unknown or empty namespace is NOT an error — it returns an empty `keys` list, so
        an empty result does not confirm the namespace name."""
        env = _resolve_scope("")
        try:
            result = await client.list_config_keys(
                namespace=namespace, environment=env, user_id=user_id
            )
            for entry in result.get("keys", []):
                k = entry["key"]
                entry["fqn"] = k if k.startswith(f"{namespace}.") else f"{namespace}.{k}"
            return result
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="namespace not found", deadline_s=client._RPC_TIMEOUT_S
                )
            ) from e

    @server.tool()
    async def set_config(
        ctx: Context,
        namespace: str,
        key: str,
        value_type: Literal["string", "int", "float", "bool"],
        value: str,
        reason: str,
        user_id: str = "",
        create_key: bool = False,
    ) -> dict:
        """Write one config value in xstockstrat-config (admin-scoped write).
        namespace: config namespace, e.g. 'marketdata'.
        key: the namespace-relative config key, e.g. 'fmp.enabled' with namespace 'marketdata' —
          send it exactly as list_config_keys returns it in `key`; a key that begins with the
          namespace is rejected with INVALID_ARGUMENT. A write to a not-yet-registered key
          at this exact (namespace, environment, user_id) scope is REFUSED with NOT_FOUND
          ("config key not registered") unless you pass create_key=true — so a typo can no longer
          silently mint an orphan key. Call list_config_keys first and copy the key verbatim.
        value_type: one of string, int, float, bool. Pass JSON-valued config as a 'string' —
          that is byte-identical to what the server stores. NOTE value_type is only honored when
          CREATING a new key; for an existing key the stored type wins and this is ignored.
        value: the new value, as a string; it is converted according to value_type.
        reason: why — required, recorded in config.config_audit; the change is attributed to your
          verified user id.
        user_id: optional per-user scope. Omit (empty) to write the global value; pass a user id to
          set that user's per-user override. A per-user write must target your own user id (any
          other is refused PERMISSION_DENIED); it may be a secret key, stored encrypted.
        create_key: set true ONLY to deliberately register a brand-new key at this scope; leave
          false (the default) for every normal update so a mistyped key is rejected rather than
          created. Key creation is audited (config.config_audit) just like an update.
        The config environment is always this agent deployment's own environment
        (production/staging, from APPLICATION_ENV) — a deployment property, not a caller choice.
        Returns {version, updated_at}. Never echoes the value back.

        Authorization uses YOUR role, not a service-wide admin override: a global write (and any
        secret write) is rejected 'admin scope required' unless your session has the admin role.
        Secret keys ARE writable through this tool — the value is encrypted at rest by the config
        service (AES-256-GCM, row-authoritative is_secret) and is never echoed back or broadcast;
        only the ciphertext is stored and only allow-listed internal services can decrypt it via
        GetSecret. Requires the Streamable HTTP transport, the only remote transport the agent
        serves since feature 079 removed the legacy SSE one."""
        # Fails fast when no verified claims are present; the backend admin gate authorizes writes.
        access_scope = _caller_access_scope(ctx, "set_config")
        # Fail fast at the edge: config attributes the write to x-user-id and rejects an empty one.
        _caller_user_id(ctx, "set_config")

        env = _resolve_scope("")

        try:
            return await client.set_config(
                namespace=namespace,
                key=key,
                value_type=value_type,
                value=value,
                environment=env,
                reason=reason,
                access_scope=access_scope,
                create_key=create_key,
                user_id=user_id,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e,
                    not_found="config key not found",
                    deadline_s=client._RPC_TIMEOUT_S,
                    write=True,
                )
            ) from e

    @server.tool()
    async def get_user_metadata(ctx: Context) -> dict:
        """Fetch the calling user's own profile metadata from xstockstrat-identity.
        Returns userId, email (read-only), phone, displayName, metadata, metadataUpdatedAt."""
        user_id = _caller_user_id(ctx, "get_user_metadata")
        try:
            return await client.get_user_metadata(user_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(e, not_found="user not found", deadline_s=client._RPC_TIMEOUT_S)
            ) from e

    @server.tool()
    async def set_user_metadata(
        ctx: Context,
        phone: str | None = None,
        display_name: str | None = None,
        metadata: dict | None = None,
    ) -> dict:
        """Update the calling user's own profile metadata. Partial update — only provided
        fields are changed. Email is read-only and cannot be set.
        phone: optional phone number.
        display_name: optional display name.
        metadata: optional JSON object (max 8KB)."""
        user_id = _caller_user_id(ctx, "set_user_metadata")
        if phone is None and display_name is None and metadata is None:
            raise ToolError("at least one field (phone, display_name, metadata) must be provided")
        try:
            return await client.update_user_metadata(
                user_id,
                phone=phone,
                display_name=display_name,
                metadata=metadata,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="user not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e

    # ── xstockstrat-identity admin: user management + cross-user profile (feature 183) ─────────
    # Every tool below is ADMIN-only: a friendly early _require_admin check rejects a non-admin
    # before any backend call (no state change), and the caller's derived x-access-scope is
    # forwarded so identity's adminGate stays the authoritative gate. The target user is always a
    # request-body user_id, never the caller's x-user-id. Passwords are write-only, never echoed.
    _VALID_ROLES = {"admin", "trader", "viewer"}

    @server.tool()
    async def manage_user(
        ctx: Context,
        operation: str,
        user_id: str = "",
        email: str = "",
        password: str = "",
        roles: list[str] | None = None,
        active: bool | None = None,
    ) -> dict:
        """Administer users (ADMIN only) — feature 183. Non-admin callers are rejected.

        operation:
          'create'         — create a user. Requires email, password, and roles (a non-empty subset
              of admin/trader/viewer). Returns the new user (userId/email/roles/isActive). The
              password is write-only and never echoed back.
          'set_roles'      — replace a user's roles. Requires user_id and a non-empty roles
              subset of admin/trader/viewer. Returns the updated user.
          'set_active'     — activate/deactivate a user. Requires user_id and active (true/false).
              Returns the updated user. (The last active admin cannot be deactivated.)
          'reset_password' — set a user's password. Requires user_id and password. Returns a success
              result; the password is never echoed back.

        For reads use list_users / get_user; for profile metadata use admin_get_user_metadata /
        admin_set_user_metadata."""
        _require_admin(ctx, "manage_user")

        def _validate_roles(rs: list[str] | None) -> list[str]:
            if not rs:
                raise ToolError("roles must be a non-empty subset of admin/trader/viewer")
            unknown = [r for r in rs if r not in _VALID_ROLES]
            if unknown:
                raise ToolError(f"unknown role(s) {unknown}; valid roles are admin/trader/viewer")
            return rs

        try:
            if operation == "create":
                if not email or not password:
                    raise ToolError("create requires email and password")
                return await client.create_user(email, password, _validate_roles(roles))
            if operation == "set_roles":
                if not user_id:
                    raise ToolError("set_roles requires a user_id")
                return await client.set_user_roles(user_id, _validate_roles(roles))
            if operation == "set_active":
                if not user_id:
                    raise ToolError("set_active requires a user_id")
                if active is None:
                    raise ToolError("set_active requires 'active' (true or false)")
                return await client.set_user_active(user_id, active)
            if operation == "reset_password":
                if not user_id or not password:
                    raise ToolError("reset_password requires user_id and password")
                return await client.reset_password(user_id, password)
            raise ToolError(
                f"unknown operation '{operation}' "
                "(expected create/set_roles/set_active/reset_password)"
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="user not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e

    @server.tool()
    async def list_users(ctx: Context) -> dict:
        """List all users — ADMIN only (feature 183). Returns {"users": [...]} with password-free
        views (userId/email/roles/isActive/createdAt). Non-admin callers are rejected."""
        _require_admin(ctx, "list_users")
        try:
            return {"users": await client.list_users()}
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    @server.tool()
    async def get_user(ctx: Context, user_id: str) -> dict:
        """Read one user by id — ADMIN only (feature 183). Returns the password-free user view.
        Non-admin callers are rejected."""
        _require_admin(ctx, "get_user")
        if not user_id:
            raise ToolError("get_user requires a user_id")
        try:
            return await client.get_user(user_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(e, not_found="user not found", deadline_s=client._RPC_TIMEOUT_S)
            ) from e

    @server.tool()
    async def admin_get_user_metadata(ctx: Context, user_id: str) -> dict:
        """Read ANY user's profile metadata by user_id — ADMIN only (feature 183).
        Returns userId, email, phone, displayName, metadata, metadataUpdatedAt. Non-admin
        callers are rejected. For your own profile use get_user_metadata."""
        _require_admin(ctx, "admin_get_user_metadata")
        if not user_id:
            raise ToolError("admin_get_user_metadata requires a user_id")
        try:
            return await client.admin_get_user_metadata(user_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(e, not_found="user not found", deadline_s=client._RPC_TIMEOUT_S)
            ) from e

    @server.tool()
    async def admin_set_user_metadata(
        ctx: Context,
        user_id: str,
        phone: str | None = None,
        display_name: str | None = None,
        metadata: dict | None = None,
    ) -> dict:
        """Partial-update ANY user's profile metadata by user_id — ADMIN only (feature 183).
        Only provided fields change; email is read-only. Non-admin callers are rejected. For your
        own profile use set_user_metadata.
        user_id: the target user.
        phone / display_name: optional.
        metadata: optional JSON object (max 8KB)."""
        _require_admin(ctx, "admin_set_user_metadata")
        if not user_id:
            raise ToolError("admin_set_user_metadata requires a user_id")
        if phone is None and display_name is None and metadata is None:
            raise ToolError("at least one field (phone, display_name, metadata) must be provided")
        try:
            return await client.admin_update_user_metadata(
                user_id, phone=phone, display_name=display_name, metadata=metadata
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="user not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e

    # ── xstockstrat-portfolio watchlist tools (feature 148) ──────────────────────────────────
    # Each forwards ONLY the caller's x-user-id (never an admin scope); portfolio enforces ownership
    # and rejects a non-owner PERMISSION_DENIED. No user_id is ever taken from a tool argument.

    @server.tool()
    async def list_watchlists(ctx: Context, limit: int = 0, page_token: str = "") -> dict:
        """List the calling user's OWN watchlists from xstockstrat-portfolio. A first-page call
        (empty page_token) idempotently ensures the caller's system-managed "Signals" list, so it
        is returned even for a user who never ingested a signal.
        limit: max lists to return; 0 = server default. Pagination is stable across pages.
        page_token: opaque token from a prior call's next_page_token; "" starts at the first page.
        Returns {"watchlists": [<watchlist>, ...], "next_page_token": <str>} where each watchlist is
            snake_case with watchlist_id, name, description, bindings (each with
            symbol/strategy_id/source), the deprecated flat symbols mirror, system_managed, and
            created_at/updated_at timestamps. An empty next_page_token means no more pages.
            Each binding carries delisted (bool) and, when true, delisted_reason
            ("UNSERVABLE_REASON_OTC" | "UNSERVABLE_REASON_NOT_TRADABLE") and first_unservable_date
            (YYYY-MM-DD).
        Only the caller's own lists are ever returned."""
        user_id = _caller_user_id(ctx, "list_watchlists")
        try:
            return await client.list_watchlists(user_id, limit=limit, page_token=page_token)
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    @server.tool()
    async def get_watchlist(ctx: Context, watchlist_id: str) -> dict:
        """Fetch one of the caller's watchlists, including its stocks, from xstockstrat-portfolio
        (read-only).
        watchlist_id: the list identifier (from list_watchlists).
        Returns {"watchlist": <watchlist>} — snake_case, with the full bindings array (each entry's
            symbol, strategy_id — "" means an unbound bare symbol — and source) plus the deprecated
            flat symbols mirror, system_managed, and timestamps. Each binding carries delisted
            (bool) and, when true, delisted_reason and first_unservable_date (YYYY-MM-DD).
        Reflects the pruned set: expired SIGNAL entries are removed automatically, MANUAL never.
        Fetching a list the caller does not own is rejected (permission denied); an unknown id is
            "watchlist not found"."""
        user_id = _caller_user_id(ctx, "get_watchlist")
        try:
            return await client.get_watchlist(user_id, watchlist_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="watchlist not found", deadline_s=client._RPC_TIMEOUT_S
                )
            ) from e

    @server.tool()
    async def manage_watchlist(
        ctx: Context,
        operation: str,
        watchlist_id: str = "",
        name: str | None = None,
        description: str | None = None,
        symbols: list[str] | None = None,
        bindings: list[dict] | None = None,
        default_strategy_id: str | None = None,
    ) -> dict:
        """Create, update, or delete one of the caller's watchlists in xstockstrat-portfolio.
        operation: 'create' | 'update' | 'delete'.
        watchlist_id: required for update/delete; ignored for create.
        name: list name. Required for create. On update, omit to keep the current name.
        description: optional list description. On update, omit to keep the current description.
        symbols: optional list of bare ticker symbols (unbound), e.g. ["NVDA","AAPL"].
        bindings: optional list of {"symbol": <ticker>, "strategy_id": <id or "">} objects — a set
            strategy_id makes the symbol a ready-made strategy candidate; "" (or omitted) is an
            unbound bare symbol. symbols and bindings may be combined in one call.
        default_strategy_id: (feature 170) the watchlist-level default strategy. It is stamped onto
            newly-added, otherwise-unbound MANUAL symbols at add time only (no retroactive rebind,
            no read-time fallback); "" clears it.

        CREATE: makes a new list owned by the caller from name (+ optional description/symbols/
            bindings/default_strategy_id). New entries are recorded as MANUAL (user-curated); a
            default_strategy_id binds the initial bare symbols.

        UPDATE has two modes. Passing default_strategy_id does a PARTIAL field-mask write of the
            scalar fields only (default_strategy_id, plus name/description when supplied); bindings
            are untouched and it cannot also replace symbols/bindings in the same call. Otherwise
            update is a READ-MODIFY-WRITE MERGE: the backend UpdateWatchlist is replace-all and
            requires a name, so this fetches the current list first and preserves every field you do
            NOT pass (omitting BOTH symbols and bindings keeps the existing stocks, so a name-only
            update renames WITHOUT clearing stocks). Passing symbols and/or bindings REPLACES the
            whole stock set with MANUAL entries; to add/remove individual stocks use
            manage_watchlist_symbols instead. (The read-then-write is not atomic.)

        DELETE: removes the list. The one system-managed signals watchlist per user is
            delete-protected and its deletion is refused by the backend.

        Returns {"watchlist": <watchlist>, "refused": [{"symbol": <ticker>, "reason":
            "UNSERVABLE_REASON_OTC" | "UNSERVABLE_REASON_NOT_TRADABLE"}]} for create and the
            read-modify-write update ("refused" always present, possibly empty; a refused symbol
            was NOT newly added — an OTC or not active-tradable US equity). A name-only update
            resubmits the stored stocks, so a stored symbol that is now unservable is dropped and
            reported in "refused". The default_strategy_id (field-mask) update never classifies
            and returns {"watchlist": <watchlist>} only. A mistyped or newly listed ticker is
            refused until the next asset-set refresh (default 6h, max 24h).
            {"deleted": true, "watchlist_id": <id>} for delete.
            Each returned binding carries delisted (bool) and, when true, delisted_reason and
            first_unservable_date. A replace-all update still drops a symbol flagged delisted and
            reports it in "refused".
        Acting on a list the caller does not own is rejected (permission denied)."""
        user_id = _caller_user_id(ctx, "manage_watchlist")
        try:
            if operation == "create":
                if not name:
                    raise ToolError("manage_watchlist(operation='create') requires a name")
                return await client.create_watchlist(
                    user_id,
                    name=name,
                    description=description or "",
                    symbols=symbols,
                    bindings=bindings,
                    default_strategy_id=default_strategy_id or "",
                )
            if operation == "update":
                if not watchlist_id:
                    raise ToolError("manage_watchlist(operation='update') requires a watchlist_id")
                return await client.update_watchlist(
                    user_id,
                    watchlist_id,
                    name=name,
                    description=description,
                    symbols=symbols,
                    bindings=bindings,
                    default_strategy_id=default_strategy_id,
                )
            if operation == "delete":
                if not watchlist_id:
                    raise ToolError("manage_watchlist(operation='delete') requires a watchlist_id")
                return await client.delete_watchlist(user_id, watchlist_id)
            raise ToolError(f"unknown operation '{operation}' (expected create/update/delete)")
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e,
                    not_found="watchlist not found",
                    deadline_s=client._RPC_TIMEOUT_S,
                    write=operation != "update",
                )
            ) from e

    @server.tool()
    async def manage_watchlist_symbols(
        ctx: Context,
        operation: str,
        watchlist_id: str,
        symbols: list[str] | None = None,
        bindings: list[dict] | None = None,
        strategy_id: str = "",
    ) -> dict:
        """Add, remove, or bulk-assign a strategy to stocks on a caller-owned watchlist.
        operation: 'add' | 'remove' | 'assign'.
        watchlist_id: required — the list to mutate.
        symbols: bare ticker symbols. For 'add' these are unbound entries; for 'remove' the symbols
            to drop; for 'assign' the symbols to rebind (they must already be on the list).
        bindings: (add only) list of {"symbol": <ticker>, "strategy_id": <id or "">} objects to add
            with a strategy binding. symbols and bindings may be combined in one add call.
        strategy_id: (assign only) the strategy to apply across all `symbols`; "" unbinds them.

        ADD unions the given symbols/bindings into the list (an already-present symbol keeps its
            stored binding — first-writer-wins) and records new entries as MANUAL (user-curated),
            distinct from the SIGNAL entries the ingest_signal watchlist path adds. The per-list
            symbol cap is enforced by the backend. REMOVE drops the given symbols; symbols not on
            the list are ignored. ASSIGN (feature 170) atomically sets `strategy_id` on every
            listed symbol in one transaction — all-or-nothing: if any symbol is not on the list the
            whole call is rejected NOT_FOUND with no partial write; "" unbinds the whole selection.

        Returns {"watchlist": <watchlist>} — the updated list (snake_case, as get_watchlist). ADD
            also returns "refused": [{"symbol": <ticker>, "reason": "UNSERVABLE_REASON_OTC" |
            "UNSERVABLE_REASON_NOT_TRADABLE"}] (always present, possibly empty): refused symbols
            (OTC, or not an active tradable US equity) were NOT newly added. A mistyped or newly
            listed ticker is refused until the next asset-set refresh (default 6h, max 24h).
            Each returned binding carries delisted (bool) and, when true, delisted_reason and
            first_unservable_date.
        Acting on a list the caller does not own is rejected (permission denied)."""
        user_id = _caller_user_id(ctx, "manage_watchlist_symbols")
        if not watchlist_id:
            raise ToolError("manage_watchlist_symbols requires a watchlist_id")
        try:
            if operation == "add":
                return await client.add_watchlist_symbols(
                    user_id, watchlist_id, symbols=symbols, bindings=bindings
                )
            if operation == "remove":
                return await client.remove_watchlist_symbols(
                    user_id, watchlist_id, symbols=symbols or []
                )
            if operation == "assign":
                if not symbols:
                    raise ToolError("manage_watchlist_symbols(operation='assign') requires symbols")
                return await client.update_watchlist_bindings(
                    user_id, watchlist_id, symbols=symbols, strategy_id=strategy_id
                )
            raise ToolError(f"unknown operation '{operation}' (expected add/remove/assign)")
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e, not_found="watchlist not found", deadline_s=client._RPC_TIMEOUT_S, write=True
                )
            ) from e

    @server.tool()
    async def manage_offline_account(
        ctx: Context,
        operation: str,
        account_id: str = "",
        display_name: str = "",
        symbol: str = "",
        side: str = "",
        order_type: str = "market",
        qty: float = 0.0,
        order_id: str = "",
        client_order_id: str = "",
        filled_qty: float = 0.0,
        filled_avg_price: float = 0.0,
        filled_at: str = "",
        fees: float | None = None,
        as_of: str = "",
        client_snapshot_id: str = "",
        positions_json: str = "",
        mode: str = "",
    ) -> dict:
        """Manage a manually-tracked OFFLINE account and its orders (feature 157).

        An offline account has no broker: orders are recorded by hand and their fills confirmed via
        ConfirmOrder, which recomputes the account's positions and P&L. All operations act on the
        CALLER's own account (ownership from the verified identity); broker accounts are rejected.

        operation:
          'create_account'  — create a new offline account. Requires display_name and mode
              ('paper' or 'live' — the account's mode, fixed at creation; other operations ignore
              mode). A live account needs a session with the trading scope. Returns
              {"account": …}.
          'record_order'    — record a NEW order (no broker submit). The account must be one of
              your OFFLINE accounts: a broker account id, or one that cannot be confirmed offline,
              is refused and no order is sent. Requires account_id, symbol,
              side ('buy'|'sell'), qty; order_type defaults 'market'. client_order_id is an optional
              idempotency nonce that must be a UUID (auto-generated when omitted). Returns
              {"order": …} (status NEW, filled_qty 0).
          'confirm_order'   — write a fill. Requires order_id, filled_qty, filled_avg_price;
              filled_at is an optional ISO-8601 time: filled_at defaults to now on first confirm;
              otherwise keeps the previously recorded time (not shown while NEW). Pass filled_at
              when partial fills land on different sessions. fees: cumulative total for the order
              (>= 0), kept when omitted. Status is derived server-side
              (NEW/PARTIALLY_FILLED/FILLED). Returns {"order": …} (with fees). Re-confirming
              replaces the fill (idempotent recompute from all confirmed orders); brokers rejected.
          'snapshot_positions' — set the effective-dated opening baseline from a brokerage statement
              (feature 163). Requires account_id and positions_json (a JSON array
              [{"symbol","qty","avg_cost_per_share"}, …]). as_of is the statement date (ISO-8601,
              defaults to now); client_snapshot_id is an idempotency nonce (auto-generated when
              omitted). Returns {"account_id", "committed_count", "rejected": [...],
              "warnings": [...]}.
          'get_order'       — read one order. Requires order_id. Returns {"order": …}.
          'list_orders'     — list an account's orders (reconciliation). Requires account_id.
              Returns {"orders": [...]}.
          'list_positions'  — list an account's positions (reconciliation). Requires account_id.
              Returns {"positions": [...]}. Each position includes source (ORDERS/BASELINE/MIXED)
              and as_of (baseline effective date) provenance fields (feature 163), plus day_pnl,
              day_pnl_pct, unrealized_pnl_pct, mark_source and mark_as_of (feature 240).

        This is the platform capability behind the monthly statement-reconciliation task: correct
        drift by recording/confirming orders (no separate set-positions path)."""
        user_id = _caller_user_id(ctx, "manage_offline_account")
        try:
            if operation == "create_account":
                if not display_name:
                    raise ToolError("create_account requires a display_name")
                _require_account_mode(mode, "create_account")
                return await client.register_offline_account(user_id, display_name, mode)
            if operation == "record_order":
                if not account_id or not symbol or not side or qty <= 0:
                    raise ToolError("record_order requires account_id, symbol, side, and qty > 0")
                nonce = client_order_id or str(uuid.uuid4())
                try:
                    uuid.UUID(nonce)
                except ValueError:
                    raise ToolError(f"client_order_id must be a UUID, got {nonce!r}") from None
                await _require_offline_account(user_id, account_id)
                return await client.record_offline_order(
                    user_id, account_id, symbol, side, order_type, qty, nonce
                )
            if operation == "confirm_order":
                if not order_id:
                    raise ToolError("confirm_order requires an order_id")
                return await client.confirm_offline_order(
                    user_id, order_id, filled_qty, filled_avg_price, filled_at or None, fees
                )
            if operation == "get_order":
                if not order_id:
                    raise ToolError("get_order requires an order_id")
                return await client.get_order(user_id, order_id)
            if operation == "list_orders":
                if not account_id:
                    raise ToolError("list_orders requires an account_id")
                return await client.list_account_orders(user_id, account_id)
            if operation == "list_positions":
                if not account_id:
                    raise ToolError("list_positions requires an account_id")
                result = await client.list_positions(user_id, account_id=account_id)
                result.pop("next_page_token", None)
                return result
            if operation == "snapshot_positions":
                if not account_id or not positions_json:
                    raise ToolError("snapshot_positions requires account_id and positions_json")
                nonce = client_snapshot_id or f"agent-{uuid.uuid4()}"
                return await client.snapshot_offline_positions(
                    user_id, account_id, as_of or None, nonce, positions_json
                )
            raise ToolError(
                f"unknown operation '{operation}' (expected create_account/record_order/"
                "confirm_order/snapshot_positions/get_order/list_orders/list_positions)"
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e,
                    not_found="account or order not found",
                    deadline_s=client._RPC_TIMEOUT_S,
                    write=operation not in ("get_order", "list_orders", "list_positions"),
                    pass_messages=_OFFLINE_UNAVAILABLE_PASS,
                )
            ) from e

    @server.tool()
    async def manage_account(
        ctx: Context,
        operation: str,
        account_id: str = "",
        display_name: str = "",
        broker_type: str = "",
        credentials_json: str = "",
        reason: str = "",
        mode: str = "",
    ) -> dict:
        """Manage BROKER accounts (Alpaca / IBKR) — feature 164.

        register/update_credentials/deregister act on the CALLER's own accounts (ownership from the
        verified identity's x-user-id); a non-owner is rejected PERMISSION_DENIED by the trading
        backend. resume requires ADMIN scope (0x04) and can act on any account — it clears a
        reconciliation halt so the poller resumes ticking (feature 169).

        Broker credentials pass through to the backend (encrypted at rest) and are NEVER echoed
        back — the returned account carries no credential field.

        operation:
          'register'          — register a new broker account. Requires display_name, broker_type
              ('alpaca' or 'ibkr'), mode ('paper' or 'live' — the account's mode, fixed at
              registration; other operations ignore mode), and credentials_json (broker-specific
              blob:
              Alpaca {"api_key":…,"api_secret":…}; IBKR {"consumer_key":…,"access_token":…,
              "access_token_secret":…,"ibkr_account_id":…,"signature_key":…,
              "encryption_key":…,"dh_prime":…}, the last three as PEM strings).
              Returns {"account": …} (with credential_status). Offline accounts are NOT
              created here — use manage_offline_account. Registering a live account, and
              rotating a live account's credentials, need a session with the trading scope and
              live trading enabled on the deployment; otherwise the backend's refusal is returned.
          'update_credentials' — rotate an account's credentials. Requires account_id and
              credentials_json. Returns {"account": …}. The backend rejects offline accounts
              (FAILED_PRECONDITION), invalid JSON (INVALID_ARGUMENT), and an IBKR blob missing
              any required field (INVALID_ARGUMENT).
          'deregister'        — deactivate an account. Requires account_id. Works for broker and
              offline accounts. Returns {"deregistered": true, "account_id": …}.
          'resume'            — clear a reconciliation halt on a broker account (admin-only,
              feature 169). Requires account_id; optional reason. Returns {"account": …}.
              Idempotent — resuming an already-running account is a no-op success.

        For a read of all your accounts (broker + offline together), use list_accounts."""
        user_id = _caller_user_id(ctx, "manage_account")
        try:
            if operation == "register":
                if broker_type.strip().lower() == "offline":
                    raise ToolError(
                        "offline accounts are created with manage_offline_account "
                        "(operation 'create_account'), not manage_account"
                    )
                if not display_name or not broker_type or not credentials_json:
                    raise ToolError(
                        "register requires display_name, broker_type ('alpaca' or 'ibkr'), "
                        "and credentials_json"
                    )
                _require_account_mode(mode, "register")
                return await client.register_broker_account(
                    user_id, display_name, broker_type, credentials_json, mode
                )
            if operation == "update_credentials":
                if not account_id or not credentials_json:
                    raise ToolError("update_credentials requires account_id and credentials_json")
                return await client.update_broker_account_credentials(
                    user_id, account_id, credentials_json
                )
            if operation == "deregister":
                if not account_id:
                    raise ToolError("deregister requires an account_id")
                return await client.deregister_broker_account(user_id, account_id)
            if operation == "resume":
                if not account_id:
                    raise ToolError("resume requires an account_id")
                scope = _caller_access_scope(ctx, "manage_account")
                if not (scope & 0x04):
                    raise ToolError("manage_account resume requires admin scope")
                return await client.resume_broker_account(
                    user_id=user_id,
                    account_id=account_id,
                    reason=reason,
                )
            raise ToolError(
                f"unknown operation '{operation}' "
                "(expected register/update_credentials/deregister/resume)"
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(
                _grpc_error_message(
                    e,
                    not_found="broker account not found",
                    deadline_s=client._RPC_TIMEOUT_S,
                    write=True,
                )
            ) from e

    @server.tool()
    async def list_accounts(ctx: Context) -> dict:
        """List the CALLER's own accounts — broker AND offline together (read-only, feature 164).

        Offline accounts (feature 157) appear alongside broker accounts, each distinguishable by its
        broker_type (BROKER_TYPE_ALPACA / BROKER_TYPE_IBKR / BROKER_TYPE_OFFLINE). Ownership is
        resolved server-side from the verified x-user-id. Credentials are not part of an account and
        are never returned. Returns {"accounts": [...]}. Each account reports is_paper (its mode,
        fixed at registration) and broker_unreachable (true while new and edited orders are blocked
        because its broker could not be read; it clears by itself).
        Correlation: each account's `id` is the join key to positions — it matches `account_id` on
            get_positions rows, and is the value get_positions_by_account_id takes as its
            `account_id` argument. Accounts carry no `symbol` or `strategy_id`. See the
            `list_correlation_guide` prompt for the full cross-tool join graph."""
        user_id = _caller_user_id(ctx, "list_accounts")
        try:
            return await client.list_broker_accounts(user_id)
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    # ── xstockstrat-portfolio position tools ───────────────────────────────────────────────
    # Both forward ONLY the caller's x-user-id; portfolio scopes by user_id and returns an empty
    # list for non-owned accounts — no data leakage, and no PERMISSION_DENIED (unlike the
    # watchlist tools).

    @server.tool()
    async def get_positions(ctx: Context, limit: int = 0, page_token: str = "") -> dict:
        """List ALL positions for the calling user across all accounts — broker and offline
        (read-only). User-bound: forwards only the caller's x-user-id; admins
        see only their own positions.
        All non-optional fields are present, including zeros; optional fields
        (e.g. `mark_as_of`) are omitted when unset.
        limit: max positions per page; 0 = server default (100, max 500).
        page_token: opaque token from a prior call's next_page_token; "" starts at first page.
        Returns {"positions": [...], "next_page_token": <str>}. Each position uses snake_case
            proto field names. An empty next_page_token means no more pages.
        Correlation: a position's `account_id` joins to list_accounts[].id (which account holds it);
            its `symbol` joins to list_opportunities[].symbol (what the Decide-queue recommends for
            the same ticker). A position carries NO `strategy_id` — you cannot link a holding to the
            strategy that recommended it directly (only inferred via `symbol` → list_opportunities).
            See the `list_correlation_guide` prompt."""
        user_id = _caller_user_id(ctx, "get_positions")
        try:
            return await client.list_positions(user_id, limit=limit, page_token=page_token)
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e

    @server.tool()
    async def get_positions_by_account_id(
        ctx: Context, account_id: str, limit: int = 0, page_token: str = ""
    ) -> dict:
        """List positions for a SINGLE ACCOUNT owned by the calling user (read-only).
        User-bound: forwards only the caller's x-user-id. If the caller does
        not own the account, the backend returns an empty list (no data leakage).
        All non-optional fields are present, including zeros; optional fields
        (e.g. `mark_as_of`) are omitted when unset.
        account_id: the account to query (required, non-empty).
        limit: max positions per page; 0 = server default (100, max 500).
        page_token: opaque token from a prior call's next_page_token; "" starts at first page.
        Returns {"positions": [...], "next_page_token": <str>}. Same shape as get_positions.
        Correlation: pass a list_accounts[].id here as `account_id`. Each returned position's
            `symbol` joins to list_opportunities[].symbol; positions carry NO `strategy_id`. See the
            `list_correlation_guide` prompt."""
        if not account_id:
            raise ToolError("account_id is required")
        user_id = _caller_user_id(ctx, "get_positions_by_account_id")
        try:
            return await client.list_positions(
                user_id,
                account_id=account_id,
                limit=limit,
                page_token=page_token,
            )
        except grpc.aio.AioRpcError as e:
            raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e


def register_prompts(server: MCPServer) -> None:
    """Register the MCP prompts surface (feature 197).

    Kept separate from register_tools so the prompts surface never picks up the tools/call
    CallerPropagationMiddleware — prompts carry no per-request caller identity. prompts/list and
    prompts/get are served by the same OAuth-gated session manager as tools/call (app/main.py).
    """
    body = _LIST_CORRELATION_PROMPT_PATH.read_text(encoding="utf-8")

    @server.prompt(
        name=_LIST_CORRELATION_PROMPT_NAME,
        title="Correlate list responses",
        description=(
            "How to join list_accounts, get_positions, get_positions_by_account_id, "
            "list_opportunities, and list_strategies on account_id / strategy_id / symbol "
            "(and which joins do NOT exist)."
        ),
    )
    def list_correlation_guide() -> str:
        return body


async def _get_source(source_slug: str) -> dict:
    """Fetch a single signal source by slug from the ingest registry.
    Raises ToolError if slug is not found or source is inactive."""
    try:
        sources = await client.list_signal_sources(include_inactive=False)
    except grpc.aio.AioRpcError as e:
        raise ToolError(_grpc_error_message(e, deadline_s=client._RPC_TIMEOUT_S)) from e
    for src in sources:
        if src["slug"] == source_slug:
            return src
    raise ToolError(f"Unknown or inactive source slug: '{source_slug}'")


def _extract_from_bytes(data: bytes, password: str | None = None) -> str:
    """Extract text from bytes. Attempts PDF parsing first; falls back to UTF-8 decode."""
    try:
        import fitz  # PyMuPDF  # noqa: PLC0415

        doc = fitz.open(stream=data, filetype="pdf")
        if doc.is_encrypted and password:
            if not doc.authenticate(password):
                raise ValueError("Failed to decrypt PDF: incorrect password")
        elif doc.is_encrypted:
            raise ValueError("PDF is password-protected but no credentials are configured")
        return "\n".join(page.get_text() for page in doc)
    except Exception as pdf_err:
        log.debug("PDF parsing failed (%s), falling back to UTF-8 decode", pdf_err)
        try:
            return data.decode("utf-8", errors="replace")
        except Exception as e:
            raise ToolError("Cannot extract text from attachment") from e


def _same_origin(a: str, b: str) -> bool:
    """Same-origin for credential-strip purposes, mirroring httpx (`_client.py:552-569`).

    Same host + scheme + effective port, OR an HTTP→HTTPS upgrade on the same host (httpx keeps
    credentials across that upgrade). Anything else is cross-origin: drop Authorization/Cookie.
    """
    pa, pb = urlparse(a), urlparse(b)
    if pa.hostname != pb.hostname:
        return False

    def _port(p: object) -> int:
        return p.port or (443 if p.scheme == "https" else 80)  # type: ignore[attr-defined]

    if pa.scheme == pb.scheme and _port(pa) == _port(pb):
        return True
    return pa.scheme == "http" and pb.scheme == "https"


# Outer bound keeping list_opportunities inside the MCP client's 60 s budget; looked up at call
# time so tests can monkeypatch it.
_POLICY_READ_TIMEOUT_S = 3.0

# auth 10 s + _get_source 10 s + this budget must stay <= 57 s (the MCP client's 60 s timeout less
# headroom); the [5,35] ceiling lives only in the config SetConfig registry.
_EXTRACT_CALL_BUDGET_DEFAULT_S = 35.0


async def _extract_call_budget_s() -> float:
    """Whole-call fetch budget for the extract tools; non-finite or <= 0 falls back to 35 s."""
    budget = await _agent_policy(
        "extract.call_budget_seconds", _EXTRACT_CALL_BUDGET_DEFAULT_S, float
    )
    if not math.isfinite(budget) or budget <= 0:
        return _EXTRACT_CALL_BUDGET_DEFAULT_S
    return budget


async def _agent_policy(key: str, default: float, cast: type) -> float:
    """Read one `agent.*` policy scalar from the agent config snapshot (F-07), falling back to
    `default` on a read failure or an absent/unparseable value. No key/value is logged (FR-6)."""
    try:
        raw = read_config_value("agent", key)
    except Exception:
        log.warning("agent policy read failed; using safe default")
        tool_metrics.record_degraded("policy_default")
        return default
    if raw is None:
        return default
    try:
        return cast(raw)
    except (TypeError, ValueError):
        return default


async def _fetch_url(
    url: str, password: str | None = None, headers: dict[str, str] | None = None
) -> str:
    """Fetch URL content through the SSRF-hardened egress path (feature 207).

    Deny-by-range IP validation + DNS-rebind pin (via `egress.build_pinned_client`), an http/https
    scheme gate (pre-request and per redirect hop), a manual bounded redirect loop that strips
    cross-origin credentials, and a streamed byte cap. Limits are config-sourced (agent.extract.*).
    For authenticated sources, `password` becomes a Bearer token; Authorization from password wins.
    Returns raw text. On any egress refusal, raises a generic error with no internal target detail.
    """
    max_redirects = int(await _agent_policy("extract.max_redirects", 5, int))
    max_bytes = int(await _agent_policy("extract.max_bytes", 5_000_000, int))
    connect_timeout = await _agent_policy("extract.connect_timeout_seconds", 10.0, float)
    read_timeout = await _agent_policy("extract.read_timeout_seconds", 30.0, float)

    headers = {str(k): str(v) for k, v in (headers or {}).items()}
    if password:
        headers["Authorization"] = f"Bearer {password}"

    try:
        egress.assert_allowed_scheme(urlparse(url).scheme)  # FR-3 pre-request
        http = egress.build_pinned_client(
            connect_timeout=connect_timeout, read_timeout=read_timeout
        )
        async with http:
            current_url = url
            redirects_left = max_redirects
            while True:
                async with http.stream("GET", current_url, headers=headers) as r:
                    if r.status_code // 100 == 3 and "location" in r.headers:
                        if redirects_left <= 0:
                            raise egress.EgressBlocked("too many redirects")
                        redirects_left -= 1
                        next_url = urljoin(current_url, r.headers["location"])
                        egress.assert_allowed_scheme(urlparse(next_url).scheme)  # per-hop FR-3
                        # @AC-5: reject a non-public redirect target before following. A literal-IP
                        # host is checked here; a hostname is validated by the connect pin (Step 3).
                        _next_host = urlparse(next_url).hostname or ""
                        try:
                            ipaddress.ip_address(_next_host)
                        except ValueError:
                            pass
                        else:
                            egress.assert_public_ip(_next_host)
                        # A cross-origin hop drops password-derived credentials (mirrors httpx).
                        if not _same_origin(current_url, next_url):
                            for h in ("Authorization", "Cookie", "cookie", "Host", "host"):
                                headers.pop(h, None)
                        current_url = next_url
                        continue
                    r.raise_for_status()
                    total = 0
                    chunks: list[bytes] = []
                    async for chunk in r.aiter_bytes():
                        total += len(chunk)
                        if total > max_bytes:
                            raise egress.EgressBlocked("response too large")
                        chunks.append(chunk)
                    return b"".join(chunks).decode(r.charset_encoding or "utf-8", errors="replace")
    except egress.EgressBlocked as e:
        # FR-6: static reason code only (never url/host/IP/port), generic caller-facing error.
        log.warning("extract egress blocked (reason=%s)", e.args[0] if e.args else "blocked")
        raise ToolError("content fetch refused by egress policy") from None
