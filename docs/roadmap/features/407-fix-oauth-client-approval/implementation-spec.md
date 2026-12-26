# Implementation Spec: fix-oauth-client-approval

**Status**: `complete`
**Created**: 2026-12-26
**Feature**: `docs/roadmap/features/407-fix-oauth-client-approval/feature.md`
**Total Steps**: 19
**Feature Branch**: `feature/fix-oauth-client-approval`

Paths: `A/` = `services/xstockstrat-agent`, `O` = `A/app/oauth_server.py`, `U/` = `services/xstockstrat-ui`,
`C/` = `services/xstockstrat-config`, `V` = `scripts/testdata/oauth-txn-vectors.json`, `F/` =
`docs/roadmap/features/407-fix-oauth-client-approval`. Line numbers were read on
`feature/fix-oauth-client-approval@e894238` (`origin/main-dev@8890c5a` merged). Design decisions are cited as
`D-n` (`F/debate.md`).

**Wording rule for every commit, PR and file of this feature** (`F/context.md`, triage session): state what the
code does after the fix; do not describe how the earlier behaviour could be used.

---

## Execution Summary

Step 1 settles the product spec (Fix Scope, `## Consumer Surface(s)`). Step 2 adds the shared `txn` vector file
that pins the wire format for both suites before either side changes. The agent then changes in three units, each a
`service` step with its `test` step: registration (3+4), the authorization request (5+6), the approval `POST`
(7+8). The UI follows in two units, the helper module (9+10) and the page (11+12), and Step 13 removes
`/auth/oauth-login`. Step 14 is the config description migration. Steps 15–18 are docs and the two signed-off
durable-rule changes. Step 19 is the named verification in a real browser through the ingress.

The agent goes first because the UI page only reads what the agent signs; between Step 5 and Step 11 the branch
cannot complete an authorization (the agent redirects to a page that does not exist yet). That is the state of a
feature branch, not of a deployment: agent and UI deploy together (Step 16, rollout).

**Consumer surfaces (C-14)**, from `F/design.md` § Chosen Approach (written into the product spec by Step 1):

- **UI** — the page `/auth/oauth-approve` (Steps 9–12) and the on-screen steps of `/accounts/authorized-apps`
  (Step 13). The page is outside the three segments and has no `NAV` entry, like `/auth/login`; it is reached by
  redirect only, so C-10(a) nav registration does not apply (`F/design.md` § Constitution Rules Touched, C-10).
- **Agent** — no MCP tool changes. The agent's OAuth HTTP routes change (Steps 3–8).

No proto change, no `identity` change, no new config key, env var, port or inter-service edge (D-3, D-4, C-18).
Trading-domain constraints (step-constraints §A) do not apply.

### Scenario Coverage (C-15)

| Scenario | Steps |
|---|---|
| AC-1 | 6 (callback issues nothing), 12 (page shows name, host and the choice), 19 |
| AC-2 | 8, 12, 19 |
| AC-3 | 8, 12, 19 |
| AC-4 | 8 |
| AC-5 | 8, 10, 12 |
| AC-6 | 8 |
| AC-7 | 4 |

### Spec-level choices (not pinned by the design)

Each is the planner's choice, listed so review can change it. None alters a `D-n`.

- **S-1 Names of new agent symbols** in `O`: `TXN_TTL_S`, `TXN_MAX_LEN`, `_OUTAGE_CODES`, `_now`, `_display_name`,
  `_approval_page_url`, `_ui_origin`, `_cookie_path`, `_cookie_name`, `_client_redirect`, `approve`. The design
  fixes their behaviour, not their names.
- **S-2 Vector file shape** (`V`): the field names in Step 2, `now` = `1798329600`, the expired case signed with
  `exp` equal to `now` (it pins the `now >= exp` boundary of D-20 on both sides), and a `binding_value` whose
  SHA-256 is every case's `bind`, so the agent suite can post a vector through the whole approval.
- **S-3 UI helper edge cases**: `readOauthTxn` answers `invalid` when `JWT_SECRET` is unset or a field has the wrong
  type; the page reads the `txn` first and reports `unavailable` only for a readable, unexpired `txn` whose approve
  URL cannot be built.
- **S-4 On-screen text** of the page (Step 11). The design fixes what is shown, not the sentences.
- **S-5 Agent split**: three units instead of one; the approval tests live in a new file
  `A/tests/test_oauth_approve.py` (`A/tests/test_oauth.py` is 401 lines today).
- **S-6 No config test step**: Step 14 is a `migration` step (C-08 pairs `service` steps). Its guarded `WHERE` text is
  proved offline against migration `041`, and the regenerated stored set proves the `UPDATE` matched on a fresh
  database.
- **S-7 Stored wiring set through CI**: this container has no running Docker daemon and no `migrate` binary
  (checked 2026-12-26), so `scripts/config-wiring-stored.json` follows the CI-artifact procedure of feature 390.
- **S-8 Step 19 needs a person with a browser** and a deployment behind the ingress. It runs on the homelab
  `staging` environment after the integration PR has merged into `main-dev` (the trunk deploy rolls it out) and
  before `/promote`, so migration `068` is applied there only once its number is final. The integration PR's
  description states that Step 19 is still open, and a failed item blocks promotion.
- **S-9 Step 18 edits the durable agent suite directly**: the change to `@AC-32` / `@AC-42` is signed off
  (`F/context.md`, round-1 gate), and promotion only adds this feature's own scenarios.
- **S-10 A signed `txn` with a missing or non-string `bind`** is answered as row 4 (`browser_mismatch`); a
  non-integer `exp` as row 3 (`expired`). The agent never signs such a value; the rule only keeps the handler total.

## Step Dependencies

- Step 2 before Steps 8 and 10: both read `V`. The vectors are produced with today's `_sign_txn` (`O:49-56`), which
  this feature does not change (R-8).
- Steps 3+4 land together: Step 3 turns `A/tests/test_oauth.py:141-153` (`test_register_returns_client_id`) red
  until Step 4 gives that test an allow-list (§C: caller and test call-site edits fold the `test` step in).
- Steps 5+6 land together: Step 6's tests name symbols Step 5 creates (`TXN_TTL_S`, `TXN_MAX_LEN`, `_now`) (§C:
  a test that references a symbol another step creates).
- Steps 7+8 land together: Step 8's tests post to a route and name constants Step 7 creates (same trigger).
- Step 7 requires Step 5: the approval reads `exp`, `bind` and the binding cookie that `authorize` writes.
- Steps 9+10 land together: Step 10 imports `readOauthTxn` / `agentApproveUrl` from the module Step 9 creates.
- Steps 11+12 land together: Step 12's vitest file imports the `load` Step 11 creates, and its Playwright cases open
  the route Step 11 creates.
- Step 11 requires Step 9 (the page calls both helpers and relies on the `safeRedirect` prefix).
- Step 13 requires Step 12: `U/e2e/nojs.spec.ts:173-188` stops using `/auth/oauth-login` in Step 12, so the removal
  passes its own verification (§C: deletes a referenced resource).
- Step 14 is independent of Steps 3–13. `scripts/config-wiring-stored.json` is regenerated only by
  `scripts/config-wiring-stored.py`, which needs a database and `migrate`. Procedure, as in
  `docs/roadmap/features/390-live-paper-any-environment/implementation-spec.md:206-217`: push the step's commit, let
  the CI job `config-wiring-stored` (`.github/workflows/ci.yml:1617-1668`) regenerate and upload the file as the
  artifact `config-wiring-stored`, download it with `gh run download`, and add it byte for byte as a second commit
  of the same step PR. Never hand-edit it. Until that second commit `check-config-wiring.mjs --final` reports
  `STALE-STORED` (`scripts/check-config-wiring.mjs:716-717`) and
  `scripts/tests/test_config_wiring_stored.py:39-43` is red: the only allowed red. Commit
  `scripts/config-heal/dryrun-fresh.tsv` too only if CI's "Fresh 041 dry-run" diff is not empty. Repeat after any
  merge of `main-dev` that touches config migrations.
- **Migration number.** `068` is free on every `origin/*` ref fetched at spec time (highest is
  `067_trading_reconciliation_unreachable_ticks`). PR #1726 may take it first: re-derive when Step 14 is written
  and again before the integration merge, and use the next free number in both file names.
- Steps 15–17 require Steps 3–14 (they describe the finished behaviour). Step 16 also carries the rollout order.
- Step 18 requires Step 8 (the changed scenarios describe the flow those tests prove).
- Step 19 is last and runs after the integration merge into `main-dev`, on the deployment that merge rolls out (S-8).
- Open risks carried from `F/design.md`, each with its home: real-browser path → Step 19; allow-list value for
  Claude.ai → Step 16 (rollout step 1) and Step 19; O-18 and O-20 → Step 16 (limits); the deactivated-person window,
  the reliance on identity never writing `aud` into a first-party token, and local compose → Step 15 / Step 16 text;
  the Starlette form behaviour → Step 8's malformed-input cases (lock is `starlette` 1.3.1, `A/uv.lock:1220-1221`).

## Common commands

```bash
# A-SETUP (once per container)
(cd services/xstockstrat-agent && uv sync --extra dev --frozen)
# A-LINT (ci.yml:474-478)
(cd services/xstockstrat-agent && uv run ruff check . && uv run ruff format --check .)
# A-TEST (ci.yml:544-550; threshold 40)
(cd services/xstockstrat-agent && uv run pytest --cov=app --cov-fail-under=40)
# U-SETUP (once per container; node_modules was absent at spec time)
pnpm install --frozen-lockfile
# U-CHECK (ci.yml:596, :830-850)
(cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage)
```

Baseline at spec time: `uv run pytest tests/test_oauth.py tests/test_sso_routes.py -q` → 42 passed;
`node scripts/check-config-wiring.mjs --final` and `--doc-check` → exit 0. The UI commands were not run (no
`node_modules`).

---

### Step 1 — docs: settle the product spec (Fix Scope, Consumer Surface)

**Status**: `done`
**Service**: `docs/roadmap/features/407-fix-oauth-client-approval`
**Files**:
- `docs/roadmap/features/407-fix-oauth-client-approval/product-spec.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `F/product-spec.md:41-48` — `## Fix Scope` still holds two "to confirm in design" checkboxes and the line
  "(Update after investigation — remove or replace each item as needed)"
- `F/product-spec.md` has no `## Consumer Surface(s)` heading (`grep -n "Consumer Surface" F/product-spec.md` → none);
  sibling shape: `docs/roadmap/features/405-fix-uncertain-cancel-status/product-spec.md:34-36`
- Source of the settled text: `F/design.md` § Chosen Approach ("Consumer surface (C-14)"), § Docs (last bullet), D-3

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. Replace the three `## Fix Scope` items and the "(Update after investigation …)" line with the settled scope:
   - No proto change: the application's name is already returned by `GetOAuthClient` (D-3).
   - No database migration in `identity`; `identity` is unchanged.
   - Config: one migration in `xstockstrat-config` that changes only the description of `agent` /
     `oauth.allowed_redirect_uris` (D-9). No value or default changes; the meaning of an empty list changes in the
     agent (registration is refused).
   - Removed: the UI page `/auth/oauth-login` (owner decision, `F/context.md`).
2. Add `## Consumer Surface(s)` after `## Affected Services`:
   - `- [x] **UI** — the new page /auth/oauth-approve (outside the three segments, reached by redirect) and the
     on-screen steps of /accounts/authorized-apps.`
   - `- [ ] **Agent** — no MCP tool changes; the agent's OAuth HTTP routes change.`
3. In `## Affected Services`, the `xstockstrat-config` line reads "a migration that updates the key's description".
4. Change nothing else in the file.

**Verification**:
```bash
grep -n "Consumer Surface" docs/roadmap/features/407-fix-oauth-client-approval/product-spec.md   # one heading
grep -c "to confirm in design\|Update after investigation" docs/roadmap/features/407-fix-oauth-client-approval/product-spec.md   # 0
```

---

### Step 2 — test: shared `txn` vectors and CI path filters

**Status**: `done`
**Service**: `scripts/testdata`, `.github/workflows`
**Files**:
- `scripts/testdata/oauth-txn-vectors.json` — create
- `.github/workflows/ci.yml` — modify (lines 65 and 70)

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness and statelessness; `xstockstrat-ui` owner — no secret values rendered in UI; Platform Lead — CI job matrix

**Codebase Evidence**:
- Rule: `docs/context-constitution.md:47` (PLAT-23) — one shared vector file, each consumer's tests read it, each
  consumer's CI path filter lists it
