"""Symbol-level inputs of the evaluation symbol job (feature 369): one read, shared by all users."""

import hashlib
import logging
import time
from collections import OrderedDict
from datetime import UTC, timedelta

import grpc
from gen.common.v1 import common_pb2
from gen.marketdata.v1 import marketdata_pb2

from app import telemetry
from app.handlers.servicer import _fetch_historical_fundamentals_paged, _FundamentalsPageError
from app.services import sector_params

log = logging.getLogger(__name__)

# Fixed invariants (design.md § 10), not config keys.
WINDOW_DAYS = 400
BARS_PAGE_SIZE = 1000
RPC_TIMEOUT_S = 30
SECTOR_TIMEOUT_S = 10
BENCHMARK_CACHE_SIZE = 64
IDENTITY_KEY = "input_identity"

_SECTOR_WARNED = False


class InputOutage(Exception):
    """An input could not be read (transport or outage); ``input`` names it."""

    def __init__(self, input_name: str):
        super().__init__(input_name)
        self.input = input_name


def _user_of(metadata) -> str:
    return next((v for k, v in (metadata or ()) if k == "x-user-id"), "")


class JobIndicators:
    """The indicators stub for one attempt: adds the attempt's trace id to every call, remembers
    successful ``ComputeIndicator`` responses across owners and ``ExecuteFormula`` per owner."""

    def __init__(self, stub, trace: str, *, monotonic=time.monotonic):
        self._stub = stub
        self._trace = trace
        self._monotonic = monotonic
        self._compute: dict[bytes, object] = {}
        self._execute: dict[tuple[str, bytes], object] = {}

    def _meta(self, metadata):
        return [*(metadata or ()), ("x-trace-id", self._trace)]

    async def ComputeIndicator(self, request, metadata=None):
        key = request.SerializeToString(deterministic=True)
        if key in self._compute:
            telemetry.record_evaluation_indicator_call("builtin_memo_hit")
            return self._compute[key]
        telemetry.record_evaluation_indicator_call("builtin")
        resp = await self._stub.ComputeIndicator(
            request, metadata=self._meta(metadata), timeout=RPC_TIMEOUT_S
        )
        self._compute[key] = resp
        return resp

    async def ExecuteFormula(self, request, metadata=None):
        key = (_user_of(metadata), request.SerializeToString(deterministic=True))
        if key in self._execute:
            telemetry.record_evaluation_indicator_call("formula_memo_hit")
            return self._execute[key]
        telemetry.record_evaluation_indicator_call("formula")
        started = self._monotonic()
        try:
            resp = await self._stub.ExecuteFormula(request, metadata=self._meta(metadata))
        finally:
            telemetry.record_evaluation_formula_duration(self._monotonic() - started)
        if getattr(resp, "success", False):
            self._execute[key] = resp
        return resp

    async def GetFormula(self, request, metadata=None):
        telemetry.record_evaluation_indicator_call("get_formula")
        return await self._stub.GetFormula(
            request, metadata=self._meta(metadata), timeout=RPC_TIMEOUT_S
        )


def _bar_time(bar):
    return bar.time.ToDatetime(tzinfo=UTC)


def _bars_request(symbol, day_end, token=""):
    request = marketdata_pb2.GetBarsRequest(
        symbol=symbol,
        timeframe_enum=common_pb2.TIMEFRAME_1DAY,
        page=common_pb2.PageRequest(page_size=BARS_PAGE_SIZE, page_token=token),
        stored_only=True,
    )
    request.range.start.FromDatetime(day_end - timedelta(days=WINDOW_DAYS))
    request.range.end.FromDatetime(day_end)
    return request


async def _read_bars(marketdata, symbol, day_end, meta) -> list:
    bars: list = []
    token = ""
    while True:
        resp = await marketdata.GetBars(
            _bars_request(symbol, day_end, token), metadata=meta, timeout=RPC_TIMEOUT_S
        )
        bars.extend(resp.bars)
        token = resp.page.next_page_token
        if not token:
            break
    return [b for b in bars if _bar_time(b) <= day_end]


async def load_primary_bars(marketdata, symbol, day_start, day_end, meta) -> list:
    try:
        return await _read_bars(marketdata, symbol, day_end, meta)
    except grpc.RpcError as e:
        raise InputOutage("bars") from e


def has_session_bar(bars, day_start, day_end) -> bool:
    return bool(bars) and day_start <= _bar_time(bars[-1]) <= day_end


