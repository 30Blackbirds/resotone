@US-R116
Feature: Move, duplicate or delete a component
  As an editor, I want to reorder, copy and remove components, so that I can
  shape the page.

  @AC-2
  Scenario: A grid is duplicated with the cards in it
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "grid" in the list of components
    And I press "Duplicate" for the component
    And I press "Save"
    Then the page is saved with the grid twice, each component with a key of its own

  @AC-3 @AC-6
  Scenario: A grid is deleted, and is back with Undo
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "grid" in the list of components
    And I press "Delete" for the component
    Then I see "Deleted grid and 2 components inside it"
    And the list of components has no "grid"
    And the screen passes the accessibility check
    When I undo the deletion
    Then the page is as it was, with "grid" selected
