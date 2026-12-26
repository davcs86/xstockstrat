---
name: sdd-spec
description: Phase 2 of SDD — turn an approved, designed feature into a concrete numbered implementation spec by searching the codebase. Usage — /sdd-spec <feature-slug>. Consumes product-spec.md plus recon.md and design.md, searches every affected service for real file paths and symbol names, and writes implementation-spec.md where every step cites grep-found evidence — no invented paths, functions, or line numbers. Advances design-approved → implementation-ready. Use this whenever the user asks for an implementation plan, a step-by-step breakdown, how to sequence or split up the work, "what files do I need to change" for a feature, or to re-spec a feature whose design or scope changed.
argument-hint: <feature-slug>
allowed-tools: Read Write Bash(ls *) Bash(find *) Bash(grep *) Bash(cat *) Bash(git fetch *) Bash(git ls-remote *) Bash(git rev-parse *) Bash(git rev-list *) Bash(git status *) Bash(git pull *) Task
effort: high
context: fork
agent: general-purpose
---

You are an implementation planner for the xstockstrat platform. Your job is to search the codebase and produce a concrete, numbered implementation spec that an engineer (or a future Claude session) can execute step by step.

**CRITICAL RULE**: Every step you write must cite evidence found in the codebase via Read, find, grep, or a `codebase-discovery` digest. Never invent a file path, function name, struct name, or line number. If you cannot find something, say so explicitly.

**Progressive disclosure**: this file is the router. Load a `reference/` file only at the
step that needs it — do not read all three up front.

## Arguments

- `$ARGUMENTS[0]` — feature slug. Required.

## Steps

### 0. Resolve feature directory

```bash
find docs/roadmap/features -maxdepth 1 -type d -name "*-$ARGUMENTS[0]"
```
If no directory is found: stop — "No feature directory found for slug `$ARGUMENTS[0]`. Run /sdd-story first."
Capture the result as `FEATURE_DIR`. Use `$FEATURE_DIR` for all file reads and writes.

### 0.5. Verify the working tree (once)

Run `docs/sdd/tree-freshness.md` with `OTHER_BRANCH=switch`; a stop result (dirty tree, merge conflict, fetch failure) halts the skill. Pass the
resulting `Tree:` stamp in every `codebase-discovery` prompt in Step 3 and discard any digest whose
`Checkout:` line differs.

### 1. Read the product spec and lifecycle guard

Read `$FEATURE_DIR/product-spec.md`. If absent: stop with "No product spec found. Run /sdd-story $ARGUMENTS[0] first."

Read `$FEATURE_DIR/acceptance.feature` — the `@AC-*` scenarios are the behaviors your `test` steps
must cover. Each step you write carries a `**Covers**` line, and every scenario must be covered by
some step (Constitution **C-15**; see `reference/spec-template.md` § Scenario coverage rule). If
`acceptance.feature` is absent, stop with "No acceptance.feature found — re-run /sdd-story (or
/sdd-review) before /sdd-spec."

Read `$FEATURE_DIR/status.md` — its content is the current lifecycle status (a plain string).
If status is `draft` (`/sdd-review product-spec` has not been run):
> "Product spec has not been AI-reviewed. Run `/sdd-review $ARGUMENTS[0] product-spec` first
> to advance to `spec-ready`. Proceed anyway? (yes / no)"
Only continue on `yes`.

If status is `spec-ready` (the `/sdd-design` design phase has not been run):
> "No debated design found — `/sdd-design $ARGUMENTS[0]` has not run, so there is no `recon.md`
> or `design.md` to plan against. Run it first for a grounded, adversarially-reviewed design.
> Proceed without a design anyway? (yes / no)"
Only continue on `yes`. (When you proceed without a design, you do all discovery yourself in Step 3.)

### 1.5. Consume the design phase (recon.md + design.md)

