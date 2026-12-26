#!/usr/bin/env python3
"""scripts/check-live-trading-gate.py <commit>

Refuses a commit whose trading service does not read LIVE_TRADING_ENABLED: that build would trade a
live account whatever the deployment's switch says. The answer never depends on this job's own
LIVE_TRADING_ENABLED. Exit 0 = the commit reads the variable, 1 = refused (reason on stderr).
"""

import re
import subprocess
import sys

NAME = "check-live-trading-gate"
VARIABLE = "LIVE_TRADING_ENABLED"
CONFIG = "services/xstockstrat-trading/internal/config/config.go"
COMMIT = re.compile(r"[0-9a-f]{7,64}")
READ = re.compile(rf'(?i:getenv|lookupenv)\("{VARIABLE}"')


def reads_variable(source: str) -> bool:
    """True when a line of the Go source, outside a `//` comment, reads the variable from the environment."""
    return any(READ.search(line.split("//", 1)[0]) for line in source.splitlines())


def refusal(commit: str) -> str | None:
    """Why the commit may not be deployed, or None. The file is read with `git show`, never a checkout."""
    if not COMMIT.fullmatch(commit):
        return "the commit must be a lowercase hex git SHA"
    shown = subprocess.run(
        ["git", "show", f"{commit}:{CONFIG}"],
        capture_output=True,
        text=True,
        check=False,
    )
    if shown.returncode != 0:
        return f"{commit} has no readable {CONFIG}, so it cannot honour {VARIABLE}"
    if not reads_variable(shown.stdout):
        return f"{commit} does not read {VARIABLE} in {CONFIG}"
    return None


def main(argv) -> int:
    if len(argv) != 2:
        print(f"usage: {argv[0]} <commit>", file=sys.stderr)
        return 1
    why = refusal(argv[1])
    if why:
        print(f"{NAME}: {why}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
