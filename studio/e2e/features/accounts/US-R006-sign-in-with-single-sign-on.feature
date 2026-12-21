@US-R006
Feature: Sign in with single sign-on
  As a person in an installation with single sign-on, I want to continue with
  the organisation's identity provider, so that I do not need a separate
  password.

  @AC-1
  Scenario: Single sign-on is offered on the sign-in and invitation screens when configured
    Given I open "Sign in"
    Then I see a button "Continue with single sign-on"
    Given "the inviter" has an organisation with a project
    And "the inviter" invited me as an editor of the project
    When I open the invitation link from my mail
    Then I see a button "Continue with single sign-on"

  @AC-1 @bare
  Scenario: Single sign-on is not offered when the operator has not configured it
    Given I open "Sign in"
    Then I see no button "Continue with single sign-on"

  @AC-2
  Scenario: The provider says who I am and Studio opens my projects overview
    Given "the inviter" has an organisation with a project
    And "the inviter" invited me as an editor of the project
    And I joined through the invitation with single sign-on
    And I log out
    When I press "Continue with single sign-on"
    And I sign in at the provider with my email
    Then I see the projects overview of the organisation of "the inviter"

  @AC-4
  Scenario: Cancelling at the provider returns to the sign-in screen with a message
    Given I open "Sign in"
    When I press "Continue with single sign-on"
    And I cancel at the provider
    Then I am on the sign-in screen
    And I see "The login service said no"

  @AC-5
  Scenario: Switching organisation is a menu in Studio, not a new sign-in
    Given "the inviter" has two organisations with a project each
    And "the inviter" invited me as an editor in both organisations
    And I joined both organisations through single sign-on
    When I switch to the other organisation in the menu bar
    Then I see the projects overview of the other organisation
    And I did not go back to the provider
