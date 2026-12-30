@US-R311
Feature: Set the preview addresses
  As a developer, I want to list the addresses the editor can show my site from,
  so that editors see drafts on the real site.

  @AC-2 @AC-6 @AC-7
  Scenario: An address added in Project settings is what the editor shows
    Given I have an organisation with a project
    And the project has a page with a summary that is published
    And the project's site is running
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then the editor says "No preview address is set"
    When I press "Set a preview address" over the page
    And I add the address of the site as "Production"
    Then the preview settings say "Saved"
    And the screen passes the accessibility check
    When I close the window
    Then the site shows the summary inside the editor
