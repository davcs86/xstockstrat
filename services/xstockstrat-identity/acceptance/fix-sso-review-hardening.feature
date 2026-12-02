# Promoted from feature 370 (fix-sso-review-hardening) acceptance.feature at launch (C-16). Do not hand-edit; scenarios are verbatim.
Feature: xstockstrat-identity - SSO session RPCs refuse in local mode (fix-sso-review-hardening)
  Regression guard for feature 370 (docs/roadmap/features/370-fix-sso-review-hardening/): SSO review
  hardening nits on shipped feature 345.

  @AC-4 @regression @feature-370
  Scenario Outline: Identity serves the SSO session RPCs only outside local mode
    Given identity/auth.mode is "<mode>" and a caller presenting the allowed mTLS peer SAN
    When it calls <rpc>
    Then it receives <result>

    Examples:
      | mode  | rpc                     | result                                         |
      | local | IssueSessionForUser     | FAILED_PRECONDITION "sso disabled", no token row written |
      | local | ResolveExternalIdentity | FAILED_PRECONDITION "sso disabled", no query run |
      | both  | IssueSessionForUser     | a session                                      |
      | both  | ResolveExternalIdentity | the linked user                                |
      | oidc  | IssueSessionForUser     | a session                                      |
      | oidc  | ResolveExternalIdentity | the linked user                                |
