@US-R344
Feature: Act on what is waiting
  As a project member, I want a list of what needs someone now, so that open
  work gets done.

  @AC-1 @AC-2 @AC-3 @AC-7
  Scenario: Retry a build that failed, and review a changed page
    Given I have an organisation with a project
    And I have a receiver
    And the build hook "Site build" of the project failed a while ago
    And the project has a published page with unpublished changes
    And I am signed in in this browser
    And I open the project
    When I open "Activity" from the menu bar
    Then I see "Site build, 502"
    And the dialog passes the accessibility check
    When I press "Retry: Site build"
    Then I see "Build hook sent again"
    And no build is waiting
    When I press "Review changes"
    Then the changed page is open in the editor
