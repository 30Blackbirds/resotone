@US-R315
Feature: Set project members' roles
  As a project Admin, I want to give each member a project role, so that people
  can do what they should and no more.

  @AC-3
  Scenario: Make a member Publisher
    Given I have an organisation with a project
    And "the editor" has the role "editor" in my project
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Members and roles" in the settings
    Then the screen passes the accessibility check
    When I choose the role "Publisher" for "the editor"
    And I save the settings
    Then "the editor" has the role of a "publisher" in my project
