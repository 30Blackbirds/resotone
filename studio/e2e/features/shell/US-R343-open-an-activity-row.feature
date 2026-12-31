@US-R343
Feature: Open what an activity row is about
  As a project member, I want a click on a row to take me to the thing, so
  that I can look at it.

  @AC-1
  Scenario: Open a publish
    Given I have an organisation with a project
    And the project has a published page with unpublished changes
    And I am signed in in this browser
    And I open the project
    When I open "Activity" from the menu bar
    And I open the row that says that I published the page
    Then History is open at the version that was published
    And the screen passes the accessibility check
    When I go back in the browser
    Then the first row of today says that I saved the page, which is "Changed"
