// Package mail sends Resotone's own mail: the links that confirm an address,
// sign a person in, reset a password or invite someone.
//
// There is one path. A mail is put in a durable queue (the mail_outbox table)
// and a worker in the server process sends it over SMTP, retrying with growing
// pauses and giving up after a fixed number of tries. So a mail server that is
// down for an hour delays mail; it does not lose it, and it never fails the
// request that asked for it.
//
// A mail's body holds a link that signs someone in, so the body is cleared as
// soon as the mail is sent or given up on, and no log line carries an address,
// a subject's personal part or a body.
package mail

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/google/uuid"
)

// Message is one mail to one address. Kind names the template it came from
// ("confirm", "sign_in", ...): it is what logs and telemetry may say about a
// mail.
type Message struct {
	Kind    string
	To      string
	Subject string
	Body    string
	// About is what a signed-in person asked for with this mail: the person
	// whose address it changes, or the invitation it carries. It is how they are
	// told that it could not be delivered. The zero id is a mail nobody signed in
	// asked for; that one failing is only logged.
	About uuid.UUID
}

// Sender delivers a message now. SMTP is the one implementation; tests use a
// fake.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Queue accepts a message for delivery later. The Postgres outbox is the one
// implementation.
type Queue interface {
	Enqueue(ctx context.Context, m Message) error
	// Undelivered is those of about whose newest mail was given up.
	Undelivered(ctx context.Context, about ...uuid.UUID) (map[uuid.UUID]bool, error)
}

// ErrPermanent marks a send failure that retrying cannot fix: the server
// refused the recipient or the message for good (an SMTP 5xx).
var ErrPermanent = errors.New("mail: permanent failure")

// Valid reports whether the message can be sent at all: one plain address,
// a subject and a body without header injection.
func (m Message) Valid() error {
	if m.Kind == "" {
		return fmt.Errorf("mail: message has no kind")
	}
	if a, err := mail.ParseAddress(m.To); err != nil || a.Address != m.To {
		return fmt.Errorf("mail: %s: the recipient is not one plain address", m.Kind)
	}
	if m.Subject == "" || strings.ContainsAny(m.Subject, "\r\n") {
		return fmt.Errorf("mail: %s: the subject is empty or has a line break", m.Kind)
	}
	if m.Body == "" {
		return fmt.Errorf("mail: %s: the body is empty", m.Kind)
	}
	return nil
}
