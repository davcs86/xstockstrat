"""
Shared async gRPC client for xstockstrat-agent.
GetConfigValue() makes a one-shot gRPC call to xstockstrat-config to resolve config values.
"""

import contextvars
import json
import logging
import math
import os
import re
from datetime import UTC, datetime
from typing import Any

import grpc
from google.protobuf.json_format import MessageToDict, ParseDict
from google.protobuf.timestamp_pb2 import Timestamp
from mcp.server.mcpserver.exceptions import ToolError

from app import mtls, sso_mode
from app.scopes import _ADMIN

log = logging.getLogger(__name__)


class ClientArgumentError(ToolError, ValueError):
    """An argument refusal raised before any RPC; its text is caller-safe and reaches the caller."""


INGEST_ENDPOINT = os.environ.get("INGEST_ENDPOINT", "xstockstrat-ingest:50055")
NOTIFY_ENDPOINT = os.environ.get("NOTIFY_ENDPOINT", "xstockstrat-notify:50059")
ANALYSIS_ENDPOINT = os.environ.get("ANALYSIS_ENDPOINT", "xstockstrat-analysis:50056")
CONFIG_ENDPOINT = os.environ.get("CONFIG_ENDPOINT", "xstockstrat-config:50060")
INDICATORS_ENDPOINT = os.environ.get("INDICATORS_ENDPOINT", "xstockstrat-indicators:50054")
IDENTITY_ENDPOINT = os.environ.get("IDENTITY_ENDPOINT", "xstockstrat-identity:50058")
PORTFOLIO_ENDPOINT = os.environ.get("PORTFOLIO_ENDPOINT", "xstockstrat-portfolio:50052")
TRADING_ENDPOINT = os.environ.get("TRADING_ENDPOINT", "xstockstrat-trading:50051")
MARKETDATA_ENDPOINT = os.environ.get("MARKETDATA_ENDPOINT", "xstockstrat-marketdata:50053")

# Fixed, not a config key: a config read cannot bound itself. Read at call time so tests can
# monkeypatch it.
_CONFIG_READ_TIMEOUT_S = 3.0
# Fixed nesting invariants under the MCP client's 60 s request timeout (PLAT-13), not config keys.
# Read at call time so tests can monkeypatch them.
_RPC_TIMEOUT_S = 10.0
_LONG_RPC_TIMEOUT_S = 45.0


def rpc_timeout_s() -> float:
    return _RPC_TIMEOUT_S


# Fixed invariant (F-07): ExecuteFormula round-trip margin over the sandbox timeout + startup grace.
_FORMULA_DEADLINE_MARGIN_MS = 2000
# Trailer analysis sets on a successful ScoreStrategy (JSON array of str); the literal is asserted
# in both the agent and analysis suites, so renaming it on one side alone breaks the contract.
_EXCLUDED_TRAILER_KEY = "x-score-excluded-symbols"


# ── Caller propagation context (PR #994) ─────────────────────────────────────
# Edge propagation: set per tool-request by `set_caller`, read by `_metadata()`. Defaults to None
# so calls outside a tool request (pre-token OAuth handshake, stdio) forward nothing.
_Caller = tuple[str, int, str]  # (user_id, access_scope, trace_id)
_CALLER: contextvars.ContextVar[_Caller | None] = contextvars.ContextVar(
    "agent_caller", default=None
)


def set_caller(user_id: str, access_scope: int, trace_id: str) -> contextvars.Token:
    """Bind the current request's caller identity for outbound header propagation.

    Returns the ``contextvars.Token`` to hand to ``reset_caller`` once the request finishes, so the
    binding never leaks onto the next request that reuses this task."""
    return _CALLER.set((user_id, access_scope, trace_id))


def reset_caller(token: contextvars.Token) -> None:
    """Undo a ``set_caller`` binding (call in a ``finally`` after the request handler returns)."""
    _CALLER.reset(token)


def clear_caller() -> None:
    """Clear the caller identity (no verified claims / stdio) so nothing stale is forwarded."""
    _CALLER.set(None)


def _metadata(*extra: tuple[str, str]) -> list[tuple[str, str]]:
    """Propagation metadata for an outbound backend gRPC call.

    Emits the caller trio (`x-user-id` when non-empty, `x-access-scope`, `x-trace-id`) from the
    per-request caller context set by `set_caller`, then any explicit ``extra`` headers whose name
    the context did not already supply — the context is the source of truth, so a redundant extra
    (e.g. a legacy per-call ``x-access-scope``) is de-duplicated rather than sent twice. When no
    caller context is bound (stdio, the pre-token OAuth handshake, or a direct unit-test call), the
    context contributes nothing and only ``extra`` is returned — preserving the pre-PR-#994 behavior
    for those paths.
    """
    caller = _CALLER.get()
    md: list[tuple[str, str]] = []
    seen: set[str] = set()
    if caller is not None:
        user_id, access_scope, trace_id = caller
        if user_id:
            md.append(("x-user-id", user_id))
            seen.add("x-user-id")
        md.append(("x-access-scope", str(access_scope)))
        seen.add("x-access-scope")
        if trace_id:
            md.append(("x-trace-id", trace_id))
            seen.add("x-trace-id")
    for k, v in extra:
        if k not in seen:
            md.append((k, v))
            seen.add(k)
    return md


def _iso_to_timestamp(iso_str: str) -> Timestamp:
    try:
        dt = datetime.fromisoformat(iso_str.replace("Z", "+00:00"))
        if dt.tzinfo is None:
            dt = dt.replace(tzinfo=UTC)
        ts = Timestamp()
        ts.FromDatetime(dt)
    except (ValueError, TypeError, OverflowError, AttributeError):
        raise ClientArgumentError("value is not a valid ISO-8601 timestamp") from None
    return ts


def _ts_to_iso(ts: Timestamp) -> str:
    """RFC3339 UTC string for a protobuf Timestamp (feature 087)."""
    return ts.ToDatetime(tzinfo=UTC).isoformat()


def _scrub_struct_nonfinite(struct) -> None:
    """In-place replace NaN/±Inf `number_value`s in a protobuf Struct with null (feature 087).

    A test_formula dry-run of unvalidated source commonly emits NaN/Inf (div-by-zero, warm-up,
    log≤0); the sandbox does not scrub these, so `MessageToDict` on the output Struct raises
    ValueError (ledger 2026-07-21). Scrubbing the Struct BEFORE projection keeps the dry-run honest
    instead of a 500. Must run on the proto, not the projected dict — MessageToDict is what raises.
    """

    def _scrub_value(v) -> None:
        kind = v.WhichOneof("kind")
        if kind == "number_value" and not math.isfinite(v.number_value):
            v.null_value = 0  # google.protobuf.NullValue.NULL_VALUE
        elif kind == "struct_value":
            _scrub_struct_nonfinite(v.struct_value)
        elif kind == "list_value":
            for item in v.list_value.values:
                _scrub_value(item)

    for v in struct.fields.values():
        _scrub_value(v)


def _build_formula_parameter(d: dict):
    """Build a FormulaParameter proto from a dict (shared by manage_formula + execute_formula)."""
    from gen.indicators.v1 import indicators_pb2  # noqa: PLC0415

    param_type_map = {
        "int": indicators_pb2.PARAMETER_TYPE_INT,
        "float": indicators_pb2.PARAMETER_TYPE_FLOAT,
        "bool": indicators_pb2.PARAMETER_TYPE_BOOL,
        "string": indicators_pb2.PARAMETER_TYPE_STRING,
    }
    p = indicators_pb2.FormulaParameter(
        name=d.get("name", ""),
        type=param_type_map.get(
            str(d.get("type", "")).lower(),
            indicators_pb2.PARAMETER_TYPE_UNSPECIFIED,
        ),
        description=d.get("description", ""),
        required=bool(d.get("required", False)),
    )
    default = d.get("default")
    if isinstance(default, bool):
        p.default_value.bool_value = default
    elif isinstance(default, (int, float)):
        p.default_value.number_value = default
    elif isinstance(default, str):
        p.default_value.string_value = default
    if d.get("min") is not None:
        p.min = float(d["min"])
    if d.get("max") is not None:
        p.max = float(d["max"])
    return p


_SEVERITY_MAP: dict[str, int] = {
    "info": 1,  # ALERT_SEVERITY_INFO
    "warning": 2,  # ALERT_SEVERITY_WARNING
    "error": 3,  # ALERT_SEVERITY_ERROR
    "critical": 4,  # ALERT_SEVERITY_CRITICAL
}


