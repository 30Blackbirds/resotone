@US-R313
Feature: Set the languages
  As a developer, I want to say which languages the project has, so that the
  editor, lists and delivery API follow.

  @AC-4
  Scenario: A removed language is hidden after a warning, and is back when it is added again
    Given I have an organisation with a project
    And the project has a page in Danish and English that is published
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Languages" in the settings
    Then the screen passes the accessibility check
    When I remove the language "en" and press Save
    Then the dialog says "Values in en will be hidden"
    And the dialog passes the accessibility check
    When I confirm "Hide them"
    Then the settings are saved
    And the site gets the headline in Danish only
    When I add the language "en"
    And I save the settings
    Then the site gets the headline in Danish and English
