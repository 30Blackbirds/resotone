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
