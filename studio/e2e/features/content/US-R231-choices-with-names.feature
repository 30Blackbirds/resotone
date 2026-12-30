@US-R231
Feature: Typed choices with names
  As a developer, I want to name the choices of a field, so that editors read
  words and the site gets values that never change.

  @AC-1
  Scenario: I add a choice with a name, and the editor offers the name
    Given I have an organisation with a project
    And the project has a published record on tape
    And I am signed in in this browser
    And I open the project
    When I add the choice "cd" called "Compact disc" and save
    Then the screen passes the accessibility check
    When I leave Components
    And I open the page in the editor
    Then the format offers "Compact disc"

  @AC-7 @AC-8
  Scenario: A choice that a page uses is removed after I confirm it
    Given I have an organisation with a project
    And the project has a published record on tape
    And I am signed in in this browser
    And I open the project
    When I remove the choice "tape" and save
    Then the dialog says "document uses tape (Cassette tape). It is live"
    And the dialog passes the accessibility check
    When I press "Cancel" in the dialog
    Then the format can still be "tape"
    When I press "Save"
    And I press "Remove the choice and save" in the dialog
    Then the format can no longer be "tape"
    When I leave Components
    And I open the page in the editor
    Then the format says that "tape" is no longer a choice
    When I press "Publish"
    Then I see "Fix this before publishing"
    And I see "Format: tape is no longer a choice"
    And the site still gets "tape"
