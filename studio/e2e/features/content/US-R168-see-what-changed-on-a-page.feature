@US-R168
Feature: See what changed on a page
  As someone who reviews or publishes, I want to see what changed since the
  page was published, so that I read only what is new.

  @AC-3 @AC-5
  Scenario: From the note to the changes to an approval
    Given I have an organisation with a project
    And the project has a page with a summary that is published
    And "the editor" has the role "editor" in my project
    And "the reviewer" has the role "reviewer" in my project
    When "the editor" opens the page
    And I change the page
    And I send the page for review with a message
    And "the reviewer" opens the page, which is among those that wait for review
    And I press "See what changed since it was published"
    Then I see what was removed from the summary and what was added
    And the screen passes the accessibility check
    When I press "Approve"
    Then the page is "Approved"
