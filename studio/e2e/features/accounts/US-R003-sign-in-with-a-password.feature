@US-R003
Feature: Sign in with a password
  As an account holder, I want to sign in with my email and password, so that
  I can reach my organisations.

  @AC-1
  Scenario: The sign-in screen offers every way in
    Given I open "Sign in"
    Then I see the heading "Sign in"
    And I see "to Resotone"
    And I see the fields "Email" and "Password"
    And I see a button "Sign in"
    And I see a button "Email me a sign-in link"
    And I see a button "Forgot password"
    And I see a button "Create an account"
    And the screen passes the accessibility check

  @AC-2
  Scenario: A correct sign-in opens the projects overview of my organisation
    Given I have an organisation with a project
    And I open "Sign in"
    When I sign in with my email and password
    Then I see the projects overview of my organisation
    And the screen passes the accessibility check

  @AC-3
  Scenario: A wrong email and a wrong password give the same message
    Given I have a confirmed account
    And I open "Sign in"
    When I sign in with my email and the wrong password
    Then I see "Wrong email or password."
    And I am on the sign-in screen
    When I sign in with an unknown email and a password
    Then I see "Wrong email or password."
    And I am on the sign-in screen

  @AC-4
  Scenario: An unconfirmed account is not signed in and can have the link again
    Given I signed up but did not confirm my address
    And I open "Sign in"
    When I sign in with my email and password
    Then I see "Wrong email or password."
    And I see "Have you not confirmed your address yet?"
    And I am on the sign-in screen
    When I press "Send the link again"
    Then I see "a new link is on its way"
    And I have received 2 confirmation mails

  @AC-8
  Scenario: Another person's state is not reused after signing in on the same browser
    Given "someone else" has an organisation with a project
    And I have a confirmed account
    And "someone else" is signed in in this browser
    When I log out
    And I sign in with my email and password
    Then I am signed in
    And I do not see the organisation of "someone else"
