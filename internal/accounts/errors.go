package accounts

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Error is a refusal the API passes on: a status, a stable code Studio can
// branch on, a message, and for a field error the field.
type Error struct {
	Status     int
	Code       string
	Field      string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Message }

func refusal(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

func fieldError(field, format string, args ...any) *Error {
	e := refusal(http.StatusBadRequest, "invalid", format, args...)
	e.Field = field
	return e
}

// The refusals the service gives. Each says the same thing whatever the
// reason behind it, where the reason would tell someone whether an address
// has an account.
var (
	// ErrNoDatabase is every route on an installation without a database.
	ErrNoDatabase = refusal(http.StatusNotImplemented, "no_database", "accounts need a database")
	// ErrNoMail is a route that needs mail on an installation that cannot send it.
	ErrNoMail = refusal(http.StatusNotImplemented, "no_mail", "this installation cannot send email")
	// ErrSignUpClosed is creating an account where self-registration is off.
	ErrSignUpClosed = refusal(http.StatusForbidden, "sign_up_closed", "this installation does not let people create accounts")
	// ErrCredentials is every failed password sign-in: unknown address, wrong
	// password, an address not confirmed yet, erased account.
	ErrCredentials = refusal(http.StatusUnauthorized, "credentials", "wrong email or password")
	// ErrDisabled is a person who proved who they are and is disabled in every
	// organisation they belong to (US-R032).
	ErrDisabled = refusal(http.StatusForbidden, "account_disabled", "account disabled")
	// ErrLinkInvalid is a link token that is malformed or unknown.
	ErrLinkInvalid = refusal(http.StatusBadRequest, "link_invalid", "this link is not valid")
	// ErrLinkExpired is a link that expired or was used.
	ErrLinkExpired = refusal(http.StatusGone, "link_expired", "this link has expired or was already used")
	// ErrLinkUsed is a confirmation link of an account that is confirmed.
	ErrLinkUsed = refusal(http.StatusGone, "link_used", "this link was already used; sign in")
	// ErrEmailTaken is a change of address to one that has an account.
	ErrEmailTaken = refusal(http.StatusConflict, "email_taken", "this address cannot be used")
	// ErrCurrentPassword is a password change with the wrong current password.
	ErrCurrentPassword = refusal(http.StatusForbidden, "current_password", "the current password is wrong")
	// ErrUnconfirmed is a password link for an account that could not sign in
	// with the new password either. Only the operator is told.
	ErrUnconfirmed = refusal(http.StatusConflict, "unconfirmed", "the address of this account was never confirmed, so a new password would not let its owner sign in")
	// ErrNotAccount is an account route for a person who signs in elsewhere.
	ErrNotAccount = refusal(http.StatusConflict, "provider_account", "this account is managed by your sign-in provider")
)

// throttled is a 429 that says when to try again.
func throttled(after time.Duration) *Error {
	e := refusal(http.StatusTooManyRequests, "throttled", "too many attempts; try again later")
	e.RetryAfter = after
	return e
}

// AsError is err as an *Error, if it is one.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
