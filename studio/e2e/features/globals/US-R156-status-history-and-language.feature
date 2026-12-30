@US-R156
Feature: Status, history and language in Global settings
  As an editor, I want to see the state of each global component, its
  history and its languages, as for a page.

  @AC-2
  Scenario: Each tab has a status lamp
    Given I have an organisation with a project
    And the project has the general settings component
    And the general settings have changes that are not published
    And the project has a navigation
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then the tab "General" shows the lamp "Changed"
    And the tab of the navigation shows the lamp "Not saved yet"
    When I press "Publish"
    Then the tab "General" shows the lamp "Published"

  @AC-3
  Scenario: History lists the versions and restores one
    Given I have an organisation with a project
    And the project has the general settings component
    And the general settings have changes that are not published
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then the site name is the changed one
    When I open the history
    And I restore the first version
    Then the site name is the published one

  @AC-4
  Scenario: A language menu chooses the language of translated fields
    Given I have an organisation with a project
    And the project has a global component with a translated field
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    And I choose "English" in the language menu
    Then the field "Tagline" shows only the language "en"

  @AC-5
  Scenario: Discard changes goes back to what is published
    Given I have an organisation with a project
    And the project has the general settings component
    And the general settings have changes that are not published
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then the site name is the changed one
    When I open the publishing menu
    And I choose "Discard changes" in the publishing menu
    And I press "Discard changes" in the dialog
    Then the site name is the published one
