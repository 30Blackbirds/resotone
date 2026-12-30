@US-R256
Feature: Import a list from CSV
  As a developer, I want to import a list from a CSV file, so that I do not
  type hundreds of entries.

  @AC-1 @AC-2
  Scenario: I see what a file does before it is imported
    Given I have an organisation with a project
    And the project has a list with two values
    And I am signed in in this browser
    And I open the project
    When I open Lists
    And I choose a file that adds a value and gives one another name
    Then the dialog says "new value"
    And the dialog says "value gets another name"
    And the dialog says "Nothing is saved yet."
    And the dialog passes the accessibility check
    And the list has two values
    When I press "Import 2 rows" in the dialog
    Then the list has the new value and the new name

  @AC-3
  Scenario: One refused row stops the whole file
    Given I have an organisation with a project
    And the project has a list with two values
    And I am signed in in this browser
    And I open the project
    When I open Lists
    And I choose a file that has the same value twice
    Then the dialog says "The value is also on line 2"
    And the dialog says "Nothing can be imported while rows are refused."
    And the dialog passes the accessibility check
    And nothing can be imported
    And the list has two values
