@US-R120
Feature: Switch the content language
  As an editor, I want to switch the language I edit, so that I can write every
  translation.

  @AC-2 @AC-4 @AC-5 @AC-6
  Scenario: A translation is written beside the language that is there
    Given I have an organisation with a project
    And the project has a page with a headline in English, and Danish as its other language
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I choose "Danish" as the language of the content
    Then the headline is empty
    When I write the headline in Danish
    Then the page shows the headline in Danish
    And the screen passes the accessibility check
    When I choose "English" as the language of the content
    Then the headline is the English one
    And the page shows the headline in English
    When I press "Save"
    Then both languages of the headline are saved
