# Runbook: Live and Paper Accounts in One Deployment

**When to use**: when feature 390 (`live-paper-any-environment`) is first deployed, whenever live
trading is turned on or off for a deployment, when a live broker account is registered, and when a
live account halts or is blocked.

**The rule.** Paper or live is a property of each broker account. It is chosen when the account is
registered and never changes. The environment name (`staging`, `production`) decides nothing about
it. A deployment trades live only when the boot variable `LIVE_TRADING_ENABLED` is exactly `true`
for its trading service.

Every command below runs with `gh` from a checkout of this repository on macOS or Linux. Config
values are changed in the config UI (`/config-ui`).

---

## Breaking changes

| What changed | What to do |
|---|---|
| The config key `trading.broker.paper` is retired. Config migration `066_trading_account_mode_keys` deletes its rows; nothing reads it. | Nothing to set. Remove the key from your own scripts and notes: it no longer chooses a mode. |
| The variable `TRADING_MODE` is removed from the release `.env`, from `deploy/homelab/compose.yml` and from `docker-compose.yml`. No service reads it. | Delete it from the `APP_ENV` secret and from any local `.env`. The release builder drops a copy it finds, and the render check fails with `legacy-trading-mode:<service>` if a service still carries it. |
| The new variable `LIVE_TRADING_ENABLED` is read once at boot by `xstockstrat-trading` only. Exactly `true` turns live trading on; unset, empty or `false` leaves it off; any other value stops the release. | Leave it unset for a paper-only deployment. To trade live, follow § Turning live trading on. |
| `RegisterBrokerAccount` requires a mode (`trading_mode` paper or live) and stores it for good. A request without one is `InvalidArgument`; it is no longer taken from the environment. | Choose Paper or Live in the registration form; agent callers pass `mode`. To change the mode of an account, remove it and register it again. |
| Broker reconciliation no longer sets `platform.trading_state` to `REDUCE_ONLY` for the whole platform; the key `trading.reconciliation.systemic_threshold_pct` is retired by config migration `067_trading_reconciliation_unreachable_ticks`. A mismatch halts its own account. An account whose broker cannot be read for `trading.reconciliation.unreachable_ticks` ticks in a row (default 10) is blocked. | Act on the alert of the one account: see § Halts and blocks. |
| A live account registered on staging gets the staging approval thresholds: an order of more than 500 shares, or of more than 50000 notional (USD), waits for approval. | Split such an order. No approval path exists, so the order would wait for ever. |
| The staging row of `platform.trading_state` was left at `REDUCE_ONLY` by the reconciliation poller (2026-12-20). The poller no longer writes that key, so nothing sets it back. | Set it to `ACTIVE` in the config UI before the first live order (§ Turning live trading on, step 3). |
| The opportunity ranking weight and held state, and the screener "Held" badge, count positions of both modes. | Nothing to change. Read "held" as held in any account, paper or live. |
| A strategy's "taken" count counts signals taken in both modes. | Nothing to change. Do not read it as a live-only figure. |
| The existing offline account "Smoke test 357" is stored as paper and stays paper. | If it holds real money, register a new live offline account for it and record its orders there. |

---

## First rollout

1. The integration pull request is green. Read-only check: staging has no bracket row that expired
   without protection (`trading.order_brackets`, see `docs/runbooks/operator-db-access.md`).
