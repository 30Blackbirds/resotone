@US-R330
Feature: Add a webhook
  As a developer, I want to add a webhook, so that Resotone calls my build
  service or another system when content changes.

  @AC-1 @AC-2 @AC-10
  Scenario: Add a build hook
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Webhooks" in the settings
    Then I see "Resotone calls these addresses when content changes"
    And I see "No webhooks yet"
    When I press "Add webhook"
    Then the dialog passes the accessibility check
    When I add the build hook "Site build"
    Then I see "Webhook added"
    And the webhook "Site build" says "Build hook" and "No calls yet"
    And the screen passes the accessibility check
