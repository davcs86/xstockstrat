"""Wording of the durable documents and of the operator note after feature 390 (@AC-16, @AC-17, @AC-109)."""

import re

import pytest
from conftest import SCRIPTS_DIR

ROOT = SCRIPTS_DIR.parent
NOTE = ROOT / "docs" / "runbooks" / "live-paper-accounts-rollout.md"
SEARCHED = (
    "CLAUDE.md",
    "docs/**/*",
    "services/*/CLAUDE.md",
    "services/*/docs/**/*",
    "services/*/acceptance/**/*",
    "packages/proto/*/v1/*.proto",
    "scripts/config-heal/catalog.tsv",
)
HISTORY = ("docs/roadmap/features/", "docs/roadmap/ledger/", "docs/reports/")
OLD_RULE = (
    "derived from environment",
    "derived from the environment",
    "derived from the deployment environment",
    "owned by the deployment environment",
    "production = live",
    "environment-owned",
    "environment-derived",
    "environment-fixed",
    "deployment-fixed",
    "paper-only dev invariant",
)
# The registered-keys log is append-only: feature 147's entry stays, superseded by feature 390's.
ALLOWED = {("docs/patterns/config-governance.md", "derived from environment"): 1}
# @AC-17: each entry is named by exactly one row of the breaking-changes table, which also says what to do.
BREAKING = (
    ("trading.broker.paper",),
    ("the variable TRADING_MODE is removed",),
    ("the new variable LIVE_TRADING_ENABLED",),
    ("RegisterBrokerAccount",),
    ("reconciliation no longer sets platform.trading_state",),
    ("500 shares", "50000 notional"),
    ("platform.trading_state", "left at REDUCE_ONLY"),
    ("ranking weight", "held state"),
    ('"taken" count',),
    ("Smoke test 357", "stays paper"),
)
# @AC-109: the rows of the scenario's table, word for word.
STATED = (
    'the first release has live trading off; turn it on by setting LIVE_TRADING_ENABLED on the GitHub "staging" environment, never at repository level, and re-running the deploy',
    'set platform.trading_state to "ACTIVE" before the first live order',
    "reload open browser tabs before registering a live account",
    "live registration, key updates, orders and order changes need the trader or admin role, also for offline accounts registered as live; cancel and remove do not",
    "registering a live account, also an offline one, alerts its owner",
    "finished Alpaca orders from before the registration are ignored",
    "an older Alpaca order that is still working halts the account: cancel it at Alpaca before you register, or cancel it and ask an admin to resume",
    "positions held at registration are taken over as they are and have no stop from xstockstrat",
    "register an account that already has history while the US market is closed: cancel every open order at Alpaca, register, check positions and cash, then place protective stops in xstockstrat as GTC stop orders of whole shares, at most 500 per order, never Trailing Stop",
    "if the first position sync fails the account may halt once: resume it after the next sync, about five minutes later",
    "an IBKR account with orders placed outside xstockstrat still halts",
    "an order placed or edited at the broker's own site is unknown to xstockstrat and halts the account again after each resume: place and edit in xstockstrat",
    "an unfilled auto-sized market or limit order, and any partly filled order, cannot be edited at Alpaca: cancel it and place a new order",
    "an edit sent within seconds of a partial fill may record a wrong filled quantity: compare with Alpaca",
    "after an edit that ended in an error, check the order at Alpaca; press Cancel only if you want it gone: the first press cancels it, or links it to the changed order and asks you to cancel again",
    "if the account was halted by a rejected edit before feature 413, or the keys were wrong at registration: cancel every working order of the account in xstockstrat, remove the account, register it again, then place the stops again",
    'to turn live off: set platform.trading_state to "REDUCE_ONLY" (this also stops new paper entries), resume any halted live account, cancel working orders in xstockstrat and bracket legs at the broker, flatten while live is still on, set the variable to "false", deploy, confirm the boot log reads off, then set trading_state back to "ACTIVE"',
    "a failed deploy puts the previous release back, with that release's switch value",
    "before a revert of this feature: cancel, flatten and deregister every live account",
    "a pre-port or pre-feature commit cannot be deployed by hand",
    "the staging environment accepts deployments only from main-dev; the guard lives in the workflow file",
    "on Alpaca, xstockstrat checks every bracket that expired without protection at the broker: when no stop works, it closes at market what the entry bought, and never more than the broker still holds",
    "on IBKR it cannot check for a working stop. It closes at market what the entry bought, and never more than the platform's own position shows. It does not follow that order: check at IBKR that it filled. After a restart it halts the account instead",
    "when it cannot prove that no stop works, or when the closing order fails, it halts the account and alerts the owner. The alert says whether an order was sent. After a rate limit it also keeps trying",
    "after such a halt: check the position at the broker, ask an admin to resume the account, then close or protect the position through xstockstrat; the halt can also occur when nothing is held",
    "a stop or take-profit still working at the broker can block the closing order or fire after it, and xstockstrat cannot cancel it: cancel it there just before you close the position, and sell at once, because the account may halt again within two minutes",
    "do not cancel a filled entry order in xstockstrat",
    "an order over 500 shares or a limit order over $50,000, also a closing one, waits for an approval nobody can give: split it",
    "a blocked account reopens by itself; a halted one needs an admin",
    'a trading restart during an outage forgets the block: a second alert, or no "reachable again" alert',
    'the "DU" check is only a mislabel guard; the mode of an IBKR account is not verified',
    "exit-cooldown entry times combine paper and live fills of a symbol",
    "the last balance of a deregistered live account stays in the Live totals",
)


