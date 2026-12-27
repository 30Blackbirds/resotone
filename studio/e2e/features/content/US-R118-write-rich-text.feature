@US-R118
Feature: Write rich text
  As a viewer, I want to read formatted text as it is, so that I know what the
  page says.

  @AC-8
  Scenario: A viewer sees the text without the toolbar
    Given "the inviter" has an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    And I choose "prose" in the list of components
    Then I can read the text without a toolbar, and not change it
