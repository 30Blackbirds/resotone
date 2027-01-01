@US-R302
Feature: Choose the kind of site and the framework
  As a developer, I want to say whether the site is new or existing, and which
  framework it uses, so that the steps and code fit my setup.

  @AC-4 @AC-5
  Scenario: The code each framework is shown gets a page and its draft
    Given I have an organisation with a project
    And the project has a page with a summary that is published
    And the page has another summary that is not published
    And I am signed in in this browser
    And I open the project
    When I open "Getting started" from the menu bar
    Then the code for Nuxt installs our module and shows the pages of the type
    And the code for the other frameworks gets the published page and, with a token, its draft
    And the dialog passes the accessibility check
