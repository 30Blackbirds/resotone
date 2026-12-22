@US-R154
Feature: Rename a navigation
  As an administrator, I want to rename a navigation, so that its name says
  what it is for.

  Background:
    Given I have an organisation with a project
    And the project has a navigation
    And I am signed in in this browser
    And I open the project
    And I open Global settings

  @AC-1
  Scenario: Rename opens a dialog with the current name
    When I press "Rename"
    Then the rename dialog holds the current name
    When I type a new name for the navigation
    And I press "Rename" in the dialog
    And I press "Rename anyway" in the dialog
    Then the navigation has its new name

  @AC-2
  Scenario: Studio warns that the site asks for the navigation by name, and needs a second click
    When I press "Rename"
    And I type a new name for the navigation
    And I press "Rename" in the dialog
    Then I see "The site asks for this navigation by name. Change the site as well, or it will stop finding it."
    And the navigation still has its old name
    And I see a button "Rename anyway"
