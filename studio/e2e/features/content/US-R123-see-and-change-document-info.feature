@US-R123
Feature: See and change document info
  As an editor, I want to see and edit a document's slug and status, so that
  its address is right.

  @AC-10
  Scenario: A published page gets another folder in Info, and its old address leads to the new one
    Given I have an organisation with a project
    And the project has a page that is published
    And the project has a folder
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press the tab "Info"
    And I choose the folder in Info
    Then the page tree shows the page as "Changed"
    And visitors still find the page at its old address
    And the screen passes the accessibility check
    When I publish with "the button"
    Then the page tree shows the page as "Published"
    And its old address leads visitors to the new one
