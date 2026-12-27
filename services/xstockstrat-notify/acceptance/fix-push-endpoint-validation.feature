# Promoted from docs/roadmap/features/408-fix-push-endpoint-validation/acceptance.feature (C-16).
Feature: fix-push-endpoint-validation (notify)
  A push subscription cannot make notify connect to a host inside the platform's network.

  @AC-1 @FR-1 @regression @feature-408
  Scenario Outline: An endpoint that no push service issues is refused
    Given signed-in user "u-7"
    When RegisterPushSubscription is called with endpoint "<endpoint>", p256dh "p" and auth "a"
    Then the answer is INVALID_ARGUMENT "endpoint is not a push service URL" and no row is stored

    Examples:
      | endpoint                    |
      | https://10.0.0.5:8443/x     |
      | https://10.0.0.5/x          |
      | https://[::1]/x             |
      | https://push.example:8443/x |
      | http://push.example/x       |
      | not a url                   |

  @AC-2 @FR-2 @regression @feature-408
  Scenario: A name that resolves to an internal address gets no connection
    Given user "u-7" has a subscription whose endpoint host resolves to 127.0.0.1, 10.0.0.5, 100.64.0.1, 169.254.169.254 or fd7a:115c:a1e0::1
    When an alert of severity WARNING targeted at "u-7" is emitted
    Then no connection is opened, the send ends with outcome "error" and the subscription row is kept

  @AC-3 @FR-1 @feature-408
  Scenario: A browser's endpoint is accepted
    When user "u-7" registers endpoint "https://fcm.googleapis.com/fcm/send/a:b-c"
    Then the subscription is stored and its id is returned
