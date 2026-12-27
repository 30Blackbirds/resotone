@US-R112
Feature: Select a component
  As an editor, I want to click a part of the page to edit it, so that I can
  find the right fields quickly.

  @AC-3 @AC-6
  Scenario: A component chosen in Layers is selected everywhere
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I open "Layers" beside the page
    And I choose the second card in Layers
    Then the second card is selected on the page, in Layers and in the panel
    And the screen passes the accessibility check

  @AC-2 @AC-4
  Scenario: A click on a card in the grid selects the card
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I open "Layers" beside the page
    And I open "Info" about the page
    And I click the first card on the page
    Then the first card is selected on the page, in Layers and in the panel
    And the path is the page, "grid" and "card"
