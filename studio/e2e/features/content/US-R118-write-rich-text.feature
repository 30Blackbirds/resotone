@US-R118
Feature: Write rich text
  As an editor, I want to format text in a rich text field, so that the page
  reads well.

  @AC-1 @AC-5 @AC-7
  Scenario: A site reads the formatted text I publish
    Given I have an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And another page is published
    And the project has a published key "Site"
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    And I choose "prose" in the list of components
    When I write a heading and a line under it
    And I make the first word bold with the keys
    And I link the last word to the other page
    Then the screen passes the accessibility check
    When I press "Save"
    And I publish with "the button"
    Then the site reads the heading, the bold word and the address of the other page

  @AC-2 @AC-6
  Scenario: Pasted text keeps only the formatting the field allows
    Given I have an organisation with a project
    And the project has a page with a text that can only be bold and italic
    And I am signed in in this browser
    And I open the project
    And I open the page in the editor
    Then the toolbar has "Bold" and "Italic" and no "Heading"
    When I paste a heading, a list and a bold word from another page
    Then the words are all there, and only the bold word is formatted
    When I press "Save"
    Then the page is saved with nothing in the text but the words and the bold

  @AC-8
  Scenario: A viewer sees the text without the toolbar
    Given "the inviter" has an organisation with a project
    And the project has a page with a banner, two cards in a grid and a text
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    And I choose "prose" in the list of components
    Then I can read the text without a toolbar, and not change it
