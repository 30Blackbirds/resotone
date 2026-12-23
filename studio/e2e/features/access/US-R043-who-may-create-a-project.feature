@US-R043
Feature: Create a project
  As an organisation admin or owner, I want to create a project, so that a new
  site has its own content and people.

  @AC-13
  Scenario: A member of the organisation is not offered New project
    Given "the inviter" has an organisation with a project
    And "the inviter" gave me the role "admin" in the project
    And I accepted the invitation
    And I am signed in in this browser
    Then I see the projects overview of the organisation of "the inviter"
    And I see no button "New project"
    And the screen passes the accessibility check
    When I open the New menu
    Then the New menu does not have "Project"

  @AC-13
  Scenario: The owner of the organisation is offered New project
    Given I have an organisation with a project
    And I am signed in in this browser
    Then I see a button "New project"
    When I open the New menu
    Then the New menu has "Project"
