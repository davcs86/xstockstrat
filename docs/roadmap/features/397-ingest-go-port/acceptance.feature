Feature: ingest-go-port
  As the platform operator, I want xstockstrat-ingest reimplemented in Go with behavior identical
  to the Python implementation, so that its memory footprint drops without any caller noticing.

  @AC-1 @FR-1
  Scenario: Backfill job reads keep codes, messages and offset pagination
    Given 3 backfill jobs exist
    When ListBackfillJobs is called with page_size 2
    Then 2 jobs are returned newest first with next_page_token "2" and total_count 2
    When ListBackfillJobs is called with page_size 2 and page_token "abc"
    Then the same first 2 jobs are returned
    When GetBackfillStatus is called with job_id "00000000-0000-4000-8000-000000000000" that does not exist
    Then the call fails with NOT_FOUND "job 00000000-0000-4000-8000-000000000000 not found"

  @AC-2 @FR-2
  Scenario: Self-serve denial reports the first failing condition
    Given a caller with x-user-id "u-7" and x-access-scope "1"
    When TriggerBackfill is called with symbols "AAPL","MSFT" and fill_mode FULL
    Then the call fails with PERMISSION_DENIED "self-serve backfill denied: multi_symbol"
    Given backfill.self_serve_max_range_days is 730
    When TriggerBackfill is called with symbol "AAPL", fill_mode GAPS_ONLY and a 731-day range
    Then the call fails with PERMISSION_DENIED "self-serve backfill denied: range_too_long (max 730 days)"

  @AC-3 @FR-2
  Scenario: A second self-serve request for a symbol with an active job is refused
    Given a QUEUED backfill job listing symbol "AAPL"
    When a non-admin caller "u-7" triggers a GAPS_ONLY backfill for "AAPL" over 30 days
    Then the call fails with ALREADY_EXISTS "a backfill for AAPL is already queued or running"
    And ingest.backfill_jobs holds exactly 1 job listing "AAPL"

  @AC-4 @FR-2
  Scenario: Identity gate and the system owner grant
    When IngestSignal is called without x-user-id
    Then the call fails with UNAUTHENTICATED "x-user-id required"
    When QuerySignals is called with x-user-id "system" and x-internal-caller "analysis-fundsignal"
    Then the call fails with PERMISSION_DENIED "x-user-id 'system' is not granted QuerySignals"
    When CancelBackfill is called with x-access-scope "3"
    Then the call fails with PERMISSION_DENIED "admin scope required"

  @AC-5 @FR-3
  Scenario: A duplicate signal returns the first signal id and stores no second row
    Given owner "u-7" holds an active source "newsletter-a" and signals.dedup_window_hours is 24
    And IngestSignal for source "newsletter-a", symbol "aapl", direction "buy", conviction 0.8 returned signal_id S
    When the same signal is ingested again
    Then the response carries signal_id S and deduplicated true
    And ingest.newsletter_signals holds exactly 1 row for owner "u-7", source "newsletter-a", symbol "AAPL"
    When the signal is ingested with conviction 0.9
    Then the response carries a new signal_id and deduplicated false

  @AC-6 @FR-3
  Scenario: Conviction null rule and validation messages
    Given owner "u-7" holds an active source "newsletter-a"
    When a signal with conviction 0 and conviction_provided unset is ingested and read back with QuerySignals
    Then the returned signal has conviction_provided false
    When a signal with conviction 0 and conviction_provided true is ingested and read back
    Then the returned signal has conviction 0 and conviction_provided true
    When a signal with conviction NaN is ingested
    Then the call fails with INVALID_ARGUMENT "conviction must be between 0.0 and 1.0"
    When a signal for source "missing-slug" is ingested
    Then the call fails with NOT_FOUND "source 'missing-slug' not found"

  @AC-7 @FR-4
  Scenario: Signal source register, masked update and reserved slugs
    Given owner "system" holds source "fundamentals"
    When owner "u-7" registers a source with slug "fundamentals"
    Then the call fails with ALREADY_EXISTS "source 'fundamentals' already exists"
    When owner "u-7" registers an mcp_client source "mcp-a" without credentials_ref
    Then the call fails with INVALID_ARGUMENT "mcp_client source requires credentials_ref"
    When owner "u-7" updates source "mcp-a" with update_mask paths "active"
    Then the call fails with INVALID_ARGUMENT "cannot update column-authoritative field(s) ['active'] via update_mask; use reactivate/deactivate for `active`"

  @AC-8 @FR-4
  Scenario: Template instantiate stamps origin and reads either implementation's payload
    Given the system template "sec-form4" at version 1 written by the Python service
    When owner "u-7" calls InstantiateTemplate with template_id "sec-form4" and slug "my-form4"
    Then the returned source has origin template_id "sec-form4", template_version 1 and update_available false
    When ManageTemplate UPDATE is called for "sec-form4" by an admin
    Then the call fails with PERMISSION_DENIED "system template 'sec-form4' is read-only"

  @AC-9 @FR-5
  Scenario: Chunk planning matches the Python planner
    Given symbols "AAPL","MSFT","NVDA", a range 2024-01-01T00:00:00Z to 2024-07-01T00:00:00Z, chunk_window_days 90 and chunk_max_bars 100
    When the job is planned
    Then the chunks have the same symbols, range_start and range_end, in the same order, as the Python plan_chunks output for those inputs
    And bars_total equals the Python estimate_bars value for those chunks

  @AC-10 @FR-5
  Scenario: A chunked job ends PARTIAL with per-symbol results
    Given marketdata BackfillBars returns bars_written 10 for "AAPL" and reports "MSFT" in failed_symbols on every attempt
    And backfill.max_retry_attempts is 1
    When an admin triggers a 1d backfill for "AAPL","MSFT" over 30 days
    Then the job ends with status PARTIAL, bars_processed 10, chunks_completed 1 and failed_symbols "MSFT"
    And the ledger receives "ingest.backfill.queued", "ingest.backfill.running" and "ingest.backfill.completed" on stream_key "backfill:<job_id>"
    And notify receives one WARNING alert titled "Backfill <job_id> partial"

  @AC-11 @FR-5
  Scenario: Cancel while queued, restart reconcile and resume
    Given backfill.max_concurrent_jobs is 1 and one job is RUNNING
    When a second job is triggered and then canceled by an admin
    Then the second job has status CANCELED and never becomes RUNNING after the first job ends
    Given a job left RUNNING with 1 COMPLETED and 1 PENDING chunk by a previous process
    When the service starts
    Then the job is first written FAILED with error "interrupted by restart" and then resumed to RUNNING
    And only the PENDING chunk is fetched from marketdata

  @AC-12 @FR-5
  Scenario: symbol_results written by Python are merged by Go
    Given a backfill_jobs row whose symbol_results is {"c1": {"AAPL": {"outcome": 2, "reason": "r1"}}, "gaps_only": {"AAPL": {"outcome": 5, "reason": "missing sessions 2024-01-02..2024-01-05"}}}
    When GetBackfillStatus is called for that job
    Then symbol_results holds exactly 1 entry for "AAPL" with the outcome and reason the Python _merged_symbol_results returns for that stored value

  @AC-13 @FR-6
  Scenario: Webhook hand-off happens once and follows notify's status code
    Given a COMPLETED job with callback_url "https://hooks.example.com/a" and no webhook marker
    When the hand-off cycle runs and notify FanoutWebhook answers OK
    Then webhook_enqueued_at is set and a second cycle sends nothing for that job
    Given another terminal job whose FanoutWebhook answers INVALID_ARGUMENT "host not allowed"
    When the hand-off cycle runs
    Then webhook_rejected_at is set and notify receives one WARNING alert titled "Backfill <job_id> webhook callback rejected"
    Given another terminal job whose FanoutWebhook answers UNAVAILABLE
    When the hand-off cycle runs
    Then no marker is written for it and no later job in that cycle is handed off

  @AC-14 @FR-7
  Scenario: The mcp_client loop ingests a tool result through the shared ingest path
    Given an active mcp_client source "mcp-a" of owner "u-7" with credentials_ref "ingest.mcp_credential.k1"
    And config GetSecret for key "mcp_credential.k1" and user_id "u-7" returns "tok"
    And the MCP server returns structuredContent {"signals": [{"symbol": "AAPL", "direction": "buy", "conviction": 0.7}, {"symbol": "", "direction": "buy", "conviction": 0.1}]}
    When one poll cycle runs
    Then the MCP request carried the header "Authorization: Bearer tok"
    And 1 signal for "AAPL" is stored for owner "u-7" and 1 item is dropped with reason "bad_symbol_direction"
    And no poll happens during the first mcp_client.poll_interval_seconds after boot

  @AC-15 @FR-8 @FR-9
  Scenario: Boot gates, healthcheck and keepalive
    Given MTLS_CERT is empty
    When the service starts
    Then it exits non-zero before binding port 50055
    Given the config service is unreachable
    When the service starts
    Then it exits non-zero after 90 seconds without binding port 50055
    Given the service is serving
    When "/app/service healthcheck" runs inside the container
    Then it exits 0
    When a client pings every 30 seconds with no open stream for 3 minutes
    Then the connection is not closed with GOAWAY too_many_pings

  @AC-16 @FR-11 @FR-12
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then check-watcher-copies, config-wiring, otel produced-signals, homelab-render, the agent tests and the UI unit tests pass
    And deploy/homelab/compose.yml sets the ingest mem_limit and GOMEMLIMIT to the pair selected in FR-12
    And render-assert.jq fails when either value is changed

  @AC-17 @FR-1 @FR-10
  Scenario: Old and new implementations agree on a recorded request set
    Given the Python service and the Go service run against copies of the same migrated database
    When the same recorded sequence of calls covering all 12 RPCs is replayed against each
    Then responses match field for field apart from server-assigned ids and timestamps
    And every remaining difference carries a letter enumerated in FR-10 and touches only the fields that letter allows

  @AC-18 @FR-10
  Scenario: The direction validation message has one fixed order
    Given owner "u-7" holds an active source "newsletter-a"
    When a signal with direction "long" is ingested
    Then the call fails with INVALID_ARGUMENT "direction must be one of {'buy', 'sell', 'hold', 'watchlist'}"