- Existing files of this kind: `scripts/testdata/oidc-issuer-vectors.json`,
  `scripts/testdata/identity-role-wire-vectors.json`
- Filters: `.github/workflows/ci.yml:65` (`xstockstrat-agent: [...]`) and `:70` (`xstockstrat-ui: [...]`), each a
  one-line array that already ends with the two vector files above
- Signing today: `O:49-56` — `base64.urlsafe_b64encode(json.dumps(data, separators=(",", ":")).encode())`, then
  `hmac.new(key, payload.encode(), hashlib.sha256).hexdigest()`, joined with `.`; `json.dumps` keeps its default
  `ensure_ascii=True` (R-8)
- Readers of the neighbouring vector file, as patterns: `A/tests/test_oidc_vectors.py:9-14`,
  `U/src/lib/server/oidcIssuer.test.ts:18`

**TDD**: `N/A (data file and CI path filter; the tests that read it are Steps 8 and 10)`

**Covers**: — (data only; asserted by Steps 8 and 10)

**Instructions**:
1. Create `V` with exactly these top-level members (S-2):
   - `"key"`: `"oauth-txn-vectors-key-not-a-secret"` — the HMAC key both suites use for this file only.
   - `"now"`: `1798329600` — Unix seconds; both suites pass this value as the clock.
   - `"binding_value"`: `"oauth-txn-vectors-binding"` — the cookie value whose SHA-256 hex is every case's `bind`.
   - `"approve_path"`: `"/oauth/approve"`, `"page_path"`: `"/auth/oauth-approve"`, `"txn_param"`: `"txn"`,
     `"decision_field"`: `"decision"`, `"allow"`: `"allow"`, `"deny"`: `"deny"`, `"max_txn_length"`: `2048`.
   - `"cases"`: four objects, each `{ "name", "txn", "expected" }`; `expected` is `"ok"`, `"invalid"` or
     `"expired"`. An `"ok"` case also has `"client_name"` and `"redirect_host"`.
2. Each `txn` signs a payload with these eight members in this order (D-20): `client_id`, `redirect_uri`,
   `code_challenge`, `resource`, `state`, `client_name` (strings), `exp` (integer), `bind` (64 lowercase hex).
   Use `client_id` `"oauthc_example"`, `redirect_uri` `"https://app.example/cb"`, `code_challenge`
   `"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"`, `resource` `"https://xstockstrat.example.test/agent"`, `state`
   `"s-1"`, `bind` = the SHA-256 hex of `binding_value`.
   - `valid`: `client_name` `"Example App"`, `exp` = `now + 600`; `expected` `"ok"`, `redirect_host`
     `"app.example"`.
   - `bad_signature`: the `valid` `txn` with the first character of its signature replaced by another hex digit;
     `expected` `"invalid"`.
   - `expired`: as `valid` with `exp` = `now`; `expected` `"expired"`.
   - `non_ascii_name`: as `valid` with `client_name` `"Žluťoučký App"`; `expected` `"ok"`, `client_name` as
     given, `redirect_host` `"app.example"`.
3. Produce every `txn` with the agent's own function, never by hand:
   `cd services/xstockstrat-agent && JWT_SECRET=oauth-txn-vectors-key-not-a-secret uv run python -c "from app.oauth_server import _sign_txn; ..."`
   and paste the printed strings into the file. Write the file as UTF-8 with two-space indentation and a final
   newline.
4. `.github/workflows/ci.yml:65` and `:70`: append `, 'scripts/testdata/oauth-txn-vectors.json'` inside each array,
   after `'scripts/testdata/identity-role-wire-vectors.json'`. Change nothing else on those lines.

**Verification**:
```bash
python3 - <<'PY'
import base64, hashlib, hmac, json
v = json.load(open("scripts/testdata/oauth-txn-vectors.json", encoding="utf-8"))
assert [c["name"] for c in v["cases"]] == ["valid", "bad_signature", "expired", "non_ascii_name"]
assert (v["approve_path"], v["page_path"], v["max_txn_length"]) == ("/oauth/approve", "/auth/oauth-approve", 2048)
for c in v["cases"]:
    payload, sig = c["txn"].rsplit(".", 1)
    good = hmac.compare_digest(sig, hmac.new(v["key"].encode(), payload.encode(), hashlib.sha256).hexdigest())
    assert good is (c["name"] != "bad_signature"), c["name"]
    data = json.loads(base64.urlsafe_b64decode(payload))
    assert list(data) == ["client_id", "redirect_uri", "code_challenge", "resource", "state", "client_name", "exp", "bind"]
    assert (v["now"] >= data["exp"]) is (c["name"] == "expired"), c["name"]
    assert data["bind"] == hashlib.sha256(v["binding_value"].encode()).hexdigest()
    assert c["txn"].isascii() and len(c["txn"]) <= v["max_txn_length"]
print("vectors ok")
PY
grep -c "scripts/testdata/oauth-txn-vectors.json" .github/workflows/ci.yml   # 2
```

---

### Step 3 — service: registration refuses a redirect URI that is not on the allow-list

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/oauth_server.py` — modify (`register`)

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness and statelessness

**Codebase Evidence**:
- `O:77-147` `register`; check order today: JSON body `:79-84` (400) → snapshot `:88-90` (503) →
  `oauth.registration_enabled` read `:91-95` (503) and value `:96-99` (403) → `redirect_uris` shape `:101-106` (400)
  → allow-list read `:109-113` (503) → per-URI loop `:116-137`
- The loop's two branches: `if allowlist:` `:121-129` answers `400 invalid_redirect_uri` / "redirect_uri not in
  allowlist"; `elif not uri.startswith("https://")` `:130-137` answers "redirect_uris must be https"
- Comment that stays true: `O:108` "Pre-check only: identity enforces https:// alone, not this allowlist."
  (`services/xstockstrat-identity/internal/service/oauth.go:20-37`, recon)
- Config-key contract (C-05, key unchanged): namespace `agent`, stored key `oauth.allowed_redirect_uris`,
  `value_type` `string`, code default `""` (`allowed_raw` falsy → empty list, `O:114-115`), reader `O:register`
  via `read_config_value` (`A/app/config/watcher.py:69-86`), seed
  `C/migrations/041_heal_config_keys_to_reader_catalog.up.sql:44`, live through the lifespan `WatchConfig` snapshot
  (AGENT-9). No new key, so no seed migration is paired; Step 14 changes the description only.
- Durable rules kept: `@AC-3 @feature-319` and `@AC-4 @feature-247` (the 503 answers come before the list check)
- F-07: the list is still read per request from the snapshot; nothing is hardcoded.

**Lands with**: `Step 4`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. In the loop at `O:116-137`, keep the `isinstance(uri, str)` check and its answer. Replace the
   `if allowlist: … elif …` pair with one check: `if uri not in allowlist:` → the existing answer
   `400 {"error": "invalid_redirect_uri", "error_description": "redirect_uri not in allowlist"}`. An empty list
   therefore refuses every URI (D-9).
2. Delete the `"redirect_uris must be https"` branch. Leave every earlier check and its order as it is.
3. Update the module docstring line `O:10` to say that registration needs an allow-listed redirect URI. No other
   edit in this step.

**Verification**:
```bash
# with Step 4 in the tree
(cd services/xstockstrat-agent && uv run pytest tests/test_oauth.py -q -k register)
grep -c "redirect_uris must be https" services/xstockstrat-agent/app/oauth_server.py   # 0
# then A-LINT
```

---

### Step 4 — test: registration and the allow-list

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/test_oauth.py` — modify

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness and statelessness

**Codebase Evidence**:
- `A/tests/test_oauth.py:141-153` `test_register_returns_client_id` posts `https://a/cb` with no allow-list and
  expects 201; `:156-159` `test_register_rejects_non_https` expects 400
- Setting a value on the snapshot the lifespan waits on: `A/tests/test_oauth.py:163-164`
  (`get_watcher("agent")._snapshot.values["oauth.registration_enabled"].bool_val = False`); string values use
  `.string_val` (`A/tests/test_config_watcher.py:41`)
- Refusal helper: `A/tests/test_oauth.py:170-174` `_assert_refused_503`
- The empty snapshot every test starts from: `A/tests/conftest.py:145-163` (`config_snapshots`, autouse)
- C-13: the redirect URI literal and the client dict are used by this file only in this step → inline is compliant.
  (Step 6 moves the example client to `conftest.py` when a second file needs it.)

**Lands with**: `Step 3`

**TDD**: `red-green required`

**Covers**: `AC-7`

**Instructions**:
1. Add `test_ac7_register_refused_while_no_redirect_uri_is_allowed` (`@AC-7`): with the default empty snapshot and
   `client.register_oauth_client` patched with an `AsyncMock`, `POST /oauth/register` with
   `{"redirect_uris": ["https://app.example/cb"], "client_name": "Example App"}` answers 400, body `error` ==
   `"invalid_redirect_uri"`, and the mock is not awaited. This is the RED assertion.
2. Change `test_register_returns_client_id`: before the request set
   `get_watcher("agent")._snapshot.values["oauth.allowed_redirect_uris"].string_val = "https://a/cb"`; it still
   expects 201.
3. Add `test_register_refuses_a_uri_missing_from_the_list`: list `"https://a/cb, https://b/cb"` (the space pins the
   `strip`), request `["https://a/cb", "https://c/cb"]` → 400, `error_description` ==
   `"redirect_uri not in allowlist"`, mock not awaited; and request `["https://b/cb"]` → 201.
4. Keep `test_register_rejects_non_https` and add to it the assertion that `error_description` is
   `"redirect_uri not in allowlist"`.
5. Add `test_register_503_checks_come_before_the_list_check` (`@AC-3` feature 319, `@AC-4` feature 247 preserved):
   with `oauth_server.read_config_value` patched to raise, a request whose URI is not on any list answers 503 via
   `_assert_refused_503`.

**Verification**:
```bash
grep -n "def .*fixture\|from .conftest\|conftest" services/xstockstrat-agent/tests/test_oauth.py   # C-13: no new inline second copy
# A-LINT, then A-TEST: uv run pytest --cov=app --cov-fail-under=40
```

---

### Step 5 — service: the authorization request carries a name, a lifetime and a browser binding; the callback issues nothing

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/client.py` — modify (`get_oauth_client`)
- `services/xstockstrat-agent/app/oauth_server.py` — modify (constants, helpers, `_verify_txn`, `authorize`, `callback`)
- `services/xstockstrat-agent/app/tool_metrics.py` — modify (docstring `:51`)

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe)

**Codebase Evidence**:
- `A/app/client.py:1567-1578` `get_oauth_client` returns `{"client_id", "redirect_uris"}`; the reply already
  carries `client_name` (`packages/proto/identity/v1/identity.proto:92-97`, field 3). Callers: `O:173` only
  (`grep -rn "get_oauth_client" services/xstockstrat-agent` → definition, that call, and test mocks in
  `A/tests/test_oauth.py:258-259`). The change adds a key; no caller or mock breaks.
- No new outbound call: `GetOAuthClient` is already made with `metadata=_metadata()` and `timeout=_RPC_TIMEOUT_S`
  (`A/app/client.py:1573-1577`), so header propagation (C-03) and the deadline rules (`@AC-5` / `@AC-10`
  feature 273) are unchanged.
- `O:33-34` `UI_BASE_URL`, `AGENT_PUBLIC_URL` (module level, read at import); `O:40-46` `_txn_key`; `O:49-56`
  `_sign_txn` (unchanged, R-8); `O:59-74` `_verify_txn` — `malformed` at `:63-65` (no dot), `bad_sig` `:66-69`,
  `decode` `:70-74`
- `O:150-197` `authorize`: `txn` fields `:181-189`; redirect to `/auth/oauth-login` with `agent_cb`, `txn`, `state`
  `:190-197`
- `O:200-245` `callback`: `state` comparison and `state_mismatch` `:204-210`; session cookie `:214`;
  `validate_token` `:224`; `issue_auth_code` `:232-238`; redirect `:243-245`
- Reason list: `A/app/tool_metrics.py:50-52` (docstring only; the counter takes any string)
- Patchable clock precedent: `A/app/sso_auth.py:49-50` (`def _now()`); module-constant lifetimes:
  `A/app/jwks.py:23,28`
- **Not found** — any cookie-setting code in the agent (`grep -rn "set_cookie" services/xstockstrat-agent/app` →
  none). Created from scratch with Starlette's `Response.set_cookie(key, value, max_age, path, secure, httponly,
  samesite)` (locked `starlette` 1.3.1, `A/uv.lock:1220-1221`).
- Deployed values that fix the cookie Path: `AGENT_PUBLIC_URL=${APP_URL}/agent` (`deploy/homelab/compose.yml:349`,
  `.do/app.yaml:396`); local `http://localhost:9000` (`docker-compose.yml:577`)
