"""Feature 368 — the shared universe drains (D-21) and the unchanged live-loop wrappers (AC-32)."""

import logging
from types import SimpleNamespace

import pytest
from gen.ingest.v1 import ingest_pb2

from app.engine import universe_reads
from app.engine.universe_reads import UniverseReadError, drain_signals, drain_watchlist
from app.handlers.servicer import _drain_positions_paged
from app.identity import SYSTEM_READ_META
from tests.conftest import RecordingStub
from tests.test_live_loop import _make_loop
from tests.test_live_loop_telemetry import metric_reader, metric_sum  # noqa: F401

_SCOPE = ingest_pb2.SIGNAL_SCOPE_SYSTEM
_META = [("x-user-id", "u-1")]


def _page(token):
    return SimpleNamespace(next_page_token=token)


def _sig_pages(n, *, pending=False):
    """A QuerySignals responder over ``n`` pages; page ``i`` holds symbol ``s<i>``."""

    def respond(req):
        i = int(req.page.page_token or 0)
        last = i == n - 1
        token = str(i + 1) if (not last or pending) else ""
        return SimpleNamespace(signals=[SimpleNamespace(symbol=f" s{i} ")], page=_page(token))

    return respond


def _wl_pages(n, *, pending=False):
    def respond(req):
        i = int(req.page.page_token or 0)
        last = i == n - 1
        token = str(i + 1) if (not last or pending) else ""
        wl = SimpleNamespace(bindings=[], symbols=[f"w{i}"])
        return SimpleNamespace(watchlists=[wl], page=_page(token))

    return respond


def _binding(symbol, delisted=False):
    return SimpleNamespace(symbol=symbol, HasField=lambda f: delisted and f == "delisted")


def _timeouts(stub, method):
    return [c.kwargs.get("timeout", "absent") for c in getattr(stub, method).await_args_list]


async def test_drain_signals_returns_normalised_union():
    stub = RecordingStub({"QuerySignals": _sig_pages(3)})
    assert await drain_signals(stub, _META, _SCOPE) == {"S0", "S1", "S2"}
    assert [c[2] for c in stub.of("QuerySignals")] == [_META] * 3


async def test_drain_watchlist_returns_normalised_union():
    stub = RecordingStub({"ListWatchlists": _wl_pages(2)})
    assert await drain_watchlist(stub, _META) == {"W0", "W1"}


async def test_rpc_error_on_page_two_carries_page_one():
    pages = _sig_pages(3)
    calls = {"n": 0}

    def respond(req):
        calls["n"] += 1
        if calls["n"] == 2:
            raise RuntimeError("ingest down")
        return pages(req)

    stub = RecordingStub({"QuerySignals": respond})
    with pytest.raises(UniverseReadError) as exc:
        await drain_signals(stub, _META, _SCOPE)
    assert exc.value.reason == "rpc"
    assert exc.value.partial == {"S0"}
    assert isinstance(exc.value.__cause__, RuntimeError)


async def test_watchlist_rpc_error_on_page_two_carries_page_one():
    pages = _wl_pages(3)
    calls = {"n": 0}

    def respond(req):
        calls["n"] += 1
        if calls["n"] == 2:
            raise RuntimeError("portfolio down")
        return pages(req)

    stub = RecordingStub({"ListWatchlists": respond})
    with pytest.raises(UniverseReadError) as exc:
        await drain_watchlist(stub, _META)
    assert (exc.value.reason, exc.value.partial) == ("rpc", {"W0"})


async def test_fifty_one_pages_raise_page_cap_with_fifty_pages():
    stub = RecordingStub({"QuerySignals": _sig_pages(51)})
    with pytest.raises(UniverseReadError) as exc:
        await drain_signals(stub, _META, _SCOPE)
    assert exc.value.reason == "page_cap"
    assert exc.value.partial == {f"S{i}" for i in range(universe_reads.DRAIN_PAGES)}
    wl = RecordingStub({"ListWatchlists": _wl_pages(51)})
    with pytest.raises(UniverseReadError) as exc:
        await drain_watchlist(wl, _META)
    assert exc.value.reason == "page_cap"
    assert len(exc.value.partial) == universe_reads.DRAIN_PAGES


async def test_exactly_fifty_pages_return_normally():
    stub = RecordingStub({"QuerySignals": _sig_pages(universe_reads.DRAIN_PAGES)})
    assert len(await drain_signals(stub, _META, _SCOPE)) == universe_reads.DRAIN_PAGES
    wl = RecordingStub({"ListWatchlists": _wl_pages(universe_reads.DRAIN_PAGES)})
    assert len(await drain_watchlist(wl, _META)) == universe_reads.DRAIN_PAGES