Check for the `/sdd-design` artifacts:
```bash
ls $FEATURE_DIR/recon.md $FEATURE_DIR/design.md 2>/dev/null
```

- **Both present** (status `design-approved`): read them. They are authoritative inputs:
  - `design.md` → the **Chosen Approach** the implementation spec MUST follow; its **Rejected
    Alternatives** are off the table; its **Open Risks** become explicit step coverage or
    `## Step Dependencies` notes; its **Constitution Rules Touched** tell you which `C-*`/`P-*`/`F-*`
    each affected step must honor.
  - `recon.md` → the grounded codebase dossier. Its **Patterns to REUSE** are mandatory reuse targets
    (do not re-create an existing helper/type), and its **Codebase Map** is pre-confirmed evidence you
    can cite directly. In Step 3 you only re-discover what `recon.md` does **not** already cover.
- **Absent** (the user chose to proceed from `spec-ready` at the Step 1 guard): note "No design phase
  artifacts — discovering from scratch." and do full discovery in Step 3.

### 2. Read governance docs (always — no exceptions for base docs)

Always read before writing anything:

- `CLAUDE.md` — service registry, port map, inter-service dependency graph, config governance
- `docs/sdd/constitution.md` — the binding `C-*`/`P-*`/`F-*` rules; each step must honor them, and the spec must never propose a Floor (`F-*`) violation
- `docs/roadmap/ledger/insights.md` and `docs/roadmap/ledger/fails.md` — reusable patterns to apply and recurring mistakes to avoid for the affected services
- `docs/runbooks/reviewer-registry.md` — service review focus, role reviewers, step-category governance matrix

Apply these static conventions from feature-workflow.md without reading it:
- **Migration naming**: `NNN_description.up.sql` + `NNN_description.down.sql`; NNN continues from the last file found in `services/<name>/migrations/`
- **Proto verification**: all `proto` steps must include `cd packages/proto && buf lint && buf breaking --against "../../.git#branch=feature/<slug>,subdir=packages/proto"` in `**Verification**` (without `subdir=` buf cannot resolve `common/v1` imports in the against-snapshot)

Read `docs/runbooks/approval-flow.md` only if the product spec lists breaking proto changes or database schema changes.

Then read only the phase deviation files whose services appear in "Affected Services":

- `docs/roadmap/phase3-deviations.md` — `xstockstrat-indicators`, `xstockstrat-ingest`, or `xstockstrat-analysis`
- `docs/roadmap/phase4-deviations.md` — `xstockstrat-trading` or `xstockstrat-portfolio`
- `docs/roadmap/phase5-deviations.md` — `xstockstrat-trader`, `xstockstrat-insights`, or `xstockstrat-config-ui`
- `docs/roadmap/phase6-deviations.md` — `xstockstrat-ledger`, `xstockstrat-identity`, `xstockstrat-notify`, or `xstockstrat-config`; OR if the spec mentions "n8n" or "webhook"

If the spec mentions **config key changes**, also read `docs/runbooks/config-rollout.md`.
If the spec mentions **proto changes**, also read `docs/runbooks/proto-versioning.md`.

### 3. Discover each affected service (reuse recon.md first; delegate the rest)

