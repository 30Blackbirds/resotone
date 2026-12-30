@US-R321
Feature: Project settings are read by everybody and saved page by page
  As a project member, I want Project settings to show what I may change and
  nothing I may not, so that I do not try things that fail.

  @AC-3 @AC-4
  Scenario: Leaving a page with a change asks first
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I give the project another name
    And I press "Languages"
    Then the dialog says "Discard unsaved changes?"
    And the dialog passes the accessibility check

  @AC-1
  Scenario: An Editor reads the settings and changes nothing
    Given I have an organisation with a project
    And "the editor" has the role "editor" in my project
    And "the editor" is signed in in this browser
    And I open the project
    When I press "Project settings"
    Then I read the project's settings
    And the settings have the pages "Project, Preview, Languages, Media"
    When I go to "Preview" in the settings
    Then I see "Only an Admin or a Developer can change these settings"
    And the settings have nothing to change
    And the screen passes the accessibility check
