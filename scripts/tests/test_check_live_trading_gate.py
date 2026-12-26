"""Tests for scripts/check-live-trading-gate.py: a throwaway repository, then this repository's own commit (feature 390)."""

import os
import subprocess
import sys

import pytest
from conftest import SCRIPTS_DIR, load_script

gate = load_script("check-live-trading-gate.py")
SCRIPT = SCRIPTS_DIR / "check-live-trading-gate.py"
REPO = SCRIPTS_DIR.parent
WITHOUT = (
    'package config\n\nimport "os"\n\n'
    "// LIVE_TRADING_ENABLED is not read by this build.\n"
    'var Env = os.Getenv("APPLICATION_ENV")\n'
)
WITH = WITHOUT + 'var Live = os.Getenv("LIVE_TRADING_ENABLED") == "true"\n'


def git(repo, *args):
    identity = ["-c", "user.name=t", "-c", "user.email=t@example.invalid"]
    done = subprocess.run(
        ["git", *identity, "-c", "commit.gpgsign=false", *args],
        cwd=repo,
        check=True,
        capture_output=True,
        text=True,
    )
    return done.stdout.strip()


def commit(repo, rel, text):
    path = repo / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    git(repo, "add", "-A")
    git(repo, "commit", "-q", "-m", "c")
    return git(repo, "rev-parse", "HEAD")


def run(repo, *args, live=None):
    env = {k: v for k, v in os.environ.items() if k != gate.VARIABLE}
    if live is not None:
        env[gate.VARIABLE] = live
    return subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        cwd=repo,
        env=env,
        check=False,
        capture_output=True,
        text=True,
        stdin=subprocess.DEVNULL,
    )


@pytest.fixture
def repo(tmp_path):
    git(tmp_path, "init", "-q")
    return tmp_path


@pytest.mark.parametrize("live", [None, "false", "true"])
def test_a_build_without_the_switch_is_refused_whatever_the_job_says(repo, live):
    """@AC-71."""
    old = commit(repo, gate.CONFIG, WITHOUT)
    new = commit(repo, gate.CONFIG, WITH)
    res = run(repo, old, live=live)
    assert res.returncode == 1
    assert old in res.stderr and gate.VARIABLE in res.stderr
    assert res.stdout == ""
    accepted = run(repo, new, live=live)
    assert (accepted.returncode, accepted.stderr) == (0, "")


def test_a_commit_without_the_trading_config_is_refused(repo):
    bare = commit(repo, "README", "x\n")
    res = run(repo, bare)
    assert res.returncode == 1
    assert res.stderr.startswith(f"{gate.NAME}: {bare} has no readable {gate.CONFIG}")
    assert gate.VARIABLE in res.stderr


def test_this_repositorys_own_commit_passes():
    """@AC-72."""
    head = git(REPO, "rev-parse", "HEAD")
    res = run(REPO, head)
    assert res.returncode == 0, res.stderr


@pytest.mark.parametrize("arg", ["HEAD", "--help", "abc", ""])
def test_anything_but_a_hex_commit_is_refused(repo, arg):
    commit(repo, gate.CONFIG, WITH)
    res = run(repo, arg)
    assert res.returncode == 1
    assert res.stderr.startswith(f"{gate.NAME}: ")


@pytest.mark.parametrize("args", [[], ["a", "b"]])
def test_wrong_argument_count_prints_usage_and_exits_1(repo, args):
    res = run(repo, *args)
    assert res.returncode == 1
    assert res.stderr.startswith("usage: ")


@pytest.mark.parametrize(
    ("source", "reads"),
    [
        (WITH, True),
        (WITHOUT, False),
        ('x := getEnv("LIVE_TRADING_ENABLED", "false")\n', True),
        ('v, ok := os.LookupEnv("LIVE_TRADING_ENABLED")\n', True),
        ('// os.Getenv("LIVE_TRADING_ENABLED")\n', False),
        ('const name = "LIVE_TRADING_ENABLED"\n', False),
        ('os.Getenv("LIVE_TRADING_ENABLED_OLD")\n', False),
    ],
)
def test_only_an_environment_read_outside_a_comment_counts(source, reads):
    assert gate.reads_variable(source) is reads
