"""deploy.yml deploys to DigitalOcean only when the app exists, and fails when it cannot tell."""

import os
import subprocess

import pytest
from conftest import SCRIPTS_DIR

WORKFLOW = SCRIPTS_DIR.parent / ".github" / "workflows" / "deploy.yml"
TEXT = WORKFLOW.read_text()


def job(name):
    """The job's text, from its `  <name>:` key to the next job."""
    body = []
    for line in TEXT.split(f"\n  {name}:\n", 1)[1].splitlines():
        if line.startswith("  ") and not line.startswith("   "):
            break
        body.append(line)
    return "\n".join(body)


def find(tmp_path, doctl):
    """Runs the find step as GitHub does (bash -e) with `doctl` replaced; returns (exit code, outputs)."""
    script = "".join(
        line[10:] + "\n"
        for line in job("app").split("        run: |\n", 1)[1].splitlines()
    )
    stub = tmp_path / "doctl"
    stub.write_text(f"#!/bin/sh\n{doctl}\n")
    stub.chmod(0o755)
    out = tmp_path / "out"
    out.touch()
    env = {
        **os.environ,
        "PATH": f"{tmp_path}:{os.environ['PATH']}",
        "GITHUB_OUTPUT": str(out),
        "APP_NAME": "xstockstrat-staging",
    }
    result = subprocess.run(
        ["bash", "-e", "-c", script], env=env, capture_output=True, check=False
    )
    return result.returncode, out.read_text()


@pytest.mark.parametrize(
    ("doctl", "expected"),
    [
        ("printf 'other\\nxstockstrat-staging\\n'", (0, "exists=true\n")),
        (
            "printf 'xstockstrat-staging-old\\nxstockstrat-production\\n'",
            (0, "exists=false\n"),
        ),
        ("true", (0, "exists=false\n")),
        ("echo 'unable to authenticate' >&2; exit 1", (1, "")),
    ],
    ids=["app exists", "only similar names", "no apps", "lookup fails"],
)
def test_the_app_is_found_by_its_exact_name(tmp_path, doctl, expected):
    assert find(tmp_path, doctl) == expected


def test_without_the_app_validate_is_skipped_and_deploy_with_it():
    assert "    needs: app\n    if: needs.app.outputs.exists == 'true'\n" in job(
        "validate"
    )
    assert "    needs: validate\n" in job("deploy")
    assert "\n    if:" not in job("deploy")
