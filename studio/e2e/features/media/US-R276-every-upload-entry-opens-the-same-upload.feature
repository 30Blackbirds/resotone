@US-R276
Feature: All upload entry points open the same upload
  As an editor, I want New and the command palette to start an upload, so that
  the shortcuts do what they say.

  @AC-2
  Scenario Outline: Upload media in <entry> opens Media and the file picker
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I choose Upload media from "<entry>" and the file picker opens
    Then Media is open
    When I pick an image
    Then the image is uploaded

    Examples:
      | entry               |
      | the New menu        |
      | the command palette |

  @AC-3
  Scenario: The upload goes to the folder last open
    Given I have an organisation with a project
    And the project has a folder in Media
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I open the folder
    And I close the window
    And I choose Upload media from "the New menu" and the file picker opens
    And I pick an image
    Then the image is uploaded
    And the folder has 1 files
