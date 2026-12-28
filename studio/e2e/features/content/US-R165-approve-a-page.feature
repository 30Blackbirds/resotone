@US-R165
Feature: Approve a page or send it back
  As a reviewer, I want to approve a page or say what should change, so that
  only pages someone has read go live.

  @AC-2 @AC-3 @AC-4
  Scenario: A page is sent back, changed, approved and published
    Given I have an organisation with a project
    And the project has a page that is a draft
    And "the editor" has the role "editor" in my project
    And "the reviewer" has the role "reviewer" in my project
    And "the publisher" has the role "publisher" in my project
    When "the editor" opens the page
    And I press "Send for review"
    Then the dialog passes the accessibility check
    When I press "Cancel"
    Then the dialog "Send for review" is closed
    When I send the page for review with a message
    Then the page is "In review"
    And the screen passes the accessibility check
    When "the reviewer" opens the page, which is among those that wait for review
    Then I see the message of the one who sent it
    And I see no button "Publish"
    And I see no button "Save"
    When I press "Send back"
    Then the dialog passes the accessibility check
    When I press "Cancel"
    Then the dialog "Send the page back" is closed
    When I send the page back and say what should change
    Then the page is "Sent back"
    When "the editor" opens the page
    Then I see what should change, on the page and as a comment
    And the screen passes the accessibility check
    When I change the page
    And I send the page for review with a message
    And "the reviewer" opens the page, which is among those that wait for review
    And I press "Approve"
    Then the page is "Approved"
    When "the publisher" opens the page
    Then I see that "the reviewer" approved it
    When I press "Publish"
    Then Studio says "Published"
    And my change is published