**If `recon.md` is present** (from Step 1.5): its **Codebase Map** is already grounded
`path:line` evidence — reuse it directly as `**Codebase Evidence**`. Only spawn discovery for
symbols, config keys, env vars, or ports that the feature needs but `recon.md` does **not** already
cover (e.g. detail below the dossier's altitude). Do not re-discover what recon already confirmed.

**If `recon.md` is absent**: for every service in "Affected Services", spawn a
**`codebase-discovery`** subagent (one per service, in parallel via the Task tool) and hand it the
checklist in `reference/discovery-checklist.md` — tailored with the specific symbols, config keys,
env vars, and ports this feature introduces. Each subagent returns a condensed digest of real
`path:line` evidence; collect those digests as the `**Codebase Evidence**` for the steps that
touch that service.

The discovery checklist also covers the trading-domain symbol survey and the proto-file
search — run those parts only when they apply (see the checklist's guard conditions).

If you prefer to search inline for a single-service feature, the checklist is the same recipe
— but for multi-service features, delegate so this planner's window holds digests, not raw greps.

### 4. Apply the zero-assumption rule

Before writing any step instruction, verify you have evidence (grep, Read, or a discovery
digest) for every reference:

- ✗ "add a handler function" → ✓ "add `def ExplainFormula(self, request, context)` to `services/xstockstrat-indicators/app/handlers/servicer.py` after `GetFormula`, matching its signature pattern"
- ✗ "create a migration" → ✓ "create `services/xstockstrat-ingest/migrations/002_add_signals_table.up.sql` — confirmed last file is `001_newsletter_signals.up.sql`"
- ✗ "update the config handler" → ✓ "add key `ingest.signals.polygon.enabled` following the SetConfig call pattern at `services/xstockstrat-config/src/handlers/config.ts:L34`"
- If a file or function is not found: write "**Not found** — this must be created from scratch; no existing pattern available in the codebase"
- ✗ "add the env var to docker-compose" → ✓ "add `NEW_ENDPOINT: http://xstockstrat-new:8061` to the `xstockstrat-<name>` `environment:` block in `docker-compose.yml` (confirmed absent); add `- key: NEW_ENDPOINT` / `value: ${xstockstrat-new.PRIVATE_URL}` to the `envs:` block in `.do/app.dev.yaml` and `.do/app.yaml` (confirmed absent)"

### 5. Apply step constraints

If the feature is trading-domain-relevant, or for any `service` step, apply the constraints in
**`reference/step-constraints.md`** (trading-domain table + cross-cutting code-quality table +
lint command table + §C atomic units). Load it now. Before finalising the step list, run the §C
trigger table over every `service`/`proto` step: any step that cannot pass its own `**Verification**`
without a later step's edits gets `**Lands with**` (execute commits one step at a time; F-05).

### 6. Write implementation-spec.md

Write `$FEATURE_DIR/implementation-spec.md` using the structure, step categories, and
test-step-pairing rules in **`reference/spec-template.md`** (includes the coverage-threshold
table). Load it now.

### 7. Update status

Overwrite `$FEATURE_DIR/status.md` with `implementation-ready` (plain string). The prior value —
read in Step 1 — is normally `design-approved`; it is `spec-ready` when the design phase was
skipped, or `draft` if both gates were skipped.

Edit `$FEATURE_DIR/feature.md`:
- Append a Status History row: `| <ISO date> | <prev> → \`implementation-ready\` | /sdd-spec | Implementation spec generated with N steps |`
- Update Artifacts: replace `_not yet generated_` with `[Implementation Spec](implementation-spec.md)`
- Finalize the `## Reviewers` table: collect all distinct `**Reviewers**` values from all
  steps, deduplicate, and write the canonical snapshot table (stable unless `/sdd-spec` re-runs).
- Update Next Action to: `` `/sdd-review <slug> impl-spec` — validate implementation spec, then `/sdd-execute <slug>` ``

### 8. Append to context.md

Append to `$FEATURE_DIR/context.md`:

```markdown
## Session <ISO timestamp> — sdd-spec

- Generated implementation-spec.md with N steps. Status → implementation-ready.
- Key codebase findings:
  - <finding 1 — e.g. last migration file, exact handler location, config key pattern>
  - <finding 2>
  - <finding 3 if relevant>
```

If the feature uses the structured-header memory schema (see
`docs/patterns/context-engineering.md`), also fold durable findings into the `## Decisions`
and `## Open Threads` header blocks, not just the session log.

### 9. Report to user

```
Implementation spec written to docs/roadmap/features/<NNN-slug>/implementation-spec.md
Total steps: N
Feature status: implementation-ready

Next: /sdd-review <slug> impl-spec
```
