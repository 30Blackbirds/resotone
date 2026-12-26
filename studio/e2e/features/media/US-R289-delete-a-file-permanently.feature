@US-R289
Feature: Delete a file permanently
  As a project administrator, I want to remove a file in the bin for good,
  so that a file that must go is gone, bytes included.

  @AC-1
  Scenario: Deleting an unused file asks first, and takes it out of the library
    Given I have an organisation with a project
    And the project has an image
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I open the image
    And I delete the image
    Then the image is not in Media

  @AC-1
  Scenario: A used file says where it is used, and is not deleted
    Given I have an organisation with a project
    And the project has a page that uses the image
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I open the image
    Then I see that the image is used on the page
    And I cannot delete the image

  @AC-4
  Scenario: "Delete permanently" asks first, saying it cannot be undone, and removes the file
    Given I have an organisation with a project
    And my project has a file in the bin
    And I am signed in in this browser
    When I open the file in the bin of my project's media
    And I press "Delete permanently"
    Then I am asked to confirm, and told it cannot be undone
    And the dialog passes the accessibility check
    When I confirm "Delete permanently"
    Then the file is no longer in the bin
    And the file is gone from my project

  @AC-4
  Scenario: Cancelling keeps the file in the bin
    Given I have an organisation with a project
    And my project has a file in the bin
    And I am signed in in this browser
    When I open the file in the bin of my project's media
    And I press "Delete permanently"
    And I cancel the confirmation
    Then the file is still in the bin

  @AC-5
  Scenario: Someone who is not an administrator is not offered "Delete permanently"
    Given "the inviter" has an organisation with a project
    And the project of "the inviter" has a file in the bin
    And "the inviter" invited me as an editor of the project
    And I accepted the invitation
    And I am signed in in this browser
    When I open the file in the bin of the media of "the inviter"'s project
    Then I see a button "Restore"
    And I see no button "Delete permanently"

  @AC-7
  Scenario: Several files are deleted together, except the one in use
    Given I have an organisation with a project
    And the project has an image, and another that a page uses
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I select both images
    Then the dialog passes the accessibility check
    When I delete the selected images
    Then only the image in use is left, and I am told why
