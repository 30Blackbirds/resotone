@US-R002
Feature: Confirm the email address
  As a person who has just created an account, I want to confirm my email
  address from a link, so that I can sign in.

  @AC-1
  Scenario: "Check your email" says a link was sent and works for 24 hours
    Given I open "Create an account"
    When I create an account with my name, my email and a password of 14 characters
    Then I see the heading "Check your email"
    And I see "It works for 24 hours"
    And the screen passes the accessibility check

  @AC-2
  Scenario: The link asks for a password, which becomes the account's, and signs me in
    Given I signed up but did not confirm my address
    When I open the confirmation link from my mail
    Then I see the heading "Confirm your address"
    And the "Password" field says "At least 12 characters"
    And the screen passes the accessibility check
    When I choose a password of 14 characters and press "Confirm and sign in"
    Then I am signed in
    And I can sign in with the password I chose

  @AC-6
  Scenario: "Send again" sends a new link and the earlier one stops working
    Given I have created an account in Studio
    When I press "Send again"
    Then I see "Sent again"
    And I have received 2 confirmation mails
    When I open the confirmation link from my first mail
    And I choose a password of 14 characters and press "Confirm and sign in"
    Then I see "This link has expired or was already used"
    When I open the confirmation link from my mail
    And I choose a password of 14 characters and press "Confirm and sign in"
    Then I am signed in

  # Known gap, expected to fail until Studio does it: The confirmation page says the link expired but offers no "Send again".
  @AC-7 @fail
  Scenario: A link older than 24 hours says it expired and offers "Send again"
    Given I signed up but did not confirm my address
    And my confirmation link is past its lifetime
    When I open the confirmation link from my mail
    And I choose a password of 14 characters and press "Confirm and sign in"
    Then I see "This link has expired or was already used"
    And I see a button "Send again"

  # Known gap, expected to fail until Studio does it: The confirmation page does not tell a used link from an expired one, and offers no "Sign in".
  @AC-8 @fail
  Scenario: A link that was already used says so and offers "Sign in"
    Given I signed up but did not confirm my address
    When I open the confirmation link from my mail
    And I choose a password of 14 characters and press "Confirm and sign in"
    Then I am signed in
    When I open the same link again
    And I choose a password of 14 characters and press "Confirm and sign in"
    Then I see "This link has expired or was already used"
    And I see a button "Sign in"

  @AC-9
  Scenario: "Back to sign in" returns to the sign-in screen
    Given I have created an account in Studio
    When I press "Back to sign in"
    Then I am on the sign-in screen

  @AC-10
  Scenario: A person with no membership lands on the empty state
    Given I signed up but did not confirm my address
    When I open the confirmation link from my mail
    And I choose a password of 14 characters and press "Confirm and sign in"
    Then I see that I am not in an organisation yet
    And the screen passes the accessibility check

  # Known gap, expected to fail until Studio does it: After accepting, Studio opens the projects overview, not the project in the editor.
  @AC-10 @fail
  Scenario: An invited person lands in the project they were invited to
    Given "the inviter" has an organisation with a project
    And "the inviter" invited me as an editor of the project
    And I signed up but did not confirm my address
    When I open the confirmation link from my mail
    And I choose a password of 14 characters and press "Confirm and sign in"
    Then I see the project open in the editor
