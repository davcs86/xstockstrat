Feature: ledger-go-port
  As the platform operator, I want xstockstrat-ledger reimplemented in Go with behavior identical
  to the Node.js implementation, so that its memory footprint drops without any caller noticing.

  @AC-1 @FR-1 @FR-2
  Scenario: A retried idempotent append returns the stored event
    Given AppendEvent was called with idempotency_key "fill:ord-1:1" and returned event_id E and sequence 41
    When AppendEvent is called again with idempotency_key "fill:ord-1:1" and a different payload
    Then the response carries event_id E and sequence 41
    And ledger.events holds exactly 1 row for that key

  @AC-2 @FR-2
  Scenario: Owner precedence and timestamp defaults on append
    Given an AppendEvent request with user_id "" , no occurred_at, and metadata x-user-id "u-7"
    When the event is appended
    Then the stored row has user_id "u-7"
    And occurred_at equals recorded_at
    And both timestamps have zero microseconds below the millisecond

  @AC-3 @FR-1
  Scenario: QueryEvents pagination keeps the sequence keyset token
    Given 3 events with sequences 10, 11 and 12 on stream_key "order:a"
    When QueryEvents is called with stream_key "order:a" and page_size 2
    Then 2 events are returned in sequence order 10, 11
    And next_page_token is "11" and total_count is 2
    When QueryEvents is called with page_token "abc"
    Then the call fails with INVALID_ARGUMENT "invalid page_token"

  @AC-4 @FR-1
  Scenario: GetEvent not-found and malformed id keep their codes
    When GetEvent is called with event_id "00000000-0000-4000-8000-000000000000" that does not exist
    Then the call fails with NOT_FOUND "Event 00000000-0000-4000-8000-000000000000 not found"
    When GetEvent is called with event_id "not-a-uuid"
    Then the call fails with INTERNAL

  @AC-5 @FR-3
  Scenario: StreamEvents replays inclusively then tails live without duplicates
    Given events with sequences 1 to 5 exist
    When StreamEvents is opened with from_sequence 3
    And an event with sequence 6 is appended while the stream is open
    Then the stream delivers sequences 3, 4, 5, 6 exactly once each, in that order

  @AC-6 @FR-3 @FR-4
  Scenario: A trimmed notification is resolved to the full event
    Given a StreamEvents subscriber on stream_key "order:big"
    When an event whose row_to_json exceeds 7000 characters is appended to "order:big"
    Then the subscriber receives that event with its full payload

  @AC-7 @FR-3 @FR-4
  Scenario: An unresolvable trimmed notification ends only the matching streams
    Given subscribers S1 on stream_key "order:big" and S2 on stream_key "order:other"
    When a trimmed notification for "order:big" names an event_id that no longer resolves
    Then S1 ends with INTERNAL and a message containing "not found while resolving trimmed notification"
    And S2 stays open

  @AC-8 @FR-3
  Scenario: A listener reconnect ends open streams with OK
    Given an open StreamEvents subscriber
    When the LISTEN connection drops and is re-established
    Then the stream ends with status OK

  @AC-9 @FR-4
  Scenario: A stalled subscriber does not delay another subscriber
    Given subscriber S1 that has stopped reading and subscriber S2 that is reading
    When 100 events are appended
    Then S2 receives all 100 events within 5 seconds

  @AC-10 @FR-5
  Scenario: ExportEvents gate, window and caller scope
    Given ledger.export.enabled is false
    When ExportEvents is called
    Then the call fails with FAILED_PRECONDITION "ledger export is disabled"
    Given ledger.export.enabled is true and ledger.export.max_window_days is 365
    When ExportEvents is called with no start
    Then the call fails with INVALID_ARGUMENT "window exceeds ledger.export.max_window_days"
    When ExportEvents is called by x-user-id "u-7" for a 1-day window holding 2 events of "u-7" and 1 of "u-8"
    Then exactly the 2 events of "u-7" are returned

  @AC-11 @FR-6
  Scenario: The service refuses to boot without TLS material
    Given DATABASE_URL has no sslmode=disable and DATABASE_CA_CERT is empty
    When the service starts
    Then it exits non-zero before opening a database connection
    Given MTLS_CERT is empty
    When the service starts
    Then it exits non-zero before binding port 50057

  @AC-12 @FR-7
  Scenario: Exec healthcheck and keepalive pings
    Given the service is serving
    When "/app/service healthcheck" runs inside the container
    Then it exits 0
    When a client pings every 30 seconds with no open stream for 3 minutes
    Then the connection is not closed with GOAWAY too_many_pings

  @AC-13 @FR-8 @FR-9
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then check-watcher-copies, config-wiring, otel produced-signals, homelab-render and the UI unit tests pass
    And deploy/homelab/compose.yml sets the ledger mem_limit and GOMEMLIMIT to the pair FR-9 names as selected
    And render-assert.jq fails when either value is changed

  @AC-14 @FR-1 @FR-10
  Scenario: Old and new implementations agree on a recorded request set
    Given the Node service and the Go service run against copies of the same migrated database
    When the same recorded sequence of AppendEvent, QueryEvents, GetEvent, StreamEvents and ExportEvents calls is replayed against each
    Then responses match field for field apart from server-assigned event_id and timestamps
    And every remaining difference carries a letter enumerated in FR-10 and touches only the fields that letter allows

  @AC-15 @FR-6
  Scenario: Config snapshot gate, pool size and telemetry never block boot
    Given the config service is unreachable
    When the service starts
    Then it exits non-zero after 90 seconds without binding port 50057
    Given the config service is reachable, DB_POOL_MAX is unset and OTEL_ENABLED is "true" with an unreachable OTLP endpoint
    When the service starts
    Then it serves on port 50057
    And it holds exactly 2 database connections: 1 pooled and 1 listener

  @AC-16 @FR-10
  Scenario: Stream errors reach the client as statuses
    Given ledger.export.enabled is true and ledger.export.max_window_days is 365
    When ExportEvents is called with no start and a 30 second deadline
    Then the client receives INVALID_ARGUMENT "window exceeds ledger.export.max_window_days" within 1 second

  @AC-17 @FR-2
  Scenario: An append whose caller gave up while waiting is still stored
    Given the only pooled connection is held for 2 seconds
    When AppendEvent is called with a 500 millisecond deadline and stream_key "order:late"
    Then the caller receives DEADLINE_EXCEEDED
    And after the connection is released ledger.events holds 1 row with stream_key "order:late"

  @AC-18 @FR-3 @FR-10
  Scenario: A reconnect during replay never skips the unreplayed range
    Given 2500 events exist and a StreamEvents subscriber opened with from_sequence 1 has received 1000 of them
    When the LISTEN connection is re-established and a new event is appended before replay continues
    Then the stream ends with status OK without delivering the new event
    And the last delivered sequence is lower than the sequence of every undelivered event
