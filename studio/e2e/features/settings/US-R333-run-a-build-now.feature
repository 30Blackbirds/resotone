@US-R333
Feature: Run a build now and see the last call
  As a developer, I want to start a build by hand and see how the last call
  went, so that I know the site is rebuilt.

  @AC-1 @AC-2 @AC-5
  Scenario: Run now calls the build service at once
    Given I have an organisation with a project
    And I have a receiver
    And the project has the build hook "Site build" to my receiver
    And I am signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Webhooks" in the settings
    Then the webhook "Site build" says "Build hook" and "No calls yet"
    When I press "Run now: Site build"
    Then I see "Build started"
    And the webhook "Site build" says "Build hook" and "200"
    And my receiver was called once, with an empty body
    And the screen passes the accessibility check

  @AC-6
  Scenario: A Publisher runs a build and sees no address
    Given I have an organisation with a project
    And I have a receiver
    And the project has the build hook "Site build" to my receiver
    And "the publisher" has the role "publisher" in my project
    And "the publisher" is signed in in this browser
    And I open the project
    When I press "Project settings"
    And I go to "Webhooks" in the settings
    And I press "Run now: Site build"
    Then I see "Build started"
    And the webhook "Site build" says "Site build" and "It worked"
    And my receiver was called once, with an empty body
    And the address of my receiver is nowhere on the screen
    And the screen passes the accessibility check
