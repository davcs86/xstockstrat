"""Tests for scripts/homelab-release-env.py: the builder's contract, then the compose render it feeds (feature 279).

The builder tests need bash and openssl; the render tests also need docker compose and jq.
A missing tool skips locally and fails under CI=true.
"""

import base64
import json
import os
import re
import shutil
import stat
import subprocess
import sys

import pytest
from conftest import SCRIPTS_DIR, load_script

REPO = SCRIPTS_DIR.parent
BUILDER = SCRIPTS_DIR / "homelab-release-env.py"
CHECK = SCRIPTS_DIR / "homelab-render-check.sh"
COMPOSE = REPO / "deploy" / "homelab" / "compose.yml"
ORACLE = REPO / "deploy" / "homelab" / "render-assert.jq"
HEX = "00112233445566778899aabbccddeeff" * 2
PROBE = "SECRETPROBE"
HOST = "db.ts.natanddavehouse.com"
# Contains "_": base64 (certs, keys) never does, so random bytes cannot match it.
EVIL = "evil_probe"

hre = load_script("homelab-release-env.py")


def _need(tools, compose=False):
    missing = [t for t in tools if shutil.which(t) is None]
    if compose and not missing:
        ok = subprocess.run(
            ["docker", "compose", "version"], capture_output=True, check=False
        )
        if ok.returncode != 0:
            missing.append("docker compose")
    if missing:
        reason = f"homelab release tests need {', '.join(missing)}"
        if os.environ.get("CI") == "true":
            pytest.fail(reason)
        pytest.skip(reason)


def _bundle(cert_path, key_path):
    doc = {"ca_cert": cert_path.read_text(), "ca_key": key_path.read_text()}
    return base64.b64encode(json.dumps(doc).encode()).decode()


def _self_signed(directory, name, cn):
    key, cert = directory / f"{name}-key.pem", directory / f"{name}.pem"
    subprocess.run(
        ["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes"]
        + ["-keyout", str(key), "-out", str(cert), "-days", "1", "-subj", f"/CN={cn}"],
        check=True,
        capture_output=True,
    )
    return cert, key


class Kit:
    """One CA, DB CA, image list and APP_ENV shared by every case; build() runs the real builder."""

    def __init__(self, work):
        self.work = work
        self.tmp = work / "tmp"
        self.tmp.mkdir()
        self.ca = work / "ca"
        subprocess.run(
            ["bash", str(SCRIPTS_DIR / "gen-dev-certs.sh")],
            env={
                **self.base_environ(),
                "CERTS_DIR": str(self.ca),
                "CA_CN": "xstockstrat-homelab-test-ca",
            },
            check=True,
            capture_output=True,
        )
        ca_dir = self.ca / "_ca"
        self.ca_b64 = _bundle(ca_dir / "ca.pem", ca_dir / "ca-key.pem")
        self.dbca, _ = _self_signed(work, "dbca", "homelab-db-test-ca")
        # The SOPS homelab.DB_CA_CERT value.
        self.db_ca_in = self.dbca.read_text().rstrip("\n")
        _, other_key = _self_signed(work, "other", "other")
        self.mismatched_ca = _bundle(ca_dir / "ca.pem", other_key)
        names = sorted(set(re.findall(r"\$\{(IMAGE_[A-Z_]+)", COMPOSE.read_text())))
        self.image_count = len(names)
        self.images = work / "images.env"
        self.images.write_text(
            "".join(
                f"{n}=ghcr.io/davcs86/xstockstrat/xstockstrat-"
                f"{n.removeprefix('IMAGE_').lower().replace('_', '-')}@sha256:{HEX}\n"
                for n in names
            )
        )
        self.base_env = "\n".join(
            [
                "DB_PASSWORD=pw",
                f"JWT_SECRET={HEX}",
                f"BROKER_ACCOUNTS_ENCRYPTION_KEY={HEX}",
                f"CONFIG_SECRETS_ENCRYPTION_KEY={HEX}",
                "SEED_USER_ID=00000000-0000-4000-8000-0000000000c1",
                "APP_URL=https://xstockstrat.example.test",
                f"SLACK_WEBHOOK_URL={PROBE}",
                "OTEL_EXPORTER_OTLP_ENDPOINT='https://otlp.example.test/otlp'",
                "OTEL_EXPORTER_OTLP_HEADERS='Authorization=Basic dGVzdA=='",
            ]
        )

    @staticmethod
    def base_environ():
        return {"PATH": os.environ["PATH"], "HOME": os.environ.get("HOME", "/")}

    def environ(self, target, app_env, mtls_ca=None, db_ca=None):
        return {
            **self.base_environ(),
            "TMPDIR": str(self.tmp),
            "TARGET_ENV": target,
            "APP_ENV": app_env,
            "MTLS_CA": self.ca_b64 if mtls_ca is None else mtls_ca,
            "DB_CA_CERT": self.db_ca_in if db_ca is None else db_ca,
        }

    def build(self, target, app_env, out, drop=(), images=None, live=None, **inputs):
        """Run the builder from another directory with only its documented inputs; `drop` unsets variables."""
        env = self.environ(target, app_env, **inputs)
        for name in drop:
            del env[name]
        if live is not None:
            env["LIVE_TRADING_ENABLED"] = live
        return subprocess.run(
            [sys.executable, str(BUILDER), str(images or self.images), str(out)],
            env=env,
            cwd=self.work,
            check=False,
            capture_output=True,
            text=True,
            stdin=subprocess.DEVNULL,
        )

    def built(self, target, app_env, name, live=None):
        out = self.work / name
        res = self.build(target, app_env, out, live=live)
        assert res.returncode == 0, res.stderr
        return out

    def tmp_clean(self):
        return not any(self.tmp.iterdir())


