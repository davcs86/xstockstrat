"""Pipeline job handlers (feature 367); `job.db()` is a handler's only database access."""

from app.engine.job_graph import PRUNE_KIND, HandlerRegistry
from app.jobs.data_stage import (
    FINALITY_KIND,
    SHARD_KIND,
    SYMBOL_KIND,
    UNIVERSE_KIND,
    make_finality_handler,
    make_shard_handler,
    make_symbol_handler,
    make_universe_handler,
)
from app.jobs.retention_prune import make_handler as make_retention_prune


def build_registry(settings, *, marketdata=None, portfolio=None, ingest=None) -> HandlerRegistry:
    registry = HandlerRegistry()
    registry.register(PRUNE_KIND, make_retention_prune(settings))
    if marketdata is not None and portfolio is not None and ingest is not None:
        registry.register(
            UNIVERSE_KIND,
            make_universe_handler(settings, portfolio=portfolio, ingest=ingest),
            child_kinds=(SHARD_KIND,),
        )
        registry.register(SHARD_KIND, make_shard_handler(), child_kinds=(SYMBOL_KIND,))
        registry.register(SYMBOL_KIND, make_symbol_handler(marketdata=marketdata))
        registry.register(FINALITY_KIND, make_finality_handler(marketdata=marketdata))
    registry.validate()
    return registry
