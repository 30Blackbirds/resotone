@US-R110
Feature: Switch pages in the page tree
  As an editor, I want a tree of the project's documents, so that I can open
  any page.

  @AC-3 @AC-12
  Scenario: A folder is made in the page tree, and opens and closes
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I make a folder in the page tree
    Then the dialog passes the accessibility check
    When I press "Create"
    Then the page tree shows the folder, open and empty
    And the screen passes the accessibility check

  @AC-13
  Scenario: A long page tree scrolls in its own panel
    Given I have an organisation with a project
    And the project has a page that is a draft
    And the project has 40 more pages
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    Then the page tree scrolls, and the editor does not
