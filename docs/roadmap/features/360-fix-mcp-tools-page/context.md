# Context: fix-mcp-tools-page  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (1) — see the 2026-12-02 entries keyed `fix-mcp-tools-page`.
**Scenario promotion (C-16)**: All `@AC-*` were already promoted with `@feature-360` (no @FR-N, Track C template gap). No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/360-fix-mcp-tools-page/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-19-mcp-tools-page-empty-on-homelab-defect` (`git show a47de0e9:docs/reports/2026-11-19-mcp-tools-page-empty-on-homelab-defect.md`).
**Open threads**: Durable @AC-19 @feature-294 (missing mTLS still answers 401) now holds only at unit level and the suite text doesn't say so (→ /context-constitution); agent-health/route.ts has no fetch timeout and its planned UI findings entry was never written. Proposing the skeleton-first new-module red shape for tdd-gate.md (insights.md:4863) is still open.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What**: /accounts/mcp-tools was empty on homelab because the UI BFF read the agent's catalog via AGENT_PUBLIC_URL, which the homelab edge 404s. Shipped further than the bug fix: the agent no longer serves the catalog publicly (unauthenticated GET /api/tools removed, now 401 from the agent itself); the catalog moved to a new internal gRPC AgentService.ListTools on agent port 50061 (mTLS, accepts only the xstockstrat-ui certificate); the BFF calls it via AGENT_ENDPOINT. Verified live on DO dev and homelab staging 2026-11-20; launched 2026-11-23.

**Why (irrecoverable)**:
- Two design runs. Run 1 (approved after 4 rounds) was a plain-HTTP fix: BFF fetches `http://${AGENT_ENDPOINT}/api/tools` on :9000, no agent change (debate.md@a47de0e9:23-40). The operator reopened the approved design with a binding steer (D-19): remove the public route, add an internal mTLS gRPC port and a new proto package agent/v1, make AGENT_ENDPOINT an ordinary gRPC host:port. The only recorded reason is the open agent finding "unauthenticated /api/tools exposes the full schema publicly — still wanted now that the UI has its own BFF?"; the operator's motive isn't written elsewhere.
- Operator rulings: env var named AGENT_ENDPOINT (the report's AGENT_INTERNAL_URL rejected); set in every deployment spec, no fallback to AGENT_PUBLIC_URL; the BFF is "always" the only entry point for the UI's client side (stated twice; durable home is the BFF-only sentence in the UI CLAUDE.md); SEV-3 was the operator's choice (report had none).
- AGENT_ENDPOINT has no default host unlike the other ten endpoints (R-11): a default would make "unset ⇒ unavailable" impossible.
- The gRPC server starts before uvicorn in _run_http, not in the Starlette lifespan (D-21, R-10): missing MTLS_* stops the process before :9000 listens, so the existing TCP healthcheck on 9000 implies 50061 is bound (healthcheck covers 9000 only); a lifespan start would force real PKI onto every TestClient(build_http_app()) test.
- No gRPC server in stdio mode, no reflection (needs a new dependency), best-effort shutdown — `finally: grpc_server.stop()` doesn't run on SIGTERM under uvicorn (O-30).
- CatalogServicer is a plain class, not the generated base class — the base would need a module-top gen.* import, forbidden by AGENT-2 (R-12).
- Schema field is Struct per repo precedent; int→double is harmless for JSON Schema (R-9).

**Rejected alternatives**: R-1 add internal_ports: [9000] up front (speculative; DO might reject a duplicate of http_port; run-1's fallback); R-2 public URL on DO only or fall back when unset (contradicts the steer; two code paths; DO keeps hairpinning through public ingress); R-3 shared HTTP base-URL helper (one consumer); R-4 a fetch timeout (out of scope; moot after run 2 since the gRPC client has a default deadline — the same gap remains in agent-health/route.ts); R-5 warn log on catalog failure (operator chose documentation only, D-10); R-6 pre-merge network probe from the DO UI console (operator declined; stayed locked even when the schema check was added); R-7 literal port pins in spec guards (fail a legitimate coordinated port move); R-8 shared YAML helper + separate guard file (revisit at a third unrelated spec guard); R-9 JSON string schema; R-10 lifespan start; R-11 default host; R-12 capturing red through the generated base class (tests generated code; false-green); R-13 copying the cancel-status interceptor (~60 lines; not worth it for one fast unary call; revisit if the agent gains a slow/streaming RPC). Recon option never registered: a plain-HTTP naming exception for _ENDPOINT plus a scoped mTLS exception for the first plaintext inter-service hop (D-6, O-6) — moot after run 2.

**Scars & gotchas**:
- The homelab public 404 proves nothing about the fix (the edge blocked /agent/api/tools before too); proof of removal is the agent's own 401 on 127.0.0.1:9000/api/tools.
- Whether DO accepts a dual-port component (http_port + internal_ports) was unknown until deploy — the agent was the first; proven only by the first real `doctl apps propose` and the page check (DO's HTTP/2 guide documents the shape).
- `doctl apps spec validate --schema-only` is offline; full validation needs a token and calls the propose API; PR CI holds no DO credentials → offline check in PR CI, server-side propose before update in the deploy workflow.
- The homelab render oracle projects only named env keys — a new guard must add its keys to render-assert.jq's projection; the oracle pins only the published port, so a container-port-only drift isn't detected (D-18, O-25).
- process.env.AGENT_PUBLIC_URL has five other read sites and the bare name also appears in comments and oauthCallback*.ts — a bare-name grep can't prove those readers unchanged.
- UI tsconfig includes **/*.ts so tsc --noEmit compiles tests → test and service steps land as one unit.
- Committed TS dist/ holds no _connect output; well-known-type outputs exist for TS only.
- The getter-over-hoisted-holder vi.mock worked (vi.doMock fallback unneeded); a fixed-value factory can't switch to null and would pass the null case vacuously (O-32). @AC-2 goes red on old code only if AGENT_PUBLIC_URL is stubbed in every case (O-34).
- Execute-host gaps: no buf/Go plugins (codegen image); Playwright dev-server cold compile > 10 s (CI mode); corepack download refused in the e2e image build; Node 22 used instead of 24.

**Permanent deviations**:
- DO validation gate: design → operator runs a manual pre-merge server-side `doctl apps spec validate` and records it (D-29/D-36) → shipped CI job do-spec-validate (offline --schema-only, doctl 1.146.0, in the CI Gate) plus a `doctl apps propose` step in deploy.yml before update, pinned by sops-secrets.test.sh → operator wanted a CI step, not a manual command. Consequence: the server-side check now runs at deploy time, after merge.
- Step count: design advised 8 (D-28) → 15 → operator ordered the impl-spec review looped until every warning was cleared; ">5 files" warnings cleared by splitting.
- D-21 "returning the bound port" → build_catalog_server returns (server, port) (caller needs the handle to start/stop).
- DO guard mutations fixed by the spec: UI env deleted, value with a scheme, agent GRPC_PORT deleted, port removed from internal_ports.
- C-16 promotion without @FR-N: design said resolve the Track C @FR-N gap first → promoted verbatim with @feature-360 and no @FR-N (as 353); operator's "no checkpoints" directive taken as the go-ahead. The promoted @AC-1/@AC-4 text names the removed route on purpose.

**Cross-feature signal**: same class as the 2026-08-11 UI self-refresh defect (fails.md:2436) — server-side code reaching a component through its public edge URL (DO routes it; homelab's edge doesn't). First consumer-side gRPC server on the agent — the agent now joins rpc.server.duration producers and the per-service error-rate alert (D-37). Three byte-identical peer_identity.py copies now (ingest, indicators, agent), held by a parity test + CI path filters (D-31/D-35). Rebase-only overlaps with 345 (agent route table; ci.yml filter line — certain textual conflict), 337, 357.

**Deferred follow-ons**: agent cancel-status telemetry gap (agent findings, open). Local docker-compose.yml sets the UI's AGENT_PUBLIC_URL to the internal address, so the connector URL shown locally isn't browser-reachable (pre-existing). No fetch timeout on agent-health/route.ts — R-4 planned a UI findings entry; none exists. Process: add the skeleton-first new-module red shape to tdd-gate.md (insights.md:4863 proposes it); Track C template emits no @FR-N. Accepted residual: during a rolling deploy the DO page briefly shows "agent unreachable". Durable @AC-19 @feature-294 (agent signal-map-instrumentation.feature, "MTLS_CERT unset … HTTP response still 401") now holds at unit level only — a real HTTP-mode agent with no MTLS no longer boots; the suite text doesn't say so (caveat was only in design.md@a47de0e9:150).

#### Ledger candidates
- insights DUP 4860-4863 (skeleton-first red for a new module).
- insights [NEW] design: when a gated operator check has an offline variant and a credentialed variant, automate both — offline `doctl apps spec validate --schema-only` in PR CI with no secrets, server-side `doctl apps propose` in the deploy workflow before `apps update` (a rejected spec stops the deploy, running app untouched), a static test pinning the step's presence/order. Replaced a prose "operator runs doctl before merge" gate; its first real run proved the unknown dual-port shape. Evidence: .github/workflows/ci.yml (do-spec-validate); .github/workflows/deploy.yml (propose step); scripts/sops-secrets.test.sh. Positive counterpart of fails.md:3755.
- insights [NEW] design: when a process serves a new fail-closed listener beside an HTTP port that already has a healthcheck, start the new listener before the HTTP server in the same coroutine so missing credentials kill the process before the healthchecked port listens — the existing healthcheck then covers both. Don't hang it on a framework lifespan that test clients also run. Evidence: services/xstockstrat-agent/app/main.py (_run_http); debate.md@a47de0e9:43,74 (D-21, R-10).
- fails DUP 4241-4244 (guards that cannot fail).
- fails [NEW] assumption: a BFF route reached a sibling component through *_PUBLIC_URL (the internet-facing edge) from inside the deployment — worked on DO, failed silently on homelab where the edge 404s; the bare catch turned it into reachable: false; the e2e spec stubbed the BFF so the real handler was never exercised. Same family as fails.md:2436. Rule: server-side code never reads a *_PUBLIC_URL to call a platform component — use the internal _ENDPOINT; a degrade-to-empty catch path needs a unit test of the real handler. Evidence: git show a47de0e9:docs/reports/2026-11-19-mcp-tools-page-empty-on-homelab-defect.md; fix PR #1589 (51da5e0).

#### Reports: 2026-11-19-mcp-tools-page-empty-on-homelab-defect — lesson recorded once as the fails entry above.

#### Runtime invariants (→ /context-constitution)
- AGENT: the @AC-19 @feature-294 "missing mTLS still answers 401" guarantee is unit-level only now (HTTP-mode boot fails closed without MTLS_*).
- UI: agentClient is null when AGENT_ENDPOINT is unset — the only endpoint constant with no default host, deliberately; adding a default would break unset ⇒ unavailable.

#### Verify round 1 folds
- **Local docker-compose.yml deliberately has no AGENT_ENDPOINT guard** (homelab guard = render-assert.jq, DO guard = dbTlsPlatformGuard.test.ts): it is local-dev only, never deployed, and a bad value fails silently as an empty catalog rather than on first run. Recorded in D-15/O-18 (debate.md@a47de0e9:37,:102); run 2's D-25 kept the split without revisiting it.
- **Deployment-value steps were categorized `test`, not `config`**, because a `config` step skips the TDD gate — that made the guard-first red→green on Steps 10 and 11 binding (D-16, debate.md@a47de0e9:38). Applying tdd-gate to infra value changes is written nowhere else.
- **Why other AGENT_PUBLIC_URL readers were safe to leave**: /accounts/api/agent-health fetches the public OAuth discovery document (unaffected); inside the UI container the public hostname resolves to the edge's public IP — the hairpin behind the bug (report :43-45, :52, `git show a47de0e9:docs/reports/2026-11-19-mcp-tools-page-empty-on-homelab-defect.md`).
- **Process scar (Track C on a ccr-* branch)**: feature/<slug> didn't exist on origin, so design and spec ran on the ccr-* branch against the tree-freshness rule; BRANCH SYNC creates feature/<slug> from main-dev, so the feature-directory PR (#1588) had to merge before /sdd-execute; Step 1's buf breaking baseline needs that branch as a local ref, hence the `git rev-parse --verify` guard.
- **Test-design reasons**: handshake rows pin exact status codes after a UI baseline on the same server because the servicer denies every non-UI peer, so "some error" would pass even with broken credentials (O-39); the fake peer context's abort must raise and the servicer must `return await context.abort`, else a no-op abort lets migrated catalog tests pass with a broken gate (O-28).
- **Fourth copy of the rpc.server.duration processor** now lives in the agent, kept honest only by the shared scripts/testdata/rpc-status-vectors.json cases (O-40, D-37).
