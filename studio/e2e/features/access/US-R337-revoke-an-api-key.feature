@US-R337
Feature: Revoke an API key
  As a project Admin or developer, I want to revoke a key, so that a leaked or
  unused key stops working.

  @AC-1 @AC-2 @AC-3
  Scenario: Revoke a key that a site uses
    Given I have an organisation with a project
    And the project has a published key "Production"
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "API keys" in the settings
    Then the delivery API answers the key with 200
    When I press "Revoke Production"
    Then the dialog says "Revoke Production?"
    And the dialog says "Sites that use this key stop getting content"
    And the dialog passes the accessibility check
    When I confirm "Revoke"
    Then I see "Key revoked"
    And I see "No keys yet"
    And the delivery API answers the key with 401