def _series_identity(series) -> dict:
    text = "".join(f"{b.time.seconds}|{b.close.hex()}\n" for b in series)
    return {
        "digest": hashlib.sha256(text.encode()).hexdigest(),
        "last_epoch": series[-1].time.seconds,
        "last_close": series[-1].close,
    }


def input_identity(symbol, bars, benchmark_bars) -> dict:
    """Per-series digest of the bars a readiness was computed from. The projection and the legacy
    port must hash the same series in the same received order, or equal inputs read as differing."""
    identity = {"P": _series_identity(bars)}
    for src, series in sorted((benchmark_bars or {}).items()):
        if series:
            identity[f"B:{src}"] = _series_identity(series)
    return identity


async def load_filings(marketdata, symbol, meta) -> list:
    try:
        return await _fetch_historical_fundamentals_paged(marketdata, symbol, meta)
    except grpc.aio.AioRpcError as e:
        if e.code() == grpc.StatusCode.NOT_FOUND:
            return []
        raise InputOutage("filings") from e
    except (grpc.RpcError, _FundamentalsPageError) as e:
        raise InputOutage("filings") from e


async def load_sector(marketdata, symbol, day_end, meta) -> int:
    global _SECTOR_WARNED
    request = marketdata_pb2.GetSectorAsOfRequest(symbol=symbol, stored_only=True)
    request.as_of.FromDatetime(day_end)
    try:
        resp = await marketdata.GetSectorAsOf(request, metadata=meta, timeout=SECTOR_TIMEOUT_S)
    except grpc.aio.AioRpcError as e:
        if e.code() != grpc.StatusCode.FAILED_PRECONDITION:
            raise InputOutage("sector") from e
        telemetry.record_evaluation_sector_unconfigured()
        if not _SECTOR_WARNED:
            _SECTOR_WARNED = True
            log.warning("evaluation: classification store not configured; default sector used")
        return sector_params.UNSPECIFIED
    except grpc.RpcError as e:
        raise InputOutage("sector") from e
    return int(resp.sector)


class BenchmarkBars:
    """A per-process LRU of fresh benchmark reads keyed ``(source_symbol, session)``."""

    def __init__(self, size: int = BENCHMARK_CACHE_SIZE):
        self._size = size
        self._entries: OrderedDict = OrderedDict()

    async def get(self, marketdata, source_symbol, session, day_start, day_end, meta) -> list:
        key = (source_symbol, session)
        if key in self._entries:
            self._entries.move_to_end(key)
            return self._entries[key]
        try:
            bars = await _read_bars(marketdata, source_symbol, day_end, meta)
        except grpc.RpcError as e:
            raise InputOutage("benchmark") from e
        if not bars:
            return []
        if not has_session_bar(bars, day_start, day_end):
            raise InputOutage("benchmark")
        self._entries[key] = bars
        if len(self._entries) > self._size:
            self._entries.popitem(last=False)
        return bars


_UNSET = object()


class SymbolInputs:
    """The lazily loaded symbol-level inputs of one attempt; a value or an outage is remembered."""

    def __init__(self, marketdata, symbol, session, day_start, day_end, meta, benchmarks):
        self._md = marketdata
        self._symbol = symbol
        self._session = session
        self._day_start = day_start
        self._day_end = day_end
        self._meta = meta
        self._benchmarks = benchmarks
        self._filings = _UNSET
        self._sector = _UNSET
        self._bench: dict[str, object] = {}

    @staticmethod
    def _resolve(value):
        if isinstance(value, InputOutage):
            raise value
        return value

    async def filings(self) -> list:
        if self._filings is _UNSET:
            try:
                self._filings = await load_filings(self._md, self._symbol, self._meta)
            except InputOutage as e:
                self._filings = e
        return self._resolve(self._filings)

    async def sector(self) -> int:
        if self._sector is _UNSET:
            try:
                self._sector = await load_sector(self._md, self._symbol, self._day_end, self._meta)
            except InputOutage as e:
                self._sector = e
        return self._resolve(self._sector)

    async def benchmark(self, source_symbol) -> list:
        if source_symbol not in self._bench:
            try:
                self._bench[source_symbol] = await self._benchmarks.get(
                    self._md,
                    source_symbol,
                    self._session,
                    self._day_start,
                    self._day_end,
                    self._meta,
                )
            except InputOutage as e:
                self._bench[source_symbol] = e
        return self._resolve(self._bench[source_symbol])
