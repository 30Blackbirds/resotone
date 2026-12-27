@US-R115
Feature: Add a component
  As an editor, I want to add a component to the page, so that I can build the
  page's content.

  @AC-1 @AC-3 @AC-6
  Scenario: A card is added to a grid until it is full
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "grid" in the list of components
    And I add a component under "Items"
    Then the dialog says "Allowed in items"
    And the dialog passes the accessibility check
    When I choose "card" in the dialog
    Then the path is the page, "grid" and "card"
    When I fill in "Title"
    And I press "Save"
    Then the page is saved with 3 cards in the grid
    When I go to "grid" by the path
    Then I see "At most 3 components"
    And there is no way to add a component under "Items"
    And the screen passes the accessibility check
