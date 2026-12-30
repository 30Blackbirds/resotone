@US-R367
Feature: The site shows drafts in the editor's preview
  As an editor, I want to see unpublished changes on the real site inside the
  editor, so that I can judge them in place.

  Background:
    Given I have an organisation with a project
    And the project has a page with a summary that is published
    And the project's site is running

  @AC-7
  Scenario: The site's own page for what is not there
    Given the site is known by an address it has no page at
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then the site says inside the editor that the page is not there

  @AC-1 @AC-4 @AC-8
  Scenario: What I type is on the site at once, and not for visitors
    Given the site is known as "Production"
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then the site shows the summary inside the editor
    When I write another summary
    Then the site shows the other summary inside the editor
    And a visitor sees the published summary on the site
