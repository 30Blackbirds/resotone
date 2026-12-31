@US-R347
Feature: See the project's usage
  As a project Admin, I want to see what the project uses on this
  installation, so that I know whether it grows.

  @AC-2 @AC-3 @AC-4 @AC-5
  Scenario: Pick a figure and change the period
    Given I have an organisation with a project
    And the project has an image
    And I am signed in in this browser
    And I open the project
    And I open "Activity" from the menu bar
    When I press the tab "Usage"
    Then Usage is of this month so far, with "API requests per day"
    And the dialog passes the accessibility check
    When I choose the figure "Media storage", which says "1 file"
    Then the chart of Usage is "Media storage per day"
    When I choose the period "Last month"
    Then the figure "Media storage" says "Not counted"
    When I choose the period "Last 12 months"
    Then the chart of Usage is "Media storage per month"
