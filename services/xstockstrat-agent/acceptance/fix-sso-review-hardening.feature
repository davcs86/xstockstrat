# Promoted from feature 370 (fix-sso-review-hardening) acceptance.feature at launch (C-16). Do not hand-edit; scenarios are verbatim.
Feature: xstockstrat-agent - JWKS key use filtering (fix-sso-review-hardening)
  Regression guard for feature 370 (docs/roadmap/features/370-fix-sso-review-hardening/): SSO review
  hardening nits on shipped feature 345.

  @AC-10 @regression @feature-370
  Scenario Outline: The agent verifies signatures only with signing keys
    Given the issuer's JWKS holds one RS256 key "k1" with use <use>
    When the agent ingests the key set
    Then key "k1" is <outcome>

    Examples:
      | use       | outcome                                          |
      | "enc"     | skipped, logging "jwks key skipped" reason "use" |
      | "sig"     | used                                             |
      | (absent)  | used                                             |
