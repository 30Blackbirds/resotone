@US-R342
Feature: Filter the activity
  As a project member, I want to filter the feed, so that I only see what I
  care about.

  @AC-1 @AC-3 @AC-7
  Scenario: Filter by kind, and see my own
    Given I have an organisation with a project
    And the project has a published page with unpublished changes
    And I am signed in in this browser
    And I open the project
    When I open "Activity" from the menu bar
    And I choose the kind "Media" in Activity
    Then I see "Nothing here"
    When I choose the kind "Pages" in Activity
    And I press the tab "Mine"
    Then the first row of today says that I saved the page, which is "Changed"
    And every tab in Activity is whole in a window 320 wide