async def test_timeout_keyword_only_when_given():
    stub = RecordingStub({"QuerySignals": _sig_pages(2)})
    await drain_signals(stub, _META, _SCOPE, timeout=10)
    assert _timeouts(stub, "QuerySignals") == [10, 10]
    stub = RecordingStub({"QuerySignals": _sig_pages(2)})
    await drain_signals(stub, _META, _SCOPE)
    assert _timeouts(stub, "QuerySignals") == ["absent", "absent"]
    wl = RecordingStub({"ListWatchlists": _wl_pages(2)})
    await drain_watchlist(wl, _META, timeout=10)
    assert _timeouts(wl, "ListWatchlists") == [10, 10]
    wl = RecordingStub({"ListWatchlists": _wl_pages(2)})
    await drain_watchlist(wl, _META)
    assert _timeouts(wl, "ListWatchlists") == ["absent", "absent"]


async def test_delisted_binding_left_out_and_symbols_fallback():
    resp = SimpleNamespace(
        watchlists=[
            SimpleNamespace(bindings=[_binding("aaa"), _binding("bbb", delisted=True)], symbols=[]),
            SimpleNamespace(bindings=[], symbols=["ccc"]),
        ],
        page=_page(""),
    )
    stub = RecordingStub({"ListWatchlists": resp})
    assert await drain_watchlist(stub, _META) == {"AAA", "CCC"}


async def test_ac32_watchlist_page_cap_through_wrapper_is_silent(metric_reader, caplog):  # noqa: F811
    loop = _make_loop()
    loop._portfolio = RecordingStub({"ListWatchlists": _wl_pages(51)})
    with caplog.at_level(logging.WARNING):
        out = await loop._drain_watchlist("o-1")
    assert out == {f"W{i}" for i in range(universe_reads.DRAIN_PAGES)}
    assert metric_sum(metric_reader, "analysis.live_loop.drain_failures") == 0
    assert not [r for r in caplog.records if r.levelno >= logging.WARNING]


async def test_rpc_failure_through_wrappers_returns_partial_and_counts(metric_reader, caplog):  # noqa: F811
    loop = _make_loop()
    wl_pages, sig_pages = _wl_pages(3), _sig_pages(3)
    n = {"wl": 0, "sig": 0}

    def wl(req):
        n["wl"] += 1
        if n["wl"] == 2:
            raise RuntimeError("portfolio down")
        return wl_pages(req)

    def sig(req):
        n["sig"] += 1
        if n["sig"] == 2:
            raise RuntimeError("ingest down")
        return sig_pages(req)

    loop._portfolio = RecordingStub({"ListWatchlists": wl})
    loop._ingest = RecordingStub({"QuerySignals": sig})
    with caplog.at_level(logging.WARNING):
        assert await loop._drain_watchlist("o-1") == {"W0"}
        assert await loop._drain_system_signals() == {"S0"}
    assert metric_sum(metric_reader, "analysis.live_loop.drain_failures", source="watchlist") == 1
    assert metric_sum(metric_reader, "analysis.live_loop.drain_failures", source="signals") == 1
    msgs = [r.getMessage() for r in caplog.records if r.levelno == logging.WARNING]
    assert "live_loop: ListWatchlists(o-1) failed: portfolio down" in msgs
    assert "live_loop: QuerySignals failed: ingest down" in msgs
    assert loop._ingest.of("QuerySignals")[0][2] == list(SYSTEM_READ_META)


async def test_drain_positions_paged_timeout_keyword():
    resp = SimpleNamespace(positions=[], page=_page(""))
    stub = RecordingStub({"ListPositions": resp})
    await _drain_positions_paged(stub, "u-1", _META)
    assert _timeouts(stub, "ListPositions") == ["absent"]
    pages = iter(["1", ""])
    stub = RecordingStub(
        {"ListPositions": lambda req: SimpleNamespace(positions=[], page=_page(next(pages)))}
    )
    await _drain_positions_paged(stub, "u-1", _META, timeout=10)
    assert _timeouts(stub, "ListPositions") == [10, 10]


# ── feature 385 — folding drains (Step 6/7; AC-1, AC-6, AC-7) ────────────────────────────────────


def _sig(symbol, conviction, headline, source="news", direction="buy"):
    return ingest_pb2.ExternalSignal(
        symbol=symbol, conviction=conviction, headline=headline, source=source, direction=direction
    )


