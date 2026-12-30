@US-R319
Feature: Duplicate the project
  As a project Admin, I want to copy a project, so that I can start a new one
  from a good setup.

  @AC-1 @AC-4 @AC-9
  Scenario: A project is duplicated without its content
    Given I have an organisation with a project
    And the project has two images and a published page with the first as its poster
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Danger zone" in the settings
    And I press "Duplicate"
    Then the dialog says "Media files are stored twice."
    And the dialog passes the accessibility check
    When the copy takes a while
    And I name the copy and duplicate the project
    Then the copy opens on how far it is
    And the screen passes the accessibility check
    And the copy is ready
    And the copy has the components of my project, and no pages or files

  @AC-5
  Scenario: A project is duplicated with its content
    Given I have an organisation with a project
    And the project has two images and a published page with the first as its poster
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Danger zone" in the settings
    And I press "Duplicate"
    And I choose to copy the content too
    And I name the copy and duplicate the project
    Then the copy is ready
    And the copy has the page as a draft, with its own copy of the poster
