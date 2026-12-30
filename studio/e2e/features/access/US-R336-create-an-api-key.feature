@US-R336
Feature: Create an API key
  As a project Admin or developer, I want to create a read-only key with a name
  and an access, so that a site can read content and nothing else.

  Background:
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    And I press "Project settings"
    And I go to "API keys" in the settings

  @AC-1 @AC-2 @AC-3
  Scenario: Create a preview key and see it once
    Then I see "No keys yet"
    And the screen passes the accessibility check
    When I press "New key"
    Then the dialog passes the accessibility check
    When I name the key "Preview" and choose "Drafts and published"
    And I press "Create"
    Then I am shown a key that starts with "rk_prv_"
    And the dialog says "You cannot see this again"
    And the dialog passes the accessibility check
    And the delivery API answers the key with 200
    When I press "Done"
    Then the keys list "Preview" with "Drafts and published" and the key masked
    And the key I was shown is nowhere on the screen
    And the screen passes the accessibility check
