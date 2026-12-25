"""Feature 369 evaluation ensure (design.md § 2 steps 0-8): run rows, passes, done, closing."""

import asyncio
import logging
from datetime import UTC, date, datetime, time, timedelta
from zoneinfo import ZoneInfo

import pytest

from app.engine.evaluation_ensure import (
    EvaluationEnsure,
    EvaluationRuns,
    aux_job,
    close_job,
    run_job,
)
from app.engine.job_graph import JobGraphSettings
from app.jobs.evaluation import (
    CLOSE_KIND,
    DISPATCH_KIND,
    LEGACY_OPPORTUNITY_KIND,
    LEGACY_READINESS_KIND,
    PARITY_KIND,
    RETENTION_KIND,
    RUN_KIND,
    SYMBOL_KIND,
)
from app.repositories.pipeline_jobs import PipelineJobsRepository
from tests import test_telemetry
from tests.conftest import (
    FakeJobRepo,
    insert_pipeline_job,
    seed_marker,
    seed_session,
    snapshot_watcher,
)
from tests.test_pipeline_telemetry import _points

metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
S25 = date(2026, 11, 25)
S30 = date(2026, 11, 30)
T0 = datetime(2026, 11, 27, 22, 0, tzinfo=UTC)
NEW_YORK = ZoneInfo("America/New_York")


class FakeEvaluationRuns:
    """An in-memory ``EvaluationRuns`` whose database clock is ``now()``; it enqueues into
    ``repo`` through the module's job specs, so lanes, keys and run ids are the real ones."""

    def __init__(self, repo, now):
        self.repo, self.now = repo, now
        self.stage: dict = {}
        self.runs: dict = {}
        self.parity: set = set()
        self.legacy: set = set()  # (session, aspect) rows of analysis.evaluation_legacy_parity
        self.pending_value = 0
        self.first_bar = None
        self.calls: list[str] = []

    def seed_stage(self, session, *, done_at=None, pass_created_at=None):
        self.stage[session] = {
            "pass_created_at": pass_created_at or self.now(),
            "done_at": done_at,
        }

    def seed_run(
        self,
        session,
        *,
        p=1,
        pass_age=timedelta(0),
        done=False,
        unevaluated=0,
        close_round=1,
        closed=False,
    ):
        self.runs[session] = {
            "pass": p,
            "pass_created_at": self.now() - pass_age,
            "done_at": self.now() if done else None,
            "unevaluated": unevaluated if done else None,
            "close_round": close_round,
            "closed_at": self.now() if closed else None,
        }

    async def _enqueue(self, spec):
        await self.repo.enqueue(
            spec.kind, spec.subject, spec.epoch, run_id=spec.run_id, lane=spec.lane
        )

    async def window(self):
        self.calls.append("window")
        now, week = self.now(), timedelta(days=7)
        sessions = []
        for s in sorted(self.stage):
            st, run = self.stage[s], self.runs.get(s)
            if st["done_at"] is None or st["done_at"] < now - week:
                continue
            keep = (
                run is None
                or run["done_at"] is None
                or run["closed_at"] is None
                or s not in self.parity
                or len({a for d, a in self.legacy if d == s}) < 2
            )
            if keep:
                sessions.append(
                    {
                        "session_date": s,
                        "run": dict(run) if run else None,
                        "parity": s in self.parity,
                        **self._legacy_flags(s, run, now),
                    }
                )
        not_closed = []
        for s, run in sorted(self.runs.items()):
            if run["close_round"] == 3 and run["done_at"] and run["closed_at"] is None:
                _, unfinished = await self.repo.count_by_run(close_job(s, 3).run_id)
                if unfinished == 0:
                    not_closed.append(s)
        return {
            "sessions": sessions,
            "stage_not_done": [
                s
                for s, st in sorted(self.stage.items())
                if st["done_at"] is None
                and now - week <= st["pass_created_at"] < now - timedelta(hours=4)
            ],
            "abandoned": [
                s
                for s, run in sorted(self.runs.items())
                if run["done_at"] is None
                and s in self.stage
                and self.stage[s]["done_at"] is not None
                and self.stage[s]["done_at"] < now - week
            ],
            "outside_window": [
                s
                for s, st in sorted(self.stage.items())
                if st["done_at"] is not None
                and now - timedelta(days=14) <= st["done_at"] < now - week
                and s not in self.runs
            ],
            "not_closed": not_closed,
        }

    def _legacy_flags(self, s, run, now):
        closed = run["closed_at"] if run else None
        start = datetime.combine(s + timedelta(days=1), time(7), tzinfo=NEW_YORK)
        end = datetime.combine(s + timedelta(days=1), time(13), tzinfo=NEW_YORK)
        return {
            "legacy_opportunity": (s, "opportunity") in self.legacy,
            "legacy_readiness": (s, "readiness") in self.legacy,
            "opp_window": closed is not None and now < closed + timedelta(hours=3),
            "opp_skip": closed is not None
            and closed + timedelta(hours=3) <= now < closed + timedelta(hours=27),
            "ready_window": start <= now < end,
            "ready_skip": end <= now < end + timedelta(hours=24),
        }

    async def data_stage_running(self):
        self.calls.append("data_stage_running")
        return any(
            st["done_at"] is None and st["pass_created_at"] > self.now() - timedelta(hours=3)
            for st in self.stage.values()
        )

    async def open_run(self, session):
        self.calls.append("open_run")
        if session not in self.runs:
            self.seed_run(session)
        await self._enqueue(run_job(session, self.runs[session]["pass"]))
        return dict(self.runs[session])

    async def enqueue_pass(self, session, p):
        self.calls.append("enqueue_pass")
        await self._enqueue(run_job(session, p))

    async def pending(self, session):
        self.calls.append("pending")
        return self.pending_value

    async def mark_done(self, session, p, pending, last_finished):
        self.calls.append("mark_done")
        run = self.runs.get(session)
        if run is None or run["pass"] != p or run["done_at"] is not None:
            return False
        run.update(done_at=self.now(), unevaluated=pending, last_job_finished_at=last_finished)
        await self._enqueue(close_job(session, 1))
        await self._enqueue(aux_job(DISPATCH_KIND, session))
        await self._enqueue(aux_job(RETENTION_KIND, session))
        return True

    async def advance(self, session, p):
        self.calls.append("advance")
        run = self.runs.get(session)
        if (
            run is None
            or run["pass"] != p
            or run["done_at"] is not None
            or self.now() < run["pass_created_at"] + timedelta(minutes=30)
        ):
            return False
        run.update({"pass": p + 1, "pass_created_at": self.now()})
        await self._enqueue(run_job(session, p + 1))
        return True

    async def next_close_round(self, session, r):
        self.calls.append("next_close_round")
        run = self.runs.get(session)
        if run is None or run["close_round"] != r or run["closed_at"] is not None:
            return False
        run["close_round"] = r + 1
        await self._enqueue(close_job(session, r + 1))
        return True

    async def enqueue_parity(self, session):
        self.calls.append("enqueue_parity")
        await self._enqueue(aux_job(PARITY_KIND, session))

    async def enqueue_aux(self, kind, session):
        self.calls.append("enqueue_aux")
        await self._enqueue(aux_job(kind, session))

    async def first_bar_at(self, session):
        return self.first_bar


