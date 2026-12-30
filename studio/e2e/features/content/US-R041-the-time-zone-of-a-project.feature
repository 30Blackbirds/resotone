@US-R041
Feature: The time zone of a project
  As a developer, I want to choose the time zone of a project, so that everyone
  who works on it reads and types times on the same clock.

  @AC-12 @in-lisbon
  Scenario: I choose a time zone by its city, and am told what that does
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I look for the time zone "copen" in the settings of the site
    Then the screen passes the accessibility check
    When I choose the time zone "Copenhagen"
    Then I see "No stored time is changed"
    And I see "what is 19:30 in Lisbon is shown as 20:30 in Copenhagen"
    When I save the settings of the site
    And I reload the page
    Then the time zone of the site is "Copenhagen"