- F-07: 600 s and 2048 are protocol bounds held as module constants (D-7, D-14), not operator settings.

**Lands with**: `Step 6`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `A/app/client.py` `get_oauth_client`: return a third key, `"client_name": resp.client_name`. Leave the call
   itself untouched.
2. `O`, module level (after `JWT_SECRET`): `TXN_TTL_S = 600`, `TXN_MAX_LEN = 2048`, and
   `def _now() -> int: return int(time.time())` (import `time`). The tests patch `_now`; nothing else in the module
   reads the wall clock (D-20).
3. `O`, helpers (S-1):
   - `_display_name(raw, client_id)`: keep the characters of `raw` for which `str.isprintable()` is true, cut to 80,
     `strip()`; an empty result returns `client_id` (design § Agent, "Name rule").
   - `_approval_page_url(txn)`: `f"{UI_BASE_URL}/auth/oauth-approve?txn={quote(txn, safe='')}"`.
   - `_cookie_path()`: the path of `AGENT_PUBLIC_URL` (via `urllib.parse.urlsplit`) with trailing slashes stripped,
     plus `/oauth/approve` — `/agent/oauth/approve` behind the ingress, `/oauth/approve` locally (D-6).
   - `_cookie_name(bind)`: `"oauth_txn_" + bind[:16]`.
4. `_verify_txn`: before the `rsplit`, a value that is not a `str` or is not ASCII (`str.isascii()`) records
   `malformed` and returns `None` (D-12, D-20). Keep the three existing branches and their reasons; a bad HMAC still
   records `bad_sig`.
5. `authorize`, from `O:181` on:
   - Build the binding: `value = secrets.token_urlsafe(32)`, `bind = hashlib.sha256(value.encode()).hexdigest()`.
   - Sign these eight members in this order: `client_id`, `redirect_uri`, `code_challenge`, `resource`, `state`,
     `client_name` (= `_display_name(oauth_client.get("client_name", ""), client_id)`), `exp` (= `_now() + TXN_TTL_S`),
     `bind`.
   - If `len(txn) > TXN_MAX_LEN`: answer `400 {"error": "invalid_request", "error_description": "request too long"}`
     and set no cookie (D-14).
   - Otherwise answer 302 to `_approval_page_url(txn)` and set the cookie on that response:
     name `_cookie_name(bind)`, value `value`, `max_age=TXN_TTL_S`, `path=_cookie_path()`,
     `secure=AGENT_PUBLIC_URL.startswith("https://")`, `httponly=True`, `samesite="strict"`.
   - The `agent_cb` and separate `state` query parameters are no longer sent.
6. `callback` becomes: read `txn` from the query; `data = _verify_txn(txn)`; `None` → the existing
   `400 {"error": "invalid_request", "error_description": "bad txn"}`; otherwise 302 to `_approval_page_url(txn)`.
   It reads no cookie, calls neither `client.validate_token` nor `client.issue_auth_code`, compares no `state`, and
   does not check `exp` (D-5, D-20). Remove the `state_mismatch` record.
7. Docstrings: the `/oauth/authorize` and `/oauth/callback` lines of the module docstring (`O:11-12`), and the
   docstrings of `authorize` and `callback`, say what each now does. `A/app/tool_metrics.py:51`:
   `"""reason: malformed | bad_sig | decode | expired | bad_origin | browser_mismatch."""`. Comments follow the
   root rule: constraints only, two lines at most.
8. Do not touch `register` or `token`.

**Verification**:
```bash
# with Step 6 in the tree
(cd services/xstockstrat-agent && uv run pytest tests/test_oauth.py -q)
grep -c "oauth-login\|agent_cb\|state_mismatch" services/xstockstrat-agent/app/oauth_server.py   # 0
grep -n "issue_auth_code\|validate_token" services/xstockstrat-agent/app/oauth_server.py          # none inside callback
# then A-LINT
```

---

### Step 6 — test: authorize, the binding cookie and the callback

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/conftest.py` — modify
- `services/xstockstrat-agent/tests/test_oauth.py` — modify

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness and statelessness

**Codebase Evidence**:
- Harness: `A/tests/test_oauth.py:23-26` (`_app()` → `build_http_app()`), `TestClient` with
  `follow_redirects=False` at `:250`; client mocks by `patch.object(client, "get_oauth_client", AsyncMock(...))`
  `:256-260`
- Counters: `counter_values(metric_reader, "oauth.txn.rejected")` (`A/tests/test_tool_metrics.py:38-40`), fixture
  `metric_reader` (`A/tests/conftest.py:381-382`)
- Existing case that changes: `A/tests/test_oauth.py:392-401`
  (`test_callback_with_mismatched_hmac_counts_bad_sig`, `@AC-47`) sends a `state` parameter that no longer exists
- Existing cases that stay: `:325-350` (`@AC-9` round trip, tamper, other key)
- **Not found** — a test of a successful `authorize`, or of what a callback `GET` issues (recon § Risks)
- Shared helpers already in `A/tests/conftest.py`: `_rpc_error` `:69-73`; module-level constants `:13-17`
- C-13: the example client and the start-an-authorization helper get a second consumer in Step 8
  (`A/tests/test_oauth_approve.py`), so they are created in `conftest.py` here (design § Tests, "Fixtures (C-13)").

**Lands with**: `Step 5`

**TDD**: `red-green required`

**Covers**: `AC-1`

**Instructions**:
1. `A/tests/conftest.py`, plain module-level helpers (imported as `from tests.conftest import …`, like `_ctx`):
   - `EXAMPLE_OAUTH_CLIENT = {"client_id": "oauthc_example", "redirect_uris": ["https://app.example/cb"], "client_name": "Example App"}`
     — the acceptance Background's application.
   - `start_authorization(tc, *, state="s-1", client=EXAMPLE_OAUTH_CLIENT, **params)`: patches
     `client.get_oauth_client` to return `client`, sends `GET /oauth/authorize` (`response_type=code`,
     `code_challenge_method=S256`, the client's id and first redirect URI, a fixed `code_challenge`, `state`,
     `resource`) without following redirects, and returns `SimpleNamespace(response, txn, data)` where `txn` is the
     `txn` query value of `Location` and `data` its decoded payload. The test client keeps the cookie.
2. `A/tests/test_oauth.py`, new cases (each names its rule in the docstring):
   - **authorize answers 302 to the approval page**: `Location` starts with
     `f"{oauth_server.UI_BASE_URL}/auth/oauth-approve?txn="` and has no `agent_cb` and no `state` parameter; the
     decoded payload has exactly the eight members of Step 5 in order, with `exp == now + oauth_server.TXN_TTL_S`
     under a patched `oauth_server._now`, `client_name == "Example App"`, and `bind` equal to the SHA-256 hex of the
     cookie value; the cookie is named `"oauth_txn_" + bind[:16]`.
   - **cookie attributes**: the `Set-Cookie` header has `HttpOnly`, `SameSite=strict` (compare case-insensitively),
     `Max-Age=600`, `Path=/oauth/approve` and no `Secure` for the default `AGENT_PUBLIC_URL`; with
     `oauth_server.AGENT_PUBLIC_URL` patched to `https://app.example.test/agent` and to
     `https://app.example.test/agent/` it has `Path=/agent/oauth/approve` and `Secure` in both.
   - **name clamp and fallback** (parametrized on the mocked `client_name`): control characters are dropped; a
     100-character name is cut to 80; surrounding spaces are stripped; `""` and a name of only control characters
     give `client_id`.
   - **length cap**: build one request with an empty `state` to measure, then choose the `state` length so that
     `len(txn) == 2045` → 302 with a cookie; one character more on the longest of them (`len(txn) == 2049`) → 400 `invalid_request` and
     no `Set-Cookie` header. (A `txn` length is always `4k + 65`, so 2048 itself cannot occur.)
   - **`@AC-1` the callback issues nothing**: start an authorization, set an `access_token` cookie on the client,
     `GET /oauth/callback?txn=…` with `client.validate_token` and `client.issue_auth_code` patched → 302 to the same
     approval-page URL; neither mock is awaited; the response sets no cookie. This is the RED assertion.
   - **callback with an expired signed `txn`**: clock patched past `exp` → still 302 to the page;
     `oauth.txn.rejected` has no `expired` point (expiry is counted on the `POST` only, D-20).
   - **callback with a bad `txn`**: no dot, a non-ASCII value, and a payload that does not decode → 400 each, with
     `malformed`, `malformed`, `decode` counted.
3. Change `test_callback_with_mismatched_hmac_counts_bad_sig`: the request sends only `txn` (no `state` query
   parameter); it still expects 400 and exactly `{(("reason", "bad_sig"),): 1}`.
4. Leave the mock at `A/tests/test_oauth.py:258-259` as it is: that case answers 400 on the redirect mismatch
   (`O:176-179`) before the name is read.

**Verification**:
```bash
grep -n "def .*fixture\|from .conftest\|conftest" services/xstockstrat-agent/tests/test_oauth.py   # imports EXAMPLE_OAUTH_CLIENT, start_authorization
# A-LINT, then A-TEST: uv run pytest --cov=app --cov-fail-under=40
```

---

### Step 7 — service: `POST /oauth/approve`, the only place a code is issued

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/oauth_server.py` — modify (`approve`, helpers, `_OUTAGE_CODES`)
- `services/xstockstrat-agent/app/main.py` — modify (import `:125-128`, route list `:290-293`)
- `services/xstockstrat-agent/app/client.py` — modify (docstring `:1604-1608`)

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe)

**Codebase Evidence**:
- Routes: `A/app/main.py:290-293`, each wrapped in `_legacy_only` (`:215-223`, 404 in `oidc`); `Mount("/")` must stay
  last (`:294-295`); handler imports `:125-128`. Rule: `A/docs/context-constitution.md:39` (a new built-in OAuth
  route must be wrapped in `_legacy_only`)
- Reading a form `POST`: `O:267` (`form = await request.form()`), `form.get(...)` `:268`
- The outage pair to lift into a constant: `O:252`
  (`code in (grpc.StatusCode.UNAVAILABLE, grpc.StatusCode.DEADLINE_EXCEEDED)`)
- `client.validate_token` `A/app/client.py:1603-1623` returns `user_id`, `email`, `roles`, `aud` (a proto string:
  `""` both for "absent" and for "empty", hence the payload read below); `client.issue_auth_code` `:1581-1600`
  takes `(user_id, client_id, redirect_uri, code_challenge, resource)`. Both are existing calls with
  `metadata=_metadata()` and `timeout=_RPC_TIMEOUT_S` — no new outbound call (C-03 unchanged; the body `user_id` of
  `IssueAuthCode` is a subject selector, `A/CLAUDE.md` § Role).
- Reading a token payload without re-checking the signature: `A/app/sso_auth.py:60-64`
  (`jwt.decode(token, options={"verify_signature": False})`, catching
  `(jwt.InvalidTokenError, ValueError, TypeError)`); PyJWT is a dependency (`A/pyproject.toml:19`)
- First-party tokens carry no `aud` (D-19; `services/xstockstrat-identity/internal/token/token.go:59-61`, cited in
  `F/debate.md`)
- `UI_BASE_URL` values: `${APP_URL}` behind the ingress (`deploy/homelab/compose.yml:348`, `.do/app.yaml:394`),
  `http://localhost:3000` locally (`docker-compose.yml:576`) — its origin is the page's origin (D-4)
- **Not found** — an `Origin` check or a cookie read other than `access_token` in the agent (recon § Risks)

**Lands with**: `Step 8`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `O`: `_OUTAGE_CODES = (grpc.StatusCode.UNAVAILABLE, grpc.StatusCode.DEADLINE_EXCEEDED)` at module level; use it
   at `O:252` in place of the inline tuple.
2. `O` helpers (S-1):
   - `_ui_origin()`: `scheme://netloc` of `UI_BASE_URL` (`urllib.parse.urlsplit`).
   - `_client_redirect(redirect_uri, params)`: appends the given pairs with `&` when the URI already has a `?`,
     else `?`, each value `quote(v, safe="")`; it is the one builder of both application redirects and adds `state`
     only when it is non-empty (D-8, D-14).
