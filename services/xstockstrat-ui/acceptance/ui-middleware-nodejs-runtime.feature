# Durable per-service business rules for xstockstrat-ui, promoted from feature 128's
# acceptance.feature at launch (Constitution C-16). Source-feature provenance is carried on every
# scenario's `@feature-128` tag. These are the guarantees a future feature must not silently break.

Feature: ui-middleware-nodejs-runtime
  As a platform engineer, xstockstrat-ui's middleware runs in the Node.js runtime and refreshes
  near-expiry access tokens by calling xstockstrat-identity's refreshSession() in-process, instead
  of self-fetching /api/auth/refresh — with no change to what a browser observes.

  @AC-1 @FR-1 @feature-128
  Scenario: The middleware runs on the Node.js runtime
    Given src/hooks.server.ts exports its handle
    When the exported handle is inspected
    Then it runs sessionHandle from src/lib/server/sessionHandle.ts, on the Node.js server that "@sveltejs/adapter-node" builds
    And sessionHandle still declares the paths it leaves alone (isPublicPath)

  @AC-2 @FR-2 @feature-128
  Scenario: A near-expiry access token is refreshed in-process, not via a self-fetch
    Given an authenticated request whose access token is within ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS of expiry
    And the request carries a valid "refresh_token" cookie
    When sessionHandle runs
    Then it calls refreshSession() from src/lib/server/identity.ts with the value of the "refresh_token" cookie
    And it makes no outbound fetch() to /api/auth/refresh
    And the browser receives one updated "Set-Cookie" for the refreshed session on that same response
    And no "/api/auth/refresh" network request is observed during the near-expiry refresh

  @AC-3 @FR-3 @feature-128
  Scenario: Refreshed cookies keep the same attributes as before the change
    Given a request whose near-expiry access token is refreshed in-process by the middleware
    When the session handle resolves the response
    Then the response sets the new "access_token" and "refresh_token" cookies via setSessionCookies
    And each cookie keeps the same httpOnly, secure, sameSite, path, and max-age attributes it had under the pre-change /api/auth/refresh flow

  @AC-4 @FR-4 @feature-128
  Scenario: An expired or invalid session still redirects to login with cookies cleared
    Given an authenticated request whose refresh_token is expired or invalid
    When sessionHandle runs and refreshSession() rejects
    Then the middleware clears the session cookies via clearSessionCookies
    And the response redirects to "/auth/login"

  @AC-5 @FR-5 @feature-128
  Scenario: PR #925's loopback workaround is removed
    Given the feature is implemented
    When src/lib/server/auth.ts and src/lib/server/sessionHandle.ts are inspected
    Then buildInternalRefreshUrl no longer exists in src/lib/server/auth.ts
    And no fetch() to /api/auth/refresh remains in src/lib/server/sessionHandle.ts
    And the session handle's public paths (PUBLIC_PREFIXES) still include "api/auth/refresh" (the route retains a live caller in src/lib/authRedirect.ts)

  @AC-6 @FR-1 @FR-7 @feature-128
  Scenario: Node.js-runtime middleware imports connect-node-backed code and the adapter-node build succeeds
    Given src/lib/server/sessionHandle.ts imports src/lib/server/identity.ts, which transitively imports "@connectrpc/connect-node"
    When the app is built with "@sveltejs/adapter-node" and packaged in the Docker image
    Then the build completes with no bundling error for the Node-only gRPC transport
    And the resulting container serves auth-guarded routes and performs an in-process token refresh

  @AC-7 @FR-6 @feature-128
  Scenario: Edge-only docs are corrected to describe the Node.js-runtime middleware
    Given the feature is implemented
    When docs/patterns/frontend-auth.md and services/xstockstrat-ui/CLAUDE.md are inspected
    Then neither states the rule "Only lib/auth.ts may be imported from middleware.ts" as a current constraint
    And both describe sessionHandle.ts running in the Node.js runtime and calling refreshSession() directly
