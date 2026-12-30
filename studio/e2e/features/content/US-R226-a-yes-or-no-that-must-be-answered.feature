@US-R226
Feature: Answer a Yes or no field
  As a developer, I want a Yes or no field that has to be answered, so that
  nobody publishes a No that no one chose.

  @AC-3
  Scenario: Neither is chosen before I choose, and No is an answer
    Given I have an organisation with a project
    And the project has a page that asks whether the concert is sold out
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then neither Yes nor No is chosen
    And the screen passes the accessibility check
    When I press "Publish"
    Then I see "Sold out is required"
    And the page is not published
    When I choose No with the keyboard
    And I press "Publish"
    Then the site is told that the concert is not sold out
