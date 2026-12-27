@US-R382
Feature: Turn on single sign-on
  As an installation administrator, I want to connect an OIDC provider, so
  that people sign in through it.

  @AC-4 @provider-down
  Scenario: With the provider down the button says so and a password still works
    Given I have a confirmed account
    And I open "Sign in"
    When I press "Continue with single sign-on"
    Then I am on the sign-in screen
    And I see "Single sign-on does not work right now"
    And the screen passes the accessibility check
    When I sign in with my email and password
    Then I am signed in
