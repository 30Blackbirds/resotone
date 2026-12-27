@US-R127
Feature: Tag a document and filter by tag
  As an editor, I want to put tags on a document and filter the tree by tag,
  so that I can find related pages.

  @AC-2 @AC-3
  Scenario: A tag put on a page in Info finds it in the page tree
    Given I have an organisation with a project
    And the project has a page that is a draft
    And the project has another page and a tag
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press the tab "Info"
    And I add the tag to the page
    Then the page has the tag
    And the screen passes the accessibility check
    When I choose the tag in the page tree
    Then the page tree shows only the page
