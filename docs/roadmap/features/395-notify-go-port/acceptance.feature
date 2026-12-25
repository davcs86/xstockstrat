Feature: notify-go-port
  As the platform operator, I want xstockstrat-notify reimplemented in Go with behavior identical
  to the Node.js implementation, so that its memory footprint drops without any caller or receiver noticing.

  @AC-1 @FR-1 @FR-2
  Scenario: EmitAlert validates, stores and answers
    When EmitAlert is called with title "\uFEFF\u00A0 " and body "b"
    Then the call fails with INVALID_ARGUMENT "title and body are required"
    And notify.alerts gains no row
    When EmitAlert is called with title "\u0085" and body "b", severity ALERT_SEVERITY_WARNING, target_user_id "" and correlation_id ""
    Then the response carries a UUIDv4 alert_id and a created_at with zero nanoseconds below the millisecond
    And the stored row has severity 2, target_user_id NULL, correlation_id NULL and context '{}'

  @AC-2 @FR-2
  Scenario: Severity outside the enum and __proto__ context keys keep the Node treatment
    When EmitAlert is called with severity 99 and context {"a":1,"__proto__":{"x":1},"nested":{"__proto__":5,"k":"v"}}
    Then the stored row has severity -1 and context {"a": 1, "nested": {"k": "v"}}
    And ListAlerts returns that alert with the severity wire value -1

  @AC-3 @FR-2
  Scenario: A matching stream receives the alert before EmitAlert answers
    Given a StreamAlerts subscriber with x-user-id "u-7", categories ["trade"] and severities [ALERT_SEVERITY_WARNING]
    When EmitAlert is called with category "trade", severity ALERT_SEVERITY_WARNING and target_user_id "u-7"
    Then the subscriber receives the alert with read false and no read_at
    And in the server-side order of events the alert is queued for the subscriber before the EmitAlert response is returned
    When EmitAlert is called with category "risk" for target_user_id "u-7", and with category "trade" for target_user_id "u-8"
    Then the subscriber receives neither alert
    Given a second subscriber for "u-7" with severities [77]
    When EmitAlert is called with severity 99 and target_user_id "u-7"
    Then the second subscriber receives the alert with the severity wire value -1

  @AC-4 @FR-2
  Scenario: StreamAlerts without an owner header registers nothing
    When StreamAlerts is opened with no x-user-id header
    Then the stream ends with INVALID_ARGUMENT "x-user-id header required" within 1 second
    And notify.stream.subscribers still reads 0

  @AC-5 @FR-2
  Scenario: A subscriber with 1024 queued alerts is evicted and nobody else is delayed
    Given subscriber S1 for "u-7" that has stopped reading and subscriber S2 for "u-7" that is reading
    When alerts for "u-7" are emitted until S1 has 1024 alerts queued, and then one more
    Then S1 ends with RESOURCE_EXHAUSTED "slow consumer evicted"
    And notify.stream.evictions is incremented once with reason "backpressure"
    And S2 received every emitted alert and every EmitAlert call answered within 1 second

  @AC-6 @FR-1 @FR-3
  Scenario: Read-side RPCs keep owner rules, codes and quirks
    Given alerts A (targeted at "u-7"), then B (untargeted, created after A) and C (targeted at "u-8")
    When ListAlerts is called by x-user-id "u-7" with limit 0, categories ["none"] and page_token "x"
    Then alerts B and A are returned newest first, without context, with next_page_token "" and unread_count 2
    When GetAlert is called by "u-7" for C, for "00000000-0000-4000-8000-000000000000" and for "not-a-uuid"
    Then each call fails with NOT_FOUND "alert not found"
    When AcknowledgeAlert is called by "u-7" for C
    Then the call fails with NOT_FOUND "alert not found"
    When ListAlerts, GetAlert, AcknowledgeAlert, MarkAlertRead or RegisterPushSubscription is called with no x-user-id header, or with the value " u-7"
    Then the call fails with INVALID_ARGUMENT "x-user-id header required"

  @AC-7 @FR-3
  Scenario: Marking read is idempotent and timestamps come back at millisecond precision
    Given alert A targeted at "u-7" was marked read by "u-7" at 2026-12-25T06:55:07.148293Z
    When MarkAlertRead is called again by "u-7" for A
    Then notify.alert_reads still holds read_at 2026-12-25T06:55:07.148293Z
    And GetAlert returns read true and read_at 2026-12-25T06:55:07.148Z
    When MarkAlertRead is called by "u-7" with alert_ids ["nope"]
    Then the call fails with INTERNAL 'invalid input syntax for type uuid: "nope"'

  @AC-8 @FR-4
  Scenario: Web Push request is what a web-push 3.6.7 receiver decodes
    Given VAPID keys are configured with subject "mailto:ops@example.com" and user "u-7" has a subscription at "https://push.example/send/abc"
    When an alert with severity ALERT_SEVERITY_WARNING, category "trade", title "T" and body "B" targeted at "u-7" is emitted
    Then one POST reaches "https://push.example/send/abc" with headers TTL "3600", Urgency "normal", Content-Encoding "aes128gcm" and Content-Type "application/octet-stream"
    And the Authorization header is "vapid t=<jwt>, k=<the configured public key>" whose JWT verifies with that key and carries aud "https://push.example", sub "mailto:ops@example.com" and exp 12 hours ahead
    And decrypting the body with the subscription keys yields {"title":"T","body":"B","icon":"/icon-192.png","tag":"trade","url":"/accounts/notifications/<alert_id>"}
    And for fixed salt and sender key the body equals, byte for byte, the ciphertext the Node library produces

  @AC-9 @FR-4
  Scenario: Push audience, pruning and boot rules
    Given push.min_severity is 2
    When an untargeted WARNING alert is emitted and identity ListAdminUserIds returns ["admin-1"]
    Then only the subscriptions of "admin-1" receive a push
    When identity ListAdminUserIds fails with UNAVAILABLE
    Then no push is sent and notify.delivery records channel "push" outcome "admin_lookup_error"
    When a push service answers 410
    Then the subscription row for that endpoint is deleted and outcome "pruned" is recorded
    Given VAPID_SUBJECT is "ops@example.com" with both keys set
    When the service starts
    Then it serves, logs one ERROR naming VAPID_SUBJECT, and records outcome "disabled" for every dispatch
    Given VAPID_PUBLIC_KEY is "abc"
    When the service starts
    Then it exits non-zero before binding port 50059

  @AC-10 @FR-5
  Scenario: The callback URL rule gives Node's verdict for every input
    Given webhook.allowed_origins is "hooks.example.com, https://other.example:8443"
    Then "https://HOOKS.example.com:443/a\b?x=1" is accepted with origin "hooks.example.com:443" and request URL "https://hooks.example.com/a/b?x=1"
    And "https://hooks.example.com./a" is rejected with reason "trailing_dot"
    And "https://user@hooks.example.com/a" is rejected with reason "userinfo"
    And "http://hooks.example.com/a" is rejected with reason "scheme"
    And "https://hooks.example.com.evil.test/a" is rejected with reason "origin_not_allowed"
    Given webhook.allowed_origins is "127.0.0.1"
    Then "https://0x7f.1/a" is accepted with origin "127.0.0.1:443" and request URL "https://127.0.0.1/a"
    And every entry of the Node-generated vector file yields the same verdict, reason, origin and request URL

  @AC-11 @FR-5
  Scenario: FanoutWebhook accept order and authorization
    When FanoutWebhook is called by a peer whose certificate DNS SAN is "xstockstrat-ui"
    Then the call fails with PERMISSION_DENIED "peer not authorized for FanoutWebhook"
    When the peer "xstockstrat-ingest" calls it with callback_url "http://hooks.example.com/a"
    Then the call fails with INVALID_ARGUMENT "callback_url rejected: scheme"
    When it calls with an allowed URL, validate_only true and an empty event_name
    Then the call succeeds and notify.webhook_deliveries gains no row
    When it calls with an allowed URL and a 257-character event_name
    Then the call fails with INVALID_ARGUMENT "event_name and idempotency_key are required (max 256 characters)"
    When it calls with a payload whose JSON text is 65537 bytes
    Then the call fails with INVALID_ARGUMENT "payload exceeds 65536 bytes"
    When it calls twice with idempotency_key "backfill:j1:done"
    Then both calls succeed and exactly 1 row exists with source_service "xstockstrat-ingest"

  @AC-12 @FR-5
  Scenario: Webhook delivery bytes, retry schedule and dead letter
    Given a pending delivery with event_name "backfill.done", source_service "xstockstrat-ingest", created_at 2026-12-25T06:55:07.148293Z and payload {"b": "<&>\u2028", "10": 1, "9": 2, "a": 1e21}
    When the worker attempts it in environment "staging"
    Then the request body is exactly {"event_name":"backfill.done","payload":{"source_service":"xstockstrat-ingest","environment":"staging","occurred_at":"2026-12-25T06:55:07.148Z","data":{"9":2,"10":1,"a":1e+21,"b":"<&>\u2028"}}} with the U+2028 character unescaped
    And the request carries Idempotency-Key equal to the row's idempotency_key and Content-Type "application/json"
    Given a second pending delivery with attempts 0 and webhook.backoff_base_seconds 30
    When the receiver answers 503 on its first attempt
    Then attempts is 1, last_error is "http 503" and next_attempt_at is 30 seconds ahead
    Given a third pending delivery
    When the receiver answers 302
    Then the row is dead with last_error "redirect not followed" and no request is sent to the Location
    And exactly one WARNING alert with category "webhook" names the event, the origin and the idempotency key
    Given a fourth pending delivery whose receiver refuses the connection
    When the worker attempts it
    Then last_error is "network: ECONNREFUSED"

  @AC-13 @FR-6
  Scenario: Fan-out gates, dedup and Slack text
    Given fanout.min_severity is 2, fanout.min_confidence_threshold is 0.7 and SLACK_WEBHOOK_URL is set
    When an INFO alert is emitted
    Then notify.delivery records channel "fanout" outcome "gated_severity" and Slack receives nothing
    When a WARNING alert with context.conviction "0.5" is emitted
    Then outcome "gated_conviction" is recorded
    When a WARNING alert with title "T", body "B", source "analysis", context {"symbol":"AAPL","conviction":0.9} is emitted at 2026-12-25T06:55:07.084Z
    Then Slack receives the JSON body {"text":"[ALERT_SEVERITY_WARNING] T (AAPL)\nB\nconviction: 0.9\nsource: analysis · 2026-12-25T06:55:07.084Z"}
    When the same alert content is emitted again within fanout.dedup_window_seconds
    Then outcome "deduped" is recorded and Slack receives nothing

  @AC-14 @FR-6
  Scenario: Commsgun email request and retries are byte-identical
    Given fanout.email_provider is "commsgun", the base configuration is set and the app key resolves
    When a WARNING alert with title "Tä<&>\r\nx" is emitted
    Then notify.email_outbox holds 1 pending row whose subject is "[ALERT_SEVERITY_WARNING] Tä<&> x"
    When the worker attempts it and commsgun answers 429 with Retry-After "120", then 200
    Then both requests carry Idempotency-Key "alert:<alert_id>", X-Commsgun-App and Authorization "Bearer <key>"
    And both request bodies are byte-identical and equal the body the Node service sends for that row
    And the first failure sets last_error "429" and next_attempt_at 120 seconds ahead
    And after the 200 the row is delivered with recipient, subject and text_body NULL
    When an alert with category "commsgun" is emitted
    Then no outbox row is created for it

  @AC-15 @FR-6
  Scenario: Commsgun terminal outcomes and incident alerts
    Given fanout.email_provider is "auto", SendGrid is enabled and a pending outbox row at its last allowed attempt
    When commsgun answers 500
    Then the row becomes undelivered with fallback "sendgrid" before any alert or SendGrid request
    And one WARNING alert with category "commsgun" titled "Email undelivered via commsgun: alert <alert_id>" is stored and escalated_at is stamped
    And SendGrid receives exactly one request with the row's subject and text
    Given fanout.email_provider is "commsgun" and commsgun.app_id is empty
    When two worker ticks run 5 seconds apart
    Then exactly one alert titled "Alert email is pinned to commsgun, which is not configured" is stored
    Given the app key resolve has failed twice with UNAVAILABLE and the base configuration is set
    When a worker tick runs
    Then one alert titled "Commsgun is set up but its app key is not available" names the cause "UNAVAILABLE"

  @AC-16 @FR-7
  Scenario: Boot order, fail-closed TLS and telemetry never blocking boot
    Given DATABASE_URL has no sslmode=disable and DATABASE_CA_CERT is empty and MTLS_CERT is empty
    When the service starts
    Then it exits non-zero naming DATABASE_CA_CERT and no mtls error is printed
    Given the config service is unreachable
    When the service starts
    Then it exits non-zero after 90 seconds without binding port 50059
    Given the config service is reachable, DB_POOL_MAX is unset and OTEL_ENABLED is "true" with an unreachable OTLP endpoint
    When the service starts
    Then it logs "delivery channels" and serves on port 50059 holding exactly 1 database connection
    And the webhook and commsgun workers run their first tick only after the port is bound
    When "/app/service healthcheck" runs
    Then it exits 0
    When a client pings every 30 seconds with no open stream for 3 minutes
    Then the connection is not closed with GOAWAY too_many_pings

  @AC-17 @FR-8 @FR-9
  Scenario: Repository gates and the homelab budget hold
    When the CI gates run on the change
    Then check-watcher-copies, config-wiring, otel produced-signals, homelab-render and the UI unit tests pass
    And deploy/homelab/compose.yml sets the notify mem_limit and GOMEMLIMIT to the pair FR-9 selected (literal values written here by the measurement step, before the integration PR)
    And render-assert.jq fails when either value is changed

  @AC-18 @FR-1 @FR-10 @FR-11
  Scenario: Old and new implementations agree on a recorded request set
    Given the Node service and the Go service run against the same migrated database
    When the same recorded sequence of calls to all nine RPCs is replayed against each
    Then responses match field for field apart from server-assigned ids and timestamps
    And every remaining difference carries a letter enumerated in FR-10 and touches only the fields that letter allows

  @AC-19 @FR-11
  Scenario: Every Node test case is accounted for
    When the ported-case ledger is checked against the 21 Node test files at the base commit
    Then every test case has exactly one row with disposition "ported", "changed:<letter>" or "not-applicable:<reason>"
    And every "ported" row names a Go test that exists

  @AC-20 @FR-10
  Scenario: Deliberate differences behave as enumerated
    When the webhook worker POSTs a delivery
    Then the request uses HTTP/1.1, carries User-Agent "Go-http-client/1.1" and ignores HTTPS_PROXY
    When a push subscription endpoint is "not a url", "http://push.example/x" or "https://PUSH.example:443/x"
    Then each send fails with outcome "error", no connection is opened and the subscription row is kept
    Given user "u-7" has two subscriptions and the push service closes the connection in the middle of the first response body
    When a WARNING alert targeted at "u-7" is emitted
    Then the first send ends with outcome "error" and the second subscription still receives its push
    Given DB_POOL_MAX is "", "0" or "3abc"
    When the service starts
    Then the query pool holds at most 1 connection

  @AC-21 @FR-7
  Scenario: Shutdown leaves queued work intact
    Given a webhook delivery and a commsgun email whose requests are in flight, and one open StreamAlerts subscriber
    When the service receives SIGTERM
    Then both requests are aborted, both rows stay pending and their attempts are unchanged
    And no further worker tick runs
    And the process exits within 6 seconds with the stream ended
    Given a commsgun row whose terminal UPDATE has just been written when SIGTERM arrives
    Then its alert and its SendGrid fallback complete before the database pool closes
