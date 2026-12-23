@US-R131
Feature: Publish a document
  As a publisher, I want to publish a document, so that visitors see it.

  @AC-1
  Scenario Outline: Publishing with <way> saves and publishes in one step
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I change the page
    And I publish with "<way>"
    Then Studio says "Published"
    And my change is published

    Examples:
      | way                 |
      | the button          |
      | the keyboard        |
      | the command palette |

  @AC-2
  Scenario: The lamp turns to Published
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    And the page tree shows the page as "Draft"
    When I press "Publish"
    Then the page tree shows the page as "Published"
    And the screen passes the accessibility check

  @AC-5
  Scenario: Publishing asks for no confirmation
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then I am not asked to confirm
    And Studio says "Published"

  @AC-6
  Scenario: An editor is not offered Publish
    Given "the inviter" has an organisation with a project
    And the project has a page that is a draft
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    Then I see a button "Save"
    And I see no button "Publish"

  @AC-7
  Scenario: A page with an empty required field is not published
    Given I have an organisation with a project
    And the project has a page with a banner whose required fields are empty
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then I see "Fix this before publishing"
    And the page is not published

  @AC-8
  Scenario: Publishing what is already live says so
    Given I have an organisation with a project
    And the project has a page that is published
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then Studio says "Already published"

  @AC-9
  Scenario: When publishing fails, the page stays as it was and Studio says so
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    And the server fails to publish
    When I press "Publish"
    Then Studio says "Could not publish, try again"
    And the page is not published

  @AC-10
  Scenario: A page that links to an unpublished page can be published
    Given I have an organisation with a project
    And the project has a page that links to an unpublished page
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then Studio says "Published"
