@US-R011
Feature: Manage my account
  As a signed-in person, I want to change my name, email, password and
  language, so that my account stays correct.

  @AC-1
  Scenario: The user menu shows my name, "My account" and the language
    Given I have an organisation with a project
    And I am signed in in this browser
    When I open the user menu
    Then the menu is headed with my name
    And the menu has "My account"
    And the menu has "Language: English"

  @AC-2
  Scenario: "My account" changes my name
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open "My account"
    When I change my name and press "Save changes"
    Then the menu bar shows my new name
    And the screen passes the accessibility check

  @AC-3
  Scenario: A new email is confirmed at the new address; the old one counts until then
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open "My account"
    When I change my email, enter my current password and press "Save changes"
    Then my account still shows my old email
    And it shows the new address as not confirmed yet
    When I open the address change link sent to the new address
    And I open "My account"
    Then my account shows the new email

  @AC-4
  Scenario: Changing the password asks for the current one and offers to sign out elsewhere
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open "My account"
    When I type a new password
    Then I am asked for my current password
    And I see "Sign out everywhere else"

  @AC-5
  Scenario: The language is the language of Studio's own interface, and follows the account
    Given I have an organisation with a project
    And I am signed in in this browser
    When I open the user menu
    And I press "Language: English"
    And I choose "Dansk" as the language of Studio
    Then Studio is in Danish
    And the screen passes the accessibility check
    When I reload the page
    Then Studio is in Danish

  @AC-6
  Scenario: For single sign-on the screen says which fields belong to the provider
    Given "the inviter" has an organisation with a project
    And "the inviter" invited me as an editor of the project
    And I open "Sign in"
    And I press "Continue with single sign-on"
    And I sign in at the provider with my email
    Then I see the project open in the editor
    When I open "My account"
    Then I see "Your account is managed by your sign-in provider"
