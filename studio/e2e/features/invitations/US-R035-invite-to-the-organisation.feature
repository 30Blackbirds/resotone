@US-R035
Feature: Invite to the organisation
  As an organisation admin or owner, I want to invite a person by email, with a
  role and project grants, so that they arrive with the right access.

  @AC-1 @AC-9
  Scenario: "Invite member" sends the invitation and shows the person as invited
    Given "the inviter" has an organisation with a project
    And "the inviter" is signed in in this browser
    When "the inviter" invites me as an editor of the project on the members page
    Then I see "Invitation sent"
    And the members page shows me as invited, as an editor of the project of "the inviter"
    And I have received 1 invitation mails
    And the screen passes the accessibility check