async def list_signal_sources(include_inactive: bool = False) -> list[dict[str, Any]]:
    """List signal sources via gRPC ListSignalSources."""
    from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(INGEST_ENDPOINT, "xstockstrat-ingest") as channel:
        stub = ingest_pb2_grpc.IngestServiceStub(channel)
        resp = await stub.ListSignalSources(
            ingest_pb2.ListSignalSourcesRequest(include_inactive=include_inactive),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return [
        {
            "slug": src.slug,
            "display_name": src.display_name,
            "source_type": src.source_type,
            "config_json": MessageToDict(src.config_json),
            "has_credentials": src.has_credentials,
            "active": src.active,
            "health": _SOURCE_HEALTH_NAME(src.health),
            "last_seen_at": (
                _ts_to_iso(src.last_seen_at) if src.HasField("last_seen_at") else None
            ),
            "last_error": src.last_error,
            # int64 → a JSON number here (manual projection), not the int64-as-string contract.
            "signals_fed": src.signals_fed,
            # reliability weight — ranking multiplier in [0, 1].
            "reliability_weight": src.reliability_weight,
            "user_id": src.user_id,
            "origin": _origin_to_dict(src),
            "extraction_instructions": src.extraction_instructions,
        }
        for src in resp.sources
    ]


def _SOURCE_HEALTH_NAME(value: int) -> str:
    """SourceHealthStatus enum value → its name (feature 087). Imported lazily per AGENT-2."""
    from gen.ingest.v1 import ingest_pb2  # noqa: PLC0415

    return ingest_pb2.SourceHealthStatus.Name(value)


async def ingest_signal(
    source: str,
    symbol: str,
    direction: str,
    valid_from: str,
    conviction: float | None = None,
    valid_until: str | None = None,
    headline: str | None = None,
    raw_url: str | None = None,
    tags: list[str] | None = None,
) -> dict[str, Any]:
    """Ingest a trading signal via gRPC IngestSignal."""
    from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # noqa: PLC0415

    signal = ingest_pb2.ExternalSignal(
        source=source,
        symbol=symbol,
        direction=direction,
        valid_from=_iso_to_timestamp(valid_from),
    )
    if conviction is not None:
        signal.conviction = conviction
        signal.conviction_provided = True
    if valid_until is not None:
        signal.valid_until.CopyFrom(_iso_to_timestamp(valid_until))
    if headline is not None:
        signal.headline = headline
    if raw_url is not None:
        signal.raw_url = raw_url
    if tags is not None:
        signal.tags.extend(tags)

    async with mtls.secure_channel(INGEST_ENDPOINT, "xstockstrat-ingest") as channel:
        stub = ingest_pb2_grpc.IngestServiceStub(channel)
        resp = await stub.IngestSignal(
            ingest_pb2.IngestSignalRequest(signal=signal),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"signal_id": resp.signal_id, "deduplicated": resp.deduplicated}


async def emit_alert(
    severity: str,
    category: str,
    title: str,
    body: str,
    source_service: str = "xstockstrat-agent",
    target_user_id: str = "",
    context: dict[str, Any] | None = None,
    tags: list[str] | None = None,
    correlation_id: str = "",
) -> dict[str, Any]:
    """Emit an alert via gRPC EmitAlert."""
    from gen.notify.v1 import notify_pb2, notify_pb2_grpc  # noqa: PLC0415
    from google.protobuf.struct_pb2 import Struct  # noqa: PLC0415

    severity_val = _SEVERITY_MAP.get(severity.lower(), 1)

    req = notify_pb2.EmitAlertRequest(
        severity=severity_val,
        category=category,
        title=title,
        body=body,
        source_service=source_service,
        target_user_id=target_user_id,
        correlation_id=correlation_id,
    )
    if context:
        req.context.CopyFrom(ParseDict(context, Struct()))
    if tags:
        req.tags.extend(tags)

    async with mtls.secure_channel(NOTIFY_ENDPOINT, "xstockstrat-notify") as channel:
        stub = notify_pb2_grpc.NotifyServiceStub(channel)
        resp = await stub.EmitAlert(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return {"alert_id": resp.alert_id}


async def ensure_signal_watchlist(user_id: str) -> str:
    """Find-or-create the caller's system-managed signals watchlist (feature 127).

    Ownership is resolved server-side from the forwarded ``x-user-id`` header; the request
    carries no body. Returns the watchlist id.
    """
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.EnsureSignalWatchlist(
            portfolio_pb2.EnsureSignalWatchlistRequest(),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return resp.watchlist.watchlist_id


async def add_watchlist_symbol(
    user_id: str,
    watchlist_id: str,
    symbol: str,
    signal_id: int | None = None,
    valid_until: str | None = None,
) -> list[dict[str, str]]:
    """Add ``symbol`` to ``watchlist_id`` as a SIGNAL-sourced, unbound binding (feature 127).

    Sends ``signal_provenance`` only for a dated signal (feature 281); an open-ended, empty or
    unparseable ``valid_until`` sends none, so portfolio leaves the entry untracked (never pruned).
    Returns the refused symbols as ``[{"symbol", "reason"}]`` (feature 282); empty when added.
    """
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    binding = portfolio_pb2.WatchlistBinding(
        symbol=symbol,
        strategy_id="",
        source=portfolio_pb2.WATCHLIST_ENTRY_SOURCE_SIGNAL,
    )
    provenance = None
    if signal_id and valid_until:
        try:
            until_ts = _iso_to_timestamp(valid_until)
        except ValueError:
            until_ts = None
        if until_ts is not None and until_ts.seconds > 0:
            provenance = portfolio_pb2.WatchlistSignalProvenance(
                signal_id=signal_id, valid_until=until_ts
            )
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.AddWatchlistSymbols(
            portfolio_pb2.AddWatchlistSymbolsRequest(
                watchlist_id=watchlist_id, bindings=[binding], signal_provenance=provenance
            ),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return _refused_to_list(resp)


# ── Watchlist management (feature 148) ───────────────────────────────────────
# Ownership is always taken server-side from the `x-user-id` header — never a request-body user_id.
# These curation tools stamp new entries MANUAL (vs the ingest_signal watchlist path's SIGNAL).


_DELISTED_DATE_RE = re.compile(r"\d{4}-\d{2}-\d{2}")


def _watchlist_to_dict(wl) -> dict[str, Any]:
    """Project a Watchlist proto to a snake_case dict (bindings + deprecated flat symbols kept).

    Each binding carries ``delisted`` (bool); a flagged one adds ``delisted_reason`` (enum NAME) and
    ``first_unservable_date`` (kept only when ``YYYY-MM-DD``).
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    out = MessageToDict(wl, preserving_proto_field_name=True)
    for entry, binding in zip(out.get("bindings", []), wl.bindings, strict=True):
        flagged = binding.HasField("delisted")
        entry["delisted"] = flagged
        if not flagged:
            continue
        entry["delisted_reason"] = common_pb2.UnservableReason.Name(binding.delisted.reason)
        # The date is an NYSE session date string: never parsed through a time zone.
        if _DELISTED_DATE_RE.fullmatch(binding.delisted.first_unservable_date):
            entry["first_unservable_date"] = binding.delisted.first_unservable_date
    return out


def _refused_to_list(resp) -> list[dict[str, str]]:
    """Project a response's ``refused_symbols`` to ``[{"symbol", "reason": <enum NAME>}]``."""
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    return [
        {"symbol": r.symbol, "reason": common_pb2.UnservableReason.Name(r.reason)}
        for r in resp.refused_symbols
    ]


def _watchlist_bindings_pb(symbols: list[str] | None, bindings: list[dict] | None, source):
    """Build WatchlistBinding protos from tool inputs, stamping every entry with ``source``.

    Both inputs are merged into one binding list (unlike the backend's either/or
    `requestBindings`, which drops `symbols` when `bindings` is present): a caller may mix bound
    `{symbol, strategy_id}` entries with bare unbound symbols in one call. No `strategy_id` means
    the entry is unbound.
    """
    from gen.portfolio.v1 import portfolio_pb2  # noqa: PLC0415

    out = []
    for b in bindings or []:
        out.append(
            portfolio_pb2.WatchlistBinding(
                symbol=b.get("symbol", ""),
                strategy_id=b.get("strategy_id", "") or "",
                source=source,
            )
        )
    for s in symbols or []:
        out.append(portfolio_pb2.WatchlistBinding(symbol=s, source=source))
    return out


async def list_watchlists(user_id: str, limit: int = 0, page_token: str = "") -> dict[str, Any]:
    """List the caller's own watchlists via gRPC ListWatchlists (paginated)."""
    from gen.common.v1 import common_pb2  # noqa: PLC0415
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    req = portfolio_pb2.ListWatchlistsRequest(
        page=common_pb2.PageRequest(page_size=limit, page_token=page_token)
    )
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.ListWatchlists(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_RPC_TIMEOUT_S
        )
    return {
        "watchlists": [_watchlist_to_dict(w) for w in resp.watchlists],
        "next_page_token": resp.page.next_page_token,
    }


async def get_watchlist(user_id: str, watchlist_id: str) -> dict[str, Any]:
    """Fetch one of the caller's watchlists (incl. bindings) via gRPC GetWatchlist."""
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.GetWatchlist(
            portfolio_pb2.GetWatchlistRequest(watchlist_id=watchlist_id),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"watchlist": _watchlist_to_dict(resp.watchlist)}


async def create_watchlist(
    user_id: str,
    name: str,
    description: str = "",
    symbols: list[str] | None = None,
    bindings: list[dict] | None = None,
    default_strategy_id: str = "",
) -> dict[str, Any]:
    """Create a new watchlist for the caller via gRPC CreateWatchlist.

    ``default_strategy_id`` (feature 170) is the watchlist-level default applied to initial
    bare/MANUAL symbols at add time; "" = none.
    """
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    req = portfolio_pb2.CreateWatchlistRequest(
        name=name,
        description=description,
        default_strategy_id=default_strategy_id,
        bindings=_watchlist_bindings_pb(
            symbols, bindings, portfolio_pb2.WATCHLIST_ENTRY_SOURCE_MANUAL
        ),
    )
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.CreateWatchlist(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_RPC_TIMEOUT_S
        )
    return {"watchlist": _watchlist_to_dict(resp.watchlist), "refused": _refused_to_list(resp)}


async def update_watchlist(
    user_id: str,
    watchlist_id: str,
    name: str | None = None,
    description: str | None = None,
    symbols: list[str] | None = None,
    bindings: list[dict] | None = None,
    default_strategy_id: str | None = None,
) -> dict[str, Any]:
    """Update a watchlist.

    Two contracts, selected by whether ``default_strategy_id`` is supplied (feature 170):

    * ``default_strategy_id`` is None → the legacy READ-MODIFY-WRITE merge over the replace-only
      UpdateWatchlist RPC. The backend replace-all path DELETEs every symbol row then re-inserts the
      request's bindings and requires a non-empty name, so this fetches the current watchlist first
      and preserves each field the caller did not supply (omitted name/description keep the stored
      value; omitting both ``symbols`` and ``bindings`` preserves the existing bindings verbatim).
      Supplying either does an explicit full replace with MANUAL-sourced entries. NOT atomic —
      acceptable for single-user agent curation.
    * ``default_strategy_id`` is not None → a PARTIAL (field-mask) write of the scalar fields only
      (``default_strategy_id`` plus ``name``/``description`` when supplied). Bindings are left
      untouched and no GetWatchlist round-trip is needed. The backend rejects a default without a
      mask, so this is the only path that sets it. Supplying ``symbols``/``bindings`` here is
      rejected — do the binding replace in a separate call (or use manage_watchlist_symbols).
    """
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415
    from google.protobuf import field_mask_pb2  # noqa: PLC0415

    meta = _metadata(("x-user-id", user_id))

    if default_strategy_id is not None:
        if symbols is not None or bindings is not None:
            raise ClientArgumentError(
                "update with default_strategy_id is a scalar field-mask write and cannot also "
                "replace symbols/bindings — do the binding change in a separate call"
            )
        paths = ["default_strategy_id"]
        if name is not None:
            paths.append("name")
        if description is not None:
            paths.append("description")
        req = portfolio_pb2.UpdateWatchlistRequest(
            watchlist_id=watchlist_id,
            name=name or "",
            description=description or "",
            default_strategy_id=default_strategy_id,
            update_mask=field_mask_pb2.FieldMask(paths=paths),
        )
        async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
            stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
            resp = await stub.UpdateWatchlist(req, metadata=meta, timeout=_RPC_TIMEOUT_S)
        return {"watchlist": _watchlist_to_dict(resp.watchlist)}

    replace = None
    if symbols is not None or bindings is not None:
        replace = _watchlist_bindings_pb(
            symbols, bindings, portfolio_pb2.WATCHLIST_ENTRY_SOURCE_MANUAL
        )
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        current = await stub.GetWatchlist(
            portfolio_pb2.GetWatchlistRequest(watchlist_id=watchlist_id),
            metadata=meta,
            timeout=_RPC_TIMEOUT_S,
        )
        wl = current.watchlist
        req = portfolio_pb2.UpdateWatchlistRequest(
            watchlist_id=watchlist_id,
            name=name if name is not None else wl.name,
            description=description if description is not None else wl.description,
            bindings=replace if replace is not None else list(wl.bindings),
        )
        resp = await stub.UpdateWatchlist(req, metadata=meta, timeout=_RPC_TIMEOUT_S)
    return {"watchlist": _watchlist_to_dict(resp.watchlist), "refused": _refused_to_list(resp)}


async def delete_watchlist(user_id: str, watchlist_id: str) -> dict[str, Any]:
    """Delete a watchlist via gRPC DeleteWatchlist (system-managed lists are refused server-side).

    Returns ``{"deleted": True, "watchlist_id": …}`` on success.
    """
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        await stub.DeleteWatchlist(
            portfolio_pb2.DeleteWatchlistRequest(watchlist_id=watchlist_id),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"deleted": True, "watchlist_id": watchlist_id}


async def add_watchlist_symbols(
    user_id: str,
    watchlist_id: str,
    symbols: list[str] | None = None,
    bindings: list[dict] | None = None,
) -> dict[str, Any]:
    """Add MANUAL-sourced symbols/bindings to a watchlist via gRPC AddWatchlistSymbols."""
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    req = portfolio_pb2.AddWatchlistSymbolsRequest(
        watchlist_id=watchlist_id,
        bindings=_watchlist_bindings_pb(
            symbols, bindings, portfolio_pb2.WATCHLIST_ENTRY_SOURCE_MANUAL
        ),
    )
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.AddWatchlistSymbols(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_RPC_TIMEOUT_S
        )
    return {"watchlist": _watchlist_to_dict(resp.watchlist), "refused": _refused_to_list(resp)}


async def remove_watchlist_symbols(
    user_id: str, watchlist_id: str, symbols: list[str]
) -> dict[str, Any]:
    """Remove symbols from a watchlist via gRPC RemoveWatchlistSymbols."""
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    req = portfolio_pb2.RemoveWatchlistSymbolsRequest(watchlist_id=watchlist_id, symbols=symbols)
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.RemoveWatchlistSymbols(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_RPC_TIMEOUT_S
        )
    return {"watchlist": _watchlist_to_dict(resp.watchlist)}


async def update_watchlist_bindings(
    user_id: str, watchlist_id: str, symbols: list[str], strategy_id: str = ""
) -> dict[str, Any]:
    """Atomically assign one ``strategy_id`` across ``symbols`` via gRPC UpdateWatchlistBindings
    (feature 170). All-or-nothing — a symbol not on the list is rejected NOT_FOUND with no partial
    write; ``strategy_id=""`` unbinds the whole set. Then re-reads the list so the tool returns the
    full updated watchlist (as get_watchlist), matching the add/remove tools' return shape.
    """
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    meta = _metadata(("x-user-id", user_id))
    req = portfolio_pb2.UpdateWatchlistBindingsRequest(
        watchlist_id=watchlist_id, symbols=symbols, strategy_id=strategy_id
    )
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        await stub.UpdateWatchlistBindings(req, metadata=meta, timeout=_RPC_TIMEOUT_S)
        current = await stub.GetWatchlist(
            portfolio_pb2.GetWatchlistRequest(watchlist_id=watchlist_id),
            metadata=meta,
            timeout=_RPC_TIMEOUT_S,
        )
    return {"watchlist": _watchlist_to_dict(current.watchlist)}


async def run_backtest(
    user_id: str,
    strategy_id: str,
    symbols: list[str],
    initial_capital: float = 100000.0,
    start: str | None = None,
    end: str | None = None,
    sizing_mode: str | None = None,
    fill_model: str | None = None,
) -> dict[str, Any]:
    """Trigger a backtest via gRPC RunBacktest.

    ``start``/``end`` are ISO date/datetime strings bounding the **evaluation window**
    (feature 071). Both omitted reproduces the pre-071 rolling default: the servicer treats
    an unset bound (``seconds == 0``) as open and defaults ``end`` → now, ``start`` →
    ``end − analysis.backtest.max_range_days``. Supplying both makes a run reproducible
    across calendar days (FR-4) and equal to the UI's result for the same window (FR-6) —
    the UI sends the identical `range` field. Warm-up bars are fetched from *before*
    ``start`` by the server, so the requested window is evaluated fully warm and no trade
    opens before ``start``.

    ``sizing_mode`` (feature 150) opts into the capital-allocation model: ``"portfolio"`` →
    a real shared-capital portfolio (concurrent positions, one order-independent equity curve);
    ``"legacy"``/``None`` leaves the field unset so the server defaults to the legacy serial
    per-symbol compounding (the sequential-parlay footgun the strat-lab skill warns about).

    ``fill_model`` (feature 151) selects the fill timing: ``"next_bar_open"`` → a bias-free fill of
    a bar-i signal at bar (i+1)'s open; ``"same_bar_close"``/``"legacy"``/``None`` leaves the field
    unset so the server defaults to the legacy same-bar-close (optimistically biased) fill.
    """
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    start_ts = _iso_to_timestamp(start) if start else None
    end_ts = _iso_to_timestamp(end) if end else None
    if (
        start_ts is not None
        and end_ts is not None
        and (start_ts.seconds, start_ts.nanos) > (end_ts.seconds, end_ts.nanos)
    ):
        raise ClientArgumentError("start must not be after end")

    req = analysis_pb2.RunBacktestRequest(
        strategy_id=strategy_id,
        # strategy_id_ref == strategy_id runs the REGISTERED definition (earns fingerprinted grade
        # evidence); an unregistered id returns NOT_FOUND, never a legacy ad-hoc SMA run.
        strategy_id_ref=strategy_id,
        symbols=list(symbols),
        initial_capital=initial_capital,
    )
    if start_ts is not None or end_ts is not None:
        tr = common_pb2.TimeRange()
        if start_ts is not None:
            tr.start.CopyFrom(start_ts)
        if end_ts is not None:
            tr.end.CopyFrom(end_ts)
        # One-sided ranges are safe: the servicer defaults each unset bound independently.
        req.range.CopyFrom(tr)

    # Leave unset for legacy/None — the server treats unset == legacy.
    if sizing_mode is not None and sizing_mode.lower() == "portfolio":
        req.sizing_mode = analysis_pb2.SIZING_MODE_PORTFOLIO
    elif sizing_mode is not None and sizing_mode.lower() == "legacy":
        req.sizing_mode = analysis_pb2.SIZING_MODE_LEGACY

    # Leave unset for legacy/None — the server defaults unset to legacy same-bar-close.
    if fill_model is not None and fill_model.lower() == "next_bar_open":
        req.fill_model = analysis_pb2.FILL_MODEL_NEXT_BAR_OPEN
    elif fill_model is not None and fill_model.lower() in ("same_bar_close", "legacy"):
        req.fill_model = analysis_pb2.FILL_MODEL_SAME_BAR_CLOSE

    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.RunBacktest(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_LONG_RPC_TIMEOUT_S
        )
    # preserving_proto_field_name keeps snake_case keys; always_print_fields_with_no_presence keeps
    # zero-valued metrics (total_return=0 — the "0 trades / 0% return" case) present, not omitted.
    return MessageToDict(
        resp,
        preserving_proto_field_name=True,
        always_print_fields_with_no_presence=True,
    )


def _build_sector_overrides(overrides: list[dict[str, Any]]):
    """Map tool-shaped overrides ({component_ref, param_name, default_value, by_sector:
    {"FINANCIALS": 12.0}}) onto SectorParamOverride messages (feature 217). Sector keys accept the
    bare name ("FINANCIALS") or the enum name ("SECTOR_FINANCIALS"), case-insensitive."""
    from gen.analysis.v1 import analysis_pb2  # noqa: PLC0415
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    out = []
    for ov in overrides:
        msg = analysis_pb2.SectorParamOverride(
            component_ref=ov.get("component_ref", ""),
            param_name=ov.get("param_name", ""),
            default_value=float(ov["default_value"]),
        )
        for name, value in (ov.get("by_sector") or {}).items():
            key = str(name).strip().upper()
            if not key.startswith("SECTOR_"):
                key = "SECTOR_" + key
            if key not in common_pb2.Sector.keys() or key == "SECTOR_UNSPECIFIED":
                valid = [k.removeprefix("SECTOR_") for k in common_pb2.Sector.keys()][1:]
                raise ClientArgumentError(f"unknown sector '{name}'. Valid: {valid}")
            msg.by_sector.add(sector=common_pb2.Sector.Value(key), value=float(value))
        out.append(msg)
    return out


def _build_component(c: dict[str, Any]):
    """Map a component dict → StrategyComponent (feature 090: shared by manage_strategy and the
    screen_symbols technical-criterion component). Raises ValueError on an unknown kind."""
    from gen.analysis.v1 import analysis_pb2  # noqa: PLC0415

    kind_map = {
        "builtin": analysis_pb2.COMPONENT_KIND_BUILTIN_INDICATOR,
        "formula": analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA,
        "fundamental": analysis_pb2.COMPONENT_KIND_FUNDAMENTAL,
    }
    kind = c.get("kind", "builtin")
    if kind not in kind_map:
        raise ClientArgumentError(
            f"unknown component kind '{kind}' (expected builtin/formula/fundamental)"
        )
    return analysis_pb2.StrategyComponent(
        ref_name=c.get("ref_name", ""),
        kind=kind_map[kind],
        indicator=c.get("indicator", ""),
        formula_id=c.get("formula_id", ""),
        params={k: float(v) for k, v in (c.get("params") or {}).items()},
        # Optional benchmark symbol; empty = evaluated symbol. Normalized (uppercase/trim)
        # server-side.
        source_symbol=c.get("source_symbol", ""),
        # Point-in-time fundamental metric name (feature 198); only meaningful when
        # kind == "fundamental". Validated against the analysis allow-list server-side.
        fundamental_metric=c.get("fundamental_metric", ""),
    )


async def screen_symbols(
    symbols: list[str],
    criteria: list[dict[str, Any]] | None = None,
    signal_sources: list[str] | None = None,
    signal_weight: float = 0.0,
    technical_weight: float = 1.0,
    min_conviction: float = 0.0,
    rank_limit: int = 0,
) -> dict[str, Any]:
    """Scan an explicit symbol universe via gRPC ScreenSymbols (feature 061, read-only).

    ``criteria`` is a list of plain dicts (JSON-shaped) mapped into ``ScreenCriterion`` protos;
    ``kind`` / ``op`` accept either the enum name (e.g. ``"SCREEN_KIND_FUNDAMENTAL"``,
    ``"COMPARATOR_GTE"``) or a numeric value. For technical kinds
    (``SCREEN_KIND_TECHNICAL_*``) supply a ``component`` dict (same shape as a strategy
    component: ``ref_name`` / ``kind`` / ``indicator`` / ``formula_id`` / ``params``) — it is
    mapped via ``_build_component`` and is required by the analysis side to score the criterion
    (feature 090). Defaults of ``0`` / ``0.0`` let the analysis side apply its own config-driven
    defaults (e.g. ``analysis.screener.default_rank_limit``).
    Read-only: carries no admin ``x-access-scope``.
    """
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    req_criteria = [
        analysis_pb2.ScreenCriterion(
            ref_name=c.get("ref_name", ""),
            kind=(
                analysis_pb2.ScreenKind.Value(c["kind"])
                if isinstance(c.get("kind"), str)
                else c.get("kind", 0)
            ),
            metric_name=c.get("metric_name", ""),
            op=(
                analysis_pb2.Comparator.Value(c["op"])
                if isinstance(c.get("op"), str)
                else c.get("op", 0)
            ),
            threshold=c.get("threshold", 0.0),
            threshold_high=c.get("threshold_high", 0.0),
            weight=c.get("weight", 0.0),
            hard_filter=c.get("hard_filter", False),
            component=(_build_component(c["component"]) if c.get("component") else None),
        )
        for c in (criteria or [])
    ]
    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.ScreenSymbols(
            analysis_pb2.ScreenSymbolsRequest(
                symbols=list(symbols),
                criteria=req_criteria,
                signal_sources=list(signal_sources or []),
                signal_weight=signal_weight,
                technical_weight=technical_weight,
                min_conviction=min_conviction,
                rank_limit=rank_limit,
            ),
            metadata=_metadata(),
            timeout=_LONG_RPC_TIMEOUT_S,
        )
    return {
        "results": [
            {
                "symbol": r.symbol,
                "score": r.score,
                "criterion_scores": dict(r.criterion_scores),
                "passed": r.passed,
                "score_unavailable": r.score_unavailable,
                "status": analysis_pb2.ScreenResultStatus.Name(r.status),
            }
            for r in resp.results
        ],
        "coverage_gaps": [
            {
                "symbol": g.symbol,
                "timeframe": common_pb2.Timeframe.Name(g.timeframe),
                # int64 fields serialize as JSON strings (matches run_backtest bars contract).
                "bars_have": str(g.bars_have),
                "bars_need": str(g.bars_need),
            }
            for g in resp.coverage_gaps
        ],
    }


def _opportunity_to_dict(o, analysis_pb2) -> dict[str, Any]:
    """Project one analysis ``Opportunity`` to a JSON dict for the agent (feature 095).

    The live-market enrichment uses **omit-not-fabricate**: an unavailable ``live_price`` /
    ``change_pct`` / ``target_price`` / ``stop_price`` is omitted entirely (never a fabricated
    ``0``); deprecated proto fields (``sparkline``, 17) are not projected; an unattributed row
    carries no ``conditions``. R:R / suggested size are UI-only (no wire field) and are not
    projected."""
    d: dict[str, Any] = {
        "symbol": o.symbol,
        "action": analysis_pb2.OpportunityActionTag.Name(o.action),
        "conviction": o.conviction,
        "passing_conditions": o.passing_conditions,
        "total_conditions": o.total_conditions,
        "thesis": o.thesis,
        "strategy_id": o.strategy_id,
        "source": o.source,
        "opportunity_key": o.opportunity_key,
        "provenance": list(o.provenance),
        "muted": o.muted,
        # feature 185 — a terminal data-unavailable row (bars/indicator fetch failure), distinct
        # from an evaluated 0/N; the agent (a one-shot, non-polling consumer) must surface it.
        "data_unavailable": o.data_unavailable,
        # feature 215 — the non-actionable fundamentals skip row, distinct from data_unavailable.
        "fundamentals_unavailable": o.fundamentals_unavailable,
        "fundamentals_gap": analysis_pb2.FundamentalsGap.Name(o.fundamentals_gap),
        "formula_unreadable": o.formula_unreadable,
        # feature 385 — the row's as-of session (YYYY-MM-DD); empty until 381 serves it.
        "session_date": o.session_date,
    }
    if o.HasField("live_price"):
        d["live_price"] = o.live_price
    if o.HasField("change_pct"):
        d["change_pct"] = o.change_pct
    if o.HasField("target_price"):
        d["target_price"] = o.target_price
    if o.HasField("stop_price"):
        d["stop_price"] = o.stop_price
    if o.conditions:
        d["conditions"] = [
            {
                "ref_name": c.ref_name,
                "lhs_value": c.lhs_value,
                "threshold": c.threshold,
                "fn": c.fn,
                "state": analysis_pb2.ConditionState.Name(c.state),
                "distance_to_threshold": c.distance_to_threshold,
            }
            for c in o.conditions
        ]
    # feature 185 (FR-6) — back-fill the two fields the projection historically drifted (so the new
    # descriptor-parity test passes with no silent allow-list), both omit-not-fabricate: an unset
    # signal_confidence (no active signal) / valid_until is omitted, never a fabricated 0/epoch.
    if o.HasField("signal_confidence"):
        d["signal_confidence"] = o.signal_confidence
    if o.HasField("valid_until"):
        d["valid_until"] = o.valid_until.ToDatetime(tzinfo=UTC).isoformat()
    # feature 199 — composite_score: shrunk 0–1 ranking ordinal; omit-not-fabricate (unset when the
    # row has nothing to fuse / NULL, never a fabricated 0.0). A ranking aid, not a cardinal input.
    if o.HasField("composite_score"):
        d["composite_score"] = o.composite_score
    # feature 200 — symbol_score: bounded symbol-level ranking ordinal; omit-not-fabricate (unset
    # when the symbol has no score-eligible opportunity / NULL). A ranking aid, not a cardinal.
    if o.HasField("symbol_score"):
        d["symbol_score"] = o.symbol_score
    return d


async def list_opportunities(
    user_id: str,
    min_conviction: float = 0.0,
    page_size: int = 50,
    page_token: str = "",
    timeout: float | None = None,
) -> dict[str, Any]:
    """List the caller's ranked Decide-queue opportunities with live-market enrichment (feature 095,
    read-only). Caller-scoped via ``x-user-id`` (no admin ``x-access-scope``) — analysis resolves
    the owner from the header, never a request body id. See ``_opportunity_to_dict`` for the
    projection's omit-not-fabricate contract.

    Feature 187: ``page_size`` / ``page_token`` pass-through for manual MCP caller pagination."""
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.ListOpportunities(
            analysis_pb2.ListOpportunitiesRequest(
                min_conviction=min_conviction,
                page=common_pb2.PageRequest(page_size=page_size, page_token=page_token),
            ),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=timeout,
        )
    # feature 185 (FR-4/FR-6) — carry the response-level pending signals so a cold or persistently
    # failed queue is reported explicitly, never as a silently-empty list to a one-shot consumer.
    return {
        "opportunities": [_opportunity_to_dict(o, analysis_pb2) for o in resp.opportunities],
        "computing": resp.computing,
        "compute_failed": resp.compute_failed,
        "next_page_token": resp.page.next_page_token,
    }


async def manage_strategy(
    user_id: str,
    operation: str,
    definition: dict[str, Any],
    update_mask: list[str] | None = None,
    access_scope: int = 0,
) -> dict[str, Any]:
    """Register/update/deactivate a stored strategy via gRPC ManageStrategy (admin-scoped).

    ``update_mask`` (feature 070) applies to ``update`` only: the listed top-level paths are the
    *only* ones taken from ``definition``; everything else is preserved server-side. A path in the
    mask whose key is absent from ``definition`` is an explicit clear. Omitting the mask entirely
    means full replace — the pre-070 behavior.
    """
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415
    from google.protobuf.struct_pb2 import Struct  # noqa: PLC0415

    op_map = {
        "register": analysis_pb2.STRATEGY_OPERATION_REGISTER,
        "update": analysis_pb2.STRATEGY_OPERATION_UPDATE,
        "deactivate": analysis_pb2.STRATEGY_OPERATION_DEACTIVATE,
        "reactivate": analysis_pb2.STRATEGY_OPERATION_REACTIVATE,
    }
    if operation not in op_map:
        raise ClientArgumentError(
            f"unknown operation '{operation}' (expected register/update/deactivate/reactivate; "
            "'score' is routed to ScoreStrategy)"
        )

    components = [_build_component(c) for c in definition.get("components", [])]

    pb_def = analysis_pb2.StrategyDefinition(
        strategy_id=definition.get("strategy_id", ""),
        display_name=definition.get("display_name", ""),
        components=components,
        entry_rule=definition.get("entry_rule", ""),
        exit_rule=definition.get("exit_rule", ""),
        # `active` is deliberately NOT sent — it is column-authoritative (the server overlays it at
        # read time); sending it would inject an unrequested key into stored definition_json.
        # protobuf field=None is omitted for an optional field; an explicit 0 sets presence.
        cooldown_days=definition.get("cooldown_days"),
        exit_cooldown_days=definition.get("exit_cooldown_days"),
        # denied_symbols is repeated (empty → sent empty, applied only if in update_mask);
        # signal_eligible is a plain bool (None → protobuf default false).
        denied_symbols=definition.get("denied_symbols", []),
        signal_eligible=definition.get("signal_eligible"),
        sector_param_overrides=_build_sector_overrides(
            definition.get("sector_param_overrides") or []
        ),
    )
    signal_params = definition.get("signal_params")
    if signal_params:
        sp = Struct()
        sp.update(signal_params)
        pb_def.signal_params.CopyFrom(sp)

    req = analysis_pb2.ManageStrategyRequest(operation=op_map[operation], definition=pb_def)
    if update_mask is not None:
        req.update_mask.paths.extend(update_mask)

    # Forward the caller's real derived scope; analysis checks the admin bit, rejecting a non-admin.
    meta = _metadata(("x-user-id", user_id), ("x-access-scope", str(access_scope)))
    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.ManageStrategy(req, metadata=meta, timeout=_RPC_TIMEOUT_S)
    return MessageToDict(resp)


async def get_strategy(user_id: str, strategy_id: str) -> dict[str, Any]:
    """Fetch a stored strategy definition via gRPC GetStrategy.

    Returns **snake_case** keys (feature 070). The consumer is the `get_strategy` MCP tool, whose
    purpose is fetch → edit → resend into `manage_strategy`, and that input is snake_case
    (`ref_name`, `entry_rule`). Matches the projection used by `run_backtest` and
    `trigger_backfill`. Safe to change: the tool is this wrapper's only caller.

    `always_print_fields_with_no_presence` applies only to fields *without* presence, so
    `optional int32 cooldown_days` stays absent when unset — a fetch→edit→resend round-trip
    cannot fabricate an explicit 0 (the inverse of the feature-069 trap).
    """
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.GetStrategy(
            analysis_pb2.GetStrategyRequest(strategy_id=strategy_id),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return MessageToDict(
        resp, preserving_proto_field_name=True, always_print_fields_with_no_presence=True
    )


def _parse_excluded_trailer(md: Any) -> list[str] | None:
    """`None` means analysis did not report the excluded symbols — never substitute `[]` (P-03)."""
    raw = md.get(_EXCLUDED_TRAILER_KEY) if md is not None else None
    if raw is None:
        log.warning("ScoreStrategy reply carried no %s trailer", _EXCLUDED_TRAILER_KEY)
        return None
    try:
        parsed = json.loads(raw)
    except ValueError:
        log.warning("ScoreStrategy %s trailer is not valid JSON", _EXCLUDED_TRAILER_KEY)
        return None
    if not isinstance(parsed, list) or not all(isinstance(s, str) for s in parsed):
        log.warning(
            "ScoreStrategy %s trailer is not a JSON array of strings", _EXCLUDED_TRAILER_KEY
        )
        return None
    return parsed


async def score_strategy(user_id: str, strategy_id: str) -> dict[str, Any]:
    """Recompute and persist the caller's strategy grade via gRPC ScoreStrategy (snake_case keys).

    `excluded_symbols` comes from the `x-score-excluded-symbols` trailer; it is `None` when the
    trailer is missing or malformed. The 45 s budget covers the server's fundamentals fan-out.
    """
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        call = stub.ScoreStrategy(
            analysis_pb2.ScoreStrategyRequest(strategy_id=strategy_id),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_LONG_RPC_TIMEOUT_S,
        )
        resp = await call
        md = await call.trailing_metadata()
    result = MessageToDict(
        resp, preserving_proto_field_name=True, always_print_fields_with_no_presence=True
    )
    result["excluded_symbols"] = _parse_excluded_trailer(md)
    return result


async def list_strategy_definitions(
    user_id: str, include_inactive: bool = False
) -> list[dict[str, Any]]:
    """List stored strategy definitions via gRPC ListStrategyDefinitions."""
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.ListStrategyDefinitions(
            analysis_pb2.ListStrategyDefinitionsRequest(include_inactive=include_inactive),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    # snake_case to match get_strategy (one casing across list→get→manage).
    return [MessageToDict(d, preserving_proto_field_name=True) for d in resp.definitions]


def formula_deadline_s(timeout_ms_override: int = 0) -> float:
    """ExecuteFormula deadline: sandbox timeout (or a smaller positive override) + startup grace +
    margin, from the indicators snapshot, capped at _LONG_RPC_TIMEOUT_S with a WARN."""
    from app.config.watcher import get_watcher, int_positive  # noqa: PLC0415

    cfg = get_watcher("indicators")
    t = int_positive(cfg, "sandbox.timeout_ms", 5000) if cfg else 5000
    g = int_positive(cfg, "sandbox.startup_grace_ms", 5000) if cfg else 5000
    if 0 < timeout_ms_override < t:
        t = timeout_ms_override
    deadline = (t + g + _FORMULA_DEADLINE_MARGIN_MS) / 1000
    if deadline > _LONG_RPC_TIMEOUT_S:
        log.warning(
            "ExecuteFormula deadline %.1fs exceeds the %.0fs cap; clamping",
            deadline,
            _LONG_RPC_TIMEOUT_S,
        )
        return _LONG_RPC_TIMEOUT_S
    return deadline


async def execute_formula(
    formula_source: str,
    input_data: dict[str, Any] | None = None,
    input_params: dict[str, Any] | None = None,
    parameters: list[dict[str, Any]] | None = None,
    timeout_ms_override: int = 0,
    deadline_s: float | None = None,
) -> dict[str, Any]:
    """Dry-run inline formula source in the sandbox via gRPC ExecuteFormula (feature 087).

    Registers nothing — read-only (`_metadata()`, no admin scope; ExecuteFormula performs no
    scope/author check, the subprocess sandbox is the security boundary). Non-finite output values
    are scrubbed to null so the projection never 500s on the median unvalidated-source case.
    """
    from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # noqa: PLC0415
    from google.protobuf.struct_pb2 import Struct  # noqa: PLC0415

    req = indicators_pb2.ExecuteFormulaRequest(
        formula_source=formula_source,
        timeout_ms_override=int(timeout_ms_override or 0),
    )
    if input_data:
        req.input_data.CopyFrom(ParseDict(input_data, Struct()))
    if input_params:
        req.input_params.CopyFrom(ParseDict(input_params, Struct()))
    if parameters:
        for d in parameters:
            req.parameters.append(_build_formula_parameter(d))

    if deadline_s is None:
        deadline_s = formula_deadline_s(timeout_ms_override)
    async with mtls.secure_channel(INDICATORS_ENDPOINT, "xstockstrat-indicators") as channel:
        stub = indicators_pb2_grpc.IndicatorsServiceStub(channel)
        resp = await stub.ExecuteFormula(req, metadata=_metadata(), timeout=deadline_s)
    _scrub_struct_nonfinite(resp.output)
    try:
        return MessageToDict(
            resp, preserving_proto_field_name=True, always_print_fields_with_no_presence=True
        )
    except ValueError as e:  # defence in depth — a non-finite slipped past the scrub
        return {"success": False, "error": f"could not serialize formula output: {e}"}


async def cancel_backfill(job_id: str, access_scope: int = 0) -> dict[str, Any]:
    """Cancel a queued/running backfill job via gRPC CancelBackfill (admin-scoped, feature 087).

    Mirrors trigger_backfill: CancelBackfill is admin-gated server-side, so it forwards the
    caller's derived x-access-scope (feature 092 — no hardcoded admin). Returns the updated job in
    the same {"job": …} envelope as get_backfill_status.
    """
    from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(INGEST_ENDPOINT, "xstockstrat-ingest") as channel:
        stub = ingest_pb2_grpc.IngestServiceStub(channel)
        resp = await stub.CancelBackfill(
            ingest_pb2.CancelBackfillRequest(job_id=job_id),
            metadata=_metadata(("x-access-scope", str(access_scope))),
            timeout=_RPC_TIMEOUT_S,
        )
    return {
        "job": MessageToDict(
            resp, preserving_proto_field_name=True, always_print_fields_with_no_presence=True
        )
    }


async def manage_formula(
    operation: str,
    formula: dict[str, Any],
) -> dict[str, Any]:
    """Register/update/delete a custom formula via gRPC indicators RPCs.

    Formula management is ownership-based (the indicators backend checks user_id vs author).
    """
    from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # noqa: PLC0415

    if operation not in ("register", "update", "delete"):
        raise ClientArgumentError(
            f"unknown operation '{operation}' (expected register/update/delete)"
        )

    parameters = [_build_formula_parameter(d) for d in formula.get("parameters", [])]

    def _build_output(d: dict):
        return indicators_pb2.FormulaOutput(
            name=d.get("name", ""),
            description=d.get("description", ""),
        )

    outputs = [_build_output(d) for d in formula.get("outputs", [])]
    warmup_period = int(formula.get("warmup_period") or 0)

    def _build_fundamental_inputs(names: list[str]) -> list[int]:
        """Convert FundamentalMetric enum NAME-strings to enum values (feature 205). A bad name
        raises with the valid catalog listed, rather than silently dropping the field (F-3/F-10)."""
        out = []
        for name in names or []:
            try:
                out.append(indicators_pb2.FundamentalMetric.Value(name))
            except ValueError as e:
                valid = [
                    v.name
                    for v in indicators_pb2.FundamentalMetric.DESCRIPTOR.values
                    if v.number != 0
                ]
                raise ClientArgumentError(
                    f"unknown fundamental metric '{name}'; valid: {', '.join(valid)}"
                ) from e
        return out

    fundamental_inputs = _build_fundamental_inputs(formula.get("fundamental_inputs", []))

    async with mtls.secure_channel(INDICATORS_ENDPOINT, "xstockstrat-indicators") as channel:
        stub = indicators_pb2_grpc.IndicatorsServiceStub(channel)
        if operation == "register":
            resp = await stub.RegisterFormula(
                indicators_pb2.RegisterFormulaRequest(
                    name=formula["name"],
                    description=formula.get("description", ""),
                    source=formula["source"],
                    author=formula.get("author", ""),
                    parameters=parameters,
                    outputs=outputs,
                    warmup_period=warmup_period,
                    fundamental_inputs=fundamental_inputs,
                ),
                metadata=_metadata(),
                timeout=_RPC_TIMEOUT_S,
            )
            return {"formula_id": resp.formula_id}
        if operation == "update":
            from google.protobuf import field_mask_pb2  # noqa: PLC0415

            req = indicators_pb2.UpdateFormulaRequest(
                formula_id=formula["formula_id"],
                name=formula.get("name", ""),
                description=formula.get("description", ""),
                source=formula.get("source", ""),
                parameters=parameters,
                outputs=outputs,
                warmup_period=warmup_period,
                fundamental_inputs=fundamental_inputs,
            )
            # AIP-161: with update_mask only the named paths apply (others preserved);
            # absent = full replace.
            update_mask = formula.get("update_mask")
            if update_mask:
                req.update_mask.CopyFrom(field_mask_pb2.FieldMask(paths=list(update_mask)))
            resp = await stub.UpdateFormula(
                req, metadata=_metadata(("x-user-id", formula["user_id"])), timeout=_RPC_TIMEOUT_S
            )
            return _formula_to_dict(resp.formula)
        resp = await stub.DeleteFormula(
            indicators_pb2.DeleteFormulaRequest(
                formula_id=formula["formula_id"],
            ),
            metadata=_metadata(("x-user-id", formula["user_id"])),
            timeout=_RPC_TIMEOUT_S,
        )
        return {"success": resp.success}


async def list_formulas(author_filter: str = "") -> list[dict[str, Any]]:
    """List the caller's custom formula definitions via gRPC ListFormulas.

    ``author_filter`` is an admin-only owner selector (indicators ignores it for a non-admin)."""
    from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(INDICATORS_ENDPOINT, "xstockstrat-indicators") as channel:
        stub = indicators_pb2_grpc.IndicatorsServiceStub(channel)
        resp = await stub.ListFormulas(
            indicators_pb2.ListFormulasRequest(author_filter=author_filter),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return [_formula_to_dict(f) for f in resp.formulas]


def _formula_to_dict(formula) -> dict[str, Any]:
    """camelCase formula projection without the deprecated, always-false ``isPublic``."""
    d = MessageToDict(formula)
    d.pop("isPublic", None)
    return d


async def get_formula(formula_id: str) -> dict[str, Any]:
    """Fetch one formula definition via gRPC GetFormula (feature 086 read tool).

    The returned dict includes the ``deleted`` flag, so a caller can do safe read-modify-write
    and see whether a formula has been soft-deleted.
    """
    from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(INDICATORS_ENDPOINT, "xstockstrat-indicators") as channel:
        stub = indicators_pb2_grpc.IndicatorsServiceStub(channel)
        resp = await stub.GetFormula(
            indicators_pb2.GetFormulaRequest(formula_id=formula_id),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return _formula_to_dict(resp)


async def list_fundamental_metrics() -> list[dict[str, Any]]:
    """List the fundamental-metrics catalog via gRPC ListFundamentalMetrics (feature 205).

    Returns each metric as a dict with `metric` (enum NAME-string), `dataKey` (snake_case), and
    `meaning` (MessageToDict camelCase encoding)."""
    from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(INDICATORS_ENDPOINT, "xstockstrat-indicators") as channel:
        stub = indicators_pb2_grpc.IndicatorsServiceStub(channel)
        resp = await stub.ListFundamentalMetrics(
            indicators_pb2.ListFundamentalMetricsRequest(),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return [MessageToDict(m) for m in resp.metrics]


async def manage_signal_source(
    operation: str,
    source: dict[str, Any],
    credentials_ref: str | None = None,
    update_mask: list[str] | None = None,
    access_scope: int = 0,
) -> dict[str, Any]:
    """Register/update/reactivate/deactivate the caller's signal source via ManageSignalSource.

    Feature 088: honest verbs. `operation` maps to the SignalSourceOperation enum; on `update`,
    `update_mask` selects the fields to merge (omitted fields are preserved server-side).
    FR-12: credentials_ref is forwarded to the backend but never echoed in the response.
    """
    from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # noqa: PLC0415
    from google.protobuf import field_mask_pb2  # noqa: PLC0415
    from google.protobuf.struct_pb2 import Struct  # noqa: PLC0415

    op_enum = {
        "register": ingest_pb2.SIGNAL_SOURCE_OPERATION_REGISTER,
        "update": ingest_pb2.SIGNAL_SOURCE_OPERATION_UPDATE,
        "reactivate": ingest_pb2.SIGNAL_SOURCE_OPERATION_REACTIVATE,
        "deactivate": ingest_pb2.SIGNAL_SOURCE_OPERATION_DEACTIVATE,
    }.get(operation, ingest_pb2.SIGNAL_SOURCE_OPERATION_UNSPECIFIED)

    src = ingest_pb2.SignalSource(
        slug=source.get("slug", ""),
        display_name=source.get("display_name", ""),
        source_type=source.get("source_type", ""),
        extractor_module=source.get("extractor_module", ""),
        extraction_instructions=source.get("extraction_instructions", ""),
        active=source.get("active", True),
    )
    config_json = source.get("config_json")
    if config_json:
        cfg = Struct()
        cfg.update(config_json)
        src.config_json.CopyFrom(cfg)

    # reliability_weight is optional double: set ONLY when supplied — an unconditional set writes
    # 0.0, which (if masked) would reset the source's weight on a field-only update.
    reliability_weight = source.get("reliability_weight")
    if reliability_weight is not None:
        src.reliability_weight = reliability_weight

    req = ingest_pb2.ManageSignalSourceRequest(source=src, operation_enum=op_enum)
    # credentials_ref: set whenever provided (including "" to clear on a masked update); the
    # update_mask decides whether the server applies it or preserves the stored ref.
    if credentials_ref is not None:
        req.credentials_ref = credentials_ref
    if update_mask:
        req.update_mask.CopyFrom(field_mask_pb2.FieldMask(paths=list(update_mask)))

    meta = _metadata(("x-access-scope", str(access_scope)))
    async with mtls.secure_channel(INGEST_ENDPOINT, "xstockstrat-ingest") as channel:
        stub = ingest_pb2_grpc.IngestServiceStub(channel)
        resp = await stub.ManageSignalSource(req, metadata=meta, timeout=_RPC_TIMEOUT_S)
    return _managed_source_to_dict(resp.source)


def _origin_to_dict(msg) -> dict[str, Any] | None:
    """Template provenance of an instance (feature 224); None when not instantiated."""
    if not msg.HasField("origin"):
        return None
    return MessageToDict(
        msg.origin, preserving_proto_field_name=True, always_print_fields_with_no_presence=True
    )


def _managed_source_to_dict(src) -> dict[str, Any]:
    # credentials_ref / bearer are never echoed (FR-12) — SignalSource carries only has_credentials.
    return {
        "slug": src.slug,
        "display_name": src.display_name,
        "source_type": src.source_type,
        "extractor_module": src.extractor_module,
        "active": src.active,
        "has_credentials": src.has_credentials,
        "reliability_weight": src.reliability_weight,
        "user_id": src.user_id,
        "origin": _origin_to_dict(src),
        "extraction_instructions": src.extraction_instructions,
    }


# ── Template catalog (feature 224) ────────────────────────────────────────────
TEMPLATE_KINDS = ("formula", "strategy", "signal_source")


def _template_target(kind: str):
    """(pb2 module, stub class, endpoint, authority) of the service that owns ``kind`` templates."""
    if kind == "formula":
        from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc  # noqa: PLC0415

        return (
            indicators_pb2,
            indicators_pb2_grpc.IndicatorsServiceStub,
            INDICATORS_ENDPOINT,
            "xstockstrat-indicators",
        )
    if kind == "strategy":
        from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415

        return (
            analysis_pb2,
            analysis_pb2_grpc.AnalysisServiceStub,
            ANALYSIS_ENDPOINT,
            "xstockstrat-analysis",
        )
    if kind == "signal_source":
        from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # noqa: PLC0415

        return ingest_pb2, ingest_pb2_grpc.IngestServiceStub, INGEST_ENDPOINT, "xstockstrat-ingest"
    raise ClientArgumentError(
        f"unknown template kind '{kind}' (expected {', '.join(TEMPLATE_KINDS)})"
    )


async def list_templates(kind: str) -> list[dict[str, Any]]:
    """List the live (non-retired) templates of ``kind`` via the owning service's ListTemplates."""
    pb2, stub_cls, endpoint, authority = _template_target(kind)
    async with mtls.secure_channel(endpoint, authority) as channel:
        resp = await stub_cls(channel).ListTemplates(
            pb2.ListTemplatesRequest(), metadata=_metadata(), timeout=_RPC_TIMEOUT_S
        )
    return [MessageToDict(t) for t in resp.templates]


async def instantiate_template(
    kind: str,
    template_id: str,
    strategy_id: str = "",
    slug: str = "",
    credentials_ref: str = "",
) -> dict[str, Any]:
    """Copy a template into a private instance owned by the caller (the forwarded x-user-id)."""
    pb2, stub_cls, endpoint, authority = _template_target(kind)
    if kind == "strategy":
        req = pb2.InstantiateTemplateRequest(template_id=template_id, strategy_id=strategy_id)
    elif kind == "signal_source":
        req = pb2.InstantiateTemplateRequest(
            template_id=template_id, slug=slug, credentials_ref=credentials_ref
        )
    else:
        req = pb2.InstantiateTemplateRequest(template_id=template_id)
    async with mtls.secure_channel(endpoint, authority) as channel:
        resp = await stub_cls(channel).InstantiateTemplate(
            req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S
        )
    if kind == "formula":
        return _formula_to_dict(resp.formula)
    if kind == "signal_source":
        return _managed_source_to_dict(resp)
    return MessageToDict(resp)


# ── OAuth 2.1 backend gRPC helpers (feature 049 Part B) ──────────────────────
# The OAuth handshake runs outside a tools/call, before any inbound user context — so no caller
# context is bound and `_metadata()` returns [] (nothing to forward at the pre-token stage).


async def register_oauth_client(redirect_uris: list[str], client_name: str) -> dict[str, Any]:
    """RFC 7591 DCR — register a public OAuth client via identity RegisterOAuthClient."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.RegisterOAuthClient(
            identity_pb2.RegisterOAuthClientRequest(
                redirect_uris=redirect_uris, client_name=client_name
            ),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"client_id": resp.client_id, "redirect_uris": list(resp.redirect_uris)}


async def get_oauth_client(client_id: str) -> dict[str, Any]:
    """Fetch a registered OAuth client (redirect validation and the name shown for approval)."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.GetOAuthClient(
            identity_pb2.GetOAuthClientRequest(client_id=client_id),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return {
        "client_id": resp.client_id,
        "redirect_uris": list(resp.redirect_uris),
        "client_name": resp.client_name,
    }


async def issue_auth_code(
    user_id: str, client_id: str, redirect_uri: str, code_challenge: str, resource: str
) -> str:
    """Mint a single-use authorization code via identity IssueAuthCode."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.IssueAuthCode(
            identity_pb2.IssueAuthCodeRequest(
                user_id=user_id,
                client_id=client_id,
                redirect_uri=redirect_uri,
                code_challenge=code_challenge,
                resource=resource,
            ),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return resp.code


async def validate_token(token: str) -> dict[str, Any]:
    """Validate a session/access JWT via identity ValidateToken; returns the claims dict.

    Used by POST /oauth/approve to derive a trustworthy user_id from the session cookie (never
    from a form field). `aud` is "" both when the claim is absent and when it is empty.
    """
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        claims = await stub.ValidateToken(
            identity_pb2.ValidateTokenRequest(token=token),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return {
        "user_id": claims.user_id,
        "email": claims.email,
        "roles": list(claims.roles),
        "aud": claims.aud,
    }


async def resolve_external_identity(
    issuer: str, subject: str, *, trace_id: str, timeout_s: float
) -> dict[str, Any]:
    """Map an SSO (issuer, subject) to the linked user via identity ResolveExternalIdentity.

    Pre-auth: only `x-trace-id` is sent, never caller claims. `AioRpcError` propagates."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.ResolveExternalIdentity(
            identity_pb2.ResolveExternalIdentityRequest(issuer=issuer, subject=subject),
            metadata=[("x-trace-id", trace_id)],
            timeout=timeout_s,
        )
    roles = []
    for r in resp.roles:
        name = _ROLE_ENUM_TO_STRING.get(r)
        if name is None:
            sso_mode._log_once(
                "warning",
                f"Dropped unknown role number {r} from ResolveExternalIdentity",
                ("identity_role_unknown", r),
                {"role": r},
            )
        else:
            roles.append(name)
    return {"user_id": resp.user_id, "roles": roles, "is_active": resp.is_active}


async def exchange_auth_code(
    code: str, code_verifier: str, redirect_uri: str, client_id: str, resource: str
) -> dict[str, Any]:
    """Exchange an authorization code for tokens via identity ExchangeAuthCode (PKCE verified)."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.ExchangeAuthCode(
            identity_pb2.ExchangeAuthCodeRequest(
                code=code,
                code_verifier=code_verifier,
                redirect_uri=redirect_uri,
                client_id=client_id,
                resource=resource,
            ),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return {
        "access_token": resp.access_token,
        "token_type": resp.token_type,
        "expires_in": resp.expires_in,
        "refresh_token": resp.refresh_token,
    }


async def refresh_oauth_token(refresh_token: str, resource: str) -> dict[str, Any]:
    """Rotate + refresh OAuth tokens via identity RefreshOAuthToken."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.RefreshOAuthToken(
            identity_pb2.RefreshOAuthTokenRequest(refresh_token=refresh_token, resource=resource),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return {
        "access_token": resp.access_token,
        "token_type": resp.token_type,
        "expires_in": resp.expires_in,
        "refresh_token": resp.refresh_token,
    }


async def get_user_metadata(user_id: str) -> dict:
    """Fetch the calling user's own profile metadata from identity."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.GetUserMetadata(
            identity_pb2.GetUserMetadataRequest(),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    m = resp.user_metadata
    return {
        "userId": m.user_id,
        "email": m.email,
        "phone": m.phone if m.HasField("phone") else None,
        "displayName": m.display_name if m.HasField("display_name") else None,
        "metadata": dict(m.metadata) if m.metadata else {},
        "metadataUpdatedAt": (
            m.metadata_updated_at.ToJsonString() if m.HasField("metadata_updated_at") else None
        ),
    }


async def update_user_metadata(
    user_id: str,
    phone: str | None = None,
    display_name: str | None = None,
    metadata: dict | None = None,
) -> dict:
    """Partial-update the calling user's own profile metadata."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415
    from google.protobuf.struct_pb2 import Struct  # noqa: PLC0415

    req = identity_pb2.UpdateUserMetadataRequest()
    if phone is not None:
        req.phone = phone
    if display_name is not None:
        req.display_name = display_name
    if metadata is not None:
        s = Struct()
        s.update(metadata)
        req.metadata.CopyFrom(s)

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.UpdateUserMetadata(
            req,
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    m = resp.user_metadata
    return {
        "userId": m.user_id,
        "email": m.email,
        "phone": m.phone if m.HasField("phone") else None,
        "displayName": m.display_name if m.HasField("display_name") else None,
        "metadata": dict(m.metadata) if m.metadata else {},
        "metadataUpdatedAt": (
            m.metadata_updated_at.ToJsonString() if m.HasField("metadata_updated_at") else None
        ),
    }


# ── Admin user management + cross-user profile (feature 183) ─────────────────
# Role string ↔ proto Role enum ints (mirrors identity ROLE_STRING_TO_ENUM). The backend
# silently drops unknown/0 enums, so the tool layer validates role strings before dispatch.
ROLE_STRING_TO_ENUM = {"admin": 1, "trader": 2, "viewer": 3}
_ROLE_ENUM_TO_STRING = {v: k for k, v in ROLE_STRING_TO_ENUM.items()}


# Admin views drop unknown role numbers silently; resolve_external_identity also WARNs
# once per value because it gates SSO access (feature 371, deliberate divergence).
def _project_user(u: Any) -> dict:
    """Project a proto User (password-free) to a camelCase dict; roles back to strings."""
    return {
        "userId": u.user_id,
        "email": u.email,
        "roles": [_ROLE_ENUM_TO_STRING[r] for r in u.roles if r in _ROLE_ENUM_TO_STRING],
        "isActive": u.is_active,
        "createdAt": u.created_at.ToJsonString() if u.HasField("created_at") else None,
    }


def _project_user_metadata(m: Any) -> dict:
    """Project a proto UserMetadata to a camelCase dict (shared by the admin metadata helpers)."""
    return {
        "userId": m.user_id,
        "email": m.email,
        "phone": m.phone if m.HasField("phone") else None,
        "displayName": m.display_name if m.HasField("display_name") else None,
        "metadata": dict(m.metadata) if m.metadata else {},
        "metadataUpdatedAt": (
            m.metadata_updated_at.ToJsonString() if m.HasField("metadata_updated_at") else None
        ),
    }


async def create_user(email: str, password: str, roles: list[str]) -> dict:
    """Admin: create a user. Password is write-only — never echoed back."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    req = identity_pb2.CreateUserRequest(
        email=email, password=password, roles=[ROLE_STRING_TO_ENUM[r] for r in roles]
    )
    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.CreateUser(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return _project_user(resp.user)


async def list_users() -> list[dict]:
    """Admin: list all users (password-free views)."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.ListUsers(
            identity_pb2.ListUsersRequest(), metadata=_metadata(), timeout=_RPC_TIMEOUT_S
        )
    return [_project_user(u) for u in resp.users]


async def get_user(user_id: str) -> dict:
    """Admin: read one user by id."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.GetUser(
            identity_pb2.GetUserRequest(user_id=user_id),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return _project_user(resp.user)


async def set_user_roles(user_id: str, roles: list[str]) -> dict:
    """Admin: replace a user's roles."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    req = identity_pb2.SetUserRolesRequest(
        user_id=user_id, roles=[ROLE_STRING_TO_ENUM[r] for r in roles]
    )
    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.SetUserRoles(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return _project_user(resp.user)


async def set_user_active(user_id: str, active: bool) -> dict:
    """Admin: activate/deactivate a user."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    req = identity_pb2.SetUserActiveRequest(user_id=user_id, active=active)
    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.SetUserActive(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return _project_user(resp.user)


async def reset_password(user_id: str, new_password: str) -> dict:
    """Admin: set a user's password. Write-only — the plaintext is never echoed back or logged."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    req = identity_pb2.UpdatePasswordRequest(user_id=user_id, new_password=new_password)
    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        await stub.UpdatePassword(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return {"success": True, "userId": user_id}


async def admin_get_user_metadata(user_id: str) -> dict:
    """Admin: read ANY user's profile metadata (target by request-body user_id)."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.AdminGetUserMetadata(
            identity_pb2.AdminGetUserMetadataRequest(user_id=user_id),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return _project_user_metadata(resp.user_metadata)


async def admin_update_user_metadata(
    user_id: str,
    phone: str | None = None,
    display_name: str | None = None,
    metadata: dict | None = None,
) -> dict:
    """Admin: partial-update ANY user's profile metadata (target by request-body user_id)."""
    from gen.identity.v1 import identity_pb2, identity_pb2_grpc  # noqa: PLC0415
    from google.protobuf.struct_pb2 import Struct  # noqa: PLC0415

    req = identity_pb2.AdminUpdateUserMetadataRequest(user_id=user_id)
    if phone is not None:
        req.phone = phone
    if display_name is not None:
        req.display_name = display_name
    if metadata is not None:
        s = Struct()
        s.update(metadata)
        req.metadata.CopyFrom(s)
    async with mtls.secure_channel(IDENTITY_ENDPOINT, "xstockstrat-identity") as channel:
        stub = identity_pb2_grpc.IdentityServiceStub(channel)
        resp = await stub.AdminUpdateUserMetadata(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return _project_user_metadata(resp.user_metadata)


async def set_strategy_live(
    user_id: str, strategy_id: str, live_enabled: bool, access_scope: int = 0
) -> dict[str, Any]:
    """Enable/disable live evaluation via SetStrategyLive RPC (admin-scoped).

    feature 092: forwards the caller's REAL derived scope (was a hardcoded admin 7) so the internal
    analysis service's role check (admin bit) rejects a non-admin.
    """
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415

    meta = _metadata(("x-user-id", user_id), ("x-access-scope", str(access_scope)))
    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.SetStrategyLive(
            analysis_pb2.SetStrategyLiveRequest(strategy_id=strategy_id, live_enabled=live_enabled),
            metadata=meta,
            timeout=_RPC_TIMEOUT_S,
        )
    defn = resp.definition
    return {
        "strategy_id": defn.strategy_id,
        "display_name": defn.display_name,
        "live_enabled": defn.live_enabled,
        "active": defn.active,
    }


async def run_fundamentals_scan(
    force: bool = False,
    dry_run: bool = False,
    symbols: list[str] | None = None,
    access_scope: int = 0,
) -> dict[str, Any]:
    """Manually trigger the fundamentals signal producer via RunFundamentalsScan (admin-scoped).

    feature 156: surfaces the pre-existing admin-scoped RPC to the MCP. Forwards the caller's REAL
    derived scope (admin never fabricated), so the analysis admin gate rejects a non-admin. Projects
    FundamentalsScanSummary to a flat dict.
    """
    from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc  # noqa: PLC0415

    meta = _metadata(("x-access-scope", str(access_scope)))
    async with mtls.secure_channel(ANALYSIS_ENDPOINT, "xstockstrat-analysis") as channel:
        stub = analysis_pb2_grpc.AnalysisServiceStub(channel)
        resp = await stub.RunFundamentalsScan(
            analysis_pb2.RunFundamentalsScanRequest(
                force=force, dry_run=dry_run, symbols=list(symbols or [])
            ),
            metadata=meta,
            timeout=_LONG_RPC_TIMEOUT_S,
        )
    return {
        "run_id": resp.run_id,
        "symbols_processed": resp.symbols_processed,
        "signals_emitted": resp.signals_emitted,
        "calls_spent": resp.calls_spent,
        "deferred_count": resp.deferred_count,
        "status": resp.status,
        "finished_at": _ts_to_iso(resp.finished_at),
    }


async def get_config_value(
    key: str, *, namespace: str, environment: str, user_id: str = ""
) -> str | None:
    """Resolve one config value via a one-shot, ENVIRONMENT-SCOPED GetConfig gRPC call.

    Feature 093 fixed three bugs in this helper:
    - **Scope (AC-1):** ``namespace`` and ``environment`` are now REQUIRED — the old body hardcoded
      ``namespace="agent"`` and sent no environment (config defaulted to dev), so a production agent
      read the dev row. Callers pass their real scope (see ``scopes.resolve_scope``).
    - **Typed projection (O1):** returns the ACTIVE oneof stringified, mirroring ``get_config``
      (:872-875). The old ``string_val``-only read returned ``None`` for a non-string key
      (``signal.alert_threshold`` is ``value_type='float'``), so the value never resolved regardless
      of scope.
    - **Error surfacing (AC-2):** a transport error propagates, not swallowed to ``None``.
      ``None`` now means only "key genuinely absent".
    """
    from gen.config.v1 import config_pb2, config_pb2_grpc  # noqa: PLC0415

    env = _config_env(environment)
    try:
        async with mtls.secure_channel(CONFIG_ENDPOINT, "xstockstrat-config") as channel:
            stub = config_pb2_grpc.ConfigServiceStub(channel)
            snapshot = await stub.GetConfig(
                config_pb2.GetConfigRequest(namespace=namespace, environment=env, user_id=user_id),
                metadata=_metadata(),
                timeout=_CONFIG_READ_TIMEOUT_S,
            )
    except grpc.aio.AioRpcError as e:
        # Surface a transport failure — never swallow to None (reserved for an absent key).
        log.warning("get_config_value: GetConfig %s for %s.%s", e.code().name, namespace, key)
        raise
    cv = snapshot.values.get(key)
    if cv is None:
        return None
    which = cv.WhichOneof("value")
    return str(getattr(cv, which)) if which else None


# ── marketdata client (feature 204) ──────────────────────────────────────────

# Canonical daily-only timeframe map (feature 143), shared by the marketdata `get_bars` reader below
# and the ingest `trigger_backfill` writer further down; mirrors ingest's servicer `_TF_ALIASES` —
# keep in lockstep, the backends reject anything else.
_TF_ALIASES = {"1d": "1d", "1Day": "1d"}
_TF_TO_ENUM = {"1d": 4}  # common.v1.Timeframe values


async def get_bars(
    symbol: str,
    timeframe: str = "1Day",
    start: str | None = None,
    end: str | None = None,
    limit: int = 500,
    page_token: str = "",
) -> dict[str, Any]:
    """Query stored daily OHLCV bars via marketdata GetBars (paginated).

    Returns ``{"bars": [...], "next_page_token": str, "total_count": int}``. ``timeframe`` is
    normalized to the canonical ``1d`` (feature 143 — daily is the only requestable interval); an
    unknown value raises ValueError rather than letting the backend reject it opaquely.
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415
    from gen.marketdata.v1 import marketdata_pb2, marketdata_pb2_grpc  # noqa: PLC0415

    if timeframe not in _TF_ALIASES:
        raise ClientArgumentError(f"unknown timeframe '{timeframe}' (expected 1d/1Day)")
    canonical = _TF_ALIASES[timeframe]
    start_ts = _iso_to_timestamp(start) if start else None
    end_ts = _iso_to_timestamp(end) if end else None
    rng = (
        common_pb2.TimeRange(start=start_ts, end=end_ts)
        if (start_ts is not None or end_ts is not None)
        else None
    )
    req = marketdata_pb2.GetBarsRequest(
        symbol=symbol,
        timeframe=canonical,
        timeframe_enum=_TF_TO_ENUM[canonical],
        range=rng,
        page=common_pb2.PageRequest(page_size=limit, page_token=page_token),
    )
    async with mtls.secure_channel(MARKETDATA_ENDPOINT, "xstockstrat-marketdata") as channel:
        stub = marketdata_pb2_grpc.MarketDataServiceStub(channel)
        resp = await stub.GetBars(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return {
        "bars": [MessageToDict(b, preserving_proto_field_name=True) for b in resp.bars],
        "next_page_token": resp.page.next_page_token,
        "total_count": resp.page.total_count,
    }


async def get_fundamentals(symbol: str) -> dict[str, Any]:
    """Fetch the latest fundamentals snapshot via marketdata GetFundamentals (cached read)."""
    from gen.marketdata.v1 import marketdata_pb2, marketdata_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(MARKETDATA_ENDPOINT, "xstockstrat-marketdata") as channel:
        stub = marketdata_pb2_grpc.MarketDataServiceStub(channel)
        resp = await stub.GetFundamentals(
            marketdata_pb2.GetFundamentalsRequest(symbol=symbol),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
    return MessageToDict(resp.fundamentals, preserving_proto_field_name=True)


async def get_historical_fundamentals(
    symbol: str,
    period_types: list[str] | None = None,
    start: str | None = None,
    end: str | None = None,
    limit: int = 50,
    page_token: str = "",
) -> dict[str, Any]:
    """Query point-in-time fundamentals periods via marketdata GetHistoricalFundamentals (paged).

    ``start``/``end`` filter ``period_end`` (inclusive); ``period_types`` filters (empty = both).
    The next cursor comes from the new ``pagination`` (PageResponse) field (feature 204).
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415
    from gen.marketdata.v1 import marketdata_pb2, marketdata_pb2_grpc  # noqa: PLC0415

    req = marketdata_pb2.GetHistoricalFundamentalsRequest(
        symbol=symbol,
        period_types=list(period_types or []),
        page=common_pb2.PageRequest(page_size=limit, page_token=page_token),
    )
    if start:
        req.range_start.CopyFrom(_iso_to_timestamp(start))
    if end:
        req.range_end.CopyFrom(_iso_to_timestamp(end))
    async with mtls.secure_channel(MARKETDATA_ENDPOINT, "xstockstrat-marketdata") as channel:
        stub = marketdata_pb2_grpc.MarketDataServiceStub(channel)
        resp = await stub.GetHistoricalFundamentals(
            req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S
        )
    return {
        "periods": [MessageToDict(p, preserving_proto_field_name=True) for p in resp.periods],
        "next_page_token": resp.pagination.next_page_token,
    }


# ── backfill client (feature 066) ────────────────────────────────────────────

# _TF_ALIASES / _TF_TO_ENUM (daily-only timeframe map) are defined above in the marketdata section —
# shared with `get_bars`.
_FILL_MODE_MAP = {"full": 1, "gaps_only": 2}  # ingest.v1.FillMode; None → UNSPECIFIED (server FULL)
# ingest.v1.BackfillDataKind (feature 198): bars = daily OHLCV; fundamentals = PIT filings history.
_DATA_KIND_MAP = {"bars": 1, "fundamentals": 2}
_BACKFILL_MAX_SYMBOLS = 50  # client-side cost-sanity cap on a paid-fetch operation


async def trigger_backfill(
    symbols: list[str],
    timeframe: str = "1d",
    start: str | None = None,
    end: str | None = None,
    overwrite: bool = False,
    fill_mode: str | None = None,
    data_kind: str = "bars",
    access_scope: int = 0,
    callback_url: str = "",
) -> dict[str, Any]:
    """Trigger a historical backfill via gRPC TriggerBackfill (write; an admin may request
    anything, any other signed-in caller only ingest's self-serve envelope).

    ``data_kind`` selects what is backfilled: ``"bars"`` (daily OHLCV, the default — requires a
    valid ``timeframe``) or ``"fundamentals"`` (point-in-time fundamentals filings history, feature
    198 — timeframe-independent, so the ``timeframe`` arg is ignored).

    Ingest validates a non-empty ``callback_url`` synchronously (https + allowlisted origin,
    decided by notify) and creates no job when it is rejected or cannot be validated. Everything
    else queues unconditionally, so the ValueError guards below are the caller's only other
    immediate feedback — bad input that passes them surfaces later as a terminal FAILED/PARTIAL
    job via get_backfill_status.
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415
    from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # noqa: PLC0415

    if not symbols:
        raise ClientArgumentError("symbols must be a non-empty list of tickers")
    if len(symbols) > _BACKFILL_MAX_SYMBOLS:
        raise ClientArgumentError(
            f"too many symbols ({len(symbols)}) — max {_BACKFILL_MAX_SYMBOLS} per call"
        )
    if data_kind not in _DATA_KIND_MAP:
        raise ClientArgumentError(f"unknown data_kind '{data_kind}' (expected bars/fundamentals)")
    is_fundamentals = data_kind == "fundamentals"
    # Fundamentals are timeframe-independent (filings, not bars) — ingest routes them past the
    # 1d-only timeframe gate, so a timeframe requirement here would be a spurious rejection.
    if not is_fundamentals and timeframe not in _TF_ALIASES:
        raise ClientArgumentError(f"unknown timeframe '{timeframe}' (expected 1d/1Day)")
    if fill_mode is not None and fill_mode not in _FILL_MODE_MAP:
        raise ClientArgumentError(f"unknown fill_mode '{fill_mode}' (expected full/gaps_only)")

    start_ts = _iso_to_timestamp(start) if start else None
    end_ts = _iso_to_timestamp(end) if end else None
    if (
        start_ts is not None
        and end_ts is not None
        and (start_ts.seconds, start_ts.nanos) > (end_ts.seconds, end_ts.nanos)
    ):
        raise ClientArgumentError("start must not be after end")

    # Fundamentals carry no timeframe; bars send both the canonical string and the enum (never the
    # string alone — ingest persists it raw).
    canonical = "" if is_fundamentals else _TF_ALIASES[timeframe]
    req = ingest_pb2.TriggerBackfillRequest(
        symbols=list(symbols),
        timeframe=canonical,
        timeframe_enum=0 if is_fundamentals else _TF_TO_ENUM[canonical],
        overwrite=overwrite,
        fill_mode=_FILL_MODE_MAP[fill_mode] if fill_mode else 0,
        data_kind=_DATA_KIND_MAP[data_kind],
    )
    if callback_url:
        req.callback_url = callback_url
    if start_ts is not None or end_ts is not None:
        tr = common_pb2.TimeRange()
        if start_ts is not None:
            tr.start.CopyFrom(start_ts)
        if end_ts is not None:
            tr.end.CopyFrom(end_ts)
        # One-sided ranges are safe: ingest treats an unset bound (seconds == 0) as open.
        req.range.CopyFrom(tr)

    # Forward the caller's real derived scope; ingest's gate (x-access-scope & 0x04) rejects
    # a non-admin.
    meta = _metadata(("x-access-scope", str(access_scope)))
    async with mtls.secure_channel(INGEST_ENDPOINT, "xstockstrat-ingest") as channel:
        stub = ingest_pb2_grpc.IngestServiceStub(channel)
        resp = await stub.TriggerBackfill(req, metadata=meta, timeout=_LONG_RPC_TIMEOUT_S)
    return {"job_id": resp.job_id, "status": ingest_pb2.BackfillStatus.Name(resp.status)}


_BACKFILL_OUTCOME_PREFIX = "BACKFILL_SYMBOL_OUTCOME_"


def _backfill_job_to_dict(job) -> dict[str, Any]:
    """Project a BackfillJob to a snake_case dict; zero-valued fields stay visible while polling.

    ``symbol_results`` entries become
    ``{"symbol", "outcome": empty|skipped|failed|incomplete, "reason"?}``.
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    out = MessageToDict(
        job, preserving_proto_field_name=True, always_print_fields_with_no_presence=True
    )
    results = []
    for r in job.symbol_results:
        name = common_pb2.BackfillSymbolOutcome.Name(r.outcome)
        entry = {"symbol": r.symbol, "outcome": name.removeprefix(_BACKFILL_OUTCOME_PREFIX).lower()}
        if r.reason:
            entry["reason"] = r.reason
        results.append(entry)
    out["symbol_results"] = results
    return out


async def get_backfill_status(
    job_id: str = "",
    status_filter: str | None = None,
    symbol: str = "",
    limit: int = 0,
    page_token: str = "",
) -> dict[str, Any]:
    """Check one backfill job or list recent jobs (read-only — no admin scope).

    With ``job_id``: gRPC GetBackfillStatus → ``{"job": {...}}``. Without: gRPC
    ListBackfillJobs → ``{"jobs": [...], "next_page_token": ...}`` — discriminated
    one-key envelopes so callers never key-sniff. AioRpcError (incl. NOT_FOUND)
    propagates; mapping to a tool error happens in the tool layer.
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415
    from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc  # noqa: PLC0415

    if job_id:
        async with mtls.secure_channel(INGEST_ENDPOINT, "xstockstrat-ingest") as channel:
            stub = ingest_pb2_grpc.IngestServiceStub(channel)
            resp = await stub.GetBackfillStatus(
                ingest_pb2.GetBackfillStatusRequest(job_id=job_id),
                metadata=_metadata(),
                timeout=_RPC_TIMEOUT_S,
            )
        return {"job": _backfill_job_to_dict(resp)}

    if status_filter is None or status_filter == "unspecified":
        mapped = 0
    else:
        try:
            mapped = ingest_pb2.BackfillStatus.Value("BACKFILL_STATUS_" + status_filter.upper())
        except ValueError as e:
            raise ClientArgumentError(
                f"unknown status_filter '{status_filter}' "
                "(expected queued/running/completed/failed/partial/canceled/unspecified)"
            ) from e
    req = ingest_pb2.ListBackfillJobsRequest(
        status_filter=mapped,
        symbol=symbol,
        page=common_pb2.PageRequest(page_size=limit, page_token=page_token),
    )
    async with mtls.secure_channel(INGEST_ENDPOINT, "xstockstrat-ingest") as channel:
        stub = ingest_pb2_grpc.IngestServiceStub(channel)
        resp = await stub.ListBackfillJobs(req, metadata=_metadata(), timeout=_RPC_TIMEOUT_S)
    return {
        "jobs": [_backfill_job_to_dict(j) for j in resp.jobs],
        "next_page_token": resp.page.next_page_token,
    }


# ── xstockstrat-config: read/write config (feature 073) ──────────────────────────────────────
# Errors here must reach the tool layer so AGENT-5's mapping can surface PERMISSION_DENIED etc.


def _config_env(environment: str) -> int:
    """Translate the caller's environment string into the proto enum ConfigService expects.
    Feature 147: environment is production/staging; trading_mode is no longer a config scope axis.
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415

    return (
        common_pb2.ENVIRONMENT_PRODUCTION
        if environment == "production"
        else common_pb2.ENVIRONMENT_STAGING
    )


def _effective_config_user_id(user_id: str) -> str:
    # Mirrors config BoundReadUserID (services/xstockstrat-config/internal/authz/authz.go);
    # the two must change together.
    caller = _CALLER.get()
    if caller and caller[0] and not (caller[1] & _ADMIN) and user_id and user_id != caller[0]:
        return caller[0]
    return user_id


async def get_config(namespace: str, environment: str, user_id: str = "") -> dict:
    """One-shot ConfigService.GetConfig. Read path — no admin scope (AGENT-3).
    Feature 147: scoped by environment (production/staging) x optional user_id (empty = global).
    """
    from gen.config.v1 import config_pb2, config_pb2_grpc  # noqa: PLC0415

    env = _config_env(environment)
    async with mtls.secure_channel(CONFIG_ENDPOINT, "xstockstrat-config") as channel:
        stub = config_pb2_grpc.ConfigServiceStub(channel)
        resp = await stub.GetConfig(
            config_pb2.GetConfigRequest(namespace=namespace, environment=env, user_id=user_id),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
        values = {}
        for key, cv in resp.values.items():
            which = cv.WhichOneof("value")
            values[key] = {
                "value": getattr(cv, which) if which else None,
                "value_type": (which or "").removesuffix("_val") or "string",
                "is_secret": cv.is_secret,
            }
        return {
            "namespace": resp.namespace,
            "version": resp.version,
            "environment": environment,
            "user_id": _effective_config_user_id(user_id),
            "values": values,
        }


async def list_config_keys(namespace: str, environment: str, user_id: str = "") -> dict:
    """ConfigService.ListKeys — metadata only, never values. Read path, no admin scope.
    Feature 147: scoped by environment (production/staging) x optional user_id (empty = global).
    """
    from gen.config.v1 import config_pb2, config_pb2_grpc  # noqa: PLC0415

    env = _config_env(environment)
    async with mtls.secure_channel(CONFIG_ENDPOINT, "xstockstrat-config") as channel:
        stub = config_pb2_grpc.ConfigServiceStub(channel)
        resp = await stub.ListKeys(
            config_pb2.ListKeysRequest(namespace=namespace, environment=env, user_id=user_id),
            metadata=_metadata(),
            timeout=_RPC_TIMEOUT_S,
        )
        return {
            "namespace": namespace,
            "environment": environment,
            "user_id": _effective_config_user_id(user_id),
            "keys": [
                {
                    "key": k.key,
                    "description": k.description,
                    "default_value": k.default_value,
                    "is_secret": k.is_secret,
                    "consuming_service": k.consuming_service,
                }
                for k in resp.keys
            ],
        }


async def set_config(
    namespace: str,
    key: str,
    value_type: str,
    value: str,
    environment: str,
    reason: str,
    access_scope: int,
    create_key: bool = False,
    user_id: str = "",
    is_secret: bool = False,
) -> dict:
    """ConfigService.SetConfig, forwarding the REAL caller's access scope.

    ``is_secret`` (feature 166) is honored only when CREATING a key (``create_key=true``); on an
    existing key the stored row's ``is_secret`` is authoritative and the request flag is ignored by
    the backend. Used to mint the caller's per-user MCP bearer secret
    ``ingest.mcp_credential.<uuid>``.

    Feature 073 introduced caller-derived scope here; feature 092 generalized it to every management
    tool (the hardcoded-admin ``_admin_metadata()`` was removed), so this is no longer an exception.
    The server-side ADMIN-bit gate (feature 074) is what enforces it, so a non-admin caller gets
    PERMISSION_DENIED here rather than a silent success.

    Attribution is the caller's ``x-user-id``, never a body field (feature 241).
    """
    from gen.config.v1 import config_pb2, config_pb2_grpc  # noqa: PLC0415

    env = _config_env(environment)
    cv = config_pb2.ConfigValue()
    try:
        if value_type == "int":
            cv.int_val = int(value)
        elif value_type == "float":
            cv.float_val = float(value)
        elif value_type == "bool":
            cv.bool_val = value.strip().lower() in ("true", "1", "yes")
        else:
            cv.string_val = value
    except (ValueError, TypeError, OverflowError):
        raise ClientArgumentError(f"value is not a valid {value_type}") from None
    # is_secret rides the ConfigValue (SetConfigRequest has no such field); the backend encrypts a
    # NEW key (create_key) at rest accordingly.
    cv.is_secret = is_secret

    async with mtls.secure_channel(CONFIG_ENDPOINT, "xstockstrat-config") as channel:
        stub = config_pb2_grpc.ConfigServiceStub(channel)
        resp = await stub.SetConfig(
            config_pb2.SetConfigRequest(
                namespace=namespace,
                key=key,
                value=cv,
                reason=reason,
                environment=env,
                create_key=create_key,
                user_id=user_id,
            ),
            # The caller's real derived scope — the server's gate decides.
            metadata=_metadata(("x-access-scope", str(access_scope))),
            timeout=_RPC_TIMEOUT_S,
        )
        return {"version": resp.version, "updated_at": resp.updated_at.ToDatetime().isoformat()}


# ── Offline account management (feature 157) ─────────────────────────────────
# Wrappers over TradingService for `manage_offline_account`. Trading enforces offline-only +
# ownership server-side; ownership is always the forwarded x-user-id, never a caller-chosen id.

_OFFLINE_SIDE = {"buy": 1, "sell": 2}  # common.v1.OrderSide
_OFFLINE_ORDER_TYPE = {"market": 1, "limit": 2, "stop": 3, "stop_limit": 4, "trailing_stop": 5}

# common.v1.BrokerType — registrable kinds for `manage_account register`. OFFLINE (3) is
# deliberately absent (use manage_offline_account); a `.get()` miss raises ValueError pre-RPC.
_BROKER_TYPE = {"alpaca": 1, "ibkr": 2}

# common.v1.TradingMode — the mode an account is registered in ('paper' / 'live').
_TRADING_MODE = {"paper": 1, "live": 2}


def _trading_mode(mode: str) -> int:
    value = _TRADING_MODE.get(mode.strip().lower())
    if value is None:
        raise ClientArgumentError(f"unsupported mode '{mode}' (expected 'paper' or 'live')")
    return value


def _order_to_dict(order: Any) -> dict[str, Any]:
    """Shape a trading.v1.Order proto into a compact JSON-safe dict for tool output."""
    return MessageToDict(order, preserving_proto_field_name=True)


def _account_to_dict(account: Any) -> dict[str, Any]:
    """Shape a trading.v1.BrokerAccount proto into a compact JSON-safe dict for tool output.

    BrokerAccount carries no credential field, so this projection can never echo submitted
    credentials (api_key/api_secret/credentials_json).
    """
    projected = MessageToDict(account, preserving_proto_field_name=True)
    # proto3 scalar bools are omitted by MessageToDict at their false zero — pin them explicitly so
    # their presence is uniform across every account (AGENT-7).
    for _bool_field in ("is_paper", "is_active", "halted", "broker_unreachable"):
        projected[_bool_field] = getattr(account, _bool_field)
    return projected


async def register_offline_account(user_id: str, display_name: str, mode: str) -> dict[str, Any]:
    """Register a new OFFLINE broker account (no credentials) via RegisterBrokerAccount.

    broker_type is BROKER_TYPE_OFFLINE (3); credentials_json is empty; mode is 'paper' or 'live'.
    Ownership is set server-side from the forwarded x-user-id.
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    trading_mode = _trading_mode(mode)
    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.RegisterBrokerAccount(
            trading_pb2.RegisterBrokerAccountRequest(
                display_name=display_name,
                broker_type=3,  # common.v1.BROKER_TYPE_OFFLINE
                credentials_json="",
                trading_mode=trading_mode,
            ),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"account": _account_to_dict(resp.account)}


async def record_offline_order(
    user_id: str,
    account_id: str,
    symbol: str,
    side: str,
    order_type: str,
    qty: float,
    client_order_id: str,
) -> dict[str, Any]:
    """Record a manual order on an OFFLINE account via TradingService.PlaceOrder (no broker submit).

    side is 'buy'/'sell'; order_type is 'market'/'limit'/… The order lands NEW with filled_qty 0
    until confirm_offline_order writes its fill.
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    side_val = _OFFLINE_SIDE.get(side.lower())
    if side_val is None:
        raise ClientArgumentError(f"invalid side {side!r}; expected 'buy' or 'sell'")
    type_val = _OFFLINE_ORDER_TYPE.get(order_type.lower())
    if type_val is None:
        raise ClientArgumentError(f"invalid order_type {order_type!r}")

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.PlaceOrder(
            trading_pb2.PlaceOrderRequest(
                symbol=symbol,
                side=side_val,
                order_type=type_val,
                qty=qty,
                account_id=account_id,
                client_order_id=client_order_id,
            ),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"order": _order_to_dict(resp)}


async def confirm_offline_order(
    user_id: str,
    order_id: str,
    filled_qty: float,
    filled_avg_price: float,
    filled_at_iso: str | None = None,
    fees: float | None = None,
) -> dict[str, Any]:
    """Confirm the fill on an OFFLINE order via TradingService.ConfirmOrder.

    The resulting status is derived server-side (NEW/PARTIALLY_FILLED/FILLED). filled_at defaults
    to now on first confirm; otherwise the previously recorded time is kept (not shown while NEW).
    fees is the order's cumulative total (>= 0); omitted keeps the recorded value, so it is sent
    only when given. Rejected for broker accounts and non-owners (server-side, order-sourced).
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    req = trading_pb2.ConfirmOrderRequest(
        order_id=order_id,
        filled_qty=filled_qty,
        filled_avg_price=filled_avg_price,
    )
    if filled_at_iso:
        ts = Timestamp()
        ts.FromDatetime(datetime.fromisoformat(filled_at_iso))
        req.filled_at.CopyFrom(ts)
    if fees is not None:
        req.fees = fees

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.ConfirmOrder(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_RPC_TIMEOUT_S
        )
    return {"order": _order_to_dict(resp)}


async def snapshot_offline_positions(
    user_id: str,
    account_id: str,
    as_of_iso: str | None,
    client_snapshot_id: str,
    positions_json: str,
) -> dict[str, Any]:
    """Submit a baseline snapshot via TradingService.SnapshotOfflinePositions (feature 163).

    positions_json is a JSON string: [{"symbol":"AAPL","qty":100,"avg_cost_per_share":150.00}, …].
    Raises ValueError on unparseable input.
    """
    import json  # noqa: PLC0415

    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    try:
        rows = json.loads(positions_json)
    except (json.JSONDecodeError, TypeError) as exc:
        raise ClientArgumentError(f"positions_json is not valid JSON: {exc}") from exc
    if not isinstance(rows, list):
        raise ClientArgumentError("positions_json must be a JSON array")

    baselines = []
    for r in rows:
        baselines.append(
            trading_pb2.PositionBaseline(
                symbol=r.get("symbol", ""),
                qty=float(r.get("qty", 0)),
                avg_cost_per_share=float(r.get("avg_cost_per_share", 0)),
            )
        )

    req = trading_pb2.SnapshotOfflinePositionsRequest(
        account_id=account_id,
        user_id=user_id,
        client_snapshot_id=client_snapshot_id,
        positions=baselines,
    )
    if as_of_iso:
        ts = Timestamp()
        ts.FromDatetime(datetime.fromisoformat(as_of_iso).astimezone(UTC))
        req.as_of.CopyFrom(ts)

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.SnapshotOfflinePositions(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_RPC_TIMEOUT_S
        )
    return MessageToDict(resp, preserving_proto_field_name=True)


async def get_order(user_id: str, order_id: str) -> dict[str, Any]:
    """Read one order via TradingService.GetOrder (read-only)."""
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.GetOrder(
            trading_pb2.GetOrderRequest(order_id=order_id),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"order": _order_to_dict(resp)}


async def list_account_orders(user_id: str, account_id: str) -> dict[str, Any]:
    """List an account's orders via TradingService.ListOrders (read-only, for reconciliation)."""
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.ListOrders(
            trading_pb2.ListOrdersRequest(user_id=user_id, account_id=account_id),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"orders": [_order_to_dict(o) for o in resp.orders]}


async def list_positions(
    user_id: str, account_id: str = "", limit: int = 0, page_token: str = ""
) -> dict[str, Any]:
    """List positions via PortfolioService.ListPositions (read-only, paginated).

    When *account_id* is empty the backend returns positions across all the
    user's accounts (broker + offline).  Pagination follows the nested
    ``PageRequest``/``PageResponse`` submessage convention.
    """
    from gen.common.v1 import common_pb2  # noqa: PLC0415
    from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc  # noqa: PLC0415

    req = portfolio_pb2.ListPositionsRequest(
        account_id=account_id,
        page=common_pb2.PageRequest(page_size=limit, page_token=page_token),
    )
    async with mtls.secure_channel(PORTFOLIO_ENDPOINT, "xstockstrat-portfolio") as channel:
        stub = portfolio_pb2_grpc.PortfolioServiceStub(channel)
        resp = await stub.ListPositions(
            req, metadata=_metadata(("x-user-id", user_id)), timeout=_RPC_TIMEOUT_S
        )
    return {
        # Zero-valued fields stay present (day_pnl 0, pct 0); unset optionals are omitted.
        "positions": [
            MessageToDict(
                p, preserving_proto_field_name=True, always_print_fields_with_no_presence=True
            )
            for p in resp.positions
        ],
        "next_page_token": resp.page.next_page_token,
    }


# ── Broker account management (feature 164) ──────────────────────────────────
# Ownership is the forwarded x-user-id (server rejects non-owners). Credentials pass through,
# encrypted at rest and never echoed (BrokerAccount has no credential field); validated server-side.


async def register_broker_account(
    user_id: str, display_name: str, broker_type: str, credentials_json: str, mode: str
) -> dict[str, Any]:
    """Register a new broker account (Alpaca/IBKR) via RegisterBrokerAccount.

    broker_type is 'alpaca' or 'ibkr'; credentials_json is the broker-specific credential blob,
    passed through verbatim; mode is 'paper' or 'live'. Ownership is set server-side from the
    forwarded x-user-id. The returned account never contains the submitted credentials.
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    bt = _BROKER_TYPE.get(broker_type.strip().lower())
    if bt is None:
        raise ClientArgumentError(
            f"unsupported broker_type '{broker_type}' (expected 'alpaca' or 'ibkr')"
        )
    trading_mode = _trading_mode(mode)

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.RegisterBrokerAccount(
            trading_pb2.RegisterBrokerAccountRequest(
                display_name=display_name,
                broker_type=bt,
                credentials_json=credentials_json,
                trading_mode=trading_mode,
            ),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"account": _account_to_dict(resp.account)}


async def update_broker_account_credentials(
    user_id: str, account_id: str, credentials_json: str
) -> dict[str, Any]:
    """Rotate a broker account's credentials via UpdateBrokerAccountCredentials.

    The backend rejects an offline account (FAILED_PRECONDITION) and invalid JSON
    (INVALID_ARGUMENT); those surface to the caller via the tool's error mapping. The returned
    account never contains the submitted credentials.
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.UpdateBrokerAccountCredentials(
            trading_pb2.UpdateBrokerAccountCredentialsRequest(
                account_id=account_id,
                credentials_json=credentials_json,
            ),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"account": _account_to_dict(resp.account)}


async def deregister_broker_account(user_id: str, account_id: str) -> dict[str, Any]:
    """Deregister (deactivate) a broker or offline account via DeregisterBrokerAccount.

    The RPC returns an empty response, so the confirmation is synthesized from the input account_id.
    Ownership is enforced server-side from the forwarded x-user-id.
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        await stub.DeregisterBrokerAccount(
            trading_pb2.DeregisterBrokerAccountRequest(account_id=account_id),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"deregistered": True, "account_id": account_id}


async def resume_broker_account(user_id: str, account_id: str, reason: str = "") -> dict[str, Any]:
    """Resume (un-halt) a broker account via ResumeAccount (feature 169).

    Clears the persisted and in-memory halt on the account so the reconciliation poller
    resumes ticking. Admin scope is enforced server-side from the forwarded x-access-scope.
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.ResumeAccount(
            trading_pb2.ResumeAccountRequest(account_id=account_id, reason=reason),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"account": _account_to_dict(resp.account)}


async def list_broker_accounts(user_id: str) -> dict[str, Any]:
    """List the caller's own accounts (broker + offline) via ListBrokerAccounts (read-only).

    Offline accounts appear as BrokerAccount rows with broker_type BROKER_TYPE_OFFLINE, so the
    single list surfaces both kinds; each entry carries its broker_type. Ownership is resolved
    server-side from the forwarded x-user-id.
    """
    from gen.trading.v1 import trading_pb2, trading_pb2_grpc  # noqa: PLC0415

    async with mtls.secure_channel(TRADING_ENDPOINT, "xstockstrat-trading") as channel:
        stub = trading_pb2_grpc.TradingServiceStub(channel)
        resp = await stub.ListBrokerAccounts(
            trading_pb2.ListBrokerAccountsRequest(),
            metadata=_metadata(("x-user-id", user_id)),
            timeout=_RPC_TIMEOUT_S,
        )
    return {"accounts": [_account_to_dict(a) for a in resp.accounts]}
