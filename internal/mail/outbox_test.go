package mail

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// With the database away, the queue says so: a mail that was not stored is
// never taken for one that will be sent, and "was it given up" has no answer.
func TestTheQueueSaysWhenTheDatabaseIsAway(t *testing.T) {
	// Port 1 of loopback: nothing listens there.
	pool, err := pgxpool.New(t.Context(), "postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	o := NewOutbox(pool, nil)

	if err := o.Enqueue(t.Context(), Message{Kind: "test", To: okPerson.Email, Subject: "s", Body: "b"}); err == nil {
		t.Error("Enqueue: no error, want one")
	}
	if got, err := o.Undelivered(t.Context(), uuid.New()); err == nil || got != nil {
		t.Errorf("Undelivered = %v, %v, want an error", got, err)
	}
	// About nothing there is nothing to ask the database.
	if got, err := o.Undelivered(t.Context()); err != nil || len(got) != 0 {
		t.Errorf("Undelivered() = %v, %v, want none", got, err)
	}
	if now := o.now(); time.Since(now) > time.Minute {
		t.Errorf("the clock says %v, want the time now", now)
	}
}
