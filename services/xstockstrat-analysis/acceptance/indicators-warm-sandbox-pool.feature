# Promoted from docs/roadmap/features/386-indicators-warm-sandbox-pool/acceptance.feature
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-386` tag.
# Durable business rules xstockstrat-analysis already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.
#
# Backed by: @AC-10 tests/test_bounded_txn_real_pg.py (real_pg).

Feature: xstockstrat-analysis — bounded_txn on a peer-closed connection
  A connection the backend closes mid-transaction fails with the original error and one accurate
  WARN, never a retried ROLLBACK or terminate on the dead socket.

  @AC-10 @FR-9 @feature-386
  Scenario: A peer-closed connection inside bounded_txn yields one accurate WARN and the original error
    Given a real PostgreSQL pool and a bounded_txn whose statement is running on backend pid P
    When the test terminates backend P with pg_terminate_backend from a second connection
    Then the caller of bounded_txn receives the same ConnectionDoesNotExistError the statement raised
    And no "bounded_txn: rollback failed" and no "bounded_txn: terminate failed" WARN is logged
    And exactly one WARN naming "ConnectionDoesNotExistError" is logged by app.repositories.read_budget
    And the pool's next acquire returns a working connection
