"""Feature 367 boot wiring: the two pools (F-06), gauge registration and scheduler disjointness."""

import inspect
from pathlib import Path
from unittest.mock import AsyncMock

import pytest

from app import main as app_main
from app.engine.job_graph import PRUNE_KIND, JobGraphSettings
from app.jobs import build_registry
from app.jobs.data_stage import FINALITY_KIND, SHARD_KIND, SYMBOL_KIND, UNIVERSE_KIND
from app.repositories.read_budget import control_pool_reset
from tests.conftest import RecordingStub, snapshot_watcher

APP = Path(__file__).resolve().parent.parent / "app"


@pytest.fixture
def create_pool(monkeypatch):
    mock = AsyncMock(side_effect=lambda *a, **k: object())
    monkeypatch.setattr(app_main.asyncpg, "create_pool", mock)
    return mock


@pytest.mark.parametrize(("flag", "cache"), [("true", 0), ("1", 0), ("false", 100), (None, 100)])
async def test_create_pool_disables_the_statement_cache_under_pgbouncer(
    create_pool, monkeypatch, flag, cache
):
    if flag is None:
        monkeypatch.delenv("DB_PGBOUNCER", raising=False)
    else:
        monkeypatch.setenv("DB_PGBOUNCER", flag)
    await app_main._create_pool("postgres://x", min_size=1, max_size=2)
    assert create_pool.call_args.kwargs["statement_cache_size"] == cache


async def test_control_pool_is_fixed_at_two_and_ignores_db_pool_max(create_pool, monkeypatch):
    monkeypatch.setenv("DB_POOL_MAX", "7")
    monkeypatch.setenv("DB_PGBOUNCER", "true")
    await app_main._create_pools("postgres://x")
    service, control = (c.kwargs for c in create_pool.call_args_list)
    assert (service["min_size"], service["max_size"]) == (1, 7)
    assert (control["min_size"], control["max_size"]) == (0, 2)
    assert control["reset"] is control_pool_reset
    assert service["statement_cache_size"] == control["statement_cache_size"] == 0


def test_pipeline_gauges_are_registered_after_telemetry_init():
    source = inspect.getsource(app_main.serve)
    assert source.index("init_telemetry(") < source.index("register_pipeline_gauges(")


def test_the_job_graph_is_disjoint_from_the_durable_scheduler():
    files = [
        APP / "engine" / "job_graph.py",
        APP / "repositories" / "pipeline_jobs.py",
        APP / "engine" / "data_stage_ensure.py",
        APP / "engine" / "evaluation_ensure.py",
        *sorted((APP / "jobs").rglob("*.py")),
    ]
    for path in files:
        text = path.read_text()
        assert "job_schedule" not in text and "DurableSchedule" not in text, path.name


_STAGE_KINDS = {UNIVERSE_KIND, SHARD_KIND, SYMBOL_KIND, FINALITY_KIND}


def test_build_registry_registers_the_stage_kinds_only_with_all_three_stubs():
    settings = JobGraphSettings(snapshot_watcher())
    assert build_registry(settings).kinds() == (PRUNE_KIND,)
    stubs = {
        "marketdata": RecordingStub(),
        "portfolio": RecordingStub(),
        "ingest": RecordingStub(),
        "cfg": snapshot_watcher(),
    }
    full = build_registry(settings, **stubs)
    assert set(full.kinds()) == {PRUNE_KIND, *_STAGE_KINDS}
    assert full.child_kinds(UNIVERSE_KIND) == (SHARD_KIND,)
    assert full.child_kinds(SHARD_KIND) == (SYMBOL_KIND,)
    assert full.child_kinds(SYMBOL_KIND) == full.child_kinds(FINALITY_KIND) == ()
    for missing in stubs:
        partial = {k: v for k, v in stubs.items() if k != missing}
        assert build_registry(settings, **partial).kinds() == (PRUNE_KIND,)


def test_serve_shares_one_job_repository_and_passes_both_ensures():
    source = inspect.getsource(app_main.serve)
    assert source.count("PipelineJobsRepository(") == 1
    assert "DataStageRuns(db_pool)" in source
    flat = "".join(source.split())
    assert "EvaluationEnsure(pipeline_repo,EvaluationRuns(db_pool,pipeline_repo)" in flat
    assert "data_stage_ensure.tick" in source and "evaluation_ensure.tick" in source
    assert "ensures=ensures" in source
    assert "indicators=servicer._indicators" in source and "cfg=cfg_watcher" in source
