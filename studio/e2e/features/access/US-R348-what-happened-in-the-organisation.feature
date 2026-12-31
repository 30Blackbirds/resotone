@US-R348
Feature: See what happened in the organisation
  As an owner or admin of an organisation, I want to see what happened to its
  projects and its people, so that I can follow what others did.

  @AC-1 @AC-3 @AC-4 @AC-6 @AC-7
  Scenario: Somebody declined an invitation
    Given I have an organisation with a project
    And somebody declined my invitation to the organisation
    And I am signed in in this browser
    When I open "Organisation"
    And I press the tab "What happened"
    Then I see the heading "What happened"
    And the first row of today says that someone declined my invitation, with no address
    And I see "Kept for 90 days on this installation. What happens inside a project is in its own Activity"
    And the screen passes the accessibility check
    When I reload the page
    And I choose the kind "Projects" on the organisation's page
    Then the only row says that I created the project

  @AC-2
  Scenario: A member has no tab
    Given "the inviter" has an organisation with a project
    And "the inviter" invited me as an editor of the project
    And I accepted the invitation
    And I am signed in in this browser
    When I open "Organisation"
    Then I see "Only an organisation admin sees who they are."
    And the page has no tabs
