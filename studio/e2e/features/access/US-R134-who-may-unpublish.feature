@US-R134
Feature: Unpublish a document
  As a publisher, I want to take a page off the live site, so that visitors no
  longer see it.

  @AC-7
  Scenario: An editor is not offered Unpublish
    Given "the inviter" has an organisation with a project
    And the project has a published page with unpublished changes
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I open the publishing menu
    Then the publishing menu has "Discard changes"
    And the publishing menu does not have "Unpublish"

  @AC-7
  Scenario: A viewer has no publishing menu
    Given "the inviter" has an organisation with a project
    And the project has a published page with unpublished changes
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    Then I see no button "Publish"
    And I see no button "More publishing actions"

  @AC-7
  Scenario: A publisher is offered Unpublish
    Given "the inviter" has an organisation with a project
    And the project has a published page with unpublished changes
    And "the inviter" gave me the role "publisher" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I open the publishing menu
    Then the publishing menu has "Unpublish"

  @AC-8
  Scenario: A double-click on the answer unpublishes once and reaches nothing under it
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    And I press "Publish"
    And the page tree shows the page as "Published"
    When I open the publishing menu
    And I choose "Unpublish" in the publishing menu
    And I double-click "Unpublish" in the confirmation
    Then the page tree shows the page as "Draft"
    And no component of the page is selected
    And the answer was sent once