class _Deployment:
    """One fake deployment on the virtual clock."""

    def __init__(self, vt, *, start=T0, enabled=True):
        self.vt, self._t0, self._w0 = vt, vt.now, start
        self.repo = FakeJobRepo(lambda: vt.now)
        self.runs = FakeEvaluationRuns(self.repo, self.wall)
        self.watcher = snapshot_watcher(**{"pipeline.evaluation_enabled": enabled})
        self.settings = JobGraphSettings(self.watcher)

    def wall(self):
        return self._w0 + timedelta(seconds=self.vt.now - self._t0)

    def ensure(self):
        return EvaluationEnsure(self.repo, self.runs, self.settings, monotonic=lambda: self.vt.now)

    def switch(self, on):
        self.watcher._snapshot.values["pipeline.evaluation_enabled"].bool_val = on

    async def tick(self, ensure, *, after=60):
        await ensure.tick()
        await self.vt.advance(after)

    def jobs(self, kind=None):
        return [j for j in self.repo.jobs.values() if kind is None or j["kind"] == kind]

    def finish(self, kind=None, run_id=None, finished_at=None):
        for j in self.jobs(kind):
            if run_id is None or j["run_id"] == run_id:
                j.update(state="succeeded", finished_at=finished_at)


def _done_stage(dep, session=S, age=timedelta(minutes=10)):
    dep.runs.seed_stage(session, done_at=dep.wall() - age, pass_created_at=dep.wall() - age)


