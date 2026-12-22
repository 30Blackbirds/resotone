@US-R150
Feature: Edit the site's general settings
  As an editor, I want one place for everything that is not a page, so that
  the whole site shows the same name, logo and contact details.

  @AC-1
  Scenario: The menu bar and the command palette open Global settings on its first tab
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    When I open "Global settings" from the menu bar
    Then Global settings is open on the tab "General"
    When I close the window
    And I go to "Global settings" from the command palette
    Then Global settings is open on the tab "General"
    And the window passes the accessibility check

  @AC-2
  Scenario: The tab shows the fields of the project's general settings component
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then the tab shows the fields "Site name, Logo, Contact email, Address and Footer text"

  @AC-4 @AC-10
  Scenario: Each global component gets a tab, a new one at once
    Given I have an organisation with a project
    And the project has the general settings component
    And the project has a navigation
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then the tabs are "General and the navigation"
    When an administrator adds the global component "SEO_defaults" in Components
    And I close the window
    And I open Global settings
    Then the tabs are "General, the navigation and SEO defaults"

  @AC-5
  Scenario: The logo is chosen in the media library
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    And I press "Choose a file" in the field "Logo"
    Then the media library opens to choose a file

  @AC-6
  Scenario: Help text and required marks show as on a page
    Given I have an organisation with a project
    And the project has the general settings component
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then the field "Footer text" is marked required
    And the field "Contact email" says "Where visitors write to"

  @AC-7
  Scenario: A project without global components says so and leads an administrator to Components
    Given I have an organisation with a project
    And I am signed in in this browser
    And I open the project
    When I open "Global settings" from the menu bar
    Then I see "No global components yet"
    And I see a button "Open Components"

  @AC-8
  Scenario: Translated fields follow the language menu
    Given I have an organisation with a project
    And the project has the general settings component
    And the project has a global component with a translated field
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    And I open the tab "Branding"
    And I choose "English" in the language menu
    Then the field "Tagline" shows only the language "en"
    When I choose "Danish" in the language menu
    Then the field "Tagline" shows only the language "da"

  @AC-9
  Scenario: An editor edits
    Given "the inviter" has an organisation with a project
    And the project has the general settings component
    And "the inviter" gave me the role "editor" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then I can change the fields
    And I see a button "Save"

  @AC-9
  Scenario: A viewer reads
    Given "the inviter" has an organisation with a project
    And the project has the general settings component
    And "the inviter" gave me the role "viewer" in the project
    And I accepted the invitation
    And I am signed in in this browser
    And I open the project
    When I open Global settings
    Then I cannot change the fields
    And I see no button "Save"
