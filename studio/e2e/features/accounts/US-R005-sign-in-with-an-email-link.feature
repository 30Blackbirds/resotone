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

  @AC-3
  Scenario: A used link says so and offers a new one
    Given I have a confirmed account
    And I open "Sign in"
    When I ask for a sign-in link for my email
    And I open the sign-in link from my mail
    Then I am signed in
    When I open the same link again
    Then I see "This link has expired or was already used"
    And I am offered a new sign-in link

  @AC-3
  Scenario: An expired link says so and is sent again
    Given I have a confirmed account
    And I open "Sign in"
    When I ask for a sign-in link for my email
    And my sign-in link is past its lifetime
    And I open the sign-in link from my mail
    Then I see "This link has expired or was already used"
    When I press "Send again"
    Then I see "Sent again. Check your email."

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

  @AC-4
  Scenario: An unknown email gets the same answers, and no mail
    Given I open "Sign in"
    When I ask for a sign-in link for an unknown email
    Then I see the heading "Check your email"
    And I see "It works for 15 minutes"
    When I press "Send again"
    Then I see "Sent again. Check your email."
    And nothing was mailed to that email

  @AC-7
  Scenario: "Send again" on "Check your email" mails a new link
    Given I have a confirmed account
    And I open "Sign in"
    When I ask for a sign-in link for my email
    And I press "Send again"
    Then I see "Sent again. Check your email."
    And I have received 2 sign-in mails
    And the screen passes the accessibility check
