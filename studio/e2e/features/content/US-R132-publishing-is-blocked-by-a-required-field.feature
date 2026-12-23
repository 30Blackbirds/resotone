@US-R132
Feature: Publishing is blocked by a required field
  As a publisher, I want to be told which field stops me publishing, so that I
  can fix it.

  @AC-1
  Scenario: Studio selects the component and says which field is required
    Given I have an organisation with a project
    And the project has a page with a banner whose required fields are empty
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then the banner is open with the cursor in "Headline"
    And I see "Headline is required"
    And the page is not published

  @AC-2
  Scenario: The field says that the document cannot be published while it is empty
    Given I have an organisation with a project
    And the project has a page with a banner whose required fields are empty
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then the field "Headline" is marked "The document cannot be published while it is empty"
    And the screen passes the accessibility check

  @AC-3
  Scenario: Every empty required field is listed, with a way to each
    Given I have an organisation with a project
    And the project has a page with a banner whose required fields are empty
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then the list "Fix this before publishing" has "Headline is required" and "Intro is required"
    When I press "Intro is required"
    Then the banner is open with the cursor in "Intro"

  @AC-1 @AC-3
  Scenario: The field is found in the second tab of a component inside a closed one
    Given I have an organisation with a project
    And the project has a page with a required field in the second tab of a nested component
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then the cursor is in "Button text"
    And I see "Button text is required"
    When I press the tab "Page"
    Then I do not see the field "Button text"
    When I press "Button text is required"
    Then the cursor is in "Button text"

  @AC-4
  Scenario: The same draft can be saved
    Given I have an organisation with a project
    And the project has a page with a banner whose required fields are empty
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I press "Publish"
    Then I see "Headline is required"
    When I fill in "Intro"
    And I press "Save"
    Then Studio says "Saved as draft"

  @AC-5
  Scenario Outline: The same block applies to publishing with <way>
    Given I have an organisation with a project
    And the project has a page with a banner whose required fields are empty
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    When I publish with "<way>"
    Then the banner is open with the cursor in "Headline"
    And the page is not published

    Examples:
      | way                 |
      | the keyboard        |
      | the command palette |
      | Publish later       |
