@US-R155
Feature: Save and publish global settings
  As an editor, I want global settings to be a draft until they are
  published, so that the site changes only when I mean it to.

  @AC-1
  Scenario: Save says "Saved as draft"
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    And I open Global settings
    When I fill in the site name
    And I press "Save"
    Then Studio says "Saved as draft"
    And the general settings are saved as a draft through the API

  @AC-2
  Scenario: Publish says "Published" and the API returns the new values
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    And I open Global settings
    When I fill in the site name and the footer text
    And I press "Publish"
    Then Studio says "Published"
    And the API returns the new published values

  @AC-3
  Scenario: An editor sees Save only
    Given "the inviter" has an organisation with a project
    And the project has the general settings component
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then I see a button "Save"
    And I see no button "Publish"

  @AC-4
  Scenario: An empty required field blocks Publish, not Save
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    And I open Global settings
    When I fill in the site name
    And I press "Save"
    Then Studio says "Saved as draft"
    When I press "Publish"
    Then Studio says "Fix this before publishing"
    And the general settings are saved as a draft through the API

  @AC-9
  Scenario: Closing the window with unsaved changes asks first
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    And I open Global settings
    When I fill in the site name
    And I close the window
    Then I see "Keep editing"

  @AC-10
  Scenario: A failed save keeps the changes and says so
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    And I open Global settings
    And saving fails
    When I fill in the site name
    And I press "Save"
    Then Studio says "Could not save, your changes are kept"
    And the site name still holds what I typed
