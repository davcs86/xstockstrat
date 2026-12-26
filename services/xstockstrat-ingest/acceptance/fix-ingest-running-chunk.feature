# Promoted from docs/roadmap/features/401-fix-ingest-running-chunk/acceptance.feature (C-16).
Feature: fix-ingest-running-chunk (ingest)
  A backfill interrupted by a restart fetches everything it had not finished.

  @AC-1 @FR-1 @regression @feature-401
  Scenario: The chunk that was being fetched at the restart is fetched again
    Given a job left RUNNING with 1 COMPLETED, 1 RUNNING and 1 PENDING chunk by a previous process
    When the service starts
    Then the RUNNING and the PENDING chunk are fetched from marketdata and the COMPLETED one is not
    And the job ends COMPLETED with all 3 chunks COMPLETED

  @AC-2 @FR-1 @regression @feature-401
  Scenario: A job whose only unfinished chunk was being fetched is resumed
    Given a job left RUNNING with 1 RUNNING chunk and no other
    When the service starts
    Then that chunk is fetched from marketdata and the job ends COMPLETED
