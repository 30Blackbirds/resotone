@US-R016
Feature: Codes from an app for Resotone's own accounts
  As a person with a Resotone account in a powerful role, I want to confirm my
  sign-in with a code from an app, so that I can work where a second sign-in
  step is required without single sign-on.

  @AC-8 @strict
  Scenario: I set up an app for a role that needs it, and come back
    Given I have a confirmed account
    And I am signed in in this browser
    When I press "New organisation"
    And I press "Set up an app"
    Then the dialog says "First enter your password again."
    And the dialog passes the accessibility check
    When I set up an app with my password
    Then I see ten recovery codes
    And the dialog passes the accessibility check
    When I press "I have saved them"
    And I press "New organisation"
    Then I can create an organisation

  @AC-9
  Scenario: I sign in with a code from my app
    Given I have a confirmed account with an app set up
    And I open "Sign in"
    When I sign in with my email and password
    Then I see the heading "Enter your code"
    And the screen passes the accessibility check
    When I enter a code from my app
    And I press "Sign in"
    Then I am signed in

  @AC-10
  Scenario: I sign in with a recovery code
    Given I have a confirmed account with an app set up
    And I open "Sign in"
    When I sign in with my email and password
    And I press "Use a recovery code instead"
    And I enter one of my recovery codes
    And I press "Sign in"
    Then I am signed in
