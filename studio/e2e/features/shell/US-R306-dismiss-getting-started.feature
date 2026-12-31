@US-R306
Feature: Dismiss Getting started and bring it back
  As a project member, I want to dismiss Getting started and still find it, so
  that the menu bar is quiet but the guide is not lost.

  @AC-1 @AC-2 @AC-3
  Scenario: Dismiss it and bring it back
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open "Getting started" from the menu bar
    And I press "Dismiss"
    Then I see "Getting started is in the Help menu"
    And the menu bar has no "Getting started"
    When I reload the page
    Then the menu bar has no "Getting started"
    When I choose "Getting started" in the Help menu
    Then I see "1 of 8 done"
    And the menu bar has "Getting started"
