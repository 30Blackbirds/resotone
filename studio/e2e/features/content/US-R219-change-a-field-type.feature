@US-R219
Feature: Change the type of a field that has values
  As a developer, I want to change a field's type and see first what would be
  lost, so that I never lose content by surprise.

  @AC-2 @AC-3
  Scenario: Values that fit follow, and the rest is removed after I confirm it
    Given I have an organisation with a project
    And the project has two published releases, and the year of one is not a number
    And I am signed in in this browser
    And I open the project
    When I change the year to "Number" and save
    Then the dialog says which year is removed
    And the dialog passes the accessibility check
    When I press "Cancel" in the dialog
    Then the site still gets both years as text
    When I press "Save"
    And I press "Remove 1 value and save" in the dialog
    Then the site gets the year that fits as a number, and none for the other
