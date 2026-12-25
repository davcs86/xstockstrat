"""Pipeline job handlers (feature 367); `job.db()` is a handler's only database access."""

from app.engine.job_graph import PRUNE_KIND, HandlerRegistry
from app.jobs import evaluation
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
from app.jobs.evaluation_legacy_opportunity import make_legacy_opportunity_handler
from app.jobs.evaluation_legacy_readiness import make_legacy_readiness_handler
from app.jobs.evaluation_parity import make_parity_handler
from app.jobs.evaluation_symbol import make_symbol_handler as make_eval_symbol_handler
from app.jobs.retention_prune import make_handler as make_retention_prune


def build_registry(
    settings,
    *,
    marketdata=None,
    portfolio=None,
    ingest=None,
    indicators=None,
    cfg=None,
    legacy_opportunity=None,
    legacy_readiness=None,
) -> HandlerRegistry:
    registry = HandlerRegistry()
    registry.register(PRUNE_KIND, make_retention_prune(settings))
    if all(x is not None for x in (marketdata, portfolio, ingest, cfg)):
        registry.register(
            UNIVERSE_KIND,
            make_universe_handler(settings, portfolio=portfolio, ingest=ingest, cfg=cfg),
            child_kinds=(SHARD_KIND,),
        )
        registry.register(SHARD_KIND, make_shard_handler(), child_kinds=(SYMBOL_KIND,))
        registry.register(SYMBOL_KIND, make_symbol_handler(marketdata=marketdata))
        registry.register(FINALITY_KIND, make_finality_handler(marketdata=marketdata))
    if all(x is not None for x in (marketdata, portfolio, indicators, cfg)):
        registry.register(
            evaluation.RUN_KIND,
            evaluation.make_run_handler(settings),
            child_kinds=(evaluation.SHARD_KIND,),
        )
        registry.register(
            evaluation.SHARD_KIND,
            evaluation.make_shard_handler(settings),
            child_kinds=(evaluation.SYMBOL_KIND,),
        )
        registry.register(
            evaluation.SYMBOL_KIND,
            make_eval_symbol_handler(
                settings, marketdata=marketdata, indicators=indicators, cfg=cfg
            ),
        )
        registry.register(evaluation.CLOSE_KIND, evaluation.make_close_handler(settings))
        registry.register(evaluation.DISPATCH_KIND, evaluation.make_dispatch_handler(settings))
        registry.register(evaluation.RETENTION_KIND, evaluation.make_retention_handler(settings))
        registry.register(
            evaluation.PARITY_KIND,
            make_parity_handler(settings, portfolio=portfolio, cfg=cfg),
        )
        if legacy_opportunity is not None:
            registry.register(
                evaluation.LEGACY_OPPORTUNITY_KIND,
                make_legacy_opportunity_handler(settings, port=legacy_opportunity, cfg=cfg),
            )
        if legacy_readiness is not None:
            registry.register(
                evaluation.LEGACY_READINESS_KIND,
                make_legacy_readiness_handler(settings, port=legacy_readiness),
            )
    registry.validate()
    return registry
