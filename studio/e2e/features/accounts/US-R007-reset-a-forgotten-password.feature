@US-R007
Feature: Reset a forgotten password
  As an account holder, I want to reset my password through my email, so that
  I can get back in without help.

  @AC-1
  Scenario: "Send link" answers the same way whether or not the address has an account
    Given I have a confirmed account
    And I open "Forgot password"
    When I ask for a reset link for my email
    Then I see the heading "Check your email"
    And the answer names my email and says nothing about whether it has an account
    When I open "Forgot password"
    And I ask for a reset link for an unknown email
    Then the answer names that email and says nothing about whether it has an account
    And the screen passes the accessibility check

  @AC-2
  Scenario: The link opens "Choose a new password"
    Given I have a confirmed account
    And I asked for a reset link
    When I open the reset link from my mail
    Then I see the heading "Choose a new password"
    And I see the fields "New password" and "Repeat it"
    And the "New password" field says "At least 12 characters"
    And I see a button "Save password"
    And the screen passes the accessibility check

  @AC-3
  Scenario: Different or short passwords show a message and keep the form
    Given I have a confirmed account
    And I asked for a reset link
    When I open the reset link from my mail
    And I enter a new password of 14 characters and repeat a different one
    And I press "Save password"
    Then I see "The two passwords are not the same."
    And I see the heading "Choose a new password"
    When I enter a new password of 11 characters twice
    And I press "Save password"
    Then the "New password" field says "Use a password of at least 12 characters."
    And I see the heading "Choose a new password"

  @AC-4
  Scenario: After saving, the sign-in screen says the password changed
    Given I have a confirmed account
    And I asked for a reset link
    When I open the reset link from my mail
    And I enter a new password of 14 characters twice
    And I press "Save password"
    Then I am on the sign-in screen
    And I see "Password changed"
    And I can sign in with the new password

  @AC-5
  Scenario: A used or expired link says so and offers a new one
    Given I have a confirmed account
    And I asked for a reset link
    When I open the reset link from my mail
    And I enter a new password of 14 characters twice
    And I press "Save password"
    Then I am on the sign-in screen
    When I open the same link again
    And I enter a new password of 14 characters twice
    And I press "Save password"
    Then I see "This link has expired or was already used"
    And I see a button "Ask for a new link"
    Given I asked for a reset link
    And my reset link is past its lifetime
    When I open the reset link from my mail
    And I enter a new password of 14 characters twice
    And I press "Save password"
    Then I see "This link has expired or was already used"

  @AC-8
  Scenario: "Back to sign in" is on the first screen
    Given I open "Forgot password"
    When I press "Back to sign in"
    Then I am on the sign-in screen