@pytest.fixture(scope="module")
def kit(tmp_path_factory):
    _need(["bash", "openssl"])
    return Kit(tmp_path_factory.mktemp("homelab"))


def assert_nothing_written(kit, out, res):
    assert not out.exists() and not out.with_name(out.name + ".tmp").exists()
    assert PROBE not in res.stdout + res.stderr
    assert "Traceback" not in res.stderr
    assert kit.tmp_clean()


# ── the builder's contract ───────────────────────────────────────────────────


@pytest.mark.parametrize("args", [[], ["only-one"], ["a", "b", "c"]])
def test_wrong_argument_count_prints_usage_and_exits_1(args):
    res = subprocess.run(
        [sys.executable, str(BUILDER), *args],
        capture_output=True,
        text=True,
        check=False,
    )
    assert res.returncode == 1
    assert res.stderr.startswith("usage: ")
    assert "<images_env> <out_env>" in res.stderr


EMPTY_INPUT = {
    "APP_ENV": {"app_env": ""},
    "MTLS_CA": {"mtls_ca": ""},
    "DB_CA_CERT": {"db_ca": ""},
}


@pytest.mark.parametrize("name", list(EMPTY_INPUT))
@pytest.mark.parametrize("how", ["unset", "empty"])
def test_a_missing_required_variable_is_named(kit, name, how):
    out = kit.work / f"req-{name}-{how}.env"
    inputs = {"target": "staging", "app_env": kit.base_env, "out": out}
    if how == "unset":
        res = kit.build(**inputs, drop=(name,))
    else:
        res = kit.build(**{**inputs, **EMPTY_INPUT[name]})
    assert res.returncode == 1
    assert f"{name} is required" in res.stderr
    assert_nothing_written(kit, out, res)


def test_required_variables_are_checked_in_order_and_before_the_target(kit):
    out = kit.work / "order.env"
    res = kit.build("qa", kit.base_env, out, drop=("APP_ENV", "MTLS_CA", "DB_CA_CERT"))
    assert "APP_ENV is required" in res.stderr
    res = kit.build("qa", kit.base_env, out, drop=("MTLS_CA",))
    assert "MTLS_CA is required" in res.stderr
    assert "TARGET_ENV" not in res.stderr


@pytest.mark.parametrize("drop", [(), ("TARGET_ENV",)])
def test_a_bad_target_exits_exactly_1_and_writes_nothing(kit, drop):
    out = kit.work / "qa.env"
    res = kit.build("qa", kit.base_env, out, drop=drop)
    assert res.returncode == 1
    expected = "homelab-release-env: TARGET_ENV must be staging or production"
    assert expected in res.stderr
    assert_nothing_written(kit, out, res)


@pytest.mark.parametrize("content", [None, ""])
def test_a_missing_or_empty_image_list_is_refused(kit, content):
    images = kit.work / "no-images.env"
    images.unlink(missing_ok=True)
    if content is not None:
        images.write_text(content)
    out = kit.work / "noimg.env"
    res = kit.build("staging", kit.base_env, out, images=images)
    assert res.returncode == 1
    assert f"homelab-release-env: {images} is empty" in res.stderr
    assert_nothing_written(kit, out, res)


@pytest.mark.parametrize("bad", [PROBE, f'-----BEGIN CERTIFICATE-----\nMII"{PROBE}'])
def test_a_db_ca_that_is_not_a_certificate_is_refused_without_printing_it(kit, bad):
    out = kit.work / "nodbca.env"
    res = kit.build("staging", kit.base_env, out, db_ca=bad)
    assert res.returncode != 0
    expected = "homelab-release-env: DB_CA_CERT is not a PEM certificate"
    assert expected in res.stderr
    assert_nothing_written(kit, out, res)


