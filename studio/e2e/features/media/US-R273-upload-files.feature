@US-R273
Feature: Upload files
  As an editor, I want to upload files by dropping them or picking them, so
  that they are in the library.

  @AC-1
  Scenario: Files dropped on Media are uploaded
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open Media
    Then the dialog passes the accessibility check
    When I drop two images on Media
    Then both images are uploaded
    And the dialog passes the accessibility check

  @AC-1
  Scenario: Upload opens a file picker
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I press Upload and the file picker opens
    And I pick an image
    Then the image is uploaded

  @AC-2
  Scenario: Several files upload at once, each with its progress
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    And uploads take a while
    When I open Media
    And I press Upload and the file picker opens
    And I pick two images
    Then each image shows its own progress
    When the uploads are let through
    Then both images are uploaded

  @AC-3
  Scenario: Files go into the open folder
    Given I have an organisation with a project
    And the project has a folder in Media
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I open the folder
    And I drop an image on Media
    Then the image is uploaded
    And the folder has 1 files

  @AC-3
  Scenario: In All media, files go to the top level
    Given I have an organisation with a project
    And the project has a folder in Media
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I open the folder
    And I open All media
    And I drop an image on Media
    Then the image is uploaded
    When I open the folder
    Then the folder is empty

  @AC-5
  Scenario: One failed upload does not stop the others, and can be tried again
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    And the first upload fails
    When I open Media
    And I drop two images on Media
    Then the first image is not uploaded and the second is
    When I try the first image again
    Then both images are uploaded

  @AC-7
  Scenario: A file whose content is in the library already is shown instead of uploaded
    Given I have an organisation with a project
    And the project has an image
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I drop a copy of the image under another name on Media
    Then I am told that the image is in Media already
    And the dialog passes the accessibility check
    When I press "Use the existing file"
    Then Media has only the image that was there, with its details open
