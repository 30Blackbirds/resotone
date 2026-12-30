@US-R316
Feature: Remove a member from the project
  As a project Admin, I want to remove someone from the project, so that a
  person who left loses access to it.

  @AC-2
  Scenario: A removed member cannot open the project
    Given I have an organisation with a project
    And "the editor" has the role "editor" in my project
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Members and roles" in the settings
    And I remove "the editor" from the project
    Then the dialog says "Their drafts and comments stay in it"
    And the dialog passes the accessibility check
    When I confirm "Remove from project"
    Then I see "Member removed"
    And "the editor" has no role in my project