3. `O`: `async def approve(request)`. Read `form = await request.form()`, `txn = form.get("txn")`.
   Build `PAGE = _approval_page_url(txn)` only after row 1 has passed (`txn` is then ASCII text). Apply the rows **in this order**; the first that matches answers. Error bodies
   are `JSONResponse({"error": <body>}, <status>)`; redirects are `RedirectResponse(<url>, status_code=303)`.

   | # | Condition | Status | Body / `Location` | `oauth.txn.rejected` | Cookie cleared |
   |---|---|---|---|---|---|
   | 1 | `_verify_txn(txn)` is `None` (missing, not text, not ASCII, no dot / HMAC mismatch / does not decode) | 400 | `invalid_request` | `malformed` / `bad_sig` / `decode` (recorded by `_verify_txn`) | no |
   | 2 | `Origin` header absent, `"null"`, or not equal to `_ui_origin()` | 403 | `access_denied` | `bad_origin` | no |
   | 3 | `exp` missing or not an integer, or `_now() >= exp` | 303 | `PAGE` | `expired` | no |
   | 4 | `bind` missing or not text; the cookie `_cookie_name(bind)` absent; or its SHA-256 hex differs from `bind` (`hmac.compare_digest`) | 403 | `access_denied` | `browser_mismatch` | no |
   | 5 | `decision` missing, not text, or neither `allow` nor `deny` | 400 | `invalid_request` | – | no |
   | 6 | `deny` | 303 | `_client_redirect(redirect_uri, error=access_denied, state)` | – | yes |
   | 7a | no or empty `access_token` cookie; `validate_token` raises `AioRpcError` `UNAUTHENTICATED`; empty `user_id`; the token payload has an `aud` key or does not decode | 303 | `PAGE` | – | no |
   | 7b | `validate_token` raises `AioRpcError` with a code in `_OUTAGE_CODES` | 503 | `server_error` | – | no |
   | 7c | `validate_token` fails any other way | 500 | `server_error` | – | no |
   | 8a | `issue_auth_code` raises `AioRpcError` with a code in `_OUTAGE_CODES` | 503 | `server_error` | – | no |
   | 8b | `issue_auth_code` fails any other way | 500 | `server_error` | – | no |
   | 9 | code issued | 303 | `_client_redirect(redirect_uri, code, state)` | – | yes |

   Details the rows rely on:
   - Row 7a's payload check runs **after** `validate_token` succeeded, on the same cookie value, with the
     `sso_auth.py:60-64` call; a key named `aud` present with any value (including `""` and `null`) is not a
     session (D-13, D-19).
   - `user_id` passed to `issue_auth_code` comes only from identity's reply, never from the token payload or the
     form. The other four arguments come from the signed `txn`.
   - "Cookie cleared" = `set_cookie(_cookie_name(bind), "", max_age=0, path=_cookie_path(), secure=<as set>,
     httponly=True, samesite="strict")` on the 303 (D-20). No other row touches the cookie.
   - Log with the existing `log`: `log.error` for 7c and 8b with the gRPC code name or exception class only; never
     the token, the `txn`, the code or the `state` (the rule of `_record_grant_failure`, `O:248-259`).
   - No row before 7 calls identity (D-12).
4. `A/app/main.py`: import `approve as oauth_approve` beside the imports at `:125-128`; add
   `Route("/oauth/approve", endpoint=_legacy_only(oauth_approve), methods=["POST"])` after the `/oauth/callback`
   route and before the `/oauth/token` route. `Mount("/")` stays last.
5. Docstrings: the module docstring's endpoint list (`O:9-13`) gains a `POST /oauth/approve` line;
   `A/app/client.py:1604-1608` (`validate_token`) names `/oauth/approve` instead of `/oauth/callback`.

**Verification**:
```bash
# with Step 8 in the tree
(cd services/xstockstrat-agent && uv run pytest tests/test_oauth_approve.py tests/test_oauth_txn_vectors.py tests/test_sso_routes.py -q)
grep -n "issue_auth_code" services/xstockstrat-agent/app/oauth_server.py   # exactly one call, inside approve
grep -n '"/oauth/approve"' services/xstockstrat-agent/app/main.py           # one Route, wrapped in _legacy_only
# header propagation: no new stub call was added (72 at spec time)
grep -c "await stub\." services/xstockstrat-agent/app/client.py              # 72
# then A-LINT
```

---

### Step 8 — test: the approval `POST`, the vectors and the whole flow

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/test_oauth_approve.py` — create
- `services/xstockstrat-agent/tests/test_oauth_txn_vectors.py` — create
- `services/xstockstrat-agent/tests/conftest.py` — modify
- `services/xstockstrat-agent/tests/test_sso_routes.py` — modify (`:147-156`)

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness and statelessness

**Codebase Evidence**:
- `oidc` 404 list: `A/tests/test_sso_routes.py:147-162` (`test_ac43_legacy_oauth_routes_are_404_in_oidc`,
  parametrized on `(method, path)`, fixture `oidc_mode` at `A/tests/conftest.py:430-431`)
- Installing a mode after the snapshot wait: `A/tests/conftest.py:445-450` (the `install` closure of `oidc_mode`:
  `install_watcher` plus a set `_snapshot_event`)
- gRPC error builder: `A/tests/conftest.py:69-73` (`_rpc_error(code, details="")`)
- Vector-reading pattern: `A/tests/test_oidc_vectors.py:9-14`
  (`Path(__file__).resolve().parents[3] / "scripts" / "testdata" / …`)
- Token grant mock for the last leg: `A/tests/test_oauth.py:281` (`patch.object(client, "exchange_auth_code", …)`)
- Step 6's `EXAMPLE_OAUTH_CLIENT` and `start_authorization` in `A/tests/conftest.py`
- C-13: `session_token` is placed in `conftest.py` by design decision (design § Tests); its consumers after this
  step are `test_oauth_approve.py` only. `EXAMPLE_OAUTH_CLIENT` / `start_authorization` now have two consumers.

**Lands with**: `Step 7`

**TDD**: `red-green required`

**Covers**: `AC-2, AC-3, AC-4, AC-5, AC-6`

**Instructions**:
1. `A/tests/conftest.py`: `session_token(**claims)` — an HS256 JWT (PyJWT, any key) whose payload is
   `{"user_id": "u-1", "exp": <far future>}` updated with `claims`; a claim passed as `None` is kept as JSON
   `null`. By default it has no `aud` key.
2. `A/tests/test_oauth_approve.py`. A local helper posts the form with
   `headers={"Origin": "http://localhost:3000"}` (the origin of the default `UI_BASE_URL`, `O:33`) unless the case
   overrides it, with `client.validate_token` and `client.issue_auth_code` patched per case. Every case asserts the
   status, the body or `Location`, the `oauth.txn.rejected` points, whether a `Set-Cookie` for the binding cookie
   is present, and `issue_auth_code`'s await count.
   - **`@AC-2`** authorize, then approve with `decision=allow` and a session: 303, `Location` ==
     `https://app.example/cb?code=<code>&state=s-1`; `issue_auth_code` awaited once with identity's `user_id` and
     the four signed values; the binding cookie is cleared (`Max-Age=0`, same name and `Path`). A second case with
     an empty `state`: `Location` has no `state` parameter. A third with a redirect URI that already has a query:
     joined with `&`.
   - **`@AC-3`** `decision=deny`: 303 to `https://app.example/cb?error=access_denied&state=s-1`; no code;
     `validate_token` not awaited; cookie cleared. Also without any `access_token` cookie: same answer.
   - **`@AC-4`** the binding cookie absent (a fresh `TestClient`, same `txn`): 403 `access_denied`,
     `browser_mismatch` counted once, no code. And the cookie of another request: start two authorizations, clear
     the first one's cookie, post the first `txn`: 403, `browser_mismatch`.
   - **`@AC-5`** `oauth_server._now` patched to `exp` and to `exp + 1`: 303 to the approval-page URL for that `txn`,
     `expired` counted once, no code, the cookie is not cleared, `validate_token` not awaited. A `txn` signed
     without `exp` (built with `_sign_txn` in the test): same answer.
   - **`@AC-6`** `Origin` absent, `"null"`, `https://other.example`, and the right host with another scheme or
     port: 403 `access_denied`, `bad_origin` counted, no code, cookie kept.
   - **Row 1**: `txn` missing; `txn` without a dot; a non-ASCII `txn`; a file part named `txn` (multipart upload);
     a forged signature; a signed payload that is not base64 JSON → 400 `invalid_request` with `malformed`,
     `malformed`, `malformed`, `malformed`, `bad_sig`, `decode`. None answers 500.
   - **Row 5**: `decision` missing, `"maybe"`, and a file part → 400 `invalid_request`; no reason counted.
   - **Row order**: a `txn` that is expired **and** posted without `Origin` → 403 `bad_origin` (row 2 before 3); a
     bad `decision` with a missing binding cookie → 403 `browser_mismatch` (row 4 before 5); an expired `txn` with
     `decision=deny` → 303 to the page, not to the application (row 3 before 6).
   - **Row 7a**, each → 303 to the page, cookie kept, `issue_auth_code` not awaited: no `access_token` cookie; an
     empty one; `validate_token` raising `_rpc_error(grpc.StatusCode.UNAUTHENTICATED)`; a reply with `user_id`
     `""`; a cookie that is not a JWT; `session_token(aud="")`, `session_token(aud="http://localhost:9000")`,
     `session_token(aud=None)`. And the accepting case: `session_token()` with no `aud` → row 9, using identity's
     `user_id` even when the token payload names another.
   - **Rows 7b, 7c, 8a, 8b**: `UNAVAILABLE` and `DEADLINE_EXCEEDED` → 503 `server_error`; `PERMISSION_DENIED` and a
     plain `RuntimeError` → 500 `server_error`; for both calls; cookie kept; no `Location` header.
   - **Two requests in one browser**: start two authorizations on one client (two cookies with different names);
     approve the second, then the first: both answer 303 with a code.
   - **Reuse within the lifetime**: posting the same `txn` again after a successful allow answers 403
     `browser_mismatch` (its cookie was cleared); posting it again after a 7a answer succeeds once a session is set.
   - **Whole flow in `local` and in `both`** (parametrized; `both` installed as at `conftest.py:445-450`): allow-list
     set as in Step 4 → `POST /oauth/register` 201 → `GET /oauth/authorize` 302 → `POST /oauth/approve` 303 with a
     code → `POST /oauth/token` 200 with the mocked token pair (`@AC-32` / `@AC-42` feature 345, as changed by
     Step 18).
   - **No label leaks**: after the cases above, no `oauth.txn.rejected` attribute value contains a `txn`, a `state`
     or a client id (`all_attribute_values`, `A/tests/test_tool_metrics.py:43-52`; `@AC-41` feature 294).
3. `A/tests/test_oauth_txn_vectors.py`, reading `V` as `test_oidc_vectors.py` reads its file, with
   `oauth_server.JWT_SECRET` patched to the file's `key` and `oauth_server._now` to its `now`:
   - per case: `_verify_txn(txn)` is `None` exactly for `expected == "invalid"`; for the others
     `_sign_txn(_verify_txn(txn)) == txn` (the format, the member order and the ASCII escaping are pinned);
     `now >= data["exp"]` exactly for `expected == "expired"`; an `"ok"` case's `client_name` equals the file's.
   - the literals: `TXN_MAX_LEN == max_txn_length`; the route list of `build_http_app()` has a `POST` route whose
     path is `approve_path`; `_approval_page_url("x")` contains `page_path + "?" + txn_param + "="`.
   - through the route: with the cookie `"oauth_txn_" + bind[:16]` set to the file's `binding_value`, a session and
     the right `Origin`, posting the `valid` case under `txn_param` with `decision_field` = the file's `allow`
     answers 303 with a code (row 9), and with the file's `deny` answers 303 with `error=access_denied` (row 6);
     the `expired` case answers 303 to the page (row 3); the `bad_signature` case answers 400 (row 1).
4. `A/tests/test_sso_routes.py:147-156`: add `("post", "/oauth/approve")` to the parametrize list (`@AC-43`).

**Verification**:
```bash
grep -n "def .*fixture\|from .conftest\|conftest" services/xstockstrat-agent/tests/test_oauth_approve.py services/xstockstrat-agent/tests/test_oauth_txn_vectors.py
grep -c '"/oauth/approve"' services/xstockstrat-agent/tests/test_sso_routes.py   # 1
# A-LINT, then A-TEST: uv run pytest --cov=app --cov-fail-under=40; confirm the new files' cases ran (pytest -q shows them, none skipped)
```

