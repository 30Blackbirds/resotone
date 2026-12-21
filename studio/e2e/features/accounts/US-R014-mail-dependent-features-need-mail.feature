@US-R014
Feature: Mail-dependent features need mail
  As an installation operator, I want Studio to behave sensibly when the
  installation cannot send mail, so that people are not left waiting for a mail
  that never comes.

  @AC-2 @bare
  Scenario: Without mail the link button is hidden and mail screens explain why
    Given I open "Sign in"
    Then I see no button "Email me a sign-in link"
    And I see no button "Forgot password"
    When I open "Forgot password"
    Then I am told the administrator must set up email
    When I open "Create an account"
    Then I see "Ask an administrator to invite you"