def _key(j):
    return (j["kind"], j["subject"], j["epoch"], j["run_id"], j["lane"])


async def test_a_done_stage_run_opens_pass_1_with_a_held_run_job(virtual_time):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    await dep.tick(dep.ensure())
    assert dep.runs.runs[S]["pass"] == 1
    assert [_key(j) for j in dep.jobs()] == [
        (RUN_KIND, "global", "2026-11-27#1", "evaluation:2026-11-27#1", 20)
    ]
    await dep.tick(dep.ensure())
    assert len(dep.jobs()) == 1


async def test_the_aux_jobs_have_their_keys_and_lanes(virtual_time):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    ensure = dep.ensure()
    await dep.tick(ensure)
    dep.finish(RUN_KIND)
    await dep.tick(ensure)
    assert {_key(j) for j in dep.jobs() if j["kind"] != RUN_KIND} == {
        (CLOSE_KIND, "global", "2026-11-27#1", "evaluation_close:2026-11-27#1", 10),
        (DISPATCH_KIND, "global", "2026-11-27", "evaluation_dispatch:2026-11-27", 10),
        (RETENTION_KIND, "global", "2026-11-27", "evaluation_retention:2026-11-27", 10),
    }
    dep.runs.runs[S]["closed_at"] = dep.wall()
    await dep.tick(ensure)
    (parity,) = dep.jobs(PARITY_KIND)
    assert _key(parity) == (PARITY_KIND, "global", "2026-11-27", "evaluation_parity:2026-11-27", 10)
    assert run_job(S, 2).lane == 20


async def test_the_tick_works_at_most_once_per_60_seconds(virtual_time):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    ensure = dep.ensure()
    await dep.tick(ensure, after=30)
    await dep.tick(ensure, after=31)
    await dep.tick(ensure, after=0)
    assert dep.runs.calls.count("window") == 2


async def test_ac21_the_switch_off_creates_nothing(virtual_time):
    dep = _Deployment(virtual_time, enabled=False)
    _done_stage(dep)
    ensure = dep.ensure()
    for _ in range(3):
        await dep.tick(ensure)
    assert dep.runs.runs == {} and dep.jobs() == []
    assert dep.runs.calls == []


async def test_ac42_a_stage_run_outside_the_window_is_logged_once(virtual_time, caplog):
    dep = _Deployment(virtual_time, start=datetime(2026, 11, 27, 12, tzinfo=UTC))
    s19 = date(2026, 11, 19)
    dep.runs.seed_stage(s19, done_at=datetime(2026, 11, 19, 22, tzinfo=UTC))
    ensure = dep.ensure()
    with caplog.at_level(logging.WARNING):
        await dep.tick(ensure)
        await dep.tick(ensure)
    assert dep.runs.runs == {}
    lines = [r.getMessage() for r in caplog.records if "outside the window" in r.getMessage()]
    assert len(lines) == 1 and "2026-11-19" in lines[0]
    assert lines[0].startswith("evaluation skipped: data stage run outside the window")


async def test_a_stale_stage_run_and_an_abandoned_run_are_logged_once(virtual_time, caplog):
    dep = _Deployment(virtual_time)
    dep.runs.seed_stage(S30, pass_created_at=dep.wall() - timedelta(hours=5))
    dep.runs.seed_stage(S25, done_at=dep.wall() - timedelta(days=8))
    dep.runs.seed_run(S25)
    ensure = dep.ensure()
    with caplog.at_level(logging.WARNING):
        await dep.tick(ensure)
        await dep.tick(ensure)
    messages = [r.getMessage() for r in caplog.records]
    assert sum("evaluation skipped: data stage run not done" in m for m in messages) == 1
    assert sum("evaluation run abandoned" in m and "2026-11-25" in m for m in messages) == 1


async def test_ac59_a_running_data_stage_blocks_new_runs_and_advances_only(virtual_time):
    dep = _Deployment(virtual_time)
    dep.runs.seed_stage(S30, pass_created_at=dep.wall() - timedelta(hours=1))
    _done_stage(dep, S, age=timedelta(hours=3))
    dep.runs.seed_run(S, pass_age=timedelta(hours=2))
    _done_stage(dep, S25, age=timedelta(days=2))
    dep.runs.seed_run(S25, done=True, closed=True)
    dep.repo.add(
        kind=RUN_KIND,
        subject="global",
        epoch="2026-11-27#1",
        run_id="evaluation:2026-11-27#1",
        state="succeeded",
    )
    dep.runs.pending_value = 3
    ensure = dep.ensure()
    await dep.tick(ensure)
    assert dep.runs.runs[S]["pass"] == 1 and S30 not in dep.runs.runs
    assert len(dep.jobs(PARITY_KIND)) == 1
    dep.runs.pending_value = 0
    await dep.tick(ensure)
    assert dep.runs.runs[S]["done_at"] is not None
    assert {j["kind"] for j in dep.jobs()} >= {CLOSE_KIND, DISPATCH_KIND, RETENTION_KIND}


