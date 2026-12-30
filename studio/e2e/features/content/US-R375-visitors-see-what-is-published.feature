@US-R375
Feature: Keep the preview key away from visitors
  As a developer, I want the preview key to stay on the server and out of the
  browser of visitors, so that nobody reads drafts by guessing.

  @AC-5
  Scenario: A visitor who opens the preview address sees the published page
    Given I have an organisation with a project
    And the project has a page with a summary that is published
    And the page has another summary that is not published
    And the project's site is running
    When a visitor opens the preview address of the page without a token
    Then the visitor sees the published summary
    When a visitor opens the preview address of the page with a token somebody made up
    Then the visitor sees the published summary
