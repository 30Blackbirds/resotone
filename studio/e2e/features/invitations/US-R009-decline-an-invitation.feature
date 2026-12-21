@US-R009
Feature: Decline an invitation
  As an invited person, I want to decline an invitation, so that it is closed.

  Background:
    Given "the inviter" has an organisation with a project
    And "the inviter" invited me as an editor of the project

  @AC-1
  Scenario: "Decline" after "Not you?" closes the invitation
    When I open the invitation link from my mail
    Then I see "Not you?"
    When I press "Decline"
    Then I see the heading "Invitation declined"
    And the screen passes the accessibility check

  @AC-2
  Scenario: A declined invitation cannot be accepted later
    When I open the invitation link from my mail
    And I press "Decline"
    Then I see the heading "Invitation declined"
    When I open the invitation link from my mail
    Then I see "This invitation was declined"
    And I see no button "Accept and sign in"

  # Known gap, expected to fail until Studio does it: Studio has no list of pending invitations (US-R037).
  @AC-4 @fail
  Scenario: A signed-in person with memberships declines from the pending list
    Given I have an organisation with a project
    And I am signed in in this browser
    When I open my pending invitations
    And I decline the invitation of "the inviter"
    Then the invitation of "the inviter" is no longer pending