async def test_an_unfinished_pass_job_is_counted_not_listed(virtual_time):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    ensure = dep.ensure()
    await dep.tick(ensure)
    await dep.tick(ensure)
    assert "count_by_run" in dep.repo.calls and "list_by_run" not in dep.repo.calls
    dep.finish(RUN_KIND)
    await dep.tick(ensure)
    assert "list_by_run" in dep.repo.calls


async def test_only_the_oldest_open_session_is_worked_on(virtual_time):
    dep = _Deployment(virtual_time)
    _done_stage(dep, S25, age=timedelta(days=2))
    _done_stage(dep, S)
    ensure = dep.ensure()
    await dep.tick(ensure)
    await dep.tick(ensure)
    assert set(dep.runs.runs) == {S25}


async def test_a_pass_with_no_job_rows_is_re_enqueued_on_the_next_tick(virtual_time):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    ensure = dep.ensure()
    await dep.tick(ensure)
    dep.repo.jobs.clear()
    await dep.tick(ensure)
    assert dep.jobs() == []
    await dep.tick(ensure)
    assert [j["epoch"] for j in dep.jobs(RUN_KIND)] == ["2026-11-27#1"]


@pytest.mark.parametrize("switched_off", [False, True])
async def test_ac31_ac43_pass_2_starts_30_minutes_after_pass_1(virtual_time, caplog, switched_off):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    ensure = dep.ensure()
    await dep.tick(ensure)
    dep.runs.pending_value = 2
    if switched_off:
        dep.switch(False)
    dep.finish(RUN_KIND)
    for _ in range(9):
        await dep.tick(ensure)
    assert dep.runs.runs[S]["pass"] == 1
    dep.switch(True)
    with caplog.at_level(logging.INFO):
        for _ in range(25):
            await dep.tick(ensure)
    assert dep.runs.runs[S]["pass"] == 2
    assert [j["epoch"] for j in dep.jobs(RUN_KIND)] == ["2026-11-27#1", "2026-11-27#2"]
    assert any("evaluation pass started" in r.getMessage() for r in caplog.records)


async def test_nothing_pending_marks_the_run_done(virtual_time, caplog):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    ensure = dep.ensure()
    await dep.tick(ensure)
    dep.finish(RUN_KIND)
    with caplog.at_level(logging.INFO):
        await dep.tick(ensure)
    run = dep.runs.runs[S]
    assert run["done_at"] is not None and run["unevaluated"] == 0
    assert {j["kind"] for j in dep.jobs()} == {RUN_KIND, CLOSE_KIND, DISPATCH_KIND, RETENTION_KIND}
    messages = [r.getMessage() for r in caplog.records]
    assert any("evaluation run done" in m for m in messages)
    assert not any("unevaluated symbols" in m for m in messages)


async def test_pass_3_with_symbols_pending_is_done_with_unevaluated(virtual_time, caplog):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    dep.runs.seed_run(S, p=3)
    dep.repo.add(
        kind=RUN_KIND,
        subject="global",
        epoch="2026-11-27#3",
        run_id="evaluation:2026-11-27#3",
        state="succeeded",
    )
    dep.runs.pending_value = 2
    with caplog.at_level(logging.WARNING):
        await dep.tick(dep.ensure())
    assert dep.runs.runs[S]["unevaluated"] == 2
    assert any(
        "evaluation run done with unevaluated symbols" in r.getMessage() for r in caplog.records
    )


async def _drain_setup(dep, *, symbol_rows=True):
    _done_stage(dep)
    dep.runs.seed_run(S)
    dep.runs.first_bar = datetime(2026, 11, 27, 21, 10, tzinfo=UTC)
    dep.repo.add(
        kind=RUN_KIND,
        subject="global",
        epoch="2026-11-27#1",
        run_id="evaluation:2026-11-27#1",
        state="succeeded",
    )
    if symbol_rows:
        for minute, second in ((15, 0), (22, 30)):
            dep.repo.add(
                kind=SYMBOL_KIND,
                subject=f"X{minute}",
                epoch="2026-11-27#1",
                run_id="evaluation:2026-11-27#1",
                state="succeeded",
                finished_at=datetime(2026, 11, 27, 21, minute, second, tzinfo=UTC),
            )


