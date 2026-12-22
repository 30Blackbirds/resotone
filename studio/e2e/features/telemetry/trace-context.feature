Feature: An editor call is one trace from the browser to the API
  Studio sends a W3C traceparent on every call to its own API, so the API's
  span joins the browser's trace. No other origin gets one.

  Background:
    Given I have an organisation with a project
    And I am signed in in this browser

  Scenario: Opening a project sends its calls in a trace the API joins
    When I open my project in the editor
    Then every call to the API carried a valid traceparent
    And no other origin got a traceparent
    And the API recorded a span in the trace of that call
