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
    When I press "Delete"
    And I confirm "Move to Bin"
    Then the page is not in Content
    When I press "Bin"
    Then the page is in the Bin
    And the screen passes the accessibility check

  @AC-2 @fail
  Scenario: A page is deleted from the page tree
    # Known gap: a row of the page tree only opens its page.
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I delete the page from the page tree
    And I confirm "Move to Bin"
    Then the page is not in Content

  @AC-4
  Scenario: Deleting asks first, naming the page, and Cancel keeps it
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Delete"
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
    Then the page is in the Bin
    When I press "Restore"
    And I press "Active content"
    Then the page is in Content as "Draft"

  @AC-5 @fail
  Scenario: Restore puts a published page back as a draft
    # Known gap: a page that was published is live again as soon as it is
    # restored.
    Given I have an organisation with a project
    And the project has a published page in the Bin
    And I am signed in in this browser
    And I open the project
    When I press "Bin"
    And I press "Restore"
    And I press "Active content"
    Then the page is in Content as "Draft"

  @AC-5 @AC-6 @fail
  Scenario: Delete for good asks first, saying it cannot be undone
    # Known gap: a page in the Bin has Restore only, in Studio and in the API.
    Given I have an organisation with a project
    And the project has a draft page in the Bin
    And I am signed in in this browser
    And I open the project
    When I press "Bin"
    And I press "Delete for good"
    Then I see "This cannot be undone."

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
