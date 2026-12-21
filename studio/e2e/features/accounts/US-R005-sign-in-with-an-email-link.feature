@US-R005
Feature: Sign in with an email link
  As an account holder, I want to receive a sign-in link by email, so that I
  can get in without typing a password.

  @AC-1
  Scenario: Asking for a link shows "Check your email" and its lifetime
    Given I have a confirmed account
    And I open "Sign in"
    When I ask for a sign-in link for my email
    Then I see the heading "Check your email"
    And I see "It works for 15 minutes"
    And the screen passes the accessibility check

  @AC-2
  Scenario: Opening the link signs me in and opens the projects overview
    Given I have an organisation with a project
    And I open "Sign in"
    When I ask for a sign-in link for my email
    And I open the sign-in link from my mail
    Then I see the projects overview of my organisation

  # Known gap, expected to fail until Studio does it: The sign-in link page offers only "Back to sign in", not a new link.
  @AC-3 @fail
  Scenario: An expired or used link says so and offers a new one
    Given I have a confirmed account
    And I open "Sign in"
    When I ask for a sign-in link for my email
    And I open the sign-in link from my mail
    Then I am signed in
    When I open the same link again
    Then I see "This link has expired or was already used"
    And I am offered a new sign-in link
    When I log out
    And I open "Sign in"
    And I ask for a sign-in link for my email
    And my sign-in link is past its lifetime
    And I open the sign-in link from my mail
    Then I see "This link has expired or was already used"
    And I am offered a new sign-in link

  @AC-5
  Scenario: "Back to sign in" returns to the sign-in screen
    Given I have a confirmed account
    And I open "Sign in"
    When I ask for a sign-in link for my email
    And I press "Back to sign in"
    Then I am on the sign-in screen

  @AC-6
  Scenario: An installation that can send mail offers a sign-in link
    Given I open "Sign in"
    Then I see a button "Email me a sign-in link"

  @AC-6 @bare
  Scenario: An installation that cannot send mail offers no sign-in link
    Given I open "Sign in"
    Then I see no button "Email me a sign-in link"
