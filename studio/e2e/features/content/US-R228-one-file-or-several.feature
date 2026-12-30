@US-R228
Feature: Switch a field between one file and several
  As a developer, I want to let a field take several files, or one again, so
  that the model can follow the design without filling in the content anew.

  @AC-7
  Scenario: A field takes several files, and one again after I confirm what goes
    Given I have an organisation with a project
    And the project has two images and a published page with the first as its poster
    And I am signed in in this browser
    And I open the project
    When I switch the poster to several files and save
    Then the dialog says "so nothing is lost"
    And the dialog passes the accessibility check
    When I press "Save" in the dialog
    Then the published page has a list with the first image
    When both images are in the published poster
    And I switch the poster to one file and save
    Then the dialog says which image is taken out of the page
    And the dialog passes the accessibility check
    When I press "Cancel" in the dialog
    Then the published page still has both images
    When I save and confirm it
    Then the published page has the first image alone
    And both images are still in Media

  @AC-5
  Scenario: A gallery that needs more files cannot be published, and says how many are missing
    Given I have an organisation with a project
    And the project has two images and a page with a gallery of images
    And I am signed in in this browser
    And I open the project
    When I set the fewest files of the gallery to 2 and the most to 3
    And I open the page with the gallery
    Then I see "Files: 0 (2 to 3), 2 missing"
    And the screen passes the accessibility check
    When I press "Publish"
    Then I see "Pictures needs more files: 2 missing (at least 2)"
    And the page is not published
    When I add both images to the gallery
    Then I see "Files: 2 (2 to 3)"
    When I press "Publish"
    Then the site gets both images of the gallery
