@US-R371
Feature: Type text on the page through the bridge
  As an editor, I want to type text directly on the site, so that I edit in
  context.

  @AC-1 @AC-2 @AC-4 @AC-5 @AC-8
  Scenario: What I type on the page is in the panel and in the draft, and can be undone
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And the project's site is running
    And the site is known as "Production"
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I turn on typing on the page
    And I type another headline on the site
    Then the panel shows the headline I typed
    When I press "Undo"
    Then the panel and the site show the headline from before
    When I open and close the search from the headline on the site
    And I go on with a headline of two lines
    And I click the first card on the site
    Then the first card is selected in the panel
    When I press "Save"
    Then the headline is saved in the draft on one line, and is so on the site
    And the rich text on the site cannot be typed in
    And the screen passes the accessibility check

  @AC-3
  Scenario: A site with the old bridge
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And the project's site is running
    And the site is known as "Production"
    And the site has the old bridge
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I click the first card on the site
    Then the first card is selected in the panel
    And the editor says "The site needs the newer bridge for this"
    And I cannot turn on typing on the page
    And the screen passes the accessibility check

  @AC-6
  Scenario: A viewer selects and does not type
    Given "the inviter" has an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And the project's site is running
    And the site is known as "Production"
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I click the first card on the site
    Then the first card is selected in the panel
    And I cannot turn on typing on the page
