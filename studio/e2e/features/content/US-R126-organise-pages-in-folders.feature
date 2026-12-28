@US-R126
Feature: Duplicate, rename and move documents and make folders
  As an editor, I want to organise pages in folders and copy or rename them,
  so that the tree matches how the site is built.

  @AC-3
  Scenario: A published page is moved, and visitors find it where it was
    Given I have an organisation with a project
    And the project has a page that is published
    And the project has a folder
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I move the page to the folder
    Then the dialog passes the accessibility check
    When I press "Move"
    Then the page is in the folder
    And the page tree shows the page as "Changed"
    And visitors still find the page at its old address

  @AC-2
  Scenario: A folder with a published page is renamed
    Given I have an organisation with a project
    And the project has a page that is published
    And the project has a folder with a published page in it
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "Rename" in the folder's menu
    Then I see "Published pages that keep their old address until they are published again: 1"
    And the dialog passes the accessibility check
    When I give the folder another name
    And I press "Rename"
    Then the page tree shows the folder with its new name
    And the page tree shows the page as "Changed"
    And visitors still find the page at its old address
    When I publish with "the button"
    Then the page tree shows the page as "Published"
    And its old address leads visitors to the new one

  @AC-2
  Scenario: An empty folder is deleted
    Given I have an organisation with a project
    And the project has a page that is a draft
    And the project has a folder
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "Delete" in the folder's menu
    Then the dialog passes the accessibility check
    When I confirm "Delete"
    Then the folder is not in the page tree
