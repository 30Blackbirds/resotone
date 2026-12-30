@US-R262
Feature: Filter the page tree by tag
  As an editor, I want to filter the page tree by tag, so that I find a group
  of documents.

  @AC-1 @AC-2 @AC-3 @AC-4
  Scenario: I find the pages that have two tags, and the filter is there after a reload
    Given I have an organisation with a project
    And the project has a page with two tags and a page with one of them
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose the first tag in the page tree
    Then the page tree says "2 pages"
    When I choose the second tag in the page tree
    Then the page tree says "1 page"
    And the page tree shows only the page
    And the screen passes the accessibility check
    When I reload the page
    Then the page tree says "1 page"
    When I press "Clear the filters"
    Then the page tree shows both pages