2. Restrict the `staging` environment to `main-dev`, and confirm that no repository-level variable
   exists (the deploy's `validate` job refuses one):

   ```bash
   gh api -X PUT 'repos/{owner}/{repo}/environments/staging' --input - <<'JSON'
   {"deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}}
   JSON
   ```

   ```bash
   gh api -X POST 'repos/{owner}/{repo}/environments/staging/deployment-branch-policies' -f name=main-dev -f type=branch
   ```

   ```bash
   gh variable list
   ```

3. Merge. Staging deploys by itself. The first release has live trading off; turn it on by setting
   `LIVE_TRADING_ENABLED` on the GitHub "staging" environment, never at repository level, and
   re-running the deploy. Until then, check the trading log line `live trading switch resolved`: it
   carries `live_trading_enabled` `false`.
4. Dispatch one commit from before this feature and expect the deploy to refuse it:

   ```bash
   gh workflow run deploy-homelab.yml --ref main-dev -f environment=staging -f image_tag=<short SHA from before the feature>
   ```

5. **Paper-account gate. Do not go on to live unless all of it passes.**
   - Place a paper limit order far from the market, edit it in xstockstrat, wait more than two
     reconciliation ticks (over two minutes), cancel it in xstockstrat. Expected: the order shows a
     new broker id after the edit, the account does not halt, and the order is canceled at Alpaca.
   - Edit a paper order at Alpaca's own site, then press Cancel twice in xstockstrat. Expected: the
     first press links the order to the changed one and asks you to cancel again; the second cancels
     it.
   - Run the edit with the US market open. With it closed, expect the edit to be refused with
     "cannot replace order in accepted status", the order unchanged and the account not halted.
   - Let one standalone paper stop order fill. Expected: xstockstrat sends no further order and the
     account does not halt.
6. Then turn live trading on (next section). The owner registers the live account with the market
   closed (§ Registering a live account, § An account that already has history).

---

## Turning live trading on

1. Set the variable on the environment:

   ```bash
   gh variable set LIVE_TRADING_ENABLED --env staging --body true
   ```

2. Run the deploy again for the release that is already out, and read the trading log: the line
   `live trading switch resolved` now carries `live_trading_enabled` `true`.

   ```bash
   gh workflow run deploy-homelab.yml --ref main-dev -f environment=staging -f image_tag=<short SHA of the running release>
   ```

3. Set `platform.trading_state` to "ACTIVE" before the first live order.
4. Reload open browser tabs before registering a live account. A tab opened before the deploy still
   shows Live as unavailable.

A failed deploy puts the previous release back, with that release's switch value.

---

## Registering a live account

- Live registration, key updates, orders and order changes need the trader or admin role, also for
  offline accounts registered as live; cancel and remove do not.
- Registering a live account, also an offline one, alerts its owner.
- The "DU" check is only a mislabel guard; the mode of an IBKR account is not verified. An IBKR
  account id that starts with `DU` is refused as live, and one that does not is refused as paper.
  Nothing else proves that the keys belong to the mode you chose.
- A live order placed in the trader UI asks "Place live order?" once before it is sent.

### An account that already has history

- Finished Alpaca orders from before the registration are ignored.
- An older Alpaca order that is still working halts the account: cancel it at Alpaca before you
  register, or cancel it and ask an admin to resume.
- Positions held at registration are taken over as they are and have no stop from xstockstrat.
- Register an account that already has history while the US market is closed: cancel every open
  order at Alpaca, register, check positions and cash, then place protective stops in xstockstrat as
  GTC stop orders of whole shares, at most 500 per order, never Trailing Stop.
- If the first position sync fails the account may halt once: resume it after the next sync, about
  five minutes later.
- An IBKR account with orders placed outside xstockstrat still halts.

---

## Orders and edits on a live account

- An order placed or edited at the broker's own site is unknown to xstockstrat and halts the account
  again after each resume: place and edit in xstockstrat.
- An unfilled auto-sized market or limit order, and any partly filled order, cannot be edited at
  Alpaca: cancel it and place a new order.
- An order placed while the US market is closed cannot be edited until Alpaca starts working it: cancel
  it and place a new order.
- An edit sent within seconds of a partial fill may record a wrong filled quantity: compare with
  Alpaca.
- After an edit that ended in an error, check the order at Alpaca; press Cancel only if you want it
  gone: the first press cancels it, or links it to the changed order and asks you to cancel again.
- "Order change rejected" means that Alpaca refused an edit it had first accepted: the order goes on with the
  quantity and prices in the alert. Edit it again, or cancel it.
- If the account was halted by a rejected edit before feature 413, or the keys were wrong at
  registration: cancel every working order of the account in xstockstrat, remove the account,
  register it again, then place the stops again.
- Do not cancel a filled entry order in xstockstrat.
- A partly filled auto-sized entry at Alpaca has no working stop: Alpaca activates it only at the complete fill. If the
  entry ends before that, you get the alert "Check the stop". Check at Alpaca that the entry has ended and that no
  stop works, then place a stop for those shares, or sell them.
- An order over 500 shares or a limit order over $50,000, also a closing one, waits for an approval
  nobody can give: split it.
- With no account selected the trader pages show no orders and no positions; they used to show those of
  every account together. Select an account in the header.
- An order stored without a mode reads "Mode unknown" and is treated as live: editing it asks first.
- While live trading is off, the UI turns off for live accounts: the Live choice of a new account, new
  orders, edits, key changes, Resume, and the fill and cancel of an offline record. Cancel on a broker order
  can still be pressed, but the trading service refuses it (§ Turning live trading off). Removing the account
  still works.
- A person without the trading role cannot choose Live for a new account, change a live account's keys, or
  place or edit a live order. The page names the reason; when both apply it names the switch.

---

## Halts and blocks

- A blocked account reopens by itself; a halted one needs an admin. An admin resumes a halted
  account with Resume on its row in the trader UI's account list.
- Blocked means the broker could not be read. The owner gets "Broker unreachable: <account> (<mode>)"
  and, when it ends, "Broker reachable again: <account> (<mode>)". New and changed orders are refused
  meanwhile; cancel still works.
- A trading restart during an outage forgets the block: a second alert, or no "reachable again"
  alert.

### A bracket that expired without protection

- On Alpaca, xstockstrat checks every bracket that expired without protection at the broker: when no
  stop works, it closes at market what the entry bought, and never more than the broker still holds. It
  alerts the owner when it sends that order. The shares stay unprotected until the order fills, and no
  second alert reports an order that waits.
- On IBKR it cannot check for a working stop. It closes at market what the entry bought, and never more
  than the platform's own position shows. It does not follow that order: check at IBKR that it filled.
  After a restart it halts the account instead.
- When it cannot prove that no stop works, or when the closing order fails, it halts the account and
  alerts the owner. The alert says whether an order was sent. After a rate limit it also keeps trying.
- After such a halt: check the position at the broker, ask an admin to resume the account, then close
  or protect the position through xstockstrat; the halt can also occur when nothing is held.
- A stop or take-profit still working at the broker can block the closing order or fire after it, and
  xstockstrat cannot cancel it: cancel it there just before you close the position, and sell at once,
  because the account may halt again within two minutes.

---

## Turning live trading off

To turn live off: set `platform.trading_state` to "REDUCE_ONLY" (this also stops new paper entries),
resume any halted live account, cancel working orders in xstockstrat and bracket legs at the broker,
flatten while live is still on, set the variable to "false", deploy, confirm the boot log reads off,
then set trading_state back to "ACTIVE".

```bash
gh variable set LIVE_TRADING_ENABLED --env staging --body false
```

With live off, a live account stays listed and can be removed, but it cannot be registered, traded,
edited, canceled or resumed. That is why the orders are canceled and the positions flattened first.

---

## Deploys, rollback and revert

- A pre-port or pre-feature commit cannot be deployed by hand. The deploy refuses an image whose
  trading service does not read `LIVE_TRADING_ENABLED`.
- The staging environment accepts deployments only from main-dev; the guard lives in the workflow
  file. A workflow run from another branch could carry a workflow without the guard, which is why
  the environment refuses it.
- Before a revert of this feature: cancel, flatten and deregister every live account. Code from
  before the feature would treat every account of the deployment as one mode.

---

## Accepted limits

- Exit-cooldown entry times combine paper and live fills of a symbol.
- The last balance of a deregistered live account stays in the Live totals.
