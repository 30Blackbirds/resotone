@US-R122
Feature: Undo and redo
  As an editor, I want to undo and redo my changes, so that mistakes cost
  nothing.

  @AC-1 @AC-6
  Scenario: Undo reaches back past a save
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I change the page
    And I press "Save"
    Then my change is saved
    When I press "Undo"
    Then my change is gone from the screen
    And the button "Save" is enabled
    And the screen passes the accessibility check
    When I press "Redo"
    Then my change is still on screen
    When I press the keys for Undo
    Then my change is gone from the screen
    When I press "Save"
    Then the page is saved without my change
