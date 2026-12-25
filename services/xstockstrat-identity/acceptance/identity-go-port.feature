# Promoted from docs/roadmap/features/394-identity-go-port/acceptance.feature (C-16). Scenarios verbatim.
# Not promoted here: @AC-5, @AC-10, @AC-15, @AC-23 (already guaranteed by features 319, 265, 242/345 and 294); @AC-3, @AC-21, @AC-22
# (one-time checks against the Node service and its removal); @AC-11 (pins the empty audience, an open defect); @AC-20 is in platform.feature.
# In @AC-6 the Node and Python verification of a Go hash was a one-time run; the committed tests pin the hash format and stored Node hashes.
Feature: identity-go-port (identity)

  @AC-1 @FR-1 @FR-2 @feature-394
  Scenario: A password login returns a session whose access token has the Node claim layout
    Given an active user "ada@example.com" with roles {"trader"} and password "correct horse"
    And identity/jwt.access_ttl_seconds is 900
    When AuthenticateUser is called with that email and password at Unix time 1798000000
    Then the response claims carry issued_at 1798000000 and expires_at 1798000900
    And the access token header decodes to {"alg":"HS256","typ":"JWT"}
    And the payload keys are, in order, user_id, email, roles, issued_at, expires_at, iat, exp
    And the payload has no "aud" key
    And identity.refresh_tokens holds the SHA-256 hex of the returned refresh token with client_id NULL

  @AC-2 @FR-1 @feature-394
  Scenario: Login refusals keep their codes and messages
    When AuthenticateUser is called with email "" and password "x"
    Then the call fails with INVALID_ARGUMENT "email and password required"
    When AuthenticateUser is called with email "nobody@example.com" that matches no user
    Then the call fails with UNAUTHENTICATED "invalid credentials"
    When AuthenticateUser is called for inactive user "off@example.com" with its correct password
    Then the call fails with UNAUTHENTICATED "invalid credentials"
    When AuthenticateUser is called for active user "ada@example.com" with password "wrong"
    Then the call fails with UNAUTHENTICATED "invalid credentials"
    When identity/auth.mode is "oidc" and AuthenticateUser is called with valid credentials
    Then the call fails with PERMISSION_DENIED "password login disabled"

  @AC-4 @FR-2 @feature-394
  Scenario: Token verification has no leeway and pins HS256
    Given a correctly signed token with exp 1798000900
    When ValidateToken is called at Unix time 1798000900
    Then the call fails with UNAUTHENTICATED "invalid or expired token"
    When ValidateToken is called with a token whose header alg is "none" or "HS512"
    Then the call fails with UNAUTHENTICATED "invalid or expired token"
    When ValidateToken is called with token ""
    Then the call fails with INVALID_ARGUMENT "token required"

  @AC-6 @FR-3 @feature-394
  Scenario: Password hashes interoperate with Node and Python bcrypt
    When CreateUser is called with password "pässword" by an admin
    Then the stored password_hash starts with "$2b$10$" and is 60 characters long
    And Node bcrypt 5.1.1 and Python bcrypt both verify "pässword" against it
    Given a user whose hash was written by Node bcrypt for a 80-byte password
    When AuthenticateUser is called with the first 72 bytes of that password
    Then the login succeeds

  @AC-7 @FR-3 @feature-394
  Scenario: Production refuses the committed seed-admin credential
    Given APPLICATION_ENV is "production" and admin@localhost still carries the seed hash from migration 002
    When AuthenticateUser is called with email "admin@localhost" and password "admin"
    Then the call fails with UNAUTHENTICATED "invalid credentials"
    And a WARN line "Refused default seed-admin login in production; rotate its password via scripts/manage-users.py reset-password" is logged

  @AC-8 @FR-4 @FR-5 @feature-394
  Scenario: A refresh token is single-use under concurrency
    Given a valid first-party refresh token R
    When 8 RefreshToken calls present R concurrently
    Then exactly 1 call succeeds with a new UUIDv4 refresh token
    And 7 calls fail with UNAUTHENTICATED "invalid or expired refresh token"
    And identity.refresh_tokens holds exactly 1 unrevoked row for that user

  @AC-9 @FR-1 @FR-4 @feature-394
  Scenario: The OAuth code flow keeps its formats and audience binding
    When RegisterOAuthClient is called with redirect_uris ["https://app.example/cb"] and client_name "App"
    Then client_id matches ^oauthc_[0-9a-f]{32}$
    When RegisterOAuthClient is called with redirect_uris ["http://app.example/cb"]
    Then the call fails with INVALID_ARGUMENT "redirect_uris must use https"
    When IssueAuthCode is called for that client with user_id of "ada@example.com", redirect_uri "https://app.example/cb", code_challenge "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" and resource "https://mcp.example"
    Then code matches ^[0-9a-f]{64}$ and identity.oauth_auth_codes stores its SHA-256 hex
    When ExchangeAuthCode is called with that code, the same client_id, redirect_uri "https://app.example/cb" and code_verifier "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
    Then token_type is "Bearer", expires_in is 900 and the access token payload has aud "https://mcp.example"

  @AC-12 @FR-6 @feature-394
  Scenario: The admin gate runs before validation and reads the scope like parseInt
    When GetUser is called with user_id "" and x-access-scope "3"
    Then the call fails with PERMISSION_DENIED "admin scope required"
    When GetUser is called with user_id "" and x-access-scope "4"
    Then the call fails with INVALID_ARGUMENT "user_id required"
    When ListUsers is called with x-access-scope "7abc"
    Then the call succeeds
    When ListUsers is called with x-access-scope "abc" or without the header
    Then the call fails with PERMISSION_DENIED "admin scope required"

  @AC-13 @FR-1 @FR-5 @feature-394
  Scenario: User management keeps role mapping and the last-admin guard
    When CreateUser is called by an admin with email "new@example.com", a password and roles [ROLE_UNSPECIFIED]
    Then the user is stored with roles {"trader"}
    When CreateUser is called again with email "new@example.com"
    Then the call fails with ALREADY_EXISTS "user already exists"
    Given exactly one active admin A
    When SetUserRoles is called for A with roles [ROLE_TRADER]
    Then the call fails with FAILED_PRECONDITION "cannot remove last admin"
    When SetUserActive is called for A with active false
    Then the call fails with FAILED_PRECONDITION "cannot remove last admin"
    Given a user whose stored roles are {"admin","auditor"}
    When GetUser is called for that user
    Then roles are [ROLE_ADMIN, ROLE_UNSPECIFIED]

  @AC-14 @FR-1 @feature-394
  Scenario: Profile metadata keeps presence semantics and the 8 KiB limit
    Given user "u-1" has phone "555" and display_name "Ada"
    When UpdateUserMetadata is called with x-user-id "u-1" and only display_name "" set
    Then the stored display_name is "" and phone is still "555"
    When UpdateUserMetadata is called with no field set
    Then the call fails with INVALID_ARGUMENT "at least one field required"
    When UpdateUserMetadata is called with a metadata object of 9000 bytes
    Then the call fails with INVALID_ARGUMENT "metadata exceeds 8KB limit"
    When GetUserMetadata is called without x-user-id
    Then the call fails with INVALID_ARGUMENT "x-user-id header required"

  @AC-16 @FR-1 @feature-394
  Scenario: External-identity refusals keep code 9 and their fixed strings
    Given identity/auth.mode is "local"
    When ResolveExternalIdentity is called by peer "xstockstrat-ui" with issuer "https://sso.example" and subject "s-1"
    Then the call fails with FAILED_PRECONDITION "sso disabled"
    When LinkExternalIdentity is called by peer "xstockstrat-ui" with a correct password
    Then the call fails with FAILED_PRECONDITION "link disabled"
    Given identity/auth.mode is "both" and ("https://sso.example","s-1") is linked to user "u-2"
    When LinkExternalIdentity is called for user "u-1" with the same issuer and subject and a correct password
    Then the call fails with FAILED_PRECONDITION "account already linked"
    When LinkExternalIdentity is called for user "u-2" with issuer "https://sso.example" and subject "s-9"
    Then the call fails with FAILED_PRECONDITION "already linked to this issuer"
    When LinkExternalIdentity is called for user "u-1" with a wrong password
    Then the call fails with FAILED_PRECONDITION "invalid credentials"
    When ResolveExternalIdentity is called for an issuer and subject with no link
    Then the call fails with FAILED_PRECONDITION "not linked"

  @AC-17 @FR-7 @feature-394
  Scenario: Admin mutations are audited to the ledger before the reply, best-effort
    Given user "u-1" has email "ada@example.com"
    When SetUserActive is called by admin "a-1" for user "u-1" with active false, x-access-scope "4" and x-trace-id "t-9"
    Then the ledger receives AppendEvent with event_type "identity.user.deactivated", source_service "xstockstrat-identity", stream_key "user:u-1", correlation_id "t-9" and idempotency_key "identity.user.deactivated:u-1:t-9"
    And the outbound call carries x-user-id "a-1", x-access-scope "4" and x-trace-id "t-9"
    And the payload is {"acting_admin_user_id":"a-1","target_user_id":"u-1","target_email":"ada@example.com","active":false}
    Given the ledger is unreachable
    When SetUserActive is called again with active true
    Then the call succeeds, the user is active, and identity.audit.failures{event_type="identity.user.activated"} increases by 1

  @AC-18 @FR-7 @feature-394
  Scenario: Token lifetimes and the login mode follow live config
    Given identity/jwt.access_ttl_seconds changes from 900 to 60 while the service runs
    When AuthenticateUser succeeds after the change
    Then expires_at minus issued_at is 60 seconds
    Given identity/auth.mode is set to "sso-only"
    When AuthenticateUser is called with valid credentials
    Then the login succeeds as in mode "local"
    And a WARN line "auth_mode_invalid" with value "sso-only" is logged exactly once

  @AC-19 @FR-8 @FR-9 @feature-394
  Scenario: The service boots fail-closed and reports health through the binary
    Given MTLS_CERT is unset
    When the service starts
    Then it exits non-zero before listening on port 50058
    Given DATABASE_URL has sslmode=require and DATABASE_CA_CERT is unset
    When the service starts
    Then it exits non-zero before opening a database connection
    Given a correctly configured service
    When "/app/service healthcheck" runs inside the container
    Then it exits 0 only after the config snapshot and the "SELECT 1" probe have succeeded
    And a client that pings every 30 seconds without an open stream is not sent GOAWAY
