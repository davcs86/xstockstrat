"""Feature 369: `analysis.projection.read_source` — only the exact value `projection` selects it."""

import pytest

from tests.conftest import snapshot_watcher
from tests.test_analysis_servicer import make_servicer
from tests.test_job_graph_settings import evaluation_seeded_rows


def _svc(**values):
    svc = make_servicer()
    svc._cfg = snapshot_watcher(**values)
    return svc


def test_unset_reads_legacy():
    assert _svc()._read_source() == "legacy"


def test_stored_projection_reads_projection():
    assert _svc(**{"projection.read_source": "projection"})._read_source() == "projection"


@pytest.mark.parametrize("stored", ["", "Projection", "projection ", "both", "legacy"])
def test_any_other_value_reads_legacy(stored):
    assert _svc(**{"projection.read_source": stored})._read_source() == "legacy"


@pytest.mark.parametrize("environment", ["staging", "production"])
def test_seeded_value_reads_legacy(environment):
    seeded = {
        key: value
        for key, typ, value, env in evaluation_seeded_rows()
        if env == environment and typ == "string"
    }
    assert seeded == {"projection.read_source": "legacy"}
    assert _svc(**seeded)._read_source() == "legacy"