async def test_ac20_marking_done_records_the_drain_once(virtual_time, metric_reader):
    dep = _Deployment(virtual_time)
    await _drain_setup(dep)
    await dep.tick(dep.ensure())
    await dep.tick(dep.ensure())
    (point,) = _points(metric_reader, "analysis.evaluation.run_drain")
    assert (point.count, point.sum) == (1, 750.0)


async def test_no_symbol_job_rows_record_no_drain(virtual_time, metric_reader):
    dep = _Deployment(virtual_time)
    await _drain_setup(dep, symbol_rows=False)
    await dep.tick(dep.ensure())
    assert dep.runs.runs[S]["done_at"] is not None
    assert _points(metric_reader, "analysis.evaluation.run_drain") == []


async def test_ac41_ac70_parity_is_enqueued_only_once_the_run_is_closed(virtual_time):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    dep.runs.seed_run(S, done=True)
    dep.repo.add(
        kind=CLOSE_KIND,
        subject="global",
        epoch="2026-11-27#1",
        run_id="evaluation_close:2026-11-27#1",
    )
    ensure = dep.ensure()
    await dep.tick(ensure)
    assert dep.jobs(PARITY_KIND) == []
    dep.runs.runs[S]["closed_at"] = dep.wall()
    await dep.tick(ensure)
    await dep.tick(ensure)
    assert len(dep.jobs(PARITY_KIND)) == 1


S16 = date(2026, 12, 16)
CLOSED16 = datetime(2026, 12, 16, 22, 10, tzinfo=UTC)


def _closed_session(dep, session=S16, closed_at=CLOSED16):
    _done_stage(dep, session, age=timedelta(hours=1))
    dep.runs.seed_run(session, done=True, closed=True)
    dep.runs.runs[session]["closed_at"] = closed_at
    dep.runs.parity.add(session)


async def test_ac17_each_aspect_is_enqueued_once_inside_its_window(virtual_time):
    dep = _Deployment(virtual_time, start=CLOSED16 + timedelta(minutes=1))
    _closed_session(dep)
    ensure = dep.ensure()
    await dep.tick(ensure)
    await dep.tick(ensure)
    (opp,) = dep.jobs(LEGACY_OPPORTUNITY_KIND)
    assert opp["run_id"] == "evaluation_legacy_parity_opportunity:2026-12-16"
    assert dep.jobs(LEGACY_READINESS_KIND) == []

    morning = datetime(2026, 12, 17, 7, tzinfo=NEW_YORK)
    await dep.vt.advance((morning - dep.wall()).total_seconds())
    await dep.tick(ensure)
    await dep.tick(ensure)
    (ready,) = dep.jobs(LEGACY_READINESS_KIND)
    assert ready["run_id"] == "evaluation_legacy_parity_readiness:2026-12-16"
    assert len(dep.jobs(LEGACY_OPPORTUNITY_KIND)) == 1


async def test_ac42_a_worker_down_past_both_windows_logs_each_skip_once(virtual_time, caplog):
    dep = _Deployment(virtual_time, start=datetime(2026, 12, 17, 14, tzinfo=NEW_YORK))
    _closed_session(dep)
    ensure = dep.ensure()
    with caplog.at_level(logging.WARNING):
        await dep.tick(ensure)
        await dep.tick(ensure)
    assert dep.jobs(LEGACY_OPPORTUNITY_KIND) == [] and dep.jobs(LEGACY_READINESS_KIND) == []
    skips = sorted(
        r.getMessage() for r in caplog.records if "legacy parity skipped" in r.getMessage()
    )
    assert skips == [
        "legacy parity skipped: outside window: session=2026-12-16 aspect=opportunity",
        "legacy parity skipped: outside window: session=2026-12-16 aspect=readiness",
    ]


