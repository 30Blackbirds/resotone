@US-R010
Feature: Log out
  As a signed-in person, I want to log out, so that nobody else can use my
  session.

  Background:
    Given I have an organisation with a project
    And I am signed in in this browser

  @AC-1
  Scenario: "Log out" is in the user menu and in the command palette under Actions
    When I open the user menu
    Then the menu has "Log out"
    When I close the menu
    And I open the command palette
    Then the palette lists "Log out" under "Actions"

  @AC-2
  Scenario: Logging out ends the session and shows the sign-in screen
    When I log out
    Then I am on the sign-in screen
    And my old session no longer works

  @AC-3
  Scenario: Going back does not show private screens
    When I log out
    And I go back in the browser
    Then I do not see my projects
    And I am on the sign-in screen
