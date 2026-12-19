package accounts

import "time"

// Clock tells the time. Every expiry and every rate limit window is measured
// with it, never with the database's now(), so a test can move time.
type Clock interface{ Now() time.Time }

// SystemClock is the wall clock.
type SystemClock struct{}

// Now is time.Now.
func (SystemClock) Now() time.Time { return time.Now() }
