@US-R275
Feature: Alt text asked for after upload
  As an editor, I want to be asked for alt text right after I upload an image,
  so that the rule is easy to follow.

  @AC-1
  Scenario: Each uploaded image without alt text is asked about
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I drop two images on Media
    Then I am asked for the alt text of an image
    When I describe the image
    And I go on to the next image
    Then I am asked for the alt text of the other image

  @AC-2
  Scenario: Skipping leaves the image in the library, flagged
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I drop an image on Media
    Then I am asked for the alt text of an image
    When I skip the alt text
    Then the image is in Media, flagged "No alt text"
