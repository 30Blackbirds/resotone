@US-R235
Feature: Choose what a link goes to
  As an editor, I want to pick a link target rather than type an address, so
  that links stay valid.

  @AC-1 @AC-5 @AC-6
  Scenario: A link to a page is chosen, published, and flagged when the page is deleted
    Given I have an organisation with a project
    And the project has a page with an empty link
    And another page is published
    And the project has a published key "Site"
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    And I search for the other page in the field "Link"
    Then the screen passes the accessibility check
    When I choose it with the keys
    Then the field "Link" shows the other page as "Published", with the cursor on Change
    And the screen passes the accessibility check
    When I press "Save"
    And I publish with "the button"
    Then the site reads a link to the other page
    When the other page is moved to the bin
    And I reload the page
    Then the field "Link" says that its page is deleted
    And the screen passes the accessibility check
