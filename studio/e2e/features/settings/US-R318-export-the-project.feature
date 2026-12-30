@US-R318
Feature: Export the project
  As a project Admin, I want to export everything in the project, so that I
  have my own copy.

  @AC-2 @AC-3 @AC-9
  Scenario: The Admin who asked for an export downloads it, and nobody else
    Given I have an organisation with a project
    And my project has a file in the bin
    And "the editor" has the role "admin" in my project
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Danger zone" in the settings
    And I press "Export"
    Then I see "Export started"
    And the export is ready, with the day it is deleted
    And the screen passes the accessibility check
    When I download the export
    Then the archive has the project and its media files
    And "the editor" cannot download my export
