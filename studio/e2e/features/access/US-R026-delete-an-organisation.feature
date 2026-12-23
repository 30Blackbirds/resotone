@US-R026
Feature: Delete an organisation
  As an organisation owner, I want to delete an organisation that has no
  projects, so that nothing is erased by accident.

  @AC-1 @fail
  Scenario: Deleting an organisation asks for its address
    # Known gap: Studio has no way to delete an organisation; the API has.
    Given I have an organisation with a project
    And I am signed in in this browser
    When I press "Members"
    And I press "Delete organisation"
    Then I am asked to type the address of what I delete
