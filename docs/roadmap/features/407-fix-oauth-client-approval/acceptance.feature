Feature: fix-oauth-client-approval (bug fix)
  As a signed-in person, I want to approve an application before it can use the agent's tools as me, so that only
  applications I chose act on my behalf.

  Background:
    Given "auth.mode" is "local"
    And a registered application "Example App" with redirect URI "https://app.example/cb"

  @AC-1 @FR-1 @regression
  Scenario: Signing in alone does not issue an authorization code
    Given I started an authorization request for "Example App" in this browser and I am signed in
    When my browser makes a GET request to the agent's callback with that request
    Then no authorization code is issued
    And I am shown "Example App" and the host "app.example" with a choice to allow or deny

  @AC-2 @FR-1 @regression
  Scenario: Allowing the application issues the code
    Given I am shown the approval choice for "Example App"
    When I allow it
    Then my browser is sent to "https://app.example/cb" with an authorization code and the request's state

  @AC-3 @FR-1 @regression
  Scenario: Denying the application issues no code
    Given I am shown the approval choice for "Example App"
    When I deny it
    Then no authorization code is issued

  @AC-4 @FR-2 @regression
  Scenario: An authorization request is refused in a browser that did not start it
    Given an authorization request for "Example App" that was started in another browser
    When I allow it in this browser while signed in
    Then the approval is refused and no authorization code is issued

  @AC-5 @FR-2 @regression
  Scenario: An authorization request that is too old is refused
    Given an authorization request for "Example App" started in this browser longer ago than its lifetime
    When I allow it while signed in
    Then the approval is refused and no authorization code is issued

  @AC-6 @FR-1 @regression
  Scenario: An approval sent from another origin is refused
    Given a valid authorization request for "Example App" started in this browser and I am signed in
    When the approval arrives without the app's own origin
    Then the approval is refused and no authorization code is issued

  @AC-7 @FR-3 @regression
  Scenario: Registration is refused while no redirect URI is allowed
    Given "oauth.registration_enabled" is "true" and "oauth.allowed_redirect_uris" is empty
    When an application registers with redirect URI "https://app.example/cb"
    Then the registration is refused