---

### Step 9 — service: UI helpers that read a `txn` and build the approve URL

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/lib/server/oauthApproval.ts` — create
- `services/xstockstrat-ui/src/lib/server/safeRedirect.ts` — modify

**Reviewers**: `xstockstrat-ui` owner — no secret values rendered in UI; Security — JWT claims minimal

**Codebase Evidence**:
- `U/src/lib/server/safeRedirect.ts:2-12` — accepts a target that starts with `/trader`, `/insights` or
  `/config-ui`, else `/trader`. Callers: `U/src/routes/auth/login/+page.server.ts:30` (password sign-in),
  `U/src/routes/api/auth/sso/start/+server.ts:37` and `U/src/routes/api/auth/sso/callback/+server.ts:119` (SSO).
  One change covers both sign-in paths.
- Where the return address comes from: `U/src/lib/server/sessionHandle.ts:145-154` (`signInTarget`: path plus
  query, as `?redirect=`), read back at `U/src/routes/auth/login/+page.server.ts:21,30` and posted to the SSO start
  by `U/src/routes/auth/login/+page.svelte:65`
- The guard to keep: `U/src/lib/server/oauthCallback.ts:10-11` — strip trailing slashes; unset or not `http(s)://`
  → `null` (D-16)
- Timing-safe comparison precedent: `U/src/lib/server/ssoTxn.ts:105-110` (`timingSafeEqual` on equal-length
  buffers); `JWT_SECRET` read from `process.env` at `ssoTxn.ts:62`
- The agent's format: `O:49-56` — `payload = urlsafe base64 (padded) of compact JSON`,
  `sig = hex(hmac_sha256(JWT_SECRET, payload))`, joined by the last `.`
- **Not found** — any UI code that reads the agent's `txn` (`grep -rn "txn" U/src/lib/server` → only `ssoTxn.ts`,
  the UI's own sealed cookie). Created from scratch.
- Server-only module: it imports `node:crypto`, so it lives under `src/lib/server/` and no `.svelte` file imports
  it (ledger `fails.md` 2026-12-02 authelia-sso, client bundle pulling `node:crypto`).

**Lands with**: `Step 10`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `oauthApproval.ts`, two exports and nothing else:
   - `readOauthTxn(raw: string | null, now: number)` returns
     `{ status: 'ok'; clientName: string; redirectHost: string } | { status: 'expired' } | { status: 'invalid' }`.
     Order: `raw` empty, or `JWT_SECRET` unset → `invalid`; split at the last `.`; compare the hex signature with
     `createHmac('sha256', JWT_SECRET).update(payload).digest('hex')` using `timingSafeEqual` (different lengths →
     `invalid`); decode the payload (`Buffer.from(payload, 'base64url')`, then `JSON.parse`) — any throw →
     `invalid`; `exp` not a number → `invalid`; `now >= exp` → `expired` (D-20); `client_name` or `redirect_uri`
     not a string, or `new URL(redirect_uri)` throws → `invalid`; else `ok` with `clientName = client_name` and
     `redirectHost = new URL(redirect_uri).host`.
     The signature is checked before anything is decoded, and nothing from an unverified value is returned (D-11,
     R-6).
   - `agentApproveUrl(agentPublicUrl: string | undefined): string | null` — the `oauthCallback.ts:10-11` rule, then
     `` `${base}/oauth/approve` ``.
2. `safeRedirect.ts`: add one accepted form, a target that starts with exactly `/auth/oauth-approve?` (D-2). A
   bare `/auth/oauth-approve`, `/auth/oauth-approve/…` and every other `/auth/…` target still fall back to
   `/trader`. Update the comment on line 1 to name it (one line).
3. No new environment variable: `JWT_SECRET` and `AGENT_PUBLIC_URL` are already set for the UI
   (`docker-compose.yml:510,517`, `.do/app.yaml:650-653`, `deploy/homelab/compose.yml:304-305`).

**Verification**:
```bash
# with Step 10 in the tree: U-CHECK
grep -rn "oauthApproval" services/xstockstrat-ui/src --include=*.svelte   # none (server-only)
```

---

### Step 10 — test: UI helpers against the shared vectors

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/lib/server/oauthApproval.test.ts` — create
- `services/xstockstrat-ui/src/lib/server/safeRedirect.test.ts` — modify
- `services/xstockstrat-ui/src/lib/server/ssoTxn.test.ts` — modify

**Reviewers**: `xstockstrat-ui` owner — no secret values rendered in UI

**Codebase Evidence**:
- Vector-reading pattern in vitest: `U/src/lib/server/oidcIssuer.test.ts:18`
  (`new URL('../../../../../scripts/testdata/oidc-issuer-vectors.json', import.meta.url)`)
- `U/src/lib/server/safeRedirect.test.ts:5-22` — `test.each` accept list `:5-10`, fallback list `:12-17`, the pinned
  dot-segment case `:20-22`; header comment `:1` (`// C-12: redirect targets are scenario one-offs`)
- `U/src/lib/server/ssoTxn.test.ts:25-32` (`LOGIN`), imports `sealSsoTxn`, `TXN_COOKIE_OPTS`, `txnCookieName`
  `:6-20`; `setCookieHeader` is exported by `@/lib/server/http` (used at
  `U/src/routes/auth/login/page.server.test.ts:9`)
- Env stubbing: `vi.stubEnv` / `vi.unstubAllEnvs` (`U/src/routes/auth/oauth-login/page.server.test.ts:47-49`)
- vitest scope: `U/vitest.config.ts:33` (`src/**/*.test.ts`), coverage on `src/lib/**` `:38`
- C-12: the vector cases come from the shared file (PLAT-23), not an inline literal; redirect targets and the
  2048-character filler are scenario one-offs. No fixture module or `INVENTORY.md` row is added in this step.

**Lands with**: `Step 9`

**TDD**: `red-green required`

**Covers**: `AC-5`

**Instructions**:
1. `oauthApproval.test.ts` (first line: the C-12 note, as the neighbouring tests have). With
   `vi.stubEnv('JWT_SECRET', vectors.key)`:
   - `test.each(vectors.cases)`: `readOauthTxn(c.txn, vectors.now)` has `status === c.expected`; an `ok` case also
     has `clientName === c.client_name` and `redirectHost === c.redirect_host` (the non-ASCII case pins the
     `\uXXXX` decoding).
   - **`@AC-5`** the `valid` case read at `exp - 1` is `ok`, at `exp` and at `exp + 1` is `expired` (`exp` taken
     from the decoded vector).
   - `invalid` for: `null`, `''`, a value with no dot, the `valid` case under another `JWT_SECRET`, the `valid`
     case with `JWT_SECRET` unset, a signature of another length.
   - `agentApproveUrl`: `https://x.test/agent` and `https://x.test/agent/` → `https://x.test/agent/oauth/approve`
     (== base + `vectors.approve_path`); `undefined`, `''`, `javascript:x`, `x.test/agent` → `null`.
2. `safeRedirect.test.ts`: add `/auth/oauth-approve?txn=abc.def` to the accept list, and `/auth/oauth-approve`,
   `/auth/oauth-approve/x?txn=a`, `/auth/oauth-approvex?txn=a`, `/auth/login`, `/auth/oauth-login?txn=a` to the
   fallback list.
3. `ssoTxn.test.ts`: one case — `sealSsoTxn({ ...LOGIN, redirect: vectors.page_path + '?txn=' + 'A'.repeat(vectors.max_txn_length) })`,
   then `setCookieHeader(txnCookieName(LOGIN.state), sealed, TXN_COOKIE_OPTS).length < 4096` (D-14).

**Verification**:
```bash
grep -n "helpers/auth\|testdata/oauth-txn-vectors" services/xstockstrat-ui/src/lib/server/oauthApproval.test.ts services/xstockstrat-ui/src/lib/server/ssoTxn.test.ts
# U-CHECK (lint, typecheck, vitest with coverage)
```

---

### Step 11 — service: the approval page `/auth/oauth-approve` and the frame header

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/routes/auth/oauth-approve/+page.server.ts` — create
- `services/xstockstrat-ui/src/routes/auth/oauth-approve/+page.svelte` — create
- `services/xstockstrat-ui/src/hooks.server.ts` — modify (`page` handle `:34-47`)

**Reviewers**: `xstockstrat-ui` owner — no secret values rendered in UI, Connect-RPC call safety; Security — auth scope

**Codebase Evidence**:
- Session gate: `U/src/lib/server/sessionHandle.ts:21-38` (`PUBLIC_PREFIXES`; the new route is **not** added),
  `:79-115` (`decideSession`: refresh in-process), `:157-162` (signed out → 303 to `signInTarget`)
- Mode read: `loadAuthMode()` `U/src/lib/server/oidcConfig.ts:45-55` returns `'local' | 'both' | 'oidc' | 'error'`;
  the sign-in page treats `'error'` as renderable (`U/src/routes/auth/login/+page.server.ts:15-19`)
- 404 from a `load`: `error(status, message)` from `@sveltejs/kit` (in use at
  `U/src/routes/(app)/accounts/profile/+page.server.ts:18`)
- Standalone card layout to copy: `U/src/routes/auth/oauth-login/+page.svelte:12-21` (`<svelte:head>`, `<main
  class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">`, `Card.Root
  class="w-full max-w-100"`, `Card.Title level={1}`), `Alert.Root variant="destructive"` `:23-25`, kit imports `:2`,
  `APP_TITLE` `:3`
- Plain form with hidden inputs and kit submit buttons:
  `U/src/routes/(app)/accounts/authorized-apps/+page.svelte:133-141`
- `page` handle: `U/src/hooks.server.ts:34-47`; the HTML-only branch at `:43-45` sets `cache-control`
- **Not found** — any `Content-Security-Policy` or `X-Frame-Options` in the UI
  (`grep -rni "frame-ancestors\|x-frame\|content-security" U/src U/e2e U/svelte.config.js U/vite.config.ts` → none)
- The forms post to the agent's origin, so `formOrigin` (`U/src/hooks.server.ts:22-30`) never sees them
- C-17 (`docs/patterns/ui-ux-governance.md`): tokens only, kit components only, every control labelled, 44 px
  targets. C-10(a): no `NAV` entry — the page is reached by redirect, like `/auth/login`.
- Kit caution (ledger `fails.md` 2026-12-24): the kit `Button`'s `name`/`value` pass-through is unverified, so
  each choice is its own form with a hidden `decision` (D-16).

**Lands with**: `Step 12`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. `+page.server.ts` exports `load` only (no `actions`):
   - `const mode = await loadAuthMode(); if (mode === 'oidc') error(404, 'Not found');` — `'error'` continues
     (D-10, D-16).
   - `const read = readOauthTxn(url.searchParams.get('txn'), Math.floor(Date.now() / 1000));`
   - `read.status !== 'ok'` → return `{ status: read.status }` (`'expired'` or `'invalid'`).
   - `const approveUrl = agentApproveUrl(process.env.AGENT_PUBLIC_URL);` — `null` → return
     `{ status: 'unavailable' }` (S-3).
   - else return `{ status: 'ok', clientName, redirectHost, txn, approveUrl }`. Only this shape carries `txn` and
     the approve URL. Every return is HTTP 200 (D-20).
   - The load does not read `locals.session` for anything: the gate already ran, and the agent decides who the
     person is from the cookie on the `POST`.
2. `+page.svelte` (S-4 for the sentences; keep them short and plain):
   - `<svelte:head><title>Authorize application · {APP_TITLE}</title></svelte:head>`; the standalone card layout of
     the evidence; `Card.Title level={1}`: `Authorize application`.
   - `status === 'ok'`: a sentence "An application asks to use your {APP_TITLE} tools. If you allow it, your
     browser is sent to:" followed by the redirect host as the emphasized fact (larger or bolder text through
     tokens/utilities the kit already uses — no colour literal, no `dark:`); below it, smaller and muted, "Name
     given by the application: {clientName}". Svelte text interpolation only — never `{@html}`.
   - two forms, each `<form method="POST" action={data.approveUrl}>` with
     `<input type="hidden" name="txn" value={data.txn} />` and
     `<input type="hidden" name="decision" value="allow" />` / `value="deny"`, and one kit
     `<Button type="submit" size="xl" class="w-full">Allow</Button>` /
     `<Button type="submit" size="xl" variant="outline" class="w-full">Deny</Button>`. No `use:enhance`, no script
     that submits: the browser must navigate to the agent and follow its redirect, with JavaScript or without.
   - any other status: one `Alert.Root variant="destructive"` and **no form** —
     `expired`: "This authorization request has expired. Start again from the application.";
     `invalid`: "Invalid authorization request.";
     `unavailable`: "Authorization is not available right now."
3. `hooks.server.ts` `page` handle: inside the existing `text/html` branch, when `event.url.pathname` starts with
   `/auth/`, also set `content-security-policy` to `frame-ancestors 'none'` (D-15). No other path gets the header.
4. Do not add the route to `PUBLIC_PREFIXES`, `NAV`, or any shell list.

**Verification**:
```bash
# with Step 12 in the tree
(cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage \
  && pnpm test:e2e -- e2e/oauth-approve.spec.ts && pnpm exec playwright test --project=no-js)
