"""Contract of the shared local_pg fixture module (scripts/local_pg.py): binary lookup and fail-vs-skip."""

import os
import subprocess
import sys
import xml.etree.ElementTree as ET
from types import SimpleNamespace

import pytest
from conftest import SCRIPTS_DIR, load_script

lp = load_script("local_pg.py")


def _path_with_pg_ctl(tmp_path):
    path_dir = tmp_path / "path"
    path_dir.mkdir()
    pg_ctl = path_dir / "pg_ctl"
    pg_ctl.write_text("#!/bin/sh\n")
    pg_ctl.chmod(0o755)
    return path_dir


def _no_path_binaries(tmp_path, monkeypatch):
    empty = tmp_path / "empty"
    empty.mkdir()
    monkeypatch.setenv("PATH", str(empty))
    monkeypatch.delenv("XSTOCKSTRAT_PG_BIN", raising=False)


def test_override_wins_over_pg_ctl_on_path(tmp_path, monkeypatch):
    monkeypatch.setenv("PATH", str(_path_with_pg_ctl(tmp_path)))
    monkeypatch.setenv("XSTOCKSTRAT_PG_BIN", "/override/bin")
    assert lp.pg_bin_dir() == "/override/bin"


def test_pg_ctl_on_path(tmp_path, monkeypatch):
    path_dir = _path_with_pg_ctl(tmp_path)
    monkeypatch.setenv("PATH", str(path_dir))
    monkeypatch.delenv("XSTOCKSTRAT_PG_BIN", raising=False)
    assert lp.pg_bin_dir() == str(path_dir)


def test_newest_install_is_chosen_by_version_number(tmp_path, monkeypatch):
    _no_path_binaries(tmp_path, monkeypatch)
    for version in ("9", "16"):
        (tmp_path / version / "bin").mkdir(parents=True)
        (tmp_path / version / "bin" / "initdb").write_text("")
    (tmp_path / "17" / "bin").mkdir(parents=True)
    dirs = [str(tmp_path / v / "bin") for v in ("9", "16", "17")]

    def fake(pattern):
        return dirs if pattern == "/usr/lib/postgresql/*/bin" else []

    monkeypatch.setattr(lp, "glob", SimpleNamespace(glob=fake))
    assert lp.pg_bin_dir() == str(tmp_path / "16" / "bin")


def test_no_install_returns_none(tmp_path, monkeypatch):
    _no_path_binaries(tmp_path, monkeypatch)
    monkeypatch.setattr(lp, "glob", SimpleNamespace(glob=lambda pattern: []))
    assert lp.pg_bin_dir() is None


def _run_fixture_project(tmp_path, report_name, ci):
    proj = tmp_path / "proj"
    proj.mkdir(exist_ok=True)
    (proj / "pytest.ini").write_text("[pytest]\n")
    (proj / "conftest.py").write_text(
        "import importlib.util\n"
        f"_spec = importlib.util.spec_from_file_location('local_pg', {str(SCRIPTS_DIR / 'local_pg.py')!r})\n"
        "_mod = importlib.util.module_from_spec(_spec)\n"
        "_spec.loader.exec_module(_mod)\n"
        "local_pg = _mod.local_pg\n"
    )
    (proj / "test_x.py").write_text("def test_needs_pg(local_pg):\n    pass\n")
    report = tmp_path / report_name
    env = {
        "PATH": os.environ["PATH"],
        "HOME": os.environ["HOME"],
        "XSTOCKSTRAT_PG_BIN": str(tmp_path / "missing"),
        "PYTEST_DISABLE_PLUGIN_AUTOLOAD": "1",
    }
    if ci:
        env["CI"] = "true"
    done = subprocess.run(
        [
            sys.executable,
            "-m",
            "pytest",
            "-p",
            "no:cacheprovider",
            f"--junitxml={report}",
            str(proj),
        ],
        cwd=proj,
        capture_output=True,
        check=False,
        text=True,
        env=env,
        timeout=120,
    )
    suite = ET.parse(report).getroot().find("testsuite")
    return done.returncode, suite


def test_fixture_fails_under_ci(tmp_path):
    returncode, suite = _run_fixture_project(tmp_path, "ci.xml", ci=True)
    assert returncode == pytest.ExitCode.TESTS_FAILED
    assert (suite.get("tests"), suite.get("errors"), suite.get("skipped")) == (
        "1",
        "1",
        "0",
    )
    error = suite.find("testcase").find("error")
    assert error is not None and "local_pg: " in error.get("message")


def test_fixture_skips_outside_ci(tmp_path):
    returncode, suite = _run_fixture_project(tmp_path, "local.xml", ci=False)
    assert returncode == pytest.ExitCode.OK
    assert (suite.get("tests"), suite.get("skipped"), suite.get("errors")) == (
        "1",
        "1",
        "0",
    )
    skipped = suite.find("testcase").find("skipped")
    assert skipped is not None and skipped.get("message").startswith("local_pg: ")
