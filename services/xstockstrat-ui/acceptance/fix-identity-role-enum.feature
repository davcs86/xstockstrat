# Promoted from feature 371 (fix-identity-role-enum) acceptance.feature at launch (C-16). Do not hand-edit; scenarios are verbatim.
Feature: xstockstrat-ui - /config-ui roles in identity wire encoding (fix-identity-role-enum)
  Regression guard for docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`).

  @AC-7 @FR-1 @FR-2 @regression @feature-371
  Scenario: The /config-ui users page shows and sets roles in identity's wire encoding
    Given identity's encoded GetUser response for a user with stored roles {trader,viewer}
    When the UI decodes it as a GetUser and as a ListUsers response with its generated identity schema
    Then the user's roles render as "Trader, Viewer"
    And the UI's SetUserRoles request for [Trader, Viewer] encodes to the bytes identity stores as {trader,viewer}