def searched_files():
    for pattern in SEARCHED:
        for path in sorted(ROOT.glob(pattern)):
            if path.is_file() and not path.relative_to(ROOT).as_posix().startswith(
                HISTORY
            ):
                yield path


def plain(text):
    """Lower case, one space between words, no Markdown code or bold marks."""
    return re.sub(r"\s+", " ", text.replace("`", "").replace("**", "")).lower()


def breaking_rows():
    """[(what changed, what to do)] of the note's "Breaking changes" table."""
    section = (
        NOTE.read_text().split("\n## Breaking changes\n", 1)[1].split("\n## ", 1)[0]
    )
    rows = [
        [cell.strip() for cell in line.strip("|").split("|")]
        for line in section.splitlines()
        if line.startswith("|")
    ]
    return [(plain(row[0]), plain(row[-1])) for row in rows[2:]]


# @AC-16: phrases are matched across line breaks; the count per (file, phrase) must equal ALLOWED.
def test_no_durable_document_states_the_old_rule():
    hits = {}
    for path in searched_files():
        flat = " ".join(path.read_text(errors="ignore").lower().split())
        for phrase in OLD_RULE:
            if flat.count(phrase):
                hits[(path.relative_to(ROOT).as_posix(), phrase)] = flat.count(phrase)
    assert hits == ALLOWED


def test_the_search_reaches_every_root_and_skips_history():
    seen = {path.relative_to(ROOT).as_posix() for path in searched_files()}
    for expected in (
        "CLAUDE.md",
        "docs/patterns/config-governance.md",
        "docs/sdd/business-rules/platform.feature",
        "services/xstockstrat-trading/CLAUDE.md",
        "services/xstockstrat-trading/docs/reconciliation.md",
        "services/xstockstrat-ui/acceptance/strategy-performance-dashboard.feature",
        "packages/proto/trading/v1/trading.proto",
        "scripts/config-heal/catalog.tsv",
    ):
        assert expected in seen
    assert not [name for name in seen if name.startswith(HISTORY)]


# @AC-17
@pytest.mark.parametrize("named", BREAKING, ids=lambda named: named[0])
def test_the_note_lists_each_breaking_change_with_its_action(named):
    rows = [
        action
        for change, action in breaking_rows()
        if all(plain(part) in change for part in named)
    ]
    assert len(rows) == 1 and len(rows[0]) > 20


# @AC-109
@pytest.mark.parametrize("row", STATED, ids=lambda row: row[:48])
def test_the_note_states_each_operating_rule(row):
    assert plain(row) in plain(NOTE.read_text())
