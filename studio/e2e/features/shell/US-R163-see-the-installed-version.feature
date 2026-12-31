@US-R163
Feature: See the installed version
  As a signed-in person, I want to see which version is running, so that I can
  quote it in a report.

  @AC-4
  Scenario: The version can be selected
    Given I have an organisation with a project
    And I am signed in in this browser
    When I open "Projects"
    Then I can select the version at the foot of the Help menu
