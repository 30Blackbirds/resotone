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
