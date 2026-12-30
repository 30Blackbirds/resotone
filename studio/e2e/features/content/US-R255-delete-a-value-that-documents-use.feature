@US-R255
Feature: Delete a value that documents use
  As a developer, I want a warning with the count before I delete a value in
  use, so that I do not silently break content.

  @AC-1 @AC-2
  Scenario: A used value is deleted after I confirm it, and the page stays up
    Given I have an organisation with a project
    And the project has a published page with a value from a list
    And I am signed in in this browser
    And I open the project
    When I open Lists
    And I delete the value of the page
    Then the dialog says "It is live"
    And the dialog says "They cannot be published again until an editor picks another value in each."
    And the dialog passes the accessibility check
    When I press "Cancel" in the dialog
    Then the list still has the value
    When I delete the value of the page
    And I press "Delete the value" in the dialog
    Then the list no longer has the value
    When I leave Lists
    And I open the page in the editor
    Then the genre says that the value is no longer a choice
    When I press "Publish"
    Then I see "Fix this before publishing"
    And the site still gets the value
