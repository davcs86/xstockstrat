"""
xstockstrat-analysis — Strategy scoring and backtesting service.

Ports:
  GRPC_PORT (50056)  — gRPC (HTTP/2), internal service-to-service
"""

import asyncio
import logging
import os
import signal

import asyncpg
import grpc
from gen.analysis.v1 import analysis_pb2_grpc
from gen.analysis.v1.analysis_pb2 import DESCRIPTOR as ANALYSIS_DESCRIPTOR
from grpc_reflection.v1alpha import reflection

from app import mtls
from app.config.watcher import ConfigWatcher
from app.handlers.servicer import AnalysisServicer
from app.repositories.read_budget import control_pool_reset
from app.supervision import spawn
from app.telemetry import init_telemetry, register_pipeline_gauges, server_interceptors

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
log = logging.getLogger(__name__)

GRPC_PORT = os.environ.get("GRPC_PORT", "50056")
CONFIG_ENDPOINT = os.environ.get("CONFIG_ENDPOINT", "xstockstrat-config:50060")
MARKETDATA_ENDPOINT = os.environ.get("MARKETDATA_ENDPOINT", "xstockstrat-marketdata:50053")
INDICATORS_ENDPOINT = os.environ.get("INDICATORS_ENDPOINT", "xstockstrat-indicators:50054")
INGEST_ENDPOINT = os.environ.get("INGEST_ENDPOINT", "xstockstrat-ingest:50055")
LEDGER_ENDPOINT = os.environ.get("LEDGER_ENDPOINT", "xstockstrat-ledger:50057")
NOTIFY_ENDPOINT = os.environ.get("NOTIFY_ENDPOINT", "xstockstrat-notify:50059")
PORTFOLIO_ENDPOINT = os.environ.get("PORTFOLIO_ENDPOINT", "xstockstrat-portfolio:50052")
TRADING_ENDPOINT = os.environ.get("TRADING_ENDPOINT", "xstockstrat-trading:50051")
DATABASE_URL = os.environ.get("DATABASE_URL", "")


async def _create_pool(dsn, **kwargs):
    return await asyncpg.create_pool(
        dsn,
        # Under PgBouncer transaction mode asyncpg's prepared-statement cache must be disabled
        # (unsafe when consecutive queries land on different backend connections).
        statement_cache_size=0 if os.environ.get("DB_PGBOUNCER") in ("true", "1") else 100,
        **kwargs,
    )


async def _create_pools(dsn):
    """The service pool and the pipeline job graph's control pool (fixed size, not env-tunable)."""
    pool = await _create_pool(dsn, min_size=1, max_size=int(os.environ.get("DB_POOL_MAX", "2")))
    control_pool = await _create_pool(dsn, min_size=0, max_size=2, reset=control_pool_reset)
    return pool, control_pool


