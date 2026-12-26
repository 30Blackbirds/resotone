@US-R015
Feature: A second sign-in step for powerful roles
  As the person responsible for an installation, I want people in powerful
  roles to have used a second sign-in step, so that a stolen password or
  mailbox alone does not change what the public sees.

  Background:
    Given I own an organisation where a second sign-in step is required
    And I am signed in without the second step

  @AC-9 @strict
  Scenario: I am asked for the step, use it, and come back to where I was
    When I open "Organisation"
    Then I see the heading "Second sign-in step needed"
    And the screen passes the accessibility check
    When I press "Continue to sign-in"
    And I sign in at the provider with a second step
    Then I am on my organisation's page and can use it

  @AC-10 @strict
  Scenario: The provider sends me back without the step
    When I open "Organisation"
    And I press "Continue to sign-in"
    And I sign in at the provider without a second step
    Then I see "You came back without a second step that counts here"
    When I press "Try again"
    And I sign in at the provider with a second step
    Then I am on my organisation's page and can use it