async def test_a_finished_legacy_job_without_its_row_is_logged_once(virtual_time, caplog):
    dep = _Deployment(virtual_time, start=CLOSED16 + timedelta(minutes=1))
    _closed_session(dep)
    ensure = dep.ensure()
    await dep.tick(ensure)
    dep.finish(LEGACY_OPPORTUNITY_KIND)
    with caplog.at_level(logging.WARNING):
        await dep.tick(ensure)
        await dep.tick(ensure)
    lines = [
        r.getMessage() for r in caplog.records if "legacy parity not written" in r.getMessage()
    ]
    assert lines == ["evaluation legacy parity not written: session=2026-12-16 aspect=opportunity"]
    assert len(dep.jobs(LEGACY_OPPORTUNITY_KIND)) == 1


@pytest.mark.parametrize("pruned", [False, True])
async def test_ac67_a_finished_round_without_closing_starts_the_next(virtual_time, pruned):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    dep.runs.seed_run(S, done=True)
    if not pruned:
        dep.repo.add(
            kind=CLOSE_KIND,
            subject="global",
            epoch="2026-11-27#1",
            run_id="evaluation_close:2026-11-27#1",
            state="succeeded",
        )
    await dep.tick(dep.ensure())
    assert dep.runs.runs[S]["close_round"] == 2
    assert [j["run_id"] for j in dep.jobs(CLOSE_KIND)][-1] == "evaluation_close:2026-11-27#2"
    assert len([j for j in dep.jobs(CLOSE_KIND) if j["epoch"] == "2026-11-27#2"]) == 1


async def test_ac71_an_unclosed_run_never_blocks_a_newer_session(virtual_time, caplog):
    dep = _Deployment(virtual_time)
    _done_stage(dep, S25, age=timedelta(days=2))
    dep.runs.seed_run(S25, done=True, close_round=3)
    dep.repo.add(
        kind=CLOSE_KIND,
        subject="global",
        epoch="2026-11-25#3",
        run_id="evaluation_close:2026-11-25#3",
        state="succeeded",
    )
    _done_stage(dep)
    ensure = dep.ensure()
    with caplog.at_level(logging.WARNING):
        await dep.tick(ensure)
        await dep.tick(ensure)
    assert S in dep.runs.runs
    lines = [
        r.getMessage() for r in caplog.records if "evaluation run not closed" in r.getMessage()
    ]
    assert len(lines) == 1 and "2026-11-25" in lines[0]


async def test_a_finished_parity_job_without_a_row_is_logged_once(virtual_time, caplog):
    dep = _Deployment(virtual_time)
    _done_stage(dep)
    dep.runs.seed_run(S, done=True, closed=True)
    dep.repo.add(
        kind=PARITY_KIND,
        subject="global",
        epoch="2026-11-27",
        run_id="evaluation_parity:2026-11-27",
        state="succeeded",
    )
    ensure = dep.ensure()
    with caplog.at_level(logging.WARNING):
        await dep.tick(ensure)
        await dep.tick(ensure)
    assert sum("evaluation parity not written" in r.getMessage() for r in caplog.records) == 1
    assert len(dep.jobs(PARITY_KIND)) == 1


# ---- the real EvaluationRuns on PostgreSQL ------------------------------------------------------

HOUR = 3600
DAY = 24 * HOUR


async def _runs(pool, repo=None):
    return EvaluationRuns(pool, repo or PipelineJobsRepository(pool))


async def _seed(pool, session, **kw):
    kw.setdefault("users", ["u1"])
    kw.setdefault("universe", [("u1", "AAPL", False)])
    kw.setdefault("bars", ["AAPL"])
    await seed_session(pool, session, **kw)


@pytest.mark.real_pg
async def test_the_window_keeps_open_unclosed_and_unreported_sessions(evaluation_pg):
    s = [date(2026, 11, d) for d in (16, 17, 18, 19, 20, 23)]
    await _seed(evaluation_pg, s[0], stage_pass_age_s=8 * DAY, eval_pass=None)
    await _seed(evaluation_pg, s[1], stage_pass_age_s=DAY, eval_pass=None)
    await _seed(evaluation_pg, s[2], stage_pass_age_s=DAY)
    await _seed(evaluation_pg, s[3], stage_pass_age_s=DAY, eval_done_age_s=60)
    await _seed(evaluation_pg, s[4], stage_pass_age_s=DAY, eval_done_age_s=60, eval_closed=True)
    await _seed(evaluation_pg, s[5], stage_pass_age_s=DAY, eval_done_age_s=60, eval_closed=True)
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_parity (session_date, report) VALUES ($1, '{}')", s[5]
    )
    await _legacy_rows(evaluation_pg, s[5], "opportunity", "readiness")
    w = await (await _runs(evaluation_pg)).window()
    assert [x["session_date"] for x in w["sessions"]] == s[1:5]
    assert w["sessions"][0]["run"] is None
    assert w["sessions"][2]["run"]["done_at"] is not None
    assert w["sessions"][3]["parity"] is False
    assert w["sessions"][3]["opp_window"] is True and w["sessions"][3]["opp_skip"] is False
    assert w["sessions"][3]["legacy_opportunity"] is False


