@US-R041
Feature: Open a project
  As a project member, I want to open a project, so that I can work in its
  editor.

  @AC-1
  Scenario: A project opens on its home page in the editor
    Given I have an organisation with a project
    And the project has a page that is published
    And that page is chosen as the home page
    And I am signed in in this browser
    When I click the project on the projects overview
    Then its home page is open in the editor
    And the menu bar names my organisation and the project
