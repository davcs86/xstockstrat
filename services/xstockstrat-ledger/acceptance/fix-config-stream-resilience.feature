# Promoted from docs/roadmap/features/258-fix-config-stream-resilience/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-258` tag.
# Durable business rules xstockstrat-ledger guarantees for idempotent AppendEvent DB failures.

Feature: xstockstrat-ledger - idempotent AppendEvent surfaces DB failures
  What xstockstrat-ledger guarantees: a pool or in-transaction failure on the idempotent append path returns a gRPC error status and releases its connection.

  # Changed by @feature-393: runtime-neutral wording; behavior unchanged (session-approved).
  @AC-5 @FR-3 @regression @feature-258
  Scenario: Idempotent AppendEvent returns an error status when no pool connection can be acquired
    Given the ledger query pool cannot supply a connection
    When AppendEvent is called with stream_key "account:a-1" and idempotency_key "k-1"
    Then the call fails with a gRPC error status

  # Changed by @feature-393: runtime-neutral wording; behavior unchanged (session-approved).
  @AC-10 @FR-3 @regression @feature-258
  Scenario: Idempotent AppendEvent returns an error status and releases its client when a query in the transaction fails
    Given the ledger acquires a connection and the INSERT inside the idempotent transaction fails with "connection terminated"
    When AppendEvent is called with stream_key "account:a-1" and idempotency_key "k-2"
    Then the call fails with a gRPC error status
    And the acquired connection is released
