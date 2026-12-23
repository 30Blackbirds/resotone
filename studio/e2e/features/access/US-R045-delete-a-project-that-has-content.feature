@US-R045
Feature: Delete a project that has content
  As an organisation owner, I want to delete a project safely, so that a site
  is hidden without anything being lost until I choose.

  @AC-2 @fail
  Scenario: Studio shows what will be hidden before it asks
    # Known gap: Studio has no way to delete a project; the API has.
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I press "Delete project"
    Then I am asked to type the address of what I delete
    And I see "1 document"
