Feature: fix-analysis-virtual-time (bug fix)
  Regression guard for defect report 2026-11-30-analysis-virtual-time-float-start-flake-defect (pruned 2026-12-02; `git show a47de0e9:docs/reports/2026-11-30-analysis-virtual-time-float-start-flake-defect.md`):
  the analysis virtual test clock starts on a fractional value and flakes the data-stage ensure test.

  @AC-1 @FR-1 @regression
  Scenario: The virtual clock keeps whole-second gaps exact whatever the real clock reads at start
    Given the real event-loop clock reads the fractional value 1234.5678 when the virtual clock starts
    When the virtual clock advances in 5-second steps 200 times
    Then every gap between a virtual time and the virtual time 60 seconds later is exactly 60 seconds

  @AC-2 @FR-2 @regression
  Scenario: A pending data-stage pass advances on the first tick after its spacing, in every run
    Given a data-stage run whose pass 1 finished and whose next pass is due at 17:00:00 New York
    When the ensure ticks every 5 virtual seconds until 17:00:10
    Then pass 2 is created with pass_created_at 17:00:00 New York
