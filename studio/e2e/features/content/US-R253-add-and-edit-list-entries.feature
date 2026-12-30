@US-R253
Feature: Add and edit list entries
  As a developer, I want to add entries with a value and a name per language,
  so that editors see names in their language.

  @AC-1
  Scenario: A list that is made and filled in is what editors choose from
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open Lists
    Then I see "No lists yet"
    And the screen passes the accessibility check
    When I make the list "Genres"
    And I add the value "dub-techno" called "Dub Techno"
    Then the list has the values "dub-techno"
    And the screen passes the accessibility check
    When a field of a page takes its choices from the list
    And I leave Lists
    And I open the page in the editor
    Then the genre offers "Dub Techno"
