@US-R274
Feature: Upload refused by the project's rules
  As an editor, I want to be told why a file is refused, so that I can fix it.

  @AC-1 @AC-5
  Scenario: A file too large and a type not allowed are refused with the reason, and the rest uploads
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I drop a file that is too large, a program and an image on Media
    Then the large file is refused as "Larger than 25 MB, the limit for this project."
    And the program is refused as "This type of file is not allowed in this project."
    And the image is uploaded
