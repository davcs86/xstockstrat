# Debate register: pipeline-cutover (381)

Mode: full. **Process note:** this run could not spawn the independent `design-proposer` /
`design-adversary` agents (fork). Rounds 1–2 were run inline, the same agent playing both roles, so
they are not independent. The orchestrator runs an independent design-adversary at the approval gate
before the operator decides.

## Round 1 — proposal

P1: a single change (operator Q1). Extend 369's dispatcher to deliver; filter by `live_enabled`;
gate delivery on a seeded-off key; make `ListOpportunities` a projection read; delete the six loops,
their keys and tables; keep `analysis.projection.read_source` with default `legacy`.

### Objections (round 1)

- O-1 (C-11, R-a): with `read_source=legacy` after retirement every read RPC has no source. Keeping
  the key with a `legacy` default ships three dead read paths. → **open, operator decision** (D-5).
- O-2 (R-b): 369's parity job joins `readiness_cache` and `strategy_cooldowns`; dropping them breaks
  it at the first session after merge. → resolved by D-9 (retire parity with them, after sign-off).
- O-3 (FR-5): "transitions created before delivery was turned on" needs a durable "since" moment;
  a process-local flag is wrong on restart and with two instances. → resolved by D-3.
- O-4 (R-c): delivering every `active` strategy changes what `SetStrategyLive` means. → resolved by
  D-4 (filter at dispatch).
- O-5 (R-d): `composite_score`, `symbol_score`, `signal_confidence` need the signal axis, which the
  projection does not store. → **open, operator decision** (D-6).
- O-6 (R-e): dropping the 215 fundamentals-unavailable alert silently changes promoted `@AC-6`. →
  **open, operator decision** (D-8).
- O-7: alert content must not change for notify consumers. → resolved by D-2.

## Round 2 — revised proposal

P2 = P1 + D-2…D-11 below, with D-5, D-6, D-7, D-8 and D-10 left as operator decisions.

### Objections (round 2)

- O-8 (FR-1): `<N>` = 10 sessions is only meaningful if the comparable subset is non-trivial each
  session; with the materializer off, legacy readiness rows exist only for pairs the operator opened.
  → D-10 adds a floor (≥ `<K>` comparable pairs per host per session) and recommends turning the
  materializer on for the shadow window (a config flip on staging, not code).
- O-9 (C-10(b)): `available_sources` and the 190 filters must be answerable from projection rows. →
  D-7 maps them; any filter without a source is listed as CHANGE.
- O-10 (rollout): no rollback after merge means a bad merge has only a forward fix. → accepted per
  operator Q1; mitigated by FR-1 gate, delivery default off (FR-6) and a pre-merge staging soak of
  the merged build behind the switch (D-11).

## Settled decisions

- **D-1** One change; merge gated by the recorded sign-off (FR-1). No code-level gate.
- **D-2** Move the notify/ledger emission out of `live_loop.py` into a shared
  `app/engine/strategy_alerts.py` and call it from the dispatcher with identical payloads.
- **D-3** Delivery "since": the dispatcher writes `analysis.evaluation_delivery(enabled_since)`
  once when it first reads the switch true (`INSERT … ON CONFLICT DO NOTHING`) and deletes it when
  it reads false. Rows with `created_at < enabled_since` are `suppressed`.
- **D-4** Dispatch joins `analysis.strategies.live_enabled`; not live → `suppressed`.
- **D-9** Retire the parity job together with `readiness_cache` and `strategy_cooldowns`; the
  sign-off evidence lives in `context.md` and the `analysis.evaluation_parity` rows, which are kept.
- **D-11** Before merge, the merged build runs on staging behind the switch (delivery off) for ≥ 1
  session, to prove reads and the dispatcher on real data.

## Rejected alternatives

- **R-1** Two-phase (switch behind flags, retire later). Rejected by the operator (Q1).
- **R-2** Process-local "delivery enabled at" timestamp. Wrong across restarts and instances (O-3).
- **R-3** Keep legacy compute-on-read for `EvaluateReadiness` only. Re-introduces program root cause 5
  (read paths trigger compute) and keeps the retired cache's keys alive.
- **R-4** Live-loop transition parity as a sign-off criterion. The live loop is not a valid baseline
  (context.md finding).

## Open — operator decisions at the gate

D-5, D-6, D-7, D-8, D-10 (see design.md § 8).
