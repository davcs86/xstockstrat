"""Owner-level universe drains shared by the live loop and the data stage (feature 368, D-21)."""

from dataclasses import dataclass

from gen.common.v1 import common_pb2
from gen.ingest.v1 import ingest_pb2
from gen.portfolio.v1 import portfolio_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from app.handlers.servicer import _normalize_symbol

DRAIN_PAGES = 50  # max pages when draining owner-scoped positions/watchlists/signals per cycle
DRAIN_PAGE_SIZE = 1000


class UniverseReadError(Exception):
    """A drain that stopped early: ``partial`` is the set read so far, ``reason`` is ``rpc`` or
    ``page_cap``."""

    def __init__(self, partial: set, reason: str):
        super().__init__(reason)
        self.partial = partial
        self.reason = reason


def _call_kwargs(meta, timeout):
    return {"metadata": meta} if timeout is None else {"metadata": meta, "timeout": timeout}


async def drain_signals(ingest, meta, scope, *, timeout=None) -> set:
    """Active-signal symbols (normalized) for one identity/scope."""
    now = Timestamp()
    now.GetCurrentTime()
    window = common_pb2.TimeRange(start=now, end=now)
    out: set = set()
    page_token = ""
    for _ in range(DRAIN_PAGES):
        try:
            resp = await ingest.QuerySignals(
                ingest_pb2.QuerySignalsRequest(
                    active_window=window,
                    page=common_pb2.PageRequest(page_size=DRAIN_PAGE_SIZE, page_token=page_token),
                    scope=scope,
                ),
                **_call_kwargs(meta, timeout),
            )
        except Exception as e:  # best-effort — no grpc import here
            raise UniverseReadError(out, "rpc") from e
        out.update(_normalize_symbol(s.symbol) for s in resp.signals)
        page_token = resp.page.next_page_token
        if not page_token:
            return out
    raise UniverseReadError(out, "page_cap")


async def drain_watchlist(portfolio, meta, *, timeout=None) -> set:
    """Watchlisted symbols (normalized) across the caller's watchlists: the ``bindings`` (a delisted
    one left out), else the deprecated flat ``symbols`` mirror."""
    out: set = set()
    page_token = ""
    for _ in range(DRAIN_PAGES):
        try:
            resp = await portfolio.ListWatchlists(
                portfolio_pb2.ListWatchlistsRequest(
                    page=common_pb2.PageRequest(page_size=DRAIN_PAGE_SIZE, page_token=page_token),
                ),
                **_call_kwargs(meta, timeout),
            )
        except Exception as e:
            raise UniverseReadError(out, "rpc") from e
        for wl in resp.watchlists:
            if wl.bindings:
                out.update(
                    _normalize_symbol(b.symbol) for b in wl.bindings if not b.HasField("delisted")
                )
            else:
                out.update(_normalize_symbol(s) for s in wl.symbols)
        page_token = resp.page.next_page_token
        if not page_token:
            return out
    raise UniverseReadError(out, "page_cap")


@dataclass(frozen=True)
class Best:
    """Feature 385 — a symbol's max-conviction active signal plus the fundsignal flag."""

    conviction: float
    direction: str
    headline: str
    fundsignal: bool


async def drain_signal_snapshot(
    ingest, meta, scope, *, fundsignal_slug, timeout=None
) -> tuple[dict[str, Best], bool]:
    """Per-symbol fold of one identity/scope's active signals → ``(folded, truncated)``.

    Strict ``>`` from -1.0 in drain order, as the legacy queue folds (servicer ``_best_sig_conv``);
    ``fundsignal`` is folded over every active signal, not only the best. A page cap keeps the
    partial fold; an RPC error raises ``UniverseReadError`` whose ``partial`` is the fold so far."""
    now = Timestamp()
    now.GetCurrentTime()
    window = common_pb2.TimeRange(start=now, end=now)
    best: dict[str, tuple[float, str, str]] = {}
    fund: dict[str, bool] = {}

    def folded() -> dict[str, Best]:
        return {s: Best(c, d, h, fund.get(s, False)) for s, (c, d, h) in best.items()}

    page_token = ""
    for _ in range(DRAIN_PAGES):
        try:
            resp = await ingest.QuerySignals(
                ingest_pb2.QuerySignalsRequest(
                    active_window=window,
                    page=common_pb2.PageRequest(page_size=DRAIN_PAGE_SIZE, page_token=page_token),
                    scope=scope,
                ),
                **_call_kwargs(meta, timeout),
            )
        except Exception as e:  # best-effort — no grpc import here
            raise UniverseReadError(folded(), "rpc") from e
        for s in resp.signals:
            sym = _normalize_symbol(s.symbol)
            fund[sym] = fund.get(sym, False) or s.source == fundsignal_slug
            if s.conviction > best.get(sym, (-1.0, "", ""))[0]:
                best[sym] = (s.conviction, s.direction, s.headline)
        page_token = resp.page.next_page_token
        if not page_token:
            return folded(), False
    return folded(), True


async def drain_watchlist_bindings(portfolio, meta, *, timeout=None) -> tuple[set, set]:
    """Feature 385 — ``(symbols, bindings)`` in one normalized pass: each non-delisted binding's
    ``(symbol, strategy_id)``, else the flat mirror's symbols with ``strategy_id = ""``."""
    symbols: set = set()
    bindings: set = set()
    page_token = ""
    for _ in range(DRAIN_PAGES):
        try:
            resp = await portfolio.ListWatchlists(
                portfolio_pb2.ListWatchlistsRequest(
                    page=common_pb2.PageRequest(page_size=DRAIN_PAGE_SIZE, page_token=page_token),
                ),
                **_call_kwargs(meta, timeout),
            )
        except Exception as e:
            raise UniverseReadError(symbols, "rpc") from e
        for wl in resp.watchlists:
            if wl.bindings:
                pairs = [
                    (_normalize_symbol(b.symbol), b.strategy_id)
                    for b in wl.bindings
                    if not b.HasField("delisted")
                ]
            else:
                pairs = [(_normalize_symbol(s), "") for s in wl.symbols]
            for n, sid in pairs:
                symbols.add(n)
                bindings.add((n, sid))
        page_token = resp.page.next_page_token
        if not page_token:
            return symbols, bindings
    raise UniverseReadError(symbols, "page_cap")