grep -n "oauth-approve" services/xstockstrat-ui/src/lib/server/sessionHandle.ts services/xstockstrat-ui/src/lib/nav.ts   # none
grep -n "@html\|use:enhance" services/xstockstrat-ui/src/routes/auth/oauth-approve/+page.svelte                            # none
```

---

### Step 12 — test: the approval page (vitest, Playwright, without JavaScript)

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/routes/auth/oauth-approve/page.server.test.ts` — create
- `services/xstockstrat-ui/e2e/oauth-approve.spec.ts` — create
- `services/xstockstrat-ui/e2e/nojs.spec.ts` — modify (`:173-188`)
- `services/xstockstrat-ui/e2e/helpers/auth.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/INVENTORY.md` — modify (row `:14`)

**Reviewers**: `xstockstrat-ui` owner — no secret values rendered in UI

**Codebase Evidence**:
- Canonical auth helpers (C-12): `U/e2e/helpers/auth.ts:20` `TEST_JWT_SECRET` (equal to the e2e server's
  `JWT_SECRET`, `U/playwright.config.ts:173`), `:29-44` `signTestJwt`, `:75-86` `addCookieWithRoles`, `:106-108`
  `addAuthCookie`; catalog row `U/e2e/fixtures/INVENTORY.md:14` ("Test JWT signing / auth cookies")
- e2e agent address: `AGENT_PUBLIC_URL: 'http://127.0.0.1:9099'`, a dead port (`U/playwright.config.ts:178`)
- Mode in e2e: the identity `auth.mode` row is absent by default (`U/e2e/mock-backend.ts:1688-1698`), i.e. `local`
- Mocking the mode read in vitest: `U/src/routes/auth/login/page.server.test.ts:6-7`
  (`vi.mock('@/lib/server/oidcConfig', () => ({ loadAuthMode: () => loadAuthMode() }))`)
- Signed-out round-trip pattern: `U/e2e/auth.spec.ts:8-19` (lands on `/auth/login?redirect=…`, signs in, comes
  back); password literal and `TEST_USER_EMAIL` as at `U/e2e/nojs.spec.ts:27-28`
- The spec fixture that waits for hydration: `U/e2e/helpers/test.ts:12-30` (`import { test } from './helpers/test'`)
- Floor checks to move: `U/e2e/oauth-login.spec.ts:143-185` (axe in both themes at 390 and 1280 px; 44 px targets,
  12 px text, no sideways scroll at 100 % and 200 %), helpers from `U/e2e/helpers/layoutFloor`
- The no-JavaScript case that uses the old page: `U/e2e/nojs.spec.ts:173-188`; project `no-js`
  (`U/playwright.config.ts:121-128`); `posted` helper `:19-20`
- C-12: the signed `txn` is a new test object with two consumers (vitest and Playwright) → helper in
  `e2e/helpers/auth.ts` plus a catalog row, in this step. Its field overrides in a spec are scenario one-offs.

**Lands with**: `Step 11`

**TDD**: `red-green required`

**Covers**: `AC-1, AC-2, AC-3, AC-5`

**Instructions**:
1. `U/e2e/helpers/auth.ts`: `signOauthTxn(overrides?: Partial<…>, secret = TEST_JWT_SECRET): string` — builds the
   eight-member payload (defaults: `client_id` `oauthc_example`, `redirect_uri` `https://app.example/cb`,
   `client_name` `Example App`, `state` `s-1`, `exp` now + 600, `bind` 64 hex), and signs it as the agent does:
   `payload = Buffer.from(JSON.stringify(data)).toString('base64')` with `+`→`-` and `/`→`_` (padding kept),
   `sig = createHmac('sha256', secret).update(payload).digest('hex')`. Doc comment: the wire format is pinned by
   `scripts/testdata/oauth-txn-vectors.json`, this helper only makes page inputs.
   `INVENTORY.md:14`: add `signOauthTxn` (feature 407) to that row's symbol list.
2. `page.server.test.ts` (vitest; `loadAuthMode` mocked as in the evidence, `vi.stubEnv` for `JWT_SECRET` =
   `TEST_JWT_SECRET` and `AGENT_PUBLIC_URL`):
   - `local` and `both` with a valid `txn` → `{ status: 'ok', clientName: 'Example App', redirectHost: 'app.example', txn, approveUrl: '<agent>/oauth/approve' }`.
   - `oidc` → the load throws a 404 (`isHttpError(thrown, 404)`).
   - mode `'error'` with a valid `txn` → `status: 'ok'` (a mode-read error still renders).
   - **`@AC-5`** an expired `txn` → `{ status: 'expired' }`, with no `txn` or `approveUrl` key.
   - no `txn`, a tampered `txn` → `{ status: 'invalid' }`.
   - `AGENT_PUBLIC_URL` unset with a valid `txn` → `{ status: 'unavailable' }`; unset with an invalid `txn` →
     `invalid`.
3. `e2e/oauth-approve.spec.ts` (signed in with `addAuthCookie` unless stated; `test` from `./helpers/test`):
   - **`@AC-1`** the page shows the heading, the host `app.example`, the name `Example App`, and the buttons
     `Allow` and `Deny`; each form's `action` is `http://127.0.0.1:9099/oauth/approve` and `method` is `POST`.
   - **`@AC-2`** clicking `Allow` sends one `POST` to that URL whose body has the page's `txn` and
     `decision=allow` (capture with `page.waitForRequest`; answer it with `page.route` so the page stays up).
   - **`@AC-3`** clicking `Deny` sends `decision=deny` with the same `txn`.
   - **`@AC-5`** `signOauthTxn({ exp: <past> })` → the expired alert text, no form, no button.
   - a tampered `txn` and a missing `txn` → "Invalid authorization request.", no form.
   - a name with markup characters (`<b>x</b>`) is shown as text (`getByText('<b>x</b>')`), and the page has no
     `b` element inside the card.
   - **signed-out round trip**: without a session, `page.goto('/auth/oauth-approve?txn=…')` lands on
     `/auth/login?redirect=…`; after the password sign-in the page shows the host for the same `txn`.
   - **frame header**: `page.request.get('/auth/login')` and a signed-in `GET /auth/oauth-approve?txn=…` both carry
     `content-security-policy: frame-ancestors 'none'`; a signed-in `GET /trader` does not carry it. Both `/auth/`
     answers keep `cache-control` with `no-store`.
   - **the kit's floor**, moved from `e2e/oauth-login.spec.ts:143-185` with `PAGES` = the `ok` page and the
     `invalid` page, signed in: axe in `light` and `dark` at 390 and 1280 px; at 390 px targets 44 × 44, text 12 px,
     no sideways scroll at 100 % and 200 % text.
4. `e2e/nojs.spec.ts:173-188`: replace the case with "the approval page posts the choice to the agent": signed in,
   open the page for a valid `txn`, click `Allow`, and assert the captured `POST` (URL, `txn`, `decision=allow`);
   a second case for `Deny`. Remove imports the old case alone used.

**Verification**:
```bash
grep -n "from '../fixtures'\|from './fixtures'\|helpers/auth" services/xstockstrat-ui/e2e/oauth-approve.spec.ts services/xstockstrat-ui/e2e/nojs.spec.ts services/xstockstrat-ui/src/routes/auth/oauth-approve/page.server.test.ts
grep -c "signOauthTxn" services/xstockstrat-ui/e2e/fixtures/INVENTORY.md   # >= 1
grep -c "oauth-login" services/xstockstrat-ui/e2e/nojs.spec.ts             # 0
(cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage \
  && pnpm test:e2e -- e2e/oauth-approve.spec.ts && pnpm exec playwright test --project=no-js)
```

---

### Step 13 — service: remove `/auth/oauth-login`

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/src/routes/auth/oauth-login/+page.server.ts` — delete
- `services/xstockstrat-ui/src/routes/auth/oauth-login/+page.svelte` — delete
- `services/xstockstrat-ui/src/routes/auth/oauth-login/page.server.test.ts` — delete
- `services/xstockstrat-ui/src/lib/server/oauthCallback.ts` — delete
- `services/xstockstrat-ui/src/lib/server/oauthCallback.test.ts` — delete
- `services/xstockstrat-ui/e2e/oauth-login.spec.ts` — delete
- `services/xstockstrat-ui/src/lib/server/sessionHandle.ts` — modify (`:34`)
- `services/xstockstrat-ui/src/lib/server/sessionHandle.test.ts` — modify (`:115-119`)
- `services/xstockstrat-ui/src/lib/server/passwordSignIn.ts` — modify (comment `:52`)
- `services/xstockstrat-ui/src/routes/(app)/accounts/authorized-apps/+page.svelte` — modify (`:200`)

**Reviewers**: `xstockstrat-ui` owner — no secret values rendered in UI

**Codebase Evidence**:
- Every reference, from `grep -rn "oauth-login\|oauthCallback\|resolveAgentCallback" services/xstockstrat-ui`
  (excluding `node_modules`, `.svelte-kit`, `build`): the three route files; `oauthCallback.ts` and its test;
  `sessionHandle.ts:34` (`'auth/oauth-login'` in `PUBLIC_PREFIXES`); `sessionHandle.test.ts:116`
  (`for (const path of ['/api/auth/login', '/auth/login', '/auth/oauth-login', '/login'])`);
  `e2e/oauth-login.spec.ts`; `e2e/nojs.spec.ts:177` (already rewritten by Step 12); `U/CLAUDE.md:189` (Step 17)
- `resolveAgentCallback` has no other importer (`U/src/routes/auth/oauth-login/+page.server.ts:3` only)
- `U/src/lib/server/passwordSignIn.ts:52` — comment "Both sign-in pages label the field Email."; the function is
  still used by `U/src/routes/auth/login/+page.server.ts:28`
- `U/src/routes/(app)/accounts/authorized-apps/+page.svelte:200` —
  `<li>Complete the OAuth sign-in; the app will then appear in your authorized list.</li>`; no test pins that
  sentence (`grep -rn "Complete the OAuth sign-in" U/src U/e2e` → that line only)
- Owner decision to remove the page: `F/context.md` (round-1 gate, closes O-13); D-18
- Library check (ledger `fails.md` 2026-12-24): the kit reads the literal path `/login` only
  (`sessionHandle.ts:138-141`); it does not name `oauth-login`

**TDD**: `red-green required` (red: the changed `sessionHandle.test.ts` case; the rest is deletion)

**Covers**: —

**Instructions**:
1. `sessionHandle.test.ts:115-119`: remove `/auth/oauth-login` from the public list and add a case that
   `isPublicPath('/auth/oauth-login')` and `isPublicPath('/auth/oauth-approve')` are both `false`. Run it: the first
   half is red.
2. `sessionHandle.ts:34`: delete the `'auth/oauth-login',` entry. Add nothing.
3. Delete the six files listed. Remove the now-empty `routes/auth/oauth-login/` directory.
4. `passwordSignIn.ts:52`: the comment becomes "The sign-in page labels the field Email." Nothing else in the
   file changes (its doc comment at `:15-18` names no page).
5. `authorized-apps/+page.svelte:200`: the list item becomes
   `<li>Sign in if asked, then choose Allow; the app will then appear in your authorized list.</li>`.
6. Grep again; the only survivors allowed are docs handled by Steps 16–17 and `docs/runbooks/hotfix-log.md:121-126`
   (history, not edited).

**Verification**:
```bash
grep -rn "oauth-login\|oauthCallback\|resolveAgentCallback" services/xstockstrat-ui --include=*.ts --include=*.svelte \
  --exclude=*.test.ts --exclude-dir=node_modules --exclude-dir=.svelte-kit --exclude-dir=build      # none