def test_a_malformed_mtls_ca_is_refused_without_printing_it(kit):
    out = kit.work / "bad.env"
    res = kit.build("staging", kit.base_env, out, mtls_ca=PROBE)
    assert res.returncode != 0
    assert_nothing_written(kit, out, res)


def test_a_ca_key_that_does_not_match_its_certificate_is_refused(kit):
    out = kit.work / "mis.env"
    res = kit.build("staging", kit.base_env, out, mtls_ca=kit.mismatched_ca)
    assert res.returncode != 0
    assert "does not match" in res.stderr
    assert "PRIVATE KEY" not in res.stdout + res.stderr
    assert_nothing_written(kit, out, res)


@pytest.mark.parametrize("failure", ["bad target", "mismatched CA key"])
def test_a_failed_build_leaves_an_existing_release_file_untouched(kit, failure):
    out = kit.work / "existing.env"
    out.write_text("previous release\n")
    if failure == "bad target":
        res = kit.build("qa", kit.base_env, out)
    else:
        res = kit.build("staging", kit.base_env, out, mtls_ca=kit.mismatched_ca)
    assert res.returncode != 0
    assert out.read_text() == "previous release\n"
    assert not out.with_name(out.name + ".tmp").exists()
    assert kit.tmp_clean()


def test_app_env_that_is_not_utf8_is_refused_without_a_traceback(kit):
    out = kit.work / "notutf8.env"
    env = kit.environ("staging", "replaced below")
    raw = {os.fsencode(k): os.fsencode(v) for k, v in env.items()}
    raw[b"APP_ENV"] = b"DB_PASSWORD=pw\nNOTE=\xff" + PROBE.encode()
    res = subprocess.run(
        [sys.executable, str(BUILDER), str(kit.images), str(out)],
        env=raw,
        capture_output=True,
        check=False,
    )
    assert res.returncode == 1
    assert b"homelab-release-env: APP_ENV is not valid UTF-8" in res.stderr
    assert b"Traceback" not in res.stderr
    assert PROBE.encode() not in res.stdout + res.stderr
    assert not out.exists() and kit.tmp_clean()


@pytest.mark.parametrize(
    ("target", "db", "role", "appenv"),
    [
        ("staging", "xstockstrat-staging", "xstockstrat_staging", "staging"),
        (
            "production",
            "xstockstrat-production",
            "xstockstrat_production",
            "production",
        ),
    ],
)
def test_a_release_file_is_owner_only_ordered_and_names_the_target(
    kit, target, db, role, appenv
):
    out = kit.work / f"contract-{target}.env"
    res = kit.build(target, kit.base_env, out)
    assert res.returncode == 0, res.stderr
    assert res.stdout == "" and PROBE not in res.stderr
    assert stat.S_IMODE(out.stat().st_mode) == 0o600
    assert not out.with_name(out.name + ".tmp").exists() and kit.tmp_clean()

    head = [
        *kit.base_env.split("\n"),
        f"DB_HOST={HOST}",
        f"DB_NAME={db}",
        f"DB_USER={role}",
        f"APPLICATION_ENV={appenv}",
        "LIVE_TRADING_ENABLED=false",
        *kit.images.read_text().splitlines(),
    ]
    lines = out.read_text().splitlines()
    assert lines[: len(head)] == head
    tail = [line.split("=", 1)[0] for line in lines[len(head) :]]
    assert tail[0] == "MTLS_CA_CERT" and tail[-1] == "DATABASE_CA_CERT"
    leaves = tail[1:-1]
    assert leaves
    assert all(re.fullmatch(r"[A-Z]+_MTLS_(CERT|KEY)", k) for k in leaves)
    # Every image but the migrator has a leaf.
    assert len(leaves) == 2 * (kit.image_count - 1)


def live_lines(out):
    lines = out.read_text().splitlines()
    return [line for line in lines if "LIVE_TRADING_ENABLED" in line]


@pytest.mark.parametrize("live", [None, ""])
def test_live_trading_is_written_off_when_the_job_sets_nothing(kit, live):
    """@AC-66."""
    out = kit.built("staging", kit.base_env, "live-unset.env", live=live)
    lines = out.read_text().splitlines()
    assert live_lines(out) == ["LIVE_TRADING_ENABLED=false"]
    assert "APPLICATION_ENV=staging" in lines
    assert not [line for line in lines if line.startswith("TRADING_MODE=")]


@pytest.mark.parametrize("live", ["true", "false"])
def test_live_trading_is_written_as_the_job_says(kit, live):
    """@AC-67."""
    out = kit.built("staging", kit.base_env, "live-set.env", live=live)
    assert live_lines(out) == [f"LIVE_TRADING_ENABLED={live}"]


