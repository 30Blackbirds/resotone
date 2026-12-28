@US-R128
Feature: Mention, reply to and resolve comments
  As a project member, I want to mention people, reply in a thread and mark a
  comment as done, so that comments lead to action.

  @AC-1 @AC-3 @AC-5 @AC-6 @AC-13
  Scenario: A colleague is mentioned, replies and resolves
    Given "the inviter" has an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And "the inviter" is signed in in this browser
    And I open the project
    And I open the page in the editor
    And I choose "banner" in the list of components
    And I open "Comments" about the page
    When I write a comment that mentions "I" from the list of members
    And I sign in after them in this browser
    And I open the project
    And I open "Activity" from the menu bar
    Then one comment is waiting for me
    And the dialog passes the accessibility check
    When I open the mention in Activity
    Then the page has Comments open at the comment on "banner"
    And the screen passes the accessibility check
    When I reply to the comment
    Then the reply is under the comment
    And no comment is waiting for me
    When I open the mention in Activity
    Then the page has Comments open at the comment on "banner"
    When I resolve the comment
    Then the comment is only shown with the resolved ones
    And I got no mail about the comment
