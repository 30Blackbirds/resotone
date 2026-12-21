@US-R008
Feature: See and accept an invitation
  As an invited person, I want to see who invites me to what before I accept,
  so that I know what I agree to.

  Background:
    Given "the inviter" has an organisation with a project
    And "the inviter" invited me as an editor of the project

  @AC-1
  Scenario: The screen shows who invited me, to which project, with which role
    When I open the invitation link from my mail
    Then I see the heading "Join" with the organisation's name
    And I see that "the inviter" invited me to edit the project as an editor
    And I see my email on the invitation
    And the screen passes the accessibility check

  # Known gap, expected to fail until Studio does it: After accepting, Studio opens the projects overview, not the project in the editor.
  @AC-2 @fail
  Scenario: Accepting makes me a member and opens the project in the editor
    Given I have a confirmed account
    When I open the invitation link from my mail
    And I press "Accept and sign in"
    And I enter my password and press "Sign in and accept"
    Then I see the project open in the editor
    And I am an editor of the project

  # Known gap, expected to fail until Studio does it: After accepting, Studio opens the projects overview, not the project in the editor.
  @AC-3 @fail
  Scenario: A person with no account gives a name and password; the email is the invited one
    When I open the invitation link from my mail
    And I press "Accept and sign in"
    And I press "Create an account"
    Then the "Email" field holds my email and cannot be changed
    When I fill in my name and my password and press "Create account"
    Then I see the project open in the editor

  @AC-5
  Scenario: Single sign-on is offered and accepts through the provider
    Given "someone else" has a confirmed account
    When I open the invitation link from my mail
    And I press "Continue with single sign-on"
    And I sign in at the provider with my email
    And I press "Accept"
    Then I see the projects overview of the organisation of "the inviter"

  # Known gap, expected to fail until Studio does it: Studio warns that the invitation is for another address but offers no way to switch account.
  @AC-6 @fail
  Scenario: Signed in as someone else, Studio asks to switch account
    Given "someone else" has a confirmed account
    And "someone else" is signed in in this browser
    When I open the invitation link from my mail
    Then I am asked to switch account

  @AC-7
  Scenario: An expired invitation says so
    Given the invitation is past its lifetime
    When I open the invitation link from my mail
    Then I see "This invitation has expired"
    And I see no button "Accept and sign in"

  @AC-7
  Scenario: A withdrawn invitation says so
    Given "the inviter" withdrew the invitation
    When I open the invitation link from my mail
    Then I see "This invitation was withdrawn"
    And I see no button "Accept and sign in"

  @AC-7
  Scenario: An accepted invitation says it was used
    Given I accepted the invitation
    When I open the invitation link from my mail
    Then I see "This invitation was already accepted"
