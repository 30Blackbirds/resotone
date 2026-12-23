@US-R292
Feature: Who may use Media
  As an organisation, I want clear roles for Media, so that files are handled
  by the right people.

  @AC-1
  Scenario Outline: The role "<role>" can upload, organise, edit, replace and delete
    Given "the inviter" has an organisation with a project
    And "the inviter" gave me the role "<role>" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I add a folder
    And I drop an image on Media
    Then the image is uploaded
    When I open the image
    And I change the copyright of the image
    And I replace the image
    And I delete the image
    Then the image is not in Media

    Examples:
      | role      |
      | editor    |
      | publisher |
      | admin     |

  @AC-2
  Scenario: A viewer can browse and search, and change nothing
    Given "the inviter" has an organisation with a project
    And the project has an image
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open Media
    And I search Media for the image
    Then the image is in Media
    And Media offers me no "Upload"
    And Media offers me no "New folder"
    When I open the image
    Then I cannot change the details of the image
    And Media offers me no "Replace file"
    And Media offers me no "Delete"
    And the dialog passes the accessibility check
