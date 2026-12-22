@US-R151
Feature: Edit SEO defaults
  As an editor, I want to set the defaults a page falls back on, so that every
  page has a title, a description and a share image.

  Background:
    Given I have an organisation with a project
    And the project has the general settings component

  @AC-1
  Scenario: The SEO defaults tab shows the title pattern, the description and the share image
    Given the project has the SEO defaults component
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    And I open the tab "SEO defaults"
    Then the tab shows the fields "Title pattern, Default description and Default share image"
    And the field "Default description" says "Used when a page has no description of its own"

  @AC-2
  Scenario: Save and Publish store the SEO defaults
    Given the project has the SEO defaults component
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    And I open the tab "SEO defaults"
    And I fill in the SEO defaults
    And I press "Save"
    Then Studio says "Saved as draft"
    When I press "Publish"
    Then Studio says "Published"
    And the SEO defaults are published

  @AC-5
  Scenario: The share image is chosen in the media library
    Given the project has the SEO defaults component
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    And I open the tab "SEO defaults"
    And I press "Choose a file" in the field "Default share image"
    Then the media library opens to choose a file

  @AC-6
  Scenario: Without an SEO defaults component there is no such tab
    Given I am signed in in this browser
    And I open the project
    When I open Global settings
    Then there is no tab "SEO defaults"
