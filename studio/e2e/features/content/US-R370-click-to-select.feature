@US-R370
Feature: Click to select between editor and site
  As an editor, I want to click a component on the site to select it in the
  editor, and the other way round, so that the two stay in step.

  @AC-1 @AC-2 @AC-3 @AC-8 @AC-9
  Scenario: A card is the same one on the site and in the editor
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And the project's site is running
    And the site is known as "Production"
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I open "Layers" beside the page
    And I click the second card on the site
    Then the second card is selected on the site, in Layers and in the panel
    When I choose the first card in Layers
    Then the first card is selected on the site, in Layers and in the panel
    And the screen passes the accessibility check
    When I change the title of the selected card
    Then the site shows the new title at once

  @AC-7
  Scenario: A site without the bridge
    Given I have an organisation with a project
    And the project has a page with a summary that is published
    And the project's site is running
    And the site is known as "Production"
    And the site does not load the bridge
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then the site shows the summary inside the editor
    And the editor says "The site has no bridge, click selection is off"
    And the screen passes the accessibility check

  @AC-5
  Scenario: A visitor gets nothing of the preview
    Given I have an organisation with a project
    And the project has a page with a summary that is published
    And the project's site is running
    Then the published page loads no preview or bridge code
