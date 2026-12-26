package accounts

import (
	"context"
	"time"

	"github.com/30blackbirds/resotone/internal/ratelimit"
)

// Limits are the operator's rate limits (US-R004, decision on C-2).
type Limits struct {
	// Account is wrong passwords per account address.
	Account ratelimit.Rule
	// Source is requests to the sign-in routes per source address.
	Source ratelimit.Rule
	// Mail is mails asked for per address: sign-up, resend, link, reset.
	Mail ratelimit.Rule
}

// DefaultLimits: 10 wrong passwords per address in 15 minutes; 100 sign-in
// requests per source address in 15 minutes; 5 mails per address an hour.
// An account is never locked for good: that would let anyone lock anyone out.
var DefaultLimits = Limits{
	Account: ratelimit.Rule{Limit: 10, Window: 15 * time.Minute},
	Source:  ratelimit.Rule{Limit: 100, Window: 15 * time.Minute},
	Mail:    ratelimit.Rule{Limit: 5, Window: time.Hour},
}

// Limiter counts events per key. Take counts one and says how long to wait
// when the rule is now exceeded. Give takes one back from the current window:
// a password check counts before it runs, so concurrent guesses cannot all
// slip under the limit, and a right password gives its count back.
type Limiter interface {
	Take(ctx context.Context, key []byte, r ratelimit.Rule, now time.Time) (time.Duration, error)
	Give(ctx context.Context, key []byte, r ratelimit.Rule, now time.Time) error
}
