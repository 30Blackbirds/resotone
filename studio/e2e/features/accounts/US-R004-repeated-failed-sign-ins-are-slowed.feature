@US-R004
Feature: Repeated failed sign-ins are slowed
  As an installation operator, I want repeated failed sign-ins to be slowed or
  blocked, so that passwords cannot be guessed.

  # The stack allows 3 failed sign-ins per account (RESONANS_LIMIT_SIGNIN_ACCOUNT).
  @AC-2
  Scenario: A throttled sign-in shows the wait, the same for known and unknown emails
    Given I have a confirmed account
    And I open "Sign in"
    When I sign in with my email and the wrong password 4 times
    Then I see "Too many attempts. Try again in"
    When I sign in with my email and password
    Then I see "Too many attempts. Try again in"
    When I sign in with an unknown email and a wrong password 4 times
    Then I see "Too many attempts. Try again in"
