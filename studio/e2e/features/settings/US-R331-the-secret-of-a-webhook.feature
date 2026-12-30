@US-R331
Feature: Make and show the secret of a Signed JSON webhook
  As a developer, I want the secret of a Signed JSON webhook to be made for me
  and shown once, so that my receiver can check the signature.

  @AC-2 @AC-4
  Scenario: The secret is shown once, and signs what my receiver gets
    Given I have an organisation with a project
    And the project has a page that is a draft
    And I have a receiver
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Webhooks" in the settings
    And I press "Add webhook"
    And I add the Signed JSON webhook "Search" to my receiver
    Then I am shown the secret of the webhook
    And the dialog says "You cannot see this again"
    And the dialog passes the accessibility check
    When I press "Done"
    Then the webhook "Search" says "Signed JSON" and "Secret set"
    And the secret I was shown is nowhere on the screen
    When the page is published
    Then my receiver gets the change, signed with the secret
