"""Feature 385 legacy parity report row, shared by the readiness and opportunity aspects."""

import json
import logging

from app.engine.job_graph import HANDLER_BLOCK_CAP_S

log = logging.getLogger(__name__)

EXISTS_SQL = (
    "SELECT 1 FROM analysis.evaluation_legacy_parity WHERE session_date = $1 AND aspect = $2"
)
INSERT_SQL = (
    "INSERT INTO analysis.evaluation_legacy_parity (session_date, aspect, counts, report) "
    "VALUES ($1, $2, $3, $4::jsonb) ON CONFLICT DO NOTHING RETURNING session_date"
)


async def write_report(job, session, aspect, counts, report) -> bool:
    """Insert the (session, aspect) row once; False when a row already exists."""
    async with job.db(HANDLER_BLOCK_CAP_S) as conn:
        inserted = await conn.fetchval(INSERT_SQL, session, aspect, counts, json.dumps(report))
    if inserted is None:
        return False
    log.info("evaluation legacy parity report: %s", json.dumps(report, sort_keys=True))
    return True
