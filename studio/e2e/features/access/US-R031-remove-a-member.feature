@US-R031
Feature: Remove a member or leave the organisation
  As an organisation admin or owner, I want to remove a person, so that access
  ends cleanly.

  @AC-5
  Scenario: Studio returns to the projects when the person was removed
    Given "the inviter" has an organisation with a project
    And the project has a page that is a draft
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    And the page is in Content as "Draft"
    When "the inviter" removes me from the organisation
    And I press the page in Content
    Then I see "You are not in an organisation yet"
    And I do not see the organisation of "the inviter"

  @AC-7 @fail
  Scenario: Removing a member asks first, saying what is lost and what is kept
    # Known gap: Members lists people, and has no Remove.
    Given "the inviter" has an organisation with a project
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And "the inviter" is signed in in this browser
    When I press "Members"
    And I press "Remove"
    Then the dialog says "loses access"
    And the dialog says "API keys they created keep working"
    And the dialog passes the accessibility check