@pytest.mark.parametrize("value", ["1", "TRUE", "yes", " true", PROBE])
def test_an_unclear_live_trading_value_stops_the_release(kit, value):
    """@AC-68."""
    out = kit.work / "live-unclear.env"
    res = kit.build("staging", kit.base_env, out, live=value)
    assert res.returncode == 1
    assert (
        res.stderr == f"{hre.NAME}: LIVE_TRADING_ENABLED must be true, false or unset\n"
    )
    assert_nothing_written(kit, out, res)


@pytest.mark.parametrize(
    "line",
    [
        "LIVE_TRADING_ENABLED=true",
        "export LIVE_TRADING_ENABLED=true",
        "LIVE_TRADING_ENABLED: true",
    ],
)
def test_app_env_cannot_turn_live_trading_on(kit, line):
    """@AC-69."""
    out = kit.built("staging", f"{kit.base_env}\n{line}", "live-appenv.env")
    assert live_lines(out) == ["LIVE_TRADING_ENABLED=false"]


OWNED_KEYS = [
    "DB_HOST",
    "DB_NAME",
    "DB_USER",
    "DATABASE_CA_CERT",
    "APPLICATION_ENV",
    "TRADING_MODE",
    "LIVE_TRADING_ENABLED",
    "IMAGE_UI",
    "IMAGE_DB_MIGRATOR",
    "MTLS_CA_CERT",
    "TRADING_MTLS_CERT",
    "UI_MTLS_KEY",
]
OWNED_FORMS = [
    "{k}={v}",
    "  {k}={v}",
    "export {k}={v}",
    "\texport \t{k} \t= {v}",
    "{k}: {v}",
    "{k}\r={v}",
]
KEPT_LINES = [
    "XDB_HOST=keep_1",
    "db_host=keep_2",
    "DB_HOSTS=keep_3",
    "# DB_HOST=keep_4",
    "IMAGE_=keep_5",
    "CONFIG_SERVICE_MTLS_CERT=keep_6",
    "exportDB_HOST=keep_7",
    "NOTE=DB_HOST=keep_8",
]


@pytest.mark.parametrize("key", OWNED_KEYS)
@pytest.mark.parametrize("form", OWNED_FORMS)
def test_every_spelling_of_a_pipeline_owned_key_is_dropped(key, form):
    line = form.format(k=key, v=EVIL)
    assert hre.filter_app_env(f"A=1\n{line}\nB=2") == "A=1\nB=2\n"


def test_lines_that_only_resemble_an_owned_key_pass_through_verbatim():
    kept = "".join(f"{line}\n" for line in KEPT_LINES)
    assert hre.filter_app_env("\n".join(KEPT_LINES)) == kept


VALUE_WITH_OTHER_LINE_ENDS = "A=1\x0bDB_NAME=x\x85DB_USER=y\u2028DB_HOST=z"


@pytest.mark.parametrize(
    ("app_env", "expected"),
    [
        ("A=1", "A=1\n"),
        # A trailing newline stays a blank line, as `printf '%s\n' "$APP_ENV"` wrote it.
        ("A=1\n", "A=1\n\n"),
        # Everything filtered: no blank line, no failure.
        ("DB_NAME=x\nIMAGE_UI=y", ""),
        (VALUE_WITH_OTHER_LINE_ENDS, VALUE_WITH_OTHER_LINE_ENDS + "\n"),
    ],
)
def test_lines_are_split_on_newline_only(app_env, expected):
    assert hre.filter_app_env(app_env) == expected


def test_app_env_cannot_override_a_pipeline_owned_key_in_the_release_file(kit):
    spellings = [f.format(k=k, v=EVIL) for k in OWNED_KEYS for f in OWNED_FORMS[:5]]
    override = "\n".join([kit.base_env, *spellings, *KEPT_LINES])
    out = kit.built("production", override, "filter.env")
    lines = out.read_text().splitlines()
    assert [line for line in lines if EVIL in line] == []
    assert [line for line in lines if "keep_" in line] == KEPT_LINES
    assert [line for line in lines if line.startswith("DB_NAME=")] == [
        "DB_NAME=xstockstrat-production"
    ]


# ── the render the release file feeds ────────────────────────────────────────


@pytest.fixture(scope="module")
def rk(kit):
    _need(["docker", "jq"], compose=True)
    assert kit.image_count == 13, "compose.yml does not name 13 images"
    return kit


def check(env_file, target):
    return subprocess.run(
        ["bash", str(CHECK), str(env_file), target],
        env=Kit.base_environ(),
        capture_output=True,
        text=True,
        check=False,
    )


def render(env_file, compose=COMPOSE):
    res = subprocess.run(
        ["docker", "compose", "--env-file", str(env_file), "-f", str(compose)]
        + ["config", "--format", "json"],
        env=Kit.base_environ(),
        capture_output=True,
        text=True,
        check=False,
    )
    assert res.returncode == 0, "render failed"
    return json.loads(res.stdout)


