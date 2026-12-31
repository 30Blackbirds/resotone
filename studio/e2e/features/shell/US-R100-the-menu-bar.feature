@US-R100
Feature: Find my way with the menu bar
  As a signed-in person, I want one bar across the top with every function in
  it, so that I always know where to go.

  @AC-10
  Scenario: The sections are never cut off, and become one menu in a narrow window
    Given I have an organisation with a project
    And I am signed in in this browser
    When I open the project
    Then the menu bar has every section uncut and both names readable in a window 1600 wide
    And the menu bar has every section uncut and both names readable in a window 1201 wide
    And the sections are one menu in a window 1200 wide
    And the sections are one menu in a window 390 wide
