"""Owner-level universe drains shared by the live loop and the data stage (feature 368, D-21)."""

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
