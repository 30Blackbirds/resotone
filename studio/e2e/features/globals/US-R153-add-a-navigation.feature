@US-R153
Feature: Add a navigation
  As an administrator, I want to add a navigation, so that the site can have
  as many menus as it needs.

  Background:
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    And I open Global settings

  @AC-1
  Scenario: Add navigation asks for a name and says what it is for
    When I press "Add navigation"
    Then the dialog "Add navigation" asks for "Name" with the hint "A new navigation component. The site asks for it by name in the delivery API"
    And the dialog passes the accessibility check

  @AC-2
  Scenario: Add creates the navigation and its tab appears
    When I press "Add navigation"
    And I type the name of a new navigation
    And I press "Add" in the dialog
    Then the dialog "Add navigation" is closed
    And a tab for the new navigation is open

  @AC-3
  Scenario: Cancel closes without creating
    When I press "Add navigation"
    And I type the name of a new navigation
    And I press "Cancel" in the dialog
    Then the dialog "Add navigation" is closed
    And there is no tab for the new navigation

  @AC-3
  Scenario: Esc closes without creating
    When I press "Add navigation"
    And I type the name of a new navigation
    And I close the window
    Then the dialog "Add navigation" is closed
    And there is no tab for the new navigation
