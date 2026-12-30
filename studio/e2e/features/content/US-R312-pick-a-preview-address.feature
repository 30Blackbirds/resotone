@US-R312
Feature: Pick a preview address in the editor
  As an editor, I want to pick which preview address the editor shows, so that I
  can switch between the production site and a local one.

  Background:
    Given I have an organisation with a project
    And the project has a page with a summary that is published

  @AC-1 @AC-2
  Scenario: Another address shows the open page
    Given the project's site is running
    And the site is known as "Production" and, with the path of the page, as "Local"
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then the editor shows the site from "Production"
    When I pick the preview address "Local"
    Then the site shows the summary inside the editor
    And the site was asked for the path of the page
    And the screen passes the accessibility check

  @AC-4
  Scenario: The site does not answer, and later it does
    Given the site is known as "Production" and, with the path of the page, as "Local"
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then the editor says "The site did not answer at Production"
    And I can choose "Show Local" in its place
    And the screen passes the accessibility check
    When I write another summary
    And the project's site is running
    Then the site shows the other summary inside the editor
    And the editor no longer says "The site did not answer at Production"