def envv(doc, service, key):
    return (doc["services"][service].get("environment") or {}).get(key, "MISSING")


def apps(doc):
    return [s for s in doc["services"] if s != "db-migrator"]


def assert_env_all(doc, appenv, live="false"):
    for s in apps(doc):
        assert envv(doc, s, "APPLICATION_ENV") == appenv, s
    for s in doc["services"]:
        assert envv(doc, s, "TRADING_MODE") == "MISSING", s
        want = live if s == "xstockstrat-trading" else "MISSING"
        assert envv(doc, s, "LIVE_TRADING_ENABLED") == want, s


def db_url(target, port):
    return (
        f"postgresql://xstockstrat_{target}:pw@{HOST}:{port}"
        f"/xstockstrat-{target}?sslmode=require"
    )


def checked_render(kit, target, name):
    env_file = kit.built(target, kit.base_env, name)
    res = check(env_file, target)
    assert res.returncode == 0, res.stderr
    return env_file, render(env_file)


@pytest.fixture(scope="module")
def staging(rk):
    return checked_render(rk, "staging", "staging.env")


@pytest.fixture(scope="module")
def production(rk):
    return checked_render(rk, "production", "prod.env")


def test_staging_renders_its_database_routes_and_mode(staging):
    _, doc = staging
    assert envv(doc, "xstockstrat-trading", "DATABASE_URL") == db_url("staging", 6432)
    assert envv(doc, "xstockstrat-trading", "DB_PGBOUNCER") == "true"
    assert envv(doc, "xstockstrat-config", "DATABASE_URL") == db_url("staging", 5432)
    assert envv(doc, "xstockstrat-config", "DB_PGBOUNCER") == "MISSING"
    assert_env_all(doc, "staging")


def test_staging_exports_telemetry_as_homelab(staging):
    _, doc = staging
    for s in apps(doc):
        assert envv(doc, s, "OTEL_ENABLED") == "true", s
        assert envv(doc, s, "HOST_PROVIDER") == "homelab", s
        assert envv(doc, s, "OTEL_EXPORTER_OTLP_ENDPOINT") not in ("", "MISSING"), s
        headers = envv(doc, s, "OTEL_EXPORTER_OTLP_HEADERS")
        assert headers.startswith("Authorization="), s


def test_staging_gives_the_db_ca_to_the_direct_services_only(rk, staging):
    _, doc = staging
    db_ca = rk.dbca.read_text()
    for s in ["config", "ledger", "identity", "notify", "ui"]:
        assert envv(doc, f"xstockstrat-{s}", "DATABASE_CA_CERT") == db_ca, s
    assert envv(doc, "xstockstrat-trading", "DATABASE_CA_CERT") == "MISSING"


def test_staging_render_shape(staging):
    _, doc = staging
    services = doc["services"]
    assert envv(doc, "xstockstrat-ui", "HOSTNAME") == "0.0.0.0"
    agent_port = envv(doc, "xstockstrat-agent", "GRPC_PORT")
    agent_endpoint = envv(doc, "xstockstrat-ui", "AGENT_ENDPOINT")
    assert agent_endpoint == f"xstockstrat-agent:{agent_port}"
    assert envv(doc, "xstockstrat-trading", "OTEL_ENABLED") == "true"
    assert len(services) == 13
    built_or_mounted = [
        n for n, s in services.items() if "build" in s or s.get("volumes")
    ]
    assert built_or_mounted == []
    unpinned = [
        n
        for n, s in services.items()
        if not re.search(r"@sha256:[0-9a-f]{64}$", s["image"])
    ]
    assert unpinned == []
    no_healthcheck = [
        n
        for n in apps(doc)
        if (services[n].get("healthcheck") or {}).get("test") is None
    ]
    assert no_healthcheck == []
    published = sorted(
        f"{n}={','.join(str(p['published']) for p in s['ports'])}"
        for n, s in services.items()
        if s.get("ports")
    )
    assert published == ["xstockstrat-agent=9000", "xstockstrat-ui=3000"]


def test_production_renders_its_database_and_mode(production):
    _, doc = production
    assert envv(doc, "xstockstrat-config", "DATABASE_URL") == db_url("production", 5432)
    assert_env_all(doc, "production")


def test_only_the_trading_service_receives_the_live_trading_switch(rk):
    """@AC-70."""
    env_file = rk.built("staging", rk.base_env, "live-render.env", live="true")
    res = check(env_file, "staging")
    assert res.returncode == 0, res.stderr
    assert_env_all(render(env_file), "staging", live="true")
    local = (REPO / "docker-compose.yml").read_text()
    assert "LIVE_TRADING_ENABLED" not in local and "TRADING_MODE" not in local


