// Package e2efake holds the stand-ins the browser tests run Resotone against:
// a mail sink that speaks just enough SMTP to receive Resotone's mail, an
// OpenID Connect provider that signs anyone in as whatever address the test
// types, and a control endpoint that ages a mailed link or an invitation so a
// test can open an expired one without waiting a day.
//
// None of it is used by the server. It runs as its own process
// (cmd/resotone-e2efake), started by scripts/e2e-stack.sh, so the same stack
// works with Docker and without it. Every listener binds to loopback.
package e2efake
