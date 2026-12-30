@US-R310
Feature: Change the project's basics
  As a project Admin, I want to change the project's name and its content
  defaults, so that the project behaves as I want.

  @AC-1 @AC-8
  Scenario: Rename the project
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    Then the screen passes the accessibility check
    When I give the project another name
    And I save the settings
    Then the menu bar shows the project's new name
