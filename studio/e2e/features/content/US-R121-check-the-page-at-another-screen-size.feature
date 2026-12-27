@US-R121
Feature: See the page while it is edited
  As a project member, I want to see the page as it is now, so that I know what
  is being worked on.

  @AC-6
  Scenario: A viewer sees the draft of the page
    Given "the inviter" has an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    Then the page shows the banner and both cards
    And the screen passes the accessibility check