async def _legacy_rows(pool, session, *aspects):
    for aspect in aspects:
        await pool.execute(
            "INSERT INTO analysis.evaluation_legacy_parity (session_date, aspect, counts, report) "
            "VALUES ($1, $2, false, '{}')",
            session,
            aspect,
        )


@pytest.mark.real_pg
async def test_a_session_stays_in_the_window_until_both_legacy_rows_exist(evaluation_pg):
    s = date(2026, 11, 23)
    await _seed(evaluation_pg, s, stage_pass_age_s=DAY, eval_done_age_s=60, eval_closed=True)
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_parity (session_date, report) VALUES ($1, '{}')", s
    )
    await _legacy_rows(evaluation_pg, s, "opportunity")
    (kept,) = (await (await _runs(evaluation_pg)).window())["sessions"]
    assert kept["legacy_opportunity"] is True and kept["legacy_readiness"] is False

    await _legacy_rows(evaluation_pg, s, "readiness")
    assert (await (await _runs(evaluation_pg)).window())["sessions"] == []


@pytest.mark.real_pg
async def test_pending_counts_universe_symbols_without_a_complete_marker(evaluation_pg):
    await _seed(
        evaluation_pg,
        S,
        universe=[("u1", "AAPL", False), ("u1", "MSFT", False), ("system", "SPY", False)],
        bars=["AAPL", "MSFT", "SPY"],
    )
    await seed_marker(evaluation_pg, S, "AAPL")
    await seed_marker(evaluation_pg, S, "MSFT", complete=False)
    assert await (await _runs(evaluation_pg)).pending(S) == 2


@pytest.mark.real_pg
async def test_the_window_reports_the_step_2_facts(evaluation_pg):
    a, b, c, d, e = (date(2026, 11, n) for n in (10, 11, 12, 13, 16))
    await _seed(evaluation_pg, a, done=False, stage_pass_age_s=5 * HOUR, eval_pass=None)
    await _seed(evaluation_pg, b, stage_pass_age_s=8 * DAY)
    await _seed(evaluation_pg, c, stage_pass_age_s=8 * DAY, eval_pass=None)
    await _seed(evaluation_pg, d, stage_pass_age_s=15 * DAY, eval_pass=None)
    await _seed(evaluation_pg, e, stage_pass_age_s=DAY, eval_done_age_s=60)
    await evaluation_pg.execute(
        "UPDATE analysis.evaluation_runs SET close_round = 3 WHERE session_date = $1", e
    )
    await insert_pipeline_job(
        evaluation_pg,
        kind=CLOSE_KIND,
        subject="global",
        epoch=f"{e}#3",
        run_id=f"evaluation_close:{e}#3",
        state="succeeded",
    )
    w = await (await _runs(evaluation_pg)).window()
    assert w["stage_not_done"] == [a]
    assert w["abandoned"] == [b]
    assert w["outside_window"] == [c]
    assert w["not_closed"] == [e]


class _RaisingRepo:
    async def enqueue(self, *args, **kwargs):
        raise RuntimeError("enqueue failed")


async def _run_row(pool, session=S):
    return dict(
        await pool.fetchrow(
            "SELECT pass, done_at, close_round, closed_at FROM analysis.evaluation_runs "
            "WHERE session_date = $1",
            session,
        )
    )


@pytest.mark.real_pg
async def test_the_transaction_rule_rolls_a_row_change_back_with_its_job(evaluation_pg):
    await _seed(evaluation_pg, S, eval_pass=None)
    runs = EvaluationRuns(evaluation_pg, _RaisingRepo())
    with pytest.raises(RuntimeError):
        await runs.open_run(S)
    assert await evaluation_pg.fetchval("SELECT count(*) FROM analysis.evaluation_runs") == 0
    await (await _runs(evaluation_pg)).open_run(S)
    await evaluation_pg.execute(
        "UPDATE analysis.evaluation_runs SET pass_created_at = now() - interval '1 hour'"
    )
    before = await _run_row(evaluation_pg)
    for call in (runs.advance(S, 1), runs.mark_done(S, 1, 0, None)):
        with pytest.raises(RuntimeError):
            await call
        assert await _run_row(evaluation_pg) == before
    await (await _runs(evaluation_pg)).mark_done(S, 1, 0, None)
    before = await _run_row(evaluation_pg)
    with pytest.raises(RuntimeError):
        await runs.next_close_round(S, 1)
    assert await _run_row(evaluation_pg) == before


