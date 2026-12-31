@US-R346
Feature: Export the activity
  As a project member, I want to read further back and keep a file, so that I
  can check what happened earlier.

  @AC-3
  Scenario: Export respects the filter
    Given I have an organisation with a project
    And the project has a page that is published
    And I have a receiver
    And the project has the build hook "Site build" to my receiver
    And I am signed in in this browser
    And I open the project
    When I open "Activity" from the menu bar
    And I choose the kind "Webhooks" in Activity
    Then I get "activity.csv" with only my webhook "Site build" when I press "Export"
