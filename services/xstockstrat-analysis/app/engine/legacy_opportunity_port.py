"""Feature 385 — read-only port onto the legacy opportunity compute for the parity job.

C-11 exception (design § 5): the parity job reaches the servicer's ``_compute_opportunities``
in-process with ``observe_only=True`` — it reads, never writes the queue or the rotation cursor.
The port ends with 381, when the legacy compute is retired.
"""

from dataclasses import dataclass

from app.identity import owner_metadata


@dataclass(frozen=True)
class Observation:
    signal_symbols: frozenset
    best_signal: dict
    held: frozenset
    bindings: frozenset
    live_by_symbol_capped: dict
    pool: tuple
    chunk: tuple
    range_start: int
    session_end_seconds: int
    drain_degraded: bool


class LegacyOpportunityPort:
    def __init__(self, svc):
        self._svc = svc

    async def compute_legacy(self, user_id, trace) -> tuple[list[dict], Observation]:
        """The legacy rows and what the compute saw, for ``user_id`` under trace ``trace``."""
        meta = [*owner_metadata(user_id), ("x-trace-id", trace)]
        return await self._svc._compute_opportunities(user_id, meta, observe_only=True)
