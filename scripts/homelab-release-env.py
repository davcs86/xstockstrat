#!/usr/bin/env python3
"""scripts/homelab-release-env.py <images_env> <out_env>

Reads TARGET_ENV, APP_ENV, MTLS_CA, DB_CA_CERT and LIVE_TRADING_ENABLED (true, false or unset = false) from
the environment. Pipeline-owned keys are dropped from APP_ENV and written last; never print a value.
"""

import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

NAME = "homelab-release-env"
SCRIPTS = Path(__file__).resolve().parent
# Database host, names and roles are homelab-edge's db_host / db_workloads; change both repos together.
DB_HOST = "db.ts.natanddavehouse.com"
TARGETS = {
    "production": ("xstockstrat-production", "xstockstrat_production", "production"),
    "staging": ("xstockstrat-staging", "xstockstrat_staging", "staging"),
}
LIVE = "LIVE_TRADING_ENABLED"
REQUIRED = ("APP_ENV", "MTLS_CA", "DB_CA_CERT")
_SP = r"[ \t\n\v\f\r]"
OWNED = re.compile(
    rf"{_SP}*(export{_SP}+)?"
    r"(DB_HOST|DB_NAME|DB_USER|DATABASE_CA_CERT|APPLICATION_ENV|TRADING_MODE|LIVE_TRADING_ENABLED|IMAGE_[A-Z_]+"
    rf"|MTLS_CA_CERT|[A-Z]+_MTLS_(CERT|KEY)){_SP}*[=:]"
)


class Refused(Exception):
    """A bad input; the message names a variable or a path, never a value."""


class ChildFailed(Exception):
    """A helper exited non-zero after printing its own message."""

    def __init__(self, code: int):
        super().__init__(code)
        self.code = code


def filter_app_env(app_env: str) -> str:
    """APP_ENV without its pipeline-owned lines. Lines end at a newline only, as dotenv reads them."""
    lines = (app_env + "\n").split("\n")[:-1]
    return "".join(f"{line}\n" for line in lines if not OWNED.match(line))


def _child(cmd, certs: str, **kwargs) -> subprocess.CompletedProcess:
    done = subprocess.run(
        [str(c) for c in cmd],
        env={**os.environ, "CERTS_DIR": certs},
        check=False,
        **kwargs,
    )
    if done.returncode != 0:
        raise ChildFailed(done.returncode)
    return done


def build(images: str, out: str, env) -> None:
    for name in REQUIRED:
        if not env.get(name):
            raise Refused(f"{name} is required")
    target = TARGETS.get(env.get("TARGET_ENV", ""))
    if target is None:
        raise Refused("TARGET_ENV must be staging or production")
    db, role, appenv = target
    live = env.get(LIVE) or "false"
    if live not in ("true", "false"):
        raise Refused(f"{LIVE} must be true, false or unset")
    if not (os.path.isfile(images) and os.path.getsize(images) > 0):
        raise Refused(f"{images} is empty")
    for name in REQUIRED:
        try:
            env[name].encode("utf-8")
        except UnicodeEncodeError:
            raise Refused(f"{name} is not valid UTF-8") from None

    # DB_CA_CERT is homelab-edge's db_tls_ca_crt; the direct-route services verify the Postgres server cert against it.
    pem = subprocess.run(
        ["openssl", "x509", "-noout"],
        input=(env["DB_CA_CERT"] + "\n").encode(),
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        check=False,
    )
    if pem.returncode != 0:
        raise Refused("DB_CA_CERT is not a PEM certificate")

    certs = tempfile.mkdtemp()
    tmp = f"{out}.tmp"
    try:
        _child(["bash", SCRIPTS / "mtls-provision.sh", "decode-ca", certs], certs)
        _child(["bash", SCRIPTS / "gen-dev-certs.sh"], certs, stdout=subprocess.DEVNULL)
        mtls = _child(
            [sys.executable, SCRIPTS / "homelab-mtls-env.py"],
            certs,
            stdout=subprocess.PIPE,
        )
        owned = (
            f"DB_HOST={DB_HOST}\nDB_NAME={db}\nDB_USER={role}\n"
            f"APPLICATION_ENV={appenv}\n{LIVE}={live}\n"
        )
        with open(images, "rb") as f:
            image_lines = f.read()
        body = (
            (filter_app_env(env["APP_ENV"]) + owned).encode()
            + image_lines
            + mtls.stdout
        )
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, "wb") as f:
            f.write(body)
        os.replace(tmp, out)
    finally:
        shutil.rmtree(certs, ignore_errors=True)
        if os.path.exists(tmp):
            os.remove(tmp)


def main(argv) -> int:
    os.umask(0o077)
    if len(argv) != 3:
        print(f"usage: {argv[0]} <images_env> <out_env>", file=sys.stderr)
        return 1
    try:
        build(argv[1], argv[2], os.environ)
    except Refused as exc:
        print(f"{NAME}: {exc}", file=sys.stderr)
        return 1
    except ChildFailed as exc:
        return exc.code
    except (OSError, ValueError, KeyboardInterrupt) as exc:
        # A traceback would print values.
        print(f"{NAME}: failed ({type(exc).__name__})", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
