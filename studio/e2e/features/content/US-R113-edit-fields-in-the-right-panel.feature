@US-R113
Feature: Edit fields in the right panel
  As a viewer, I want to see what a page holds, so that I can read it without
  changing it.

  @AC-9
  Scenario: A viewer reads every field and changes none
    Given "the inviter" has an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    And I choose "banner" in the list of components
    Then I can read "Headline" and not change it
    And there is nothing to add, move, copy or delete a component with
    And the screen passes the accessibility check

  @AC-4
  Scenario: A broken rule is said while I type, and stops publishing but not saving
    Given I have an organisation with a project
    And the project has a page whose code must be three capital letters
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I type "ab1" as the code
    Then the code says "Code does not match the pattern"
    And the screen passes the accessibility check
    When I press "Save"
    Then Studio says "Saved as draft"
    When I press "Publish"
    Then Studio says "Fix this before publishing"
    And the page is not published
    When I type "ABC" as the code
    Then the code says nothing
    When I press "Publish"
    Then Studio says "Published"
