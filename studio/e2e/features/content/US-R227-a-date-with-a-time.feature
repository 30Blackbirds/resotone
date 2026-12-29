@US-R227
Feature: A date with a time
  As an editor, I want to type the time of a concert as the clock there shows
  it, so that the site gets the right moment wherever I am.

  @AC-4 @in-lisbon
  Scenario: The time is typed on the clock of the project, and the site gets the moment
    Given I have an organisation with a project
    And the project has a page with the time of a concert
    And I am signed in in this browser
    And I open the project
    When I set the time zone of the site to "Copenhagen"
    And I open the page in the editor
    Then the concert says "Copenhagen time (Europe/Copenhagen), as set for the project"
    When I type "2027-01-15T19:30" as the time of the concert
    And I press "Publish"
    Then Studio says "Published"
    And the site gets "2027-01-15T18:30:00.000Z" as the time of the concert
    And the screen passes the accessibility check
    When I set the time zone of the site to "Tokyo"
    And I open the page in the editor
    Then the time of the concert is "2027-01-16T03:30"
    And the site gets "2027-01-15T18:30:00.000Z" as the time of the concert

  @AC-4 @in-lisbon
  Scenario: A project with no time zone shows my own, and says so
    Given I have an organisation with a project
    And the project has a page with the time of a concert
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    Then the concert says "Your own time zone: Lisbon (Europe/Lisbon). The project has no time zone"
