@US-R001
Feature: Create an account
  As a new person, I want to create an account with my name, email and a
  password, so that I can use Studio.

  @AC-1
  Scenario: The form asks for name, email and a password of at least 12 characters
    Given I open "Create an account"
    Then I see the fields "Name", "Email" and "Password"
    And the "Password" field says "At least 12 characters"
    And the screen passes the accessibility check

  @AC-2
  Scenario: A password shorter than 12 characters is refused and the form keeps what I typed
    Given I open "Create an account"
    When I fill in my name, my email and a password of 11 characters
    And I press "Create account"
    Then the "Password" field says "Use a password of at least 12 characters."
    And the "Name" field still holds my name
    And the "Email" field still holds my email
    And the screen passes the accessibility check

  @AC-6
  Scenario: The screen links to sign in and says an organisation comes once I am in
    Given I open "Create an account"
    Then I see "You can create an organisation once you are in"
    When I press "Sign in"
    Then I am on the sign-in screen
