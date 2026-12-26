"""Order and gating rules of .github/workflows/deploy-homelab.yml, read as text (feature 390)."""

import re
import subprocess

import pytest
from conftest import SCRIPTS_DIR

WORKFLOW = SCRIPTS_DIR.parent / ".github" / "workflows" / "deploy-homelab.yml"
TAG_STEP = "Validate the image tag (production only from main)"
CHECKOUT_STEP = "Check out the images' own commit"
VARIABLE = "LIVE_TRADING_ENABLED"
REPO_LEVEL = "${{ vars.LIVE_TRADING_ENABLED }}"
GUARD = 'python3 scripts/check-live-trading-gate.py "$src"'


def job(name):
    """The job's lines, from its `  <name>:` key to the next job."""
    lines = WORKFLOW.read_text().splitlines()
    start = lines.index(f"  {name}:")
    rest = lines[start + 1 :]
    end = next((i for i, line in enumerate(rest) if re.match(r"  \S", line)), len(rest))
    return rest[:end]


def steps(name):
    """[(step name or '', step text)] in file order."""
    out = []
    for line in job(name)[job(name).index("    steps:") + 1 :]:
        if line.startswith("      - "):
            named = re.fullmatch(r"      - name: (.*)", line)
            out.append([named.group(1) if named else "", ""])
        if out:
            out[-1][1] += line + "\n"
    return [(n, body) for n, body in out]


def step(job_name, step_name):
    found = [body for n, body in steps(job_name) if n == step_name]
    assert len(found) == 1, f"{step_name!r} appears {len(found)} times"
    return found[0]


def run_script(body):
    """The step's `run: |` block, dedented."""
    block = body.split("        run: |\n", 1)[1]
    return "".join(line[10:] + "\n" for line in block.splitlines())


def test_the_guard_runs_after_the_production_branch_rule_and_before_the_commit_is_used():
    """@AC-73."""
    body = step("deploy", TAG_STEP)
    branch_rule = body.index("production deploys run only from main")
    guard = body.index(GUARD)
    written = body.index("SRC_SHA=")
    assert branch_rule < guard < written
    names = [n for n, _ in steps("deploy")]
    assert names.index(TAG_STEP) < names.index(CHECKOUT_STEP)
    assert sum(GUARD in b for _, b in steps("deploy")) == 1


def repo_level_step():
    found = [body for _, body in steps("validate") if REPO_LEVEL in body]
    assert len(found) == 1
    return found[0]


def test_validate_has_no_environment_and_deploy_waits_for_it():
    """@AC-140."""
    assert not [line for line in job("validate") if line.startswith("    environment:")]
    assert "    needs: validate" in job("deploy")
    assert f"      {VARIABLE}: {REPO_LEVEL}" in job("deploy")


@pytest.mark.parametrize(("value", "code"), [("true", 1), ("false", 1), ("", 0)])
def test_a_repository_level_value_fails_validate(value, code):
    """@AC-140."""
    body = repo_level_step()
    name = re.search(rf"          (\w+): {re.escape(REPO_LEVEL)}\n", body).group(1)
    res = subprocess.run(
        ["bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", run_script(body)],
        env={"PATH": "/usr/bin:/bin", name: value},
        check=False,
        capture_output=True,
        text=True,
    )
    assert res.returncode == code
    if code:
        error = res.stdout + res.stderr
        assert "::error::" in error and VARIABLE in error and "environment" in error