@pytest.mark.real_pg
async def test_the_row_changes_commit_their_jobs(evaluation_pg):
    await _seed(evaluation_pg, S, eval_pass=None)
    runs = await _runs(evaluation_pg)
    await runs.open_run(S)
    await evaluation_pg.execute(
        "UPDATE analysis.evaluation_runs SET pass_created_at = now() - interval '31 minutes'"
    )
    assert await runs.advance(S, 1)
    assert await runs.mark_done(S, 2, 1, None)
    assert await runs.next_close_round(S, 1)
    await runs.enqueue_parity(S)
    rows = await evaluation_pg.fetch(
        "SELECT kind, epoch, run_id, lane FROM analysis.pipeline_jobs ORDER BY job_id"
    )
    assert [tuple(r) for r in rows] == [
        (RUN_KIND, "2026-11-27#1", "evaluation:2026-11-27#1", 20),
        (RUN_KIND, "2026-11-27#2", "evaluation:2026-11-27#2", 20),
        (CLOSE_KIND, "2026-11-27#1", "evaluation_close:2026-11-27#1", 10),
        (DISPATCH_KIND, "2026-11-27", "evaluation_dispatch:2026-11-27", 10),
        (RETENTION_KIND, "2026-11-27", "evaluation_retention:2026-11-27", 10),
        (CLOSE_KIND, "2026-11-27#2", "evaluation_close:2026-11-27#2", 10),
        (PARITY_KIND, "2026-11-27", "evaluation_parity:2026-11-27", 10),
    ]
    row = await evaluation_pg.fetchrow(
        "SELECT unevaluated, close_round FROM analysis.evaluation_runs WHERE session_date = $1", S
    )
    assert (row["unevaluated"], row["close_round"]) == (1, 2)
    assert await runs.first_bar_at(S) is not None


@pytest.mark.real_pg
async def test_advance_waits_30_minutes(evaluation_pg):
    await _seed(evaluation_pg, S, eval_pass_age_s=29 * 60)
    runs = await _runs(evaluation_pg)
    assert not await runs.advance(S, 1)
    await evaluation_pg.execute(
        "UPDATE analysis.evaluation_runs SET pass_created_at = now() - interval '30 minutes'"
    )
    assert await runs.advance(S, 1)


@pytest.mark.real_pg
async def test_mark_done_and_advance_are_compare_and_set(evaluation_pg):
    await _seed(evaluation_pg, S, eval_pass_age_s=HOUR)
    a, b = await _runs(evaluation_pg), await _runs(evaluation_pg)
    assert sorted(await asyncio.gather(a.advance(S, 1), b.advance(S, 1))) == [False, True]
    assert sorted(await asyncio.gather(a.mark_done(S, 2, 0, None), b.mark_done(S, 2, 0, None))) == [
        False,
        True,
    ]


@pytest.mark.real_pg
async def test_data_stage_running_is_a_stage_run_not_done_within_3_hours(evaluation_pg):
    await _seed(evaluation_pg, S, done=False, stage_pass_age_s=4 * HOUR, eval_pass=None)
    runs = await _runs(evaluation_pg)
    assert not await runs.data_stage_running()
    await _seed(evaluation_pg, S30, done=False, stage_pass_age_s=HOUR, eval_pass=None)
    assert await runs.data_stage_running()


@pytest.mark.real_pg
async def test_the_readiness_window_is_07_to_13_new_york_on_the_next_day(evaluation_pg):
    from app.engine import evaluation_ensure

    sql = (
        f"SELECT {evaluation_ensure._READY_START} AS start, {evaluation_ensure._READY_END} AS end "
        "FROM (SELECT $1::date AS session_date) d"
    )
    row = await evaluation_pg.fetchrow(sql, S16)
    assert row["start"] == datetime(2026, 12, 17, 7, tzinfo=NEW_YORK)
    assert row["end"] == datetime(2026, 12, 17, 13, tzinfo=NEW_YORK)