async def serve():
    init_telemetry()
    register_pipeline_gauges()

    cfg_watcher = ConfigWatcher(endpoint=CONFIG_ENDPOINT, namespace="analysis")
    await cfg_watcher.wait_for_snapshot(timeout_seconds=90)
    log.info("config snapshot received")

    # WatchConfig is per-namespace, so fundsignal's live marketdata.fundamentals.provider read
    # (the FMP-budget cap, re-read each cycle) needs its own marketdata subscription.
    md_cfg_watcher = ConfigWatcher(endpoint=CONFIG_ENDPOINT, namespace="marketdata")
    await md_cfg_watcher.wait_for_snapshot(timeout_seconds=90)
    log.info("marketdata config snapshot received")

    db_pool = control_pool = None
    if DATABASE_URL:
        db_pool, control_pool = await _create_pools(DATABASE_URL)
        log.info("analysis DB pools created")

    servicer = AnalysisServicer(
        config_watcher=cfg_watcher,
        marketdata_channel=grpc.aio.secure_channel(
            MARKETDATA_ENDPOINT,
            mtls.channel_credentials(),
            options=[("grpc.max_receive_message_length", 8 * 1024 * 1024)]
            + mtls.target_override("xstockstrat-marketdata"),
        ),
        indicators_channel=grpc.aio.secure_channel(
            INDICATORS_ENDPOINT,
            mtls.channel_credentials(),
            options=mtls.target_override("xstockstrat-indicators"),
        ),
        ingest_channel=grpc.aio.secure_channel(
            INGEST_ENDPOINT,
            mtls.channel_credentials(),
            options=mtls.target_override("xstockstrat-ingest"),
        ),
        ledger_channel=grpc.aio.secure_channel(
            LEDGER_ENDPOINT,
            mtls.channel_credentials(),
            options=mtls.target_override("xstockstrat-ledger"),
        ),
        db_pool=db_pool,
        notify_channel=grpc.aio.secure_channel(
            NOTIFY_ENDPOINT,
            mtls.channel_credentials(),
            options=mtls.target_override("xstockstrat-notify"),
        ),
        portfolio_channel=grpc.aio.secure_channel(
            PORTFOLIO_ENDPOINT,
            mtls.channel_credentials(),
            options=mtls.target_override("xstockstrat-portfolio"),
        ),
        trading_channel=grpc.aio.secure_channel(
            TRADING_ENDPOINT,
            mtls.channel_credentials(),
            options=mtls.target_override("xstockstrat-trading"),
        ),
    )

    # ── gRPC server ────────────────────────────────────────────────────────
    grpc_server = grpc.aio.server(interceptors=server_interceptors())
    analysis_pb2_grpc.add_AnalysisServiceServicer_to_server(servicer, grpc_server)

    service_names = (
        ANALYSIS_DESCRIPTOR.services_by_name["AnalysisService"].full_name,
        reflection.SERVICE_NAME,
    )
    reflection.enable_server_reflection(service_names, grpc_server)

    grpc_server.add_secure_port(f"[::]:{GRPC_PORT}", mtls.server_credentials())
    log.info("analysis gRPC service starting on port %s", GRPC_PORT)
    await grpc_server.start()

    def handle_shutdown(sig, _):
        asyncio.get_event_loop().create_task(grpc_server.stop(grace=5))

    signal.signal(signal.SIGINT, handle_shutdown)
    signal.signal(signal.SIGTERM, handle_shutdown)

    # ── Live strategy→alert evaluation loop ──────────────────────────────────
    if db_pool is not None:
        # ── Hydrate persisted strategy scores ──
        # Best-effort — a hydrate failure never blocks startup.
        try:
            await servicer.hydrate_scores()
            log.info("strategy scores hydrated from DB")
        except Exception as e:
            log.warning("failed to hydrate strategy scores: %s", e)

        # Background: the recompute may page fundamentals, so it must not delay the live loop.
        async def _boot_recompute():
            try:
                n = await servicer.recompute_unscored_pairs()
                log.info("boot recompute: %d ambiguous strategy score pairs", n)
            except Exception as e:
                log.warning("failed boot recompute of strategy scores: %s", e)

        spawn(_boot_recompute(), "boot-recompute", forever=False)

        from app.engine.data_stage_ensure import DataStageEnsure, DataStageRuns
        from app.engine.job_graph import JobGraphSettings, JobGraphWorker
        from app.engine.live_loop import _LIVE_CALL_TIMEOUT_S, ClosedBarCutoff, LiveEvaluationLoop
        from app.repositories.strategy_cooldowns import StrategyCooldownsRepository
        from app.services.evaluator import StrategyEvaluator

        pipeline_settings = JobGraphSettings(cfg_watcher)
        live_loop = LiveEvaluationLoop(
            config_watcher=cfg_watcher,
            db_pool=db_pool,
            marketdata_stub=servicer._marketdata,
            ingest_stub=servicer._ingest,
            notify_stub=servicer._notify,
            ledger_stub=servicer._ledger,
            evaluator=StrategyEvaluator(
                servicer._indicators, (), call_timeout_s=_LIVE_CALL_TIMEOUT_S
            ),
            cooldowns_repo=StrategyCooldownsRepository(db_pool),
            portfolio_stub=servicer._portfolio,
            cutoff=ClosedBarCutoff(servicer._marketdata, DataStageRuns(db_pool), pipeline_settings),
        )
        # ── Hydrate persisted re-entry cooldowns ──
        # Best-effort — a failure never blocks startup.
        try:
            await live_loop.hydrate_cooldowns()
            log.info("strategy cooldowns hydrated from DB")
        except Exception as e:
            log.warning("failed to hydrate strategy cooldowns: %s", e)
        spawn(live_loop.run_forever(), "live-loop", forever=True)
        log.info("live evaluation loop started")

        # ── Boot-time entry-time backfill for exit-cooldown ──
        # Non-blocking — runs concurrently with run_forever(), never delays server start.
        from app.engine.entry_backfill import run_once as backfill_entry_times

        spawn(
            backfill_entry_times(live_loop, db_pool, servicer._trading, cfg_watcher),
            "entry-backfill",
            forever=False,
        )
        log.info("entry-time backfill task started")

        # ── Fundamentals signal producer ──
        from app.engine.fundsignal_loop import FundamentalsSignalLoop

        fundsignal_loop = FundamentalsSignalLoop(
            config_watcher=cfg_watcher,
            db_pool=db_pool,
            marketdata_stub=servicer._marketdata,
            ingest_stub=servicer._ingest,
            portfolio_stub=servicer._portfolio,
            indicators_stub=servicer._indicators,
            notify_stub=servicer._notify,
            ledger_stub=servicer._ledger,
            md_config_watcher=md_cfg_watcher,
        )
        servicer._fundsignal_loop = fundsignal_loop
        spawn(fundsignal_loop.run_forever(), "fundsignal-loop", forever=True)
        log.info("fundamentals signal producer loop started")

        # ── Order-snapshot + P&L pattern consumer ──
        # Non-blocking — never delays server start.
        from app.engine.pnl_pattern_consumer import PnLPatternConsumer, SnapshotComposer

        pnl_pattern_consumer = PnLPatternConsumer(
            db_pool=db_pool,
            ledger_stub=servicer._ledger,
            config_watcher=cfg_watcher,
            composer=SnapshotComposer(
                marketdata_stub=servicer._marketdata,
                indicators_stub=servicer._indicators,
                ingest_stub=servicer._ingest,
            ),
        )
        spawn(pnl_pattern_consumer.run_forever(), "pnl-pattern-consumer", forever=True)
        log.info("pnl pattern consumer started")

        # ── Opportunity queue daily refresh ──
        spawn(servicer.run_opportunity_refresh_forever(), "opportunity-refresh", forever=True)
        log.info("opportunity queue daily refresh started")

        # ── Readiness materializer (feature 180) ──
        # Self-gates on analysis.readiness_materializer.enabled (default OFF), so an unconditional
        # spawn is safe (mirrors the other loops); pre-warms watchlist readiness rows.
        spawn(servicer.run_readiness_materializer_forever(), "readiness-materializer", forever=True)
        log.info("readiness materializer started")

        # ── Template intent reconcile sweep (feature 224) ──
        spawn(servicer.run_template_intent_sweep_forever(), "template-intent-sweep", forever=True)
        log.info("template intent sweep started")

        # ── Pipeline job graph (feature 367) ──
        from app.engine.evaluation_ensure import EvaluationEnsure, EvaluationRuns
        from app.engine.legacy_opportunity_port import LegacyOpportunityPort
        from app.engine.legacy_readiness_port import LegacyReadinessPort
        from app.jobs import build_registry, evaluation
        from app.repositories.pipeline_jobs import PipelineJobsRepository

        pipeline_repo = PipelineJobsRepository(control_pool)
        data_stage_ensure = DataStageEnsure(
            pipeline_repo, DataStageRuns(db_pool), servicer._marketdata, pipeline_settings
        )
        registry = build_registry(
            pipeline_settings,
            marketdata=servicer._marketdata,
            portfolio=servicer._portfolio,
            ingest=servicer._ingest,
            indicators=servicer._indicators,
            cfg=cfg_watcher,
            legacy_opportunity=LegacyOpportunityPort(servicer),
            legacy_readiness=LegacyReadinessPort(servicer),
        )
        evaluation_ensure = EvaluationEnsure(
            pipeline_repo, EvaluationRuns(db_pool, pipeline_repo), pipeline_settings
        )
        ensures = (data_stage_ensure.tick,)
        if evaluation.RUN_KIND in registry.kinds():
            ensures = (data_stage_ensure.tick, evaluation_ensure.tick)
        pipeline_worker = JobGraphWorker(
            pipeline_repo, db_pool, pipeline_settings, registry, ensures=ensures
        )
        pipeline_worker.start_listening()
        spawn(pipeline_worker.run_claim_forever(), "pipeline-claim", forever=True)
        spawn(pipeline_worker.run_maintenance_forever(), "pipeline-maintenance", forever=True)
        spawn(pipeline_worker.run_heartbeat_forever(), "pipeline-heartbeat", forever=True)
        log.info("pipeline job graph worker started")

    await grpc_server.wait_for_termination()


if __name__ == "__main__":
    asyncio.run(serve())
