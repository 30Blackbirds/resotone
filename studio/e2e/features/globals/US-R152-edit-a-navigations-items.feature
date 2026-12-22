@US-R152
Feature: Edit a navigation's items
  As an editor, I want to arrange the items of a menu, so that visitors find
  the pages that matter.

  Background:
    Given I have an organisation with a project
    And the project has a navigation with three items
    And I am signed in in this browser
    And I open the project
    And I open Global settings

  @AC-1
  Scenario: A navigation tab shows its name, Rename and a table of items
    When I open the tab of the navigation
    Then the tab shows the name of the navigation and the word "navigation"
    And I see a button "Rename"
    And the items table has the columns "Move, Label, Links to and Actions"
    And every item has a grip and a menu
    And the window passes the accessibility check

  @AC-2
  Scenario: Links to shows a page with its slug, or an address marked external
    When I open the tab of the navigation
    Then the item linking to a page shows the page and its slug
    And the item linking to an address shows it marked "external"

  @AC-3
  Scenario: Dragging an item reorders it, and the order is kept with the draft
    When I open the tab of the navigation
    And I drag the last item to the top
    Then the items are in the order "4, 2, 3"
    When I press "Save"
    Then Studio says "Saved as draft"
    When I reopen Global settings on the navigation
    Then the items are in the order "4, 2, 3"

  @AC-3
  Scenario: An item moves down with the keyboard
    When I open the tab of the navigation
    And I move the first item down with the keyboard
    Then the items are in the order "3, 2, 4"

  @AC-4
  Scenario: Add item adds a link to a page or to an address
    When I open the tab of the navigation
    And I add an item linking to a page
    And I add an item linking to an address
    Then the table has the new items

  @AC-5
  Scenario: An item's menu edits and removes it
    When I open the tab of the navigation
    And I choose "Edit" on the item 2
    And I change its label
    Then the item 2 is called by its new label
    When I choose "Remove" on the item 3
    Then the item 3 is gone

  @AC-7
  Scenario: An item linking to an unpublished page is flagged, not removed
    When I open the tab of the navigation
    Then the item linking to an unpublished page is flagged "page is not published"

  @AC-11
  Scenario: An empty navigation says so and offers Add item
    When I press "Add navigation"
    And I type the name of a new navigation
    And I press "Add" in the dialog
    Then I see "No items yet"
    And I see a button "Add item"
