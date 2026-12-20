// Package accounts is Resotone's own sign-in: accounts with a password, the
// links mailed to confirm an address, sign in or reset a password, and the
// sessions a sign-in starts.
//
// An account is a person of issuer "resotone" whose sub is their own id. It is
// never joined to a person of another issuer by address (OQ-16): a human who
// also signs in through single sign-on is two people.
//
// A session is an opaque token with the SessionPrefix. The database keeps only
// its SHA-256, so a copy of the database signs nobody in, and ending a session
// is deleting a fact, not waiting for a token to expire. Studio's server holds
// the token in its sealed cookie; the browser never sees it.
//
// Nothing here logs or traces an address, a name, a password or a token.
package accounts