def _sig_responder(pages_of_signals, *, pending=False):
    def respond(req):
        i = int(req.page.page_token or 0)
        last = i == len(pages_of_signals) - 1
        token = str(i + 1) if (not last or pending) else ""
        return SimpleNamespace(signals=pages_of_signals[i], page=_page(token))

    return respond


async def test_signal_snapshot_folds_max_conviction_first_seen_and_fundsignal():
    from app.engine.universe_reads import Best, drain_signal_snapshot

    pages = [
        [_sig("aapl", 0.4, "A"), _sig("AAPL", 0.7, "B", direction="sell")],
        [_sig("AAPL", 0.7, "C", source="fundamentals"), _sig("msft", 0.2, "M", "fundamentals")],
    ]
    stub = RecordingStub({"QuerySignals": _sig_responder(pages)})
    folded, truncated = await drain_signal_snapshot(
        stub, _META, _SCOPE, fundsignal_slug="fundamentals"
    )
    assert truncated is False
    assert folded["AAPL"] == Best(0.7, "sell", "B", True)
    assert folded["MSFT"] == Best(0.2, "buy", "M", True)


async def test_signal_snapshot_page_cap_returns_partial_truncated(monkeypatch):
    from app.engine.universe_reads import drain_signal_snapshot

    monkeypatch.setattr(universe_reads, "DRAIN_PAGES", 2)
    pages = [[_sig("A", 0.1, "a")], [_sig("B", 0.2, "b")], [_sig("C", 0.3, "c")]]
    stub = RecordingStub({"QuerySignals": _sig_responder(pages)})
    folded, truncated = await drain_signal_snapshot(stub, _META, _SCOPE, fundsignal_slug="f")
    assert truncated is True
    assert set(folded) == {"A", "B"}


async def test_signal_snapshot_rpc_error_carries_partial_fold():
    from app.engine.universe_reads import drain_signal_snapshot

    pages = [[_sig("A", 0.1, "a")], [_sig("B", 0.2, "b")]]
    inner = _sig_responder(pages)
    calls = {"n": 0}

    def respond(req):
        calls["n"] += 1
        if calls["n"] == 2:
            raise RuntimeError("ingest down")
        return inner(req)

    stub = RecordingStub({"QuerySignals": respond})
    with pytest.raises(UniverseReadError) as exc:
        await drain_signal_snapshot(stub, _META, _SCOPE, fundsignal_slug="f")
    assert exc.value.reason == "rpc"
    assert set(exc.value.partial) == {"A"}


def _wl(bindings=(), symbols=()):
    return SimpleNamespace(bindings=list(bindings), symbols=list(symbols))


def _wb(symbol, strategy_id, delisted=False):
    return SimpleNamespace(
        symbol=symbol, strategy_id=strategy_id, HasField=lambda f: delisted and f == "delisted"
    )


async def test_bindings_normalized_and_deduplicated_across_watchlists():
    from app.engine.universe_reads import drain_watchlist_bindings

    w1 = _wl([_wb("aapl", "sma-cross"), _wb("DEAD", "x", delisted=True)])
    w2 = _wl([_wb("AAPL", "sma-cross"), _wb("tsla", "")])
    stub = RecordingStub(
        {"ListWatchlists": lambda req: SimpleNamespace(watchlists=[w1, w2], page=_page(""))}
    )
    symbols, bindings = await drain_watchlist_bindings(stub, _META)
    assert bindings == {("AAPL", "sma-cross"), ("TSLA", "")}
    assert symbols == {"AAPL", "TSLA"}


async def test_watchlist_without_bindings_stores_unbound_symbols():
    from app.engine.universe_reads import drain_watchlist_bindings

    stub = RecordingStub(
        {
            "ListWatchlists": lambda req: SimpleNamespace(
                watchlists=[_wl(symbols=["NVDA", "amd"])], page=_page("")
            )
        }
    )
    symbols, bindings = await drain_watchlist_bindings(stub, _META)
    assert bindings == {("NVDA", ""), ("AMD", "")}
    assert symbols == {"NVDA", "AMD"}


async def test_set_drains_unchanged_by_folding_drains():
    sig = RecordingStub({"QuerySignals": _sig_pages(2)})
    wl = RecordingStub({"ListWatchlists": _wl_pages(2)})
    assert await drain_signals(sig, _META, _SCOPE) == {"S0", "S1"}
    assert await drain_watchlist(wl, _META) == {"W0", "W1"}