# the only remaining mentions are the negative test cases added by Steps 10 and 13:
grep -rln "oauth-login" services/xstockstrat-ui/src --include=*.test.ts   # sessionHandle.test.ts, safeRedirect.test.ts
(cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage \
  && pnpm test:e2e -- e2e/oauth-approve.spec.ts e2e/auth.spec.ts e2e/accounts && pnpm exec playwright test --project=no-js)
```

---

### Step 14 — migration: description of `agent` / `oauth.allowed_redirect_uris`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/migrations/068_agent_redirect_allowlist_description.up.sql` — create
- `services/xstockstrat-config/migrations/068_agent_redirect_allowlist_description.down.sql` — create
- `scripts/config-wiring-stored.json` — modify (CI artifact, second commit — see Step Dependencies)
- `scripts/config-heal/dryrun-fresh.tsv` — modify only if CI's fresh dry-run diff is not empty

**Reviewers**: DBA — migration numbering, up+down pair, run order; `xstockstrat-config` owner — config key naming, environment scoping

**Codebase Evidence**:
- Last migration: `C/migrations/067_trading_reconciliation_unreachable_ticks.{up,down}.sql` → next `068`
  (`ls services/xstockstrat-config/migrations | tail`); no `068` on any fetched `origin/*` ref
- Seed row (applied, never edited — F-01): `C/migrations/041_heal_config_keys_to_reader_catalog.up.sql:44`, with
  the description ``Comma-separated exact redirect URIs; empty = require `https://` at registration only``
- Guarded description-only update, the pattern to follow: `C/migrations/052_alpaca_adaptive_rate_limit_keys.up.sql:21-25`
  (`UPDATE config.config_values SET description = '<new>' WHERE namespace = … AND key = … AND description = '<old>';`)
  and its inverse `C/migrations/052_alpaca_adaptive_rate_limit_keys.down.sql:12-16`
- Stored rows that change: `scripts/config-wiring-stored.json:124-147` (the two `oauth.allowed_redirect_uris`
  entries, `production` and `staging`, `description` at `:130` and `:142`); the file's `inputs_sha256` changes with
  any new migration file (`scripts/config-wiring-stored.py:51-63`)
- Frozen catalog, left as it is (D-9): `scripts/config-heal/catalog.tsv:6`
- Key contract (C-05), unchanged: namespace `agent`, stored key `oauth.allowed_redirect_uris` (namespace-relative),
  `string`, default `""`, reader `O:register`, seed `041`, live through `WatchConfig`. `SetConfig` has no validator
  for it (`C/src/grpc/configServiceImpl.ts:115-199`, recon) and none is added.
- Durable rules kept: `@AC-14 @feature-295` (config), `@AC-2 @feature-318` (migration numbering)

**TDD**: `N/A (SQL migration; no executable logic — S-6)`

**Covers**: —

