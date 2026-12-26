@US-R290
Feature: Choose a file from Media for a field
  As an editor, I want to pick files from the library, so that I can use them
  in a field.

  @AC-2 @AC-4
  Scenario: A gallery takes several images in one visit, and I put them in order
    Given I have an organisation with a project
    And the project has two images and a page with a gallery of images
    And I am signed in in this browser
    And I open the project
    When I add files to the gallery
    Then Media says that the field takes images only
    And the dialog passes the accessibility check
    When I choose both images
    Then the gallery has both images in the order I chose them
    When I move the second image up
    Then the gallery has the second image first, also after I save and reload
