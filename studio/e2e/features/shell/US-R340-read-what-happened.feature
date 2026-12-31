@US-R340
Feature: Read what happened in the project
  As a project member, I want a feed of what changed and who did it, so that I
  know the state of the project.

  @AC-1 @AC-3
  Scenario: Read the feed
    Given I have an organisation with a project
    And the project has a published page with unpublished changes
    And I am signed in in this browser
    And I open the project
    When I open "Activity" from the menu bar
    Then the first row of today says that I saved the page, which is "Changed"
    And the dialog passes the accessibility check
