@US-R130
Feature: Save a draft
  As an editor, I want to save my changes as a draft, so that nothing is lost
  and nothing goes live.

  @AC-1
  Scenario: Save and its shortcut store the draft
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I change the page
    And I press "Save"
    Then Studio says "Saved as draft"
    And my change is saved
    When I change the page again
    And I press the keys for Save
    Then my second change is saved
    And Studio says "Saved as draft"

  @AC-2
  Scenario Outline: After Save, a page that was "<before>" shows "<after>"
    Given I have an organisation with a project
    And the project has a page that is <before>
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I change the page
    And I press "Save"
    Then Studio says "Saved as draft"
    And the page tree shows the page as "<after>"

    Examples:
      | before    | after   |
      | published | Changed |
      | a draft   | Draft   |

  @AC-3
  Scenario: A draft with empty required fields can be saved
    Given I have an organisation with a project
    And the project has a page with a banner whose required fields are empty
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I open the banner
    And I fill in "Intro"
    And I press "Save"
    Then Studio says "Saved as draft"

  @AC-5
  Scenario: Save is disabled until something changed
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    Then the button "Save" is disabled
    And the screen passes the accessibility check
    When I change the page
    Then the button "Save" is enabled

  @AC-6
  Scenario: A failed save keeps the changes and offers to try again
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    And the connection is lost while "saving"
    When I change the page
    And I press "Save"
    Then I see "Could not save, your changes are kept"
    And my change is still on screen
    When the connection is back
    And I press "Try again"
    Then Studio says "Saved as draft"
    And my change is saved

  @AC-8
  Scenario: Switching project with unsaved changes warns first
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I change the page
    And I choose "All projects" in the project menu
    Then I see "Leave without saving?"
    And the dialog passes the accessibility check
    When I confirm "Stay"
    Then my change is still on screen
    When I press "Save"
    Then Studio says "Saved as draft"
    When I change the page again
    And I choose "All projects" in the project menu
    And I confirm "Leave"
    Then I see the projects overview of my organisation

  @AC-8
  Scenario: Closing the tab with unsaved changes warns first
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I change the page
    Then the browser asks before it closes the tab

  @AC-9
  Scenario: A viewer has no Save
    Given "the inviter" has an organisation with a project
    And the project has a page that is a draft
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    Then I see no button "Save"
