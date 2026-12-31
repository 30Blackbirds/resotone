@US-R300
Feature: Open Getting started and see progress
  As a developer on a new project, I want Getting started to open by itself and
  show how far I am, so that I know what is left to connect my site.

  @AC-1 @AC-2 @AC-5
  Scenario: A new project opens Getting started, and a tick is kept
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open "Projects"
    When I create a project from the New menu
    Then Getting started is open for the new project
    And I see "1 of 8 done"
    And the dialog passes the accessibility check
    When I tick "Write the first page" as done
    Then I see "2 of 8 done"
    When I reload the page
    Then I see "2 of 8 done"