**Instructions**:
1. Re-derive the number first (Step Dependencies, "Migration number"); `068` is assumed below.
2. `…up.sql`: a two-line header comment (service, feature 407, "description only; stored keys are
   namespace-relative"), then one statement:
   `UPDATE config.config_values SET description = 'Comma-separated exact redirect URIs that may register; empty = registration is refused' WHERE namespace = 'agent' AND key = 'oauth.allowed_redirect_uris' AND description = 'Comma-separated exact redirect URIs; empty = require `https://` at registration only';`
   The `WHERE` description must equal the `041` text byte for byte, backticks included. No `value_data`,
   `default_value`, `environment` or `user_id` appears in the statement: a row an operator has re-described is left
   alone, and no value changes.
3. `…down.sql`: the same statement with the two description texts swapped.
4. Do not edit `041_*` or any other committed migration (F-01). Do not edit `scripts/config-heal/catalog.tsv`.
5. `scripts/config-wiring-stored.json`: follow the CI-artifact procedure in Step Dependencies. Never hand-edit.
6. This migration is applied nowhere before the integration merge (Step 19 runs after it, S-8).
7. Two commits, one step (F-05): before the first commit every check in Verification above the "after the
   stored-set commit" line passes; the step is not done, and its status is not flipped, until the second commit's
   checks pass too.

**Verification**:
```bash
ls services/xstockstrat-config/migrations/068_*.up.sql services/xstockstrat-config/migrations/068_*.down.sql
# read both: one UPDATE each; the down swaps exactly the two texts of the up
OLD='Comma-separated exact redirect URIs; empty = require `https://` at registration only'
grep -cF "$OLD" services/xstockstrat-config/migrations/041_heal_config_keys_to_reader_catalog.up.sql   # >= 1
grep -cF "description = '$OLD'" services/xstockstrat-config/migrations/068_*.up.sql                      # 1
grep -ciE "value_data|default_value|INSERT|DELETE" services/xstockstrat-config/migrations/068_*.sql      # 0 in both
# after the stored-set commit:
grep -c "URIs that may register; empty = registration is refused" scripts/config-wiring-stored.json     # 2
node --test scripts/config-wiring.test.mjs && node scripts/check-config-wiring.mjs --final && node scripts/check-config-wiring.mjs --doc-check
(cd services/xstockstrat-config && pnpm run lint)
```
CI-only: `migration-rerun`, `migration-order-gate`, `config-wiring-stored`.

---

### Step 15 — docs: agent docs

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/docs/oauth.md` — modify
- `services/xstockstrat-agent/CLAUDE.md` — modify
- `services/xstockstrat-agent/docs/context-constitution.md` — modify (row AGENT-6, `:21`)

**Reviewers**: none

**Codebase Evidence**:
- `A/docs/oauth.md:8-11` (the only cross-request linkage is the signed `txn` in URLs), `:17-26` (route table; `:21`
  "https-only", `:22` "delegates login to the UI", `:23` "Derives user from the same-origin `access_token` cookie;
  mints the code"), `:33` ("the four `/oauth/*` routes")
- `A/CLAUDE.md:108-113` (§ OAuth 2.1 edge auth), `:140` (key row: "empty = require `https://` at registration
  only")
- `A/docs/context-constitution.md:21` (AGENT-6, with `~L` anchors into `O`), `:39` (the `_legacy_only` rule, still
  true)
- What to describe: `F/design.md` § Agent and § Docs

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `oauth.md`:
   - Intro (`:8-11`): the agent is still stateless; the cross-request linkage is the signed `txn` in the URL **and**
     one per-request binding cookie in the browser. No in-memory store; `instance_count > 1` stays safe.
   - Route table: `POST /oauth/register` — the redirect URI must be on `agent` / `oauth.allowed_redirect_uris`
     (an empty list refuses registration); `GET /oauth/authorize` — validates, signs the `txn` (600 s, at most 2048
     characters), sets the binding cookie, sends the browser to the UI's `/auth/oauth-approve`;
     `GET /oauth/callback` — a signed `txn` is sent to the approval page; no session is read and no code is issued;
     new row `POST /oauth/approve` — the only place a code is issued: a same-origin form post from the approval
     page with the `txn` and `decision`.
   - A new section "Approval" with the flow diagram of `F/design.md` § Flow, the twelve-row answer table of Step 7,
     the cookie's attributes, and these three statements: a `txn` can be used again within 600 s in the same
     browser while each code is single-use; a person deactivated while their access token is still valid can
     approve until it expires (identity's `ValidateToken` and `IssueAuthCode` do not read the active flag); the
     session rule relies on identity never writing `aud` into a first-party token.
   - `:33`: "the five `/oauth/*` routes".
2. `A/CLAUDE.md`: § OAuth 2.1 edge auth gains one sentence (a code is issued only after the signed-in person allows
   the named application on the UI's `/auth/oauth-approve`; details in `oauth.md`); the key row `:140` description
   becomes `Comma-separated exact redirect URIs that may register; empty = registration is refused` (the migration's
   text, verbatim).
3. `context-constitution.md` AGENT-6: add that the `txn` carries `exp` and `bind`, that `bind` is the SHA-256 of a
   per-request cookie scoped to `<AGENT_PUBLIC_URL path>/oauth/approve`, and that the UI verifies the same HMAC
   with the same `JWT_SECRET` before it renders; refresh the `~L` anchors to the current lines; stamp it
   "⟳ Refreshed <date>" as the row's convention shows.
4. Follow the wording rule at the top of this spec. macOS-compatible commands only, if any.

**Verification**:
```bash
grep -n "oauth/approve" services/xstockstrat-agent/docs/oauth.md services/xstockstrat-agent/CLAUDE.md services/xstockstrat-agent/docs/context-constitution.md
grep -c "the four \`/oauth/\*\` routes\|require \`https://\` at registration" services/xstockstrat-agent/docs/oauth.md services/xstockstrat-agent/CLAUDE.md   # 0 each
(cd services/xstockstrat-agent && uv run pytest -q)   # doc-reading tests still pass
```

---

### Step 16 — docs: runbooks, rollout and the config key table

**Status**: `done`
**Service**: `docs/runbooks`, `docs/patterns`
**Files**:
- `docs/runbooks/mcp-tools.md` — modify
- `docs/runbooks/authelia-sso-cutover.md` — modify (`:150`)
- `docs/patterns/config-governance.md` — modify (`:1281`)

**Reviewers**: none

**Codebase Evidence**:
- `docs/runbooks/mcp-tools.md:46` (route row listing the four `/oauth/*` endpoints), `:79-86` (flow steps 2–4:
  "https-only redirect URIs", "delegates login to the unified UI (`/auth/oauth-login`)", "UI login → callback"),
  `:94` ("the four `/oauth/*` routes"), `:105-106` (the Claude.ai redirect URIs, listed for `oidc` connectors),
  `:111-113` (Claude Code: "the agent's own DCR refuses its `http` redirect (`400 invalid_redirect_uri`,
  "redirect_uris must be https")"), `:2073` (key table: "_(empty — any https:// URI)_")
- `docs/runbooks/authelia-sso-cutover.md:150` — "`local` restores password login and the built-in MCP OAuth server
  at once."
- `docs/patterns/config-governance.md:1281` — the `agent.oauth.allowed_redirect_uris` row
- Agent tests that read the runbook: `A/tests/test_extraction_instructions.py:26`,
  `test_ingest_signal_watchlist.py:252`, `test_list_correlation_parity.py:23`, `test_score_strategy_parity.py:20`,
  `test_template_tools.py:265` — none reads the OAuth sections
- Durable rule extended: `@AC-20 @feature-345` (`docs/sdd/business-rules/platform.feature:2911-2916`) — the client
  IDs and redirect URIs it names stay in the runbook
- Text decided in the debate: O-17, O-21, O-22, O-23 (`F/debate.md`); `F/design.md` § Docs

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `mcp-tools.md`:
   - `:46`: add `POST /oauth/approve` to the route row.
   - Flow steps 2–4 (`:79-86`): **DCR** — the redirect URI must be listed in `agent` /
     `oauth.allowed_redirect_uris`; the agent checks the list only, and identity refuses a URI that is not `https`
     (O-21). **Authorize** — the agent signs a `txn` valid for 600 s, binds it to the browser with a cookie, and
     sends the browser to the UI's `/auth/oauth-approve`. **Approve** — the person signs in if asked (password or
     SSO), sees the application's redirect host and name, and chooses Allow or Deny; the page posts the choice to
     `/oauth/approve`, where the agent reads the person from the session cookie and issues a single-use code only
     for Allow.
   - `:94`: "the five `/oauth/*` routes".
   - `:111-113` (Claude Code): in `local` and `both` the agent refuses a redirect URI that is not on the allow-list
     (`400 invalid_redirect_uri`, "redirect_uri not in allowlist").
   - `:2073`: default cell `_(empty — registration is refused)_`.
   - New subsection "Rollout of the approval step (feature 407)" with these steps, in this order:
     1. Set `agent` / `oauth.allowed_redirect_uris` first, to the exact https redirect URIs in use. The list is
        checked at registration only. The Claude.ai URIs documented for `oidc` connectors are the candidate; confirm
        them on dev (compare with `SELECT DISTINCT unnest(redirect_uris) FROM identity.oauth_clients;`, then register
        a connector and expect 201).
     2. Deploy the agent and the UI together; if that is not possible, the agent first. With mixed versions
        authorization cannot complete until both are updated.
     3. Check: registration answers 201, the page names the application and its host, Allow connects, a tool call
        succeeds; repeat with Deny.
     4. Restart an authorization that was in progress during the deploy from the application.
     5. Rollback: both together; leave the allow-list as it is; the migration can stay.

     Limits: local `docker compose` cannot run this flow; if single sign-on fails during an authorization, start
     again from the application; several abandoned single sign-on starts within ten minutes can exceed the
     request-header limit, which clears by itself when they expire (O-18, O-20).
2. `authelia-sso-cutover.md:150`: after the sentence, add a pointer — new registrations need the allow-list step of
   `docs/runbooks/mcp-tools.md` § Rollout of the approval step.
3. `config-governance.md:1281`: description `Comma-separated exact redirect URIs that may register; empty =
   registration is refused` (verbatim, as in Steps 14 and 15).
4. Follow the wording rule at the top of this spec; shell snippets stay macOS-compatible.

**Verification**:
```bash
grep -n "oauth/approve\|Rollout of the approval step" docs/runbooks/mcp-tools.md
grep -c "oauth-login\|any https:// URI\|redirect_uris must be https\|four \`/oauth/\*\` routes" docs/runbooks/mcp-tools.md   # 0
grep -n "URIs that may register; empty = registration is refused" docs/patterns/config-governance.md
grep -n "auth_callback" docs/runbooks/mcp-tools.md        # @AC-20 (345): both redirect URIs still listed
node scripts/check-config-wiring.mjs --doc-check
(cd services/xstockstrat-agent && uv run pytest -q)       # the runbook-reading tests still pass
```

---

### Step 17 — docs: UI docs

**Status**: `done`
**Service**: `xstockstrat-ui`
**Files**:
- `services/xstockstrat-ui/CLAUDE.md` — modify
- `docs/patterns/frontend-auth.md` — modify
- `docs/patterns/nextjs-frontends.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `U/CLAUDE.md:134` (`hooks.server.ts` row: "theme and `no-store` on every page"), `:142` (`routes/auth/login/**`
  row), `:189` (`AGENT_PUBLIC_URL` … "the /auth/oauth-login callback check; unset ⇒ every OAuth agent login is
  rejected")
- `docs/patterns/frontend-auth.md:15` (`hooks.server.ts` row), `:28` (`oauthCallback.ts` row), `:91`
  (`PUBLIC_PREFIXES` list naming `auth/oauth-login`)
- `docs/patterns/nextjs-frontends.md:41` (`PUBLIC_PREFIXES` list naming `auth/oauth-login`)

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `U/CLAUDE.md`: `:134` adds "and `Content-Security-Policy: frame-ancestors 'none'` on HTML under `/auth/`"; add a
   row for `src/routes/auth/oauth-approve/**` (session-gated; shows the redirect host and the application's name
   from a `txn` it verifies with `JWT_SECRET`; two plain forms post to the agent; 404 in `oidc`) and for
   `src/lib/server/oauthApproval.ts`; `:189` becomes "/accounts connector URL + the approval page's form target;
   unset ⇒ the approval page shows an alert and no form".
2. `frontend-auth.md`: `:15` as above; replace the `oauthCallback.ts` row (`:28`) with an `oauthApproval.ts` /
   `routes/auth/oauth-approve` row; remove `auth/oauth-login` from the list at `:91`; add one sentence that
   `safeRedirect` also accepts the exact prefix `/auth/oauth-approve?`, so both password and SSO sign-in return to
   the approval page.
3. `nextjs-frontends.md:41`: remove `auth/oauth-login` from the list.
4. Follow the wording rule at the top of this spec.

**Verification**:
```bash
grep -c "oauth-login\|oauthCallback" services/xstockstrat-ui/CLAUDE.md docs/patterns/frontend-auth.md docs/patterns/nextjs-frontends.md   # 0 each
grep -n "oauth-approve\|frame-ancestors" services/xstockstrat-ui/CLAUDE.md docs/patterns/frontend-auth.md
```

---

### Step 18 — docs: the two signed-off changes to durable agent rules (C-16)

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/acceptance/authelia-sso.feature` — modify (`@AC-32` `:85-90`, `@AC-42` `:92-97`)

**Reviewers**: none

**Codebase Evidence**:
- `A/acceptance/authelia-sso.feature:85-90` (`@AC-32 @FR-2 @FR-14 @feature-345` "Both mode keeps the built-in OAuth
  server for MCP") and `:92-97` (`@AC-42 @FR-14 @feature-345` "Local-mode MCP keeps the built-in OAuth server")
- Sign-off: `F/context.md`, "Owner decisions at the round-1 gate (2026-12-26)" — each scenario gains the
  precondition that `oauth.allowed_redirect_uris` holds the client's redirect URI and the step that the person
  allows the application; the token outcome stays
- `F/design.md` § Business Rules Touched (C-16): CHANGE `@AC-32`, CHANGE `@AC-42`; every other listed rule is
  EXTEND or PRESERVE and is **not** edited here (its new behaviour arrives by promotion of this feature's
  scenarios at integration)
- Proof of the changed rules: Step 8, "Whole flow in `local` and in `both`"

**TDD**: `N/A (docs)`

**Covers**: —

**Instructions**:
1. `@AC-32`: add after the `Given` line
   `And agent/oauth.allowed_redirect_uris holds the redirect URI Claude registers with`; change the `When` line to
   `When Claude registers at "/agent/oauth/register", starts "/agent/oauth/authorize", the signed-in person allows the application on "/auth/oauth-approve" and Claude exchanges the code at "/agent/oauth/token"`.
   Leave both `Then`/`And` outcome lines and the tags as they are.
2. `@AC-42`: the same two edits (its `Given` names the DigitalOcean dev app; keep it). Leave its outcome lines and
   tags as they are.
3. Above each of the two scenarios add the comment line
   `# Changed by feature 407 (C-16, operator sign-off 2026-12-26): registration needs an allow-list entry and the person allows the application.`
   (the convention of `A/acceptance/fix-agent-getconfig-deadline.feature:17`).
4. Edit no other scenario in this file or in any other suite. Do not renumber or retag.

**Verification**:
```bash
git diff --stat -- services/xstockstrat-agent/acceptance/   # one file
git diff -- services/xstockstrat-agent/acceptance/authelia-sso.feature | grep -c "^[-+] .*Then\|^[-+] .*@AC"   # 0: no outcome or tag line changed
grep -c "allows the application" services/xstockstrat-agent/acceptance/authelia-sso.feature                    # 4 (two comments, two steps)
```

---

### Step 19 — test: verification in a real browser through the ingress

**Status**: `skipped`
**Service**: `xstockstrat-agent`, `xstockstrat-ui`
**Files**: none (evidence in `context.md`)

**Reviewers**: `xstockstrat-agent` owner — OAuth 2.1 edge-auth correctness; `xstockstrat-ui` owner — no secret values rendered in UI

**Codebase Evidence**:
- Why no automated test covers it: in e2e the UI and the agent are different origins (`localhost:3000` and the
  dead port `127.0.0.1:9099`, `U/playwright.config.ts:178`), and local compose gives the UI a container
  hostname as the form target (`docker-compose.yml:517`); the agent shares the UI's origin only behind the ingress
  (`.do/app.yaml:13-23`, `deploy/homelab/compose.yml:304-305,347-349`). `F/design.md` § Open Risks, first item.
- The homelab `staging` environment is rolled out by the trunk deploy on a push to `main-dev`
  (`.github/workflows/deploy-homelab.yml`)
- Mode commands: `docs/runbooks/authelia-sso-cutover.md` (`set-auth-mode`)
- Rollout order this step follows: Step 16's subsection

**TDD**: `N/A (evidence run; no code)`

**Covers**: `AC-1, AC-2, AC-3`

**Instructions**:
This step needs a person with a browser and operator access; `/sdd-execute` stops here and asks the owner (S-8).
On the homelab `staging` deployment, after the integration PR has merged into `main-dev` and rolled out:
1. Set the allow-list as in rollout step 1 and record the value used (it settles the open risk "allow-list value
   for Claude.ai").
2. Mode `local`, signed out: add the connector in Claude.ai, sign in with the password when asked, see the page
   name the application and its redirect host, choose Allow, and call one tool (for example `list_strategies`).
3. Start a second connection and choose Deny: the application reports that access was denied and
   `/accounts/authorized-apps` lists no new grant for it.
4. On a deployment in mode `both`: repeat item 2 signing in with SSO.
5. In the browser's developer tools, after `/agent/oauth/authorize`: one cookie named `oauth_txn_…` with Path
   `/agent/oauth/approve`, `Secure`, `HttpOnly`, `SameSite=Strict`; after Allow it is gone.
6. Response headers of the approval page include `content-security-policy: frame-ancestors 'none'`.
7. Record in `context.md`: the deployment, the commit, the date, and pass or fail per item. Do not record tokens,
   codes, cookie values or a `txn`.

**Verification**:
```bash
APP=<the deployment's APP_URL>
curl -sI "$APP/auth/login" | grep -i "content-security-policy: frame-ancestors 'none'"          # 1 line
curl -s -o /dev/null -w '%{http_code}\n' -X POST "$APP/agent/oauth/approve"                     # 400 (no txn), not 404
curl -s -X POST "$APP/agent/oauth/register" -H 'content-type: application/json' \
  -d '{"redirect_uris":["https://not-listed.example/cb"]}' | grep -c invalid_redirect_uri        # 1
grep -c "Step 19 evidence" docs/roadmap/features/407-fix-oauth-client-approval/context.md        # 1
```
Items 2–6 pass and are recorded in `context.md` under the heading "Step 19 evidence". A failed item blocks
promotion to `main` and is handled as a deviation (`/sdd-execute` deviation protocol), not by editing this step.

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### D-1 — Step 8: how the `both` mode is set in the whole-flow test
- **Spec said**: install `both` "as at `conftest.py:445-450`" (the `install` closure of the `oidc_mode` fixture).
- **Done instead**: the test sets `auth.mode` on the conftest snapshot in place
  (`get_watcher("identity")._snapshot.values["auth.mode"].string_val = mode`), the mechanism
  `tests/test_oauth.py` already uses for the registration policy.
- **Why**: the closure is local to that fixture; reusing it would need a new shared helper for one consumer.
- **Disposition**: equivalent mechanism, same assertion; no behaviour difference.

### D-2 — Step 7: binding comparison on bytes
- **Spec said**: compare the cookie's SHA-256 hex with `bind` using `hmac.compare_digest`.
- **Done instead**: both sides are encoded to bytes first, so a signed `bind` that is not ASCII text is answered as
  row 4 (`browser_mismatch`) instead of raising (the spec's S-10 intent: the handler stays total).
- **Disposition**: within the step's scope; no new behaviour for values the agent signs.

### D-3 — Steps 11+12: Playwright commands and one test input
- **Spec said**: `pnpm test:e2e -- e2e/oauth-approve.spec.ts`; "a tampered `txn`" for the invalid case.
- **Done instead**: `pnpm exec playwright test e2e/oauth-approve.spec.ts --project=chromium --trace off` (the same
  runner without pnpm's forwarded `--`); the Playwright invalid case signs the request with another key, and the
  vitest load test covers both a changed signature and another key.
- **Disposition**: equivalent verification; no behaviour difference. Run on Node v22.24.0 (the pin is 24); CI runs 24.

### D-4 — Step 14: the stored-set commit comes after the docs steps
- **Spec said**: push the step's commit, let CI's `config-wiring-stored` job regenerate the file, add it as a second
  commit of the same step.
- **Done instead**: the migration commit is on the feature branch now; CI runs on pull requests only, and
  sequential mode opens one integration PR at the end, so the artifact (and the second commit) follows that PR's
  first CI run. Step 14 stays `pending` until then; Steps 15–18 run in between (they depend on the behaviour, not
  on the stored file).
- **Disposition**: ordering only; `STALE-STORED` is the one expected red until the second commit (the spec's own
  "only allowed red").

### D-5 — Step 19: waived by the owner
- **Spec said**: run the real-browser verification on homelab `staging` after the integration merge.
- **Done instead**: skipped. Homelab `staging` runs `identity` / `auth.mode` = `oidc` (read back 2026-12-26), where
  the built-in OAuth routes answer 404, so the step cannot run there without a mode change. The owner chose to
  accept the automated coverage and waive the step (2026-12-26).
- **Not verified as a result**: the binding cookie (`SameSite=Strict`, Path under the `/agent` ingress) on a real
  form post after a sign-in round trip, and the Claude.ai redirect URIs for registration in `local` / `both`.
  Both stay open risks for the first deployment that runs `local` or `both`.
- **Disposition**: owner sign-off; no code change.
