@US-R133
Feature: Publish later
  As a publisher, I want to plan a publish on the clock of the project, so that
  the page goes live when I meant it to.

  @AC-5 @in-lisbon
  Scenario: A page is planned on the clock of the project, and keeps its moment
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    When I set the time zone of the site to "Copenhagen"
    And I open the page in the editor
    And I plan the page for 1 May next year at "09:00"
    Then the dialog says "Copenhagen time (Europe/Copenhagen), as set for the project"
    And the dialog passes the accessibility check
    When I press "Schedule" in the dialog
    Then I see "09:00, Copenhagen time"
    And the page is planned for 1 May next year at "07:00" in UTC
    When I set the time zone of the site to "Tokyo"
    And I open the page in the editor
    Then I see "16:00, Tokyo time"
    And the page is planned for 1 May next year at "07:00" in UTC
