Feature: config-go-port
  As the platform operator, I want xstockstrat-config reimplemented in Go with behavior identical
  to the Node.js implementation, so that its memory footprint drops while every dependent service
  keeps booting and receiving configuration unchanged.

  @AC-1 @FR-1 @FR-4
  Scenario: A new subscriber receives the full namespace as a SNAPSHOT
    Given global staging rows "limits.max" (int "5") and "feature.on" (bool "true") in namespace "acme"
    When WatchConfig is opened with namespace "acme" and environment ENVIRONMENT_STAGING
    Then the first message has update_type SNAPSHOT, environment ENVIRONMENT_STAGING and no updated_at
    And values holds int_val 5 for "limits.max" and bool_val true for "feature.on"
    And changed_keys holds "limits.max" and "feature.on"

  @AC-2 @FR-2
  Scenario: Stored zero values and prefix parsing survive the read path
    Given global staging rows in namespace "acme": "z.int" (int "0"), "z.float" (float "0.0"), "z.str" (string ""), "p.int" (int "5.9"), "j.doc" (json "{\"a\":1}") and "b.yes" (bool "TRUE")
    When GetConfig is called with namespace "acme"
    Then "z.int" carries a set int_val 0, "z.float" a set float_val 0 and "z.str" a set string_val ""
    And "p.int" carries int_val 5
    And "j.doc" carries string_val "{\"a\":1}"
    And "b.yes" carries bool_val false
    And changed_keys is empty

  @AC-3 @FR-3
  Scenario: The snapshot version matches the Node service for the same rows
    Given the version vectors recorded from the Node implementation, including keys that sort differently by UTF-16 code unit and by code point, float values "1e21" and "0.1", and a secret row updated at "2026-01-02T03:04:05.678Z"
    When GetConfig is served by the Go service for each vector's rows
    Then the response version equals the 16-character version the Node service returned for the same rows

  @AC-4 @FR-4 @FR-5
  Scenario: A committed change reaches subscribers as a full-namespace DELTA
    Given a WatchConfig subscriber on namespace "acme" that has received its SNAPSHOT
    When SetConfig writes "limits.max" = int_val 7 in namespace "acme" with x-access-scope "4" and x-user-id "u-1"
    Then the subscriber receives a message with update_type DELTA whose values hold int_val 7 for "limits.max" and every other key of the namespace
    And its version differs from the SNAPSHOT's version

  @AC-5 @FR-4
  Scenario: A per-user subscriber sees its override and no one else's
    Given global row "ui.theme" = "light" and per-user rows "ui.theme" = "dark" for user "u-7" and "ui.theme" = "blue" for user "u-8" in namespace "acme"
    When WatchConfig is opened with namespace "acme" and user_id "u-7"
    Then the SNAPSHOT carries string_val "dark" for "ui.theme"

  @AC-6 @FR-4
  Scenario: A change that lands during the snapshot read is delivered right after the SNAPSHOT
    Given a WatchConfig subscriber on namespace "acme" whose snapshot read is in flight
    When a change to namespace "acme" is broadcast before that read completes
    Then the subscriber receives the SNAPSHOT followed by exactly one DELTA

  @AC-7 @FR-5
  Scenario: The last payload is re-sent every liveness tick
    Given a WatchConfig subscriber on namespace "acme" that received a SNAPSHOT with version V
    When 10 seconds pass with no config change
    Then the subscriber receives a message with update_type DELTA, version V and the same values

  @AC-8 @FR-5
  Scenario: An unchanged namespace is not re-broadcast on a notification
    Given a WatchConfig subscriber on namespace "acme" with last version V
    When a config_changed notification for namespace "acme" arrives and the reloaded version is still V
    Then no message is written to that subscriber for that notification

  @AC-9 @FR-5
  Scenario: A lost listener reconnects and resyncs every subscriber
    Given a WatchConfig subscriber on namespace "acme" with last version V and no config change
    When the LISTEN connection is terminated
    Then within 5 seconds the service is listening again
    And the subscriber receives a DELTA with version V
    And config.listener_reconnects has increased by 1

  @AC-10 @FR-5
  Scenario: Malformed and foreign notifications are ignored
    When a notification "not json" arrives on config_changed
    And a notification "{\"key\":\"x\"}" arrives on config_changed
    And a heartbeat "00000000-0000-4000-8000-000000000000:1" from another instance arrives on config_heartbeat
    Then no subscriber receives a message because of them
    And when no own heartbeat returns for 30 seconds the service logs "config LISTEN connection lost" with error "change feed heartbeat missed"

  @AC-11 @FR-6
  Scenario: SetConfig checks run in the contract order
    When SetConfig is called without admin scope for namespace "analysis" key "analysis.engine.eval_interval_seconds"
    Then the call fails with INVALID_ARGUMENT "config key must be namespace-relative: send \"engine.eval_interval_seconds\" with namespace \"analysis\" (got \"analysis.engine.eval_interval_seconds\")"
    When SetConfig is called without admin scope for namespace "analysis" key "engine.eval_interval_seconds" with float_val 5
    Then the call fails with PERMISSION_DENIED "admin scope required"
    When SetConfig is called with x-access-scope "4" and no x-user-id for that key
    Then the call fails with INVALID_ARGUMENT "propagated identity required: send x-user-id or an authorized x-internal-caller"
    When SetConfig is called with x-access-scope "4abc" and x-user-id "u-1" for that key with float_val 5
    Then the call fails with INVALID_ARGUMENT "analysis.engine.eval_interval_seconds must be a number in [30, 600] (got: 5)"
    When SetConfig is called with admin scope and x-user-id "u-1" for namespace "acme" key "never.seen" with string_val "x"
    Then the call fails with NOT_FOUND "config key not registered: acme.never.seen (env=staging, user=global); pass create_key=true to register it"

  @AC-12 @FR-6
  Scenario: Per-user writes are owner-only even for an admin
    When SetConfig is called with x-access-scope "4", x-user-id "u-1" and user_id "u-2"
    Then the call fails with PERMISSION_DENIED "per-user config is self-service: you may only write your own user_id"

  @AC-13 @FR-6
  Scenario: The internal caller may only escalate the trading state from the trading peer
    Given the mTLS peer certificate carries DNS SAN "xstockstrat-trading"
    When SetConfig is called with x-internal-caller "trading-reconciliation-poller" for namespace "platform" key "trading_state" with string_val "HALTED"
    Then the write succeeds and the stored row has updated_by and caller_identity "trading-reconciliation-poller"
    When the same caller writes string_val "ACTIVE"
    Then the call fails with PERMISSION_DENIED "admin scope required"
    Given the mTLS peer certificate carries DNS SAN "xstockstrat-notify"
    When the same caller writes string_val "HALTED"
    Then the call fails with PERMISSION_DENIED "admin scope required"

  @AC-14 @FR-6
  Scenario: Cross-key ordering and write coercions
    Given global staging row "quotes.batch_timeout_ms" = "2000" in namespace "marketdata"
    When SetConfig writes namespace "portfolio" key "marketdata.quote_timeout_ms" with float_val 1500, x-access-scope "4" and x-user-id "u-1"
    Then the call fails with INVALID_ARGUMENT and a message starting "portfolio.marketdata.quote_timeout_ms (1500) must be greater than marketdata.quotes.batch_timeout_ms (stored: 2000)"
    Given global staging row "limits.label" with value_type "string" in namespace "acme"
    When SetConfig writes namespace "acme" key "limits.label" with float_val 5.0, x-access-scope "4" and x-user-id "u-1"
    Then the stored value_data is "5" and the stored value_type is still "string"

  @AC-15 @FR-7
  Scenario: A non-admin read of another user's scope is bound to the caller
    Given per-user rows "ui.theme" = "dark" for "u-7" and "blue" for "u-8" in namespace "acme"
    When GetConfig is called with x-user-id "u-7", no admin scope and user_id "u-8"
    Then "ui.theme" carries string_val "dark"
    When ListKeys is called with the same headers and user_id "u-8"
    Then exactly one entry for "ui.theme" is returned with current_value "dark"

  @AC-16 @FR-7
  Scenario: ListKeys redacts secrets and reports bounds
    Given a secret row "alpaca.api_key" in namespace "marketdata" and the key "quotes.batch_timeout_ms"
    When ListKeys is called with namespace "marketdata"
    Then the entry for "alpaca.api_key" has is_secret true and current_value "[redacted]"
    And the entry for "quotes.batch_timeout_ms" has validation FLOAT_SCALAR with min_value 500 and max_value 5000

  @AC-17 @FR-8
  Scenario: Secrets written by either implementation decrypt in the other
    Given a blob produced by the Node encryptSecret for plaintext "s3cr3t-ü" under key K
    When the Go service decrypts it under key K
    Then the plaintext is "s3cr3t-ü"
    Given a blob produced by the Go service for plaintext "s3cr3t-ü" under key K
    When the recorded Node decryptSecret is applied to it
    Then the plaintext is "s3cr3t-ü"
    And the stored value_data of a secret row written through SetConfig is "[redacted]"

  @AC-18 @FR-8
  Scenario: GetSecret serves plaintext only to the allow-listed peer
    Given a stored secret "alpaca.api_key" = "PK123" in namespace "marketdata"
    When GetSecret is called with x-internal-caller "marketdata" from a peer with DNS SAN "xstockstrat-marketdata"
    Then the response is value "PK123" and found true
    When GetSecret is called with x-internal-caller "marketdata" from a peer with DNS SAN "xstockstrat-ingest"
    Then the call fails with PERMISSION_DENIED "not authorized to resolve this secret"
    When GetSecret is called by the allow-listed peer for "fmp.api_key" that has no ciphertext
    Then the response is value "" and found false
    When the stored ciphertext cannot be authenticated
    Then the call fails with INTERNAL "secret decrypt failed"

  @AC-19 @FR-11 @FR-12
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then config-wiring, otel produced-signals, homelab-render, the UI unit tests, the agent tests and the migration-SQL checks pass
    And deploy/homelab/compose.yml sets the config mem_limit and GOMEMLIMIT to the pair selected by FR-12 (or mem_limit "160m" with no GOMEMLIMIT when FR-12 selects none)
    And render-assert.jq fails when either value is changed

  @AC-20 @FR-9
  Scenario: The service refuses to boot without its key and TLS material
    Given CONFIG_SECRETS_ENCRYPTION_KEY is unset
    When the service starts
    Then it exits non-zero before binding port 50060
    Given DATABASE_URL has no sslmode=disable and DATABASE_CA_CERT is empty
    When the service starts
    Then it exits non-zero before opening a database connection
    Given MTLS_CERT is empty
    When the service starts
    Then it exits non-zero before binding port 50060

  @AC-21 @FR-9
  Scenario: The direct-connection budget stays at two
    Given DB_POOL_MAX is unset and 3 WatchConfig subscribers are connected
    When the service has been serving for 30 seconds
    Then it holds at most 2 database connections, one of which is the listener

  @AC-22 @FR-10
  Scenario: Exec healthcheck and keepalive pings
    Given the service is serving
    When "/app/service healthcheck" runs inside the container
    Then it exits 0
    When a client pings every 30 seconds with no open stream for 3 minutes
    Then the connection is not closed with GOAWAY too_many_pings

  @AC-23 @FR-1 @FR-13
  Scenario: Old and new implementations agree on a recorded request set
    Given transcripts of WatchConfig, GetConfig, GetSecret, SetConfig and ListKeys calls recorded from the Node service
    When the same calls are replayed against the Go service on a migrated database
    Then responses match field for field apart from SetConfig's time-derived version and updated_at
    And every remaining difference carries a letter enumerated in FR-13 and touches only the fields that letter allows

  @AC-24 @FR-13
  Scenario: A failed subscriber receives a status and same-scope subscribers do not collide
    Given a WatchConfig subscriber whose snapshot read fails with database error "boom"
    Then the client receives INTERNAL with a message starting "Internal error: "
    When two WatchConfig subscribers with the same namespace, environment and user open in the same millisecond
    Then both receive a SNAPSHOT

  @AC-25 @FR-9
  Scenario: Every dependent service receives a snapshot from the Go service
    Given the Go config service is running in the compose stack
    When xstockstrat-ledger, a Go service and a Python service start
    Then each logs its config snapshot within 90 seconds and reports healthy

  @AC-26 @FR-5
  Scenario: The re-send stops while the ordered queue is wedged
    Given a WatchConfig subscriber on namespace "acme" that received its SNAPSHOT
    When a reload has been running for more than 30 seconds
    Then the service logs "config serial chain stalled" once
    And the subscriber receives no re-sent DELTA until the queue drains

  @AC-27 @FR-8
  Scenario: GetSecret refuses a prefixed key first and never falls back across scopes
    When GetSecret is called without x-internal-caller for namespace "marketdata" key "marketdata.alpaca.api_key"
    Then the call fails with INVALID_ARGUMENT "config key must be namespace-relative: send \"alpaca.api_key\" with namespace \"marketdata\" (got \"marketdata.alpaca.api_key\")"
    Given a global secret "alpaca.api_key" = "PK123" in namespace "marketdata" and no row for user "u-7"
    When the allow-listed marketdata peer calls GetSecret for "alpaca.api_key" with user_id "u-7"
    Then the response is value "" and found false