def test_app_env_cannot_override_pipeline_owned_values_in_the_render(rk):
    override = "\n".join(
        [
            rk.base_env,
            f"DB_NAME={EVIL}",
            f"DB_USER={EVIL}",
            f"DATABASE_CA_CERT={EVIL}",
            f"IMAGE_UI={EVIL}",
            f"APPLICATION_ENV={EVIL}",
            "export TRADING_MODE=paper",
            "LIVE_TRADING_ENABLED=true",
            f"DB_HOST: {EVIL}.example.test",
            "OTEL_ENABLED=false",
            "HOST_PROVIDER=digitalocean",
        ]
    )
    env_file = rk.built("production", override, "override.env")
    lines = env_file.read_text().splitlines()
    # Precondition: these two lines pass through the filter.
    assert "OTEL_ENABLED=false" in lines and "HOST_PROVIDER=digitalocean" in lines
    assert EVIL not in env_file.read_text()
    res = check(env_file, "production")
    assert res.returncode == 0, res.stderr
    doc = render(env_file)
    assert envv(doc, "xstockstrat-config", "DATABASE_URL") == db_url("production", 5432)
    ui_image = f"ghcr.io/davcs86/xstockstrat/xstockstrat-ui@sha256:{HEX}"
    assert doc["services"]["xstockstrat-ui"]["image"] == ui_image
    assert_env_all(doc, "production")
    for s in apps(doc):
        assert envv(doc, s, "OTEL_ENABLED") == "true", s
        assert envv(doc, s, "HOST_PROVIDER") == "homelab", s


def test_mtls_leaf_verifies_against_the_rendered_ca(rk, production, tmp_path):
    _, doc = production
    env = doc["services"]["xstockstrat-trading"]["environment"]
    cert, key, ca = tmp_path / "c.pem", tmp_path / "k.pem", tmp_path / "ca.pem"
    cert.write_text(env["MTLS_CERT"])
    key.write_text(env["MTLS_KEY"])
    ca.write_text(env["MTLS_CA_CERT"])

    def openssl(*args):
        return subprocess.run(
            ["openssl", *args], capture_output=True, text=True, check=False
        )

    assert openssl("verify", "-CAfile", str(ca), str(cert)).returncode == 0
    text = openssl("x509", "-in", str(cert), "-noout", "-text").stdout
    assert "DNS:xstockstrat-trading" in text
    cert_pub = openssl("x509", "-in", str(cert), "-noout", "-pubkey").stdout
    assert cert_pub and cert_pub == openssl("pkey", "-in", str(key), "-pubout").stdout
    assert ca.read_text() == (rk.ca / "_ca" / "ca.pem").read_text()


def without(app_env, prefix):
    lines = app_env.split("\n")
    return "\n".join(line for line in lines if not line.startswith(prefix))


def test_a_missing_required_value_names_the_variable(rk):
    env_file = rk.built("staging", without(rk.base_env, "DB_PASSWORD="), "nopw.env")
    res = check(env_file, "staging")
    assert res.returncode != 0
    assert "required variable DB_PASSWORD is missing a value" in res.stderr


def oracle(text, target="production", host=HOST):
    res = subprocess.run(
        ["jq", "-c", "--arg", "target", target, "--arg", "host", host]
        + ["-f", str(ORACLE)],
        input=text,
        capture_output=True,
        text=True,
        check=False,
    )
    return res.stdout.strip() if res.returncode == 0 else "ERR"


def test_the_oracle_passes_the_unmodified_production_render(production):
    assert oracle(json.dumps(production[1])) == "[]"


