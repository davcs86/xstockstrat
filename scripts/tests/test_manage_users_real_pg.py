"""Feature 372 @AC-1/@AC-2: SET_AUTH_MODE_SQL against a real PostgreSQL with the config migrations."""

import json
import os
import subprocess
import uuid

import psycopg
import pytest
from conftest import SCRIPTS_DIR, load_script
from psycopg import sql
from psycopg.conninfo import make_conninfo

pytestmark = pytest.mark.real_pg

mu = load_script("manage-users.py")
pg_bin_dir = load_script("local_pg.py").pg_bin_dir

_CONFIG_MIGRATIONS = (
    SCRIPTS_DIR.parent / "services" / "xstockstrat-config" / "migrations"
)


@pytest.fixture
def config_db(local_pg):
    name = f"cfg_{uuid.uuid4().hex}"
    with psycopg.connect(local_pg, autocommit=True) as admin:
        admin.execute(
            sql.SQL("CREATE DATABASE {} TEMPLATE template0 ENCODING 'UTF8'").format(
                sql.Identifier(name)
            )
        )
    dsn = make_conninfo(local_pg, dbname=name)
    psql = os.path.join(pg_bin_dir(), "psql")
    for path in sorted(_CONFIG_MIGRATIONS.glob("*.up.sql")):
        done = subprocess.run(
            [psql, "-X", "-q", "-v", "ON_ERROR_STOP=1", "--single-transaction"]
            + ["-d", dsn, "-f", str(path)],
            capture_output=True,
            check=False,
            text=True,
            env={**os.environ, "PGCLIENTENCODING": "UTF8"},
            timeout=60,
        )
        if done.returncode:
            pytest.fail(f"{path.name}: {done.stderr[-500:]}", pytrace=False)
    return dsn


def _modes(dsn):
    with psycopg.connect(dsn) as conn:
        rows = conn.execute(mu.AUTH_MODE_ROWS_SQL).fetchall()
    return {env: value for env, value, _ in rows}


def _set_auth_mode(dsn, value, environment):
    with psycopg.connect(dsn, autocommit=True) as listener:
        listener.execute("LISTEN config_changed")
        with psycopg.connect(dsn) as writer:
            result = writer.execute(
                mu.SET_AUTH_MODE_SQL,
                (value, "feature-372 test", environment, environment),
            ).fetchone()
            writer.commit()
            writer.execute("NOTIFY config_changed, '__sentinel__'")
            writer.commit()
        payloads = []
        for notify in listener.notifies(timeout=5.0):
            if notify.payload == "__sentinel__":
                break
            payloads.append(json.loads(notify.payload))
        else:
            pytest.fail("sentinel NOTIFY not received", pytrace=False)
    return result, payloads


_XFAIL = pytest.mark.xfail(
    strict=True,
    raises=psycopg.errors.IndeterminateDatatype,
    reason="feature 372: untyped environment param in SET_AUTH_MODE_SQL",
)


@_XFAIL
@pytest.mark.parametrize(
    ("env", "other"), [("staging", "production"), ("production", "staging")]
)
def test_set_auth_mode_changes_only_target_environment_and_notifies(
    config_db, env, other
):
    assert _modes(config_db) == {"production": "local", "staging": "local"}

    result, payloads = _set_auth_mode(config_db, "both", env)

    assert result == (1, 1)
    assert _modes(config_db) == {env: "both", other: "local"}
    assert payloads == [
        {
            "namespace": "identity",
            "key": "auth.mode",
            "environment": env,
            "user_id": None,
        }
    ]


@_XFAIL
def test_set_auth_mode_without_seeded_row_updates_nothing_and_notifies(config_db):
    with psycopg.connect(config_db) as conn:
        conn.execute(
            "DELETE FROM config.config_values WHERE namespace = 'identity' "
            "AND key = 'auth.mode' AND environment = 'staging' AND user_id IS NULL"
        )

    result, payloads = _set_auth_mode(config_db, "local", "staging")

    assert result == (0, 1)
    assert _modes(config_db) == {"production": "local"}
    assert payloads == [
        {
            "namespace": "identity",
            "key": "auth.mode",
            "environment": "staging",
            "user_id": None,
        }
    ]
