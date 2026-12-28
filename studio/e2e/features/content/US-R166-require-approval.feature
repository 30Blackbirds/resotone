@US-R166
Feature: Require approval before publishing
  As an administrator, I want pages to be approved before they are published, so
  that nobody puts a page live alone.

  @AC-4
  Scenario: Publish waits until someone else has approved the page
    Given I have an organisation with a project
    And the project has a page that is a draft
    And pages of the project must be approved before they are published
    And "the reviewer" has the role "reviewer" in my project
    And "the publisher" has the role "publisher" in my project
    When "the publisher" opens the page
    And I change the page
    And I press "Save"
    Then the page cannot be published, and says why
    And the screen passes the accessibility check
    When I send the page for review with a message
    Then the page cannot be published
    When "the reviewer" opens the page, which is among those that wait for review
    And I press "Approve"
    Then the page is "Approved"
    When "the publisher" opens the page
    And I press "Publish"
    Then Studio says "Published"
    And my change is published
