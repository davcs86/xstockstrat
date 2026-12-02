# Promoted from docs/roadmap/features/322-fix-retired-surface-proto-cleanup/acceptance.feature (C-16).
# Provenance: @feature-322.

Feature: fix-retired-surface-proto-cleanup (bug fix)
  Regression guard for the opportunity sparkline removal residue.

  # guards: docs/reports/2026-10-19-opportunity-sparkline-removal-residue-defect.md (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-10-19-opportunity-sparkline-removal-residue-defect.md`)
  @AC-2 @regression @feature-322
  Scenario: The opportunity contract and consumers reflect the client-side sparkline
    Given live opportunity enrichment calls only BatchGetLatestPrice for 30 symbols
    When the durable opportunity acceptance, analysis.proto and the agent opportunity projection are read
    Then @AC-8 no longer requires BatchGetBars for the sparkline
    And Opportunity.sparkline field 17 is marked deprecated and its field number is kept
    And the agent tool output carries no sparkline key
