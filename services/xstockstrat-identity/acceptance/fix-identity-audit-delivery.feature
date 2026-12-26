# Promoted from docs/roadmap/features/402-fix-identity-audit-delivery/acceptance.feature (C-16).
Feature: fix-identity-audit-delivery (identity)
  Every admin user change and SSO link leaves an event in the ledger, and a ledger in trouble never holds an admin up for long.

  @AC-1 @FR-1 @FR-2 @regression @feature-402
  Scenario: An admin user change is in the ledger before the admin gets the reply
    When SetUserActive is called by admin "a-1" for user "u-1" with active false, x-access-scope "4" and x-trace-id "t-9"
    Then the ledger receives AppendEvent with event_type "identity.user.deactivated", source_service "xstockstrat-identity", stream_key "user:u-1" and correlation_id "t-9"
    And the outbound call carries x-user-id "a-1", x-access-scope "4" and x-trace-id "t-9"
    And the payload is {"acting_admin_user_id":"a-1","target_user_id":"u-1","active":false}

  @AC-2 @FR-2 @regression @feature-402
  Scenario: No audit payload carries an e-mail address, a password or a metadata value
    Given user "u-1" has email "ada@example.com"
    When an admin calls CreateUser, UpdatePassword, SetUserRoles, SetUserActive and AdminUpdateUserMetadata for that user
    Then the 5 events carry target_user_id "u-1" and none contains "ada@example.com"
    And the metadata event names the changed fields only

  @AC-3 @FR-3 @regression @feature-402
  Scenario: A ledger that never answers holds an admin's reply for 3 seconds at most
    Given the ledger accepts AppendEvent and never answers
    When an admin calls CreateUser
    Then the call succeeds after 3 seconds and the user exists
    And one ERROR "ledger did not answer the audit append in time (best-effort)" names eventType "identity.user.created" and timeout "3s"
    And identity.audit.failures{event_type="identity.user.created"} increases by 1

  @AC-4 @FR-3 @feature-402
  Scenario: A ledger that is down or refuses the event is logged as a failed append
    Given the ledger answers AppendEvent with UNAVAILABLE "down"
    When an admin calls CreateUser
    Then the call succeeds and one ERROR "ledger audit append failed (best-effort)" has error "14 UNAVAILABLE: down"

  @AC-5 @FR-1 @regression @feature-402
  Scenario: A user who links an SSO account does not wait for the ledger
    Given the ledger accepts AppendEvent and never answers
    When LinkExternalIdentity succeeds for user "u-1" and issuer "https://auth.example"
    Then the reply arrives before the ledger answers
    And the event "identity.external.linked" carries {"user_id":"u-1","issuer":"https://auth.example","outcome":"linked"}

  @AC-6 @FR-4 @regression @feature-402
  Scenario: Two changes with the same trace id are both recorded
    Given an admin sends x-trace-id "t-9" on every request
    When SetUserRoles is called twice for user "u-1", first with TRADER and then with ADMIN
    Then the ledger receives 2 "identity.user.roles_updated" events, both with correlation_id "t-9" and no idempotency_key