TRD = '.services["xstockstrat-trading"]'
CFG = '.services["xstockstrat-config"]'
UI = '.services["xstockstrat-ui"]'
IND = '.services["xstockstrat-indicators"]'
NTF = '.services["xstockstrat-notify"]'
ANA = '.services["xstockstrat-analysis"]'
LED = '.services["xstockstrat-ledger"]'
IDN = '.services["xstockstrat-identity"]'
ING = '.services["xstockstrat-ingest"]'
OTHER_LIMITS = (
    '[.services | to_entries[] | select(.key != "xstockstrat-ui" and .key != "db-migrator")'
    ' | .value.mem_limit // "0" | tonumber] | add'
)
MUTATIONS = [
    ("services", 'del(.services["db-migrator"])'),
    ("unclassified:xstockstrat-new", f'.services["xstockstrat-new"] = {TRD}'),
    ("depends-migrator:xstockstrat-config", f'del({CFG}.depends_on["db-migrator"])'),
    ("depends-migrator:xstockstrat-trading", f'del({CFG}.depends_on["db-migrator"])'),
    ("ui-hostname", f"del({UI}.environment.HOSTNAME)"),
    ("agent-endpoint", f"del({UI}.environment.AGENT_ENDPOINT)"),
    (
        "agent-endpoint",
        f'{UI}.environment.AGENT_ENDPOINT = "http://xstockstrat-agent:50061"',
    ),
    (
        "agent-endpoint",
        '.services["xstockstrat-agent"].environment.GRPC_PORT = "50062"',
    ),
    (
        "live-trading:xstockstrat-trading",
        f'{TRD}.environment.LIVE_TRADING_ENABLED = "yes"',
    ),
    (
        "live-trading:xstockstrat-trading",
        f"del({TRD}.environment.LIVE_TRADING_ENABLED)",
    ),
    ("live-trading:xstockstrat-ui", f'{UI}.environment.LIVE_TRADING_ENABLED = "true"'),
    (
        "live-trading:db-migrator",
        '.services["db-migrator"].environment.LIVE_TRADING_ENABLED = "false"',
    ),
    ("legacy-trading-mode:xstockstrat-ui", f'{UI}.environment.TRADING_MODE = "paper"'),
    (
        "image:xstockstrat-config",
        f'{CFG}.image = "ghcr.io/davcs86/xstockstrat/xstockstrat-config:latest"',
    ),
    ("ports", f'{TRD}.ports = [{{"target": 50051, "published": "50051"}}]'),
    ("direct:xstockstrat-config", f'{CFG}.environment.DB_PGBOUNCER = "true"'),
    (
        "healthcheck:xstockstrat-ledger",
        'del(.services["xstockstrat-ledger"].healthcheck)',
    ),
    ("db-ca:xstockstrat-config", f"del({CFG}.environment.DATABASE_CA_CERT)"),
    ("db-ca:xstockstrat-ui", f'{UI}.environment.DATABASE_CA_CERT = "x"'),
    ("services", ".services = {}"),
    ("pooled:xstockstrat-trading", f'{TRD}.environment.DATABASE_URL = "x-{PROBE}"'),
    ("mtls:xstockstrat-trading", f'{TRD}.environment.MTLS_KEY = "{PROBE}"'),
    (
        "direct:xstockstrat-config",
        (
            f"{CFG}.environment.DATABASE_URL"
            ' |= sub("xstockstrat_production:"; "xstockstrat-production:")'
        ),
    ),
    (
        "direct:xstockstrat-config",
        (
            f"{CFG}.environment.DATABASE_URL"
            ' |= sub("/xstockstrat-production[?]"; "/xstockstrat_production?")'
        ),
    ),
    ("pool-budget", f'{CFG}.environment.DB_POOL_MAX = "5"'),
    ("pool-budget", f"del({NTF}.environment.DB_POOL_MAX)"),
    ("pool-budget:xstockstrat-trading", f'{TRD}.environment.DB_POOL_MAX = "2"'),
    ("mem-limit:xstockstrat-trading", f"del({TRD}.mem_limit)"),
    ("mem-budget", f"{UI}.mem_limit = (3221225473 - ({OTHER_LIMITS}) | tostring)"),
    ("mem-limit:xstockstrat-indicators", f"del({IND}.mem_limit)"),
    ("mem-limit:xstockstrat-indicators", f"del({IND}.memswap_limit)"),
    ("mem-limit:xstockstrat-indicators", f'{IND}.mem_limit = "1073741824"'),
    ("mem-limit:xstockstrat-ledger", f'{LED}.mem_limit = "67108864"'),
    ("mem-limit:xstockstrat-ledger", f'{LED}.environment.GOMEMLIMIT = "64MiB"'),
    ("mem-limit:xstockstrat-ledger", f"del({LED}.environment.GOMEMLIMIT)"),
    ("mem-limit:xstockstrat-identity", f'{IDN}.mem_limit = "67108864"'),
    ("mem-limit:xstockstrat-identity", f'{IDN}.environment.GOMEMLIMIT = "64MiB"'),
    ("mem-limit:xstockstrat-identity", f"del({IDN}.environment.GOMEMLIMIT)"),
    ("mem-limit:xstockstrat-ingest", f'{ING}.mem_limit = "67108864"'),
    ("mem-limit:xstockstrat-ingest", f'{ING}.environment.GOMEMLIMIT = "64MiB"'),
    ("mem-limit:xstockstrat-ingest", f"del({ING}.environment.GOMEMLIMIT)"),
    ("mem-limit:xstockstrat-notify", f'{NTF}.mem_limit = "67108864"'),
    ("mem-limit:xstockstrat-notify", f'{NTF}.environment.GOMEMLIMIT = "64MiB"'),
    ("mem-limit:xstockstrat-notify", f"del({NTF}.environment.GOMEMLIMIT)"),
    ("mem-limit:xstockstrat-config", f'{CFG}.mem_limit = "134217728"'),
    ("mem-limit:xstockstrat-config", f'{CFG}.environment.GOMEMLIMIT = "96MiB"'),
    ("mem-limit:xstockstrat-config", f"del({CFG}.environment.GOMEMLIMIT)"),
    ("notify-identity", f"del({NTF}.environment.IDENTITY_ENDPOINT)"),
    (
        "notify-identity",
        f'{NTF}.environment.IDENTITY_ENDPOINT = "http://xstockstrat-identity:50058"',
    ),
    ("otel:xstockstrat-ui", f'{UI}.environment.OTEL_ENABLED = "false"'),
    (
        "otel:xstockstrat-trading",
        f'{TRD}.environment.OTEL_EXPORTER_OTLP_HEADERS = "{PROBE}"',
    ),
    (
        "host-provider:xstockstrat-analysis",
        f'{ANA}.environment.HOST_PROVIDER = "digitalocean"',
    ),
    ("application-env:", ".", "staging"),
    ("target", ".", "qa"),
]


