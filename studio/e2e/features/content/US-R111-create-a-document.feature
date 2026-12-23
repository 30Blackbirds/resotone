@US-R111
Feature: Create a document
  As an editor, I want to create a document of a content type, so that I can
  start a new page.

  @AC-1 @fail
  Scenario: The dialog "New document" asks for a title and a content type
    # Known gap: there is no dialog. "Create new" is a page of its own that
    # asks for the type first and the title after.
    Given I have an organisation with a project
    And the project has a content type
    And I am signed in in this browser
    And I open the project
    When I choose "Document" in the New menu
    Then the dialog "New document" asks for "Title" and "Content type"

  @AC-2
  Scenario: A new page starts from the page tree, from New and from the command palette
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    And I press "New document"
    Then I can create a page
    When I press "Back to Content"
    And I choose "Document" in the New menu
    Then I can create a page
    When I press "Back to Content"
    And I run "New document" from the command palette
    Then I can create a page

  @AC-3
  Scenario: Create waits for a content type and a title
    Given I have an organisation with a project
    And the project has a content type
    And I am signed in in this browser
    And I open the project
    When I choose "Document" in the New menu
    Then I can create a page
    And I see no button "Create and open editor"
    And the screen passes the accessibility check
    When I choose the content type
    Then the button "Create and open editor" is disabled
    And the screen passes the accessibility check
    When I give the page a title
    Then the button "Create and open editor" is enabled

  @AC-4
  Scenario: Create makes a draft and opens it in the editor
    Given I have an organisation with a project
    And the project has a content type
    And I am signed in in this browser
    And I open the project
    When I choose "Document" in the New menu
    And I choose the content type
    And I give the page a title
    And I press "Create and open editor"
    Then the new page is open in the editor as "Draft"

  @AC-5 @fail
  Scenario: Esc closes without creating
    # Known gap: "Create new" is a page, so it has no Cancel, and Esc does
    # nothing.
    Given I have an organisation with a project
    And the project has a content type
    And I am signed in in this browser
    And I open the project
    When I choose "Document" in the New menu
    Then I can create a page
    When I close the window
    Then I am no longer creating a page

  @AC-6
  Scenario: Without content types, an administrator is pointed to Components
    Given I have an organisation with a project
    And the project has no content types
    And I am signed in in this browser
    And I open the project
    When I choose "Document" in the New menu
    Then I see "This project has no content types yet"
    And the screen passes the accessibility check
    When I press "Open Components"
    Then I see the heading "Components"

  @AC-6
  Scenario: Without content types, an editor is told to ask an administrator
    Given "the inviter" has an organisation with a project
    And the project has no content types
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I choose "Document" in the New menu
    Then I see "This project has no content types yet"
    And I see "Ask an administrator"
    And I see no button "Open Components"

  @AC-8 @fail
  Scenario: A new page goes in the folder selected in the page tree
    # Known gap: the page tree has no folders.
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I am signed in in this browser
    And I open the project
    When I open the page in the editor
    And I select a folder in the page tree
    And I press "New document"
    Then I can create a page

  @AC-10
  Scenario: When creating fails, the text stays and Studio says what went wrong
    Given I have an organisation with a project
    And the project has a content type
    And I am signed in in this browser
    And I open the project
    And the connection is lost while "creating a page"
    When I choose "Document" in the New menu
    And I choose the content type
    And I give the page a title
    And I press "Create and open editor"
    Then I see "Could not create"
    And the title is still there
