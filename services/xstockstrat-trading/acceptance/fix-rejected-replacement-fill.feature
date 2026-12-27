# Promoted from docs/roadmap/features/413-fix-rejected-replacement-fill/acceptance.feature (C-16).
Feature: An edit that Alpaca rejects afterwards does not lose the original order (trading)

  Alpaca answers an edit with a new broker order. "ord-1" is an order for 10 at limit 100, sent as "b-1" and edited to 7 at 101,
  which Alpaca accepted as "b-2".

  @AC-1 @feature-413
  Scenario: The original filled before the edit took effect
    Given Alpaca reports "b-2" as rejected and "b-1" as filled with 10 at 99.5
    When the fill poller runs
    Then "ord-1" is FILLED with 10 of 10 at 99.5, linked to "b-1"
    And exactly 1 "order.filled" and 1 "order.replace_rejected" event are written, and no "order.rejected" event
    And reconciliation does not halt the account

  @AC-2 @feature-413
  Scenario: The original still works
    Given Alpaca reports "b-2" as rejected and "b-1" as new
    When the fill poller runs
    Then "ord-1" is NEW with quantity 10 and limit 100, linked to "b-1"
    And a later fill of "b-1" is recorded on "ord-1"

  @AC-3 @feature-413
  Scenario: The original was replaced, so the rejection ends the order
    Given Alpaca reports "b-2" as rejected and "b-1" as replaced after 4 shares filled at 99.5
    When the fill poller runs
    Then "ord-1" is REJECTED with 4 shares filled at 99.5

  @AC-4 @feature-413
  Scenario: The original cannot be read, or its replacement is still pending
    Given Alpaca reports "b-2" as rejected, and reading "b-1" fails or returns pending_replace
    When the fill poller runs
    Then "ord-1" is unchanged
    And the poll that can read a settled "b-1" records its state

  @AC-5 @feature-413
  Scenario: Only a rejected, unfilled replacement is ignored by reconciliation
    Given Alpaca lists an order xstockstrat has no record of
    When the order is rejected, has a "replaces" id and no filled shares
    Then reconciliation ignores it
    And it still halts the account when it has filled shares, replaces nothing or is not rejected

  @AC-6 @feature-413
  Scenario: A cancel that finds the rejected replacement
    Given Alpaca refuses to cancel "b-2" and reports it as rejected
    When the user cancels "ord-1"
    Then the answer follows the state of "b-1": FILLED when it filled, "cancel again" when it still works

  @AC-7 @feature-413
  Scenario: The owner learns that the edit did not take effect
    Given Alpaca reports "b-2" as rejected and "b-1" as new
    When the fill poller runs 3 times
    Then the owner gets exactly 1 CRITICAL alert "Order change rejected" naming quantity 10 and limit 100

  @AC-8 @feature-413
  Scenario: The original's fill is read while the edit is on its way
    Given "b-1" filled for 10 before Alpaca's answer to the edit is stored
    When the fill poller and the edit store their results in either order
    Then "ord-1" ends FILLED with 10 of 10, linked to "b-1"
    And exactly 1 "order.filled" event is written, with quantity 10

  @AC-9 @feature-413
  Scenario: The order was canceled before the rejection was seen
    Given "ord-1" was canceled while linked to "b-2", which Alpaca reports as rejected, and "b-1" filled for 10
    When the fill poller runs
    Then "ord-1" is FILLED with 10 shares and exactly 1 "order.filled" event is written