@pytest.mark.parametrize("case", MUTATIONS, ids=lambda c: f"{c[0]} <- {c[1][-40:]}")
def test_the_oracle_names_every_broken_render_without_printing_a_value(
    production, case
):
    label, jq_filter, target = (*case, "production")[:3]
    mutated = subprocess.run(
        ["jq", jq_filter],
        input=json.dumps(production[1]),
        capture_output=True,
        text=True,
        check=False,
    )
    out = oracle(mutated.stdout, target) if mutated.returncode == 0 else "ERR"
    assert f'"{label}' in out
    assert PROBE not in out


def test_indicators_renders_a_768_mib_memory_and_swap_limit(production):
    svc = production[1]["services"]["xstockstrat-indicators"]
    limits = (str(svc["mem_limit"]), str(svc["memswap_limit"]))
    assert limits == ("805306368", "805306368")


def test_the_oracle_reports_a_malformed_db_host_and_a_non_object_input(production):
    out = oracle(json.dumps(production[1]), host=f"x/{PROBE}")
    assert '"db-host"' in out and PROBE not in out
    out = oracle(f'"{PROBE}"')
    assert out not in ("", "[]", "ERR") and PROBE not in out


def test_a_line_compose_cannot_parse_fails_the_render_without_printing_the_file(rk):
    garbled = f"{rk.base_env}\nBAD!KEY={PROBE}"
    res = check(rk.built("staging", garbled, "garbled.env"), "staging")
    assert res.returncode != 0
    assert PROBE not in res.stdout + res.stderr
    assert "details suppressed" in res.stderr


def test_an_unclosed_quote_fails_the_render_without_printing_the_rest_of_the_file(rk):
    unclosed = f'{rk.base_env}\nBROKEN="{PROBE}'
    res = check(rk.built("staging", unclosed, "unclosed.env"), "staging")
    assert res.returncode != 0
    assert PROBE not in res.stdout + res.stderr
    assert "PRIVATE KEY" not in res.stdout + res.stderr


# Rollback and skew (feature 332): an old ref with a new image fails closed; a new ref with an old image is inert.


def test_a_release_without_the_otlp_lines_fails_closed(rk):
    no_otlp = without(rk.base_env, "OTEL_EXPORTER_OTLP_")
    res = check(rk.built("staging", no_otlp, "nootlp.env"), "staging")
    assert res.returncode != 0
    named = (
        r"required variable OTEL_EXPORTER_OTLP_(ENDPOINT|HEADERS) is missing a value"
    )
    assert re.search(named, res.stderr)

    no_header = without(rk.base_env, "OTEL_EXPORTER_OTLP_HEADERS=")
    res = check(rk.built("staging", no_header, "nohdr.env"), "staging")
    assert res.returncode != 0
    named = "required variable OTEL_EXPORTER_OTLP_HEADERS is missing a value"
    assert named in res.stderr
    assert PROBE not in res.stdout + res.stderr


def test_an_older_compose_file_ignores_the_new_release_lines(staging, tmp_path):
    env_file, _ = staging
    old = tmp_path / "old-compose.yml"
    kept = [
        line.replace('OTEL_ENABLED: "true"', 'OTEL_ENABLED: "false"')
        for line in COMPOSE.read_text().splitlines(keepends=True)
        if "HOST_PROVIDER:" not in line and "OTEL_EXPORTER_OTLP_" not in line
    ]
    old.write_text("".join(kept))
    doc = render(env_file, old)
    for s in apps(doc):
        assert envv(doc, s, "OTEL_EXPORTER_OTLP_HEADERS") == "MISSING", s
        assert envv(doc, s, "OTEL_ENABLED") == "false", s
