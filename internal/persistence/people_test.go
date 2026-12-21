//go:build integration

package persistence

import "github.com/30blackbirds/resotone/internal/testfake"

// The fake people these tests use, from rockfaker via internal/testfake. Each name is the
// role or the address it replaced; the same index is the same person in every file here.
var (
	firstLoginPerson   = testfake.Person(0)
	lastLoginPerson    = testfake.Person(1)
	otherPerson        = testfake.Person(2)
	invitedTwicePerson = testfake.Person(3)
	expiredPerson      = testfake.Person(4)
)
