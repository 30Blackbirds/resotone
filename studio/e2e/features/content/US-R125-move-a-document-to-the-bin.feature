@US-R125
Feature: Move a document to the Bin and restore it
  As an editor, I want to delete a document and be able to get it back, so
  that a mistake is not final.

  @AC-2
  Scenario: A page is deleted from the editor, and is then only in the Bin
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "Move to Bin" in the page's menu
    And I confirm "Move to Bin"
    Then the page is not in Content
    When I press "Bin"
    Then the page is in the Bin
    And the dialog passes the accessibility check

  @AC-2 @AC-5
  Scenario: A page is deleted from the page tree, and Undo brings it back
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I delete the page from the page tree
    And I confirm "Move to Bin"
    Then the page is not in Content
    And I see "Moved to the Bin"
    When I press "Undo"
    Then the page tree shows the page as "Draft"

  @AC-4
  Scenario: Deleting asks first, naming the page, and Cancel keeps it
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "Move to Bin" in the page's menu
    Then I am asked whether to move the page to the Bin
    And the dialog passes the accessibility check
    When I cancel the confirmation
    Then the page tree shows the page as "Draft"

  @AC-5
  Scenario: Restore puts a draft back as a draft
    Given I have an organisation with a project
    And the project has a draft page in the Bin
    And I am signed in in this browser
    And I open the project
    When I press "Bin"
    And I restore the page
    And I close the window
    Then the page is in Content as "Draft"

  @AC-5
  Scenario: Restore puts a published page back as a draft
    Given I have an organisation with a project
    And the project has a published page in the Bin
    And I am signed in in this browser
    And I open the project
    When I press "Bin"
    And I restore the page
    And I close the window
    Then the page is in Content as "Draft"

  @AC-5 @AC-6
  Scenario: Delete for good asks first, saying it cannot be undone
    Given I have an organisation with a project
    And the project has a draft page in the Bin
    And I am signed in in this browser
    And I open the project
    When I press "Bin"
    And I press "Delete for good" on the page
    Then the dialog says "This cannot be undone."
    And the dialog passes the accessibility check
    When I confirm "Delete for good"
    Then I see "The Bin is empty"

  @AC-8
  Scenario: An empty Bin says so
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I press "Bin"
    Then I see "The Bin is empty"

  @AC-11
  Scenario: A menu item that links to a binned page is flagged, not removed
    Given I have an organisation with a project
    And the project has a navigation with three items
    And the page a menu item links to is in the Bin
    And I am signed in in this browser
    And I open the project
    And I open Global settings
    When I open the tab of the navigation
    Then the item linking to a binned page is flagged "page is gone"

  @AC-12
  Scenario: A double-click on the answer deletes once and reaches nothing under it
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And the project has another page
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I delete the other page from the page tree
    And I double-click "Move to Bin" in the confirmation
    Then the page tree shows only the page
    And no component of the page is selected
    And the answer was sent once

  @AC-12
  Scenario: A click where the answer was, after a slow deletion, reaches nothing under it
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And the project has another page
    And the API takes 800 ms to delete a page
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I delete the other page from the page tree
    And I click "Move to Bin" in the confirmation, and the same spot again once it closes
    Then the page tree shows only the page
    And no component of the page is selected
    And the answer was sent once
