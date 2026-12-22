//go:build integration

package accounts_test

import "github.com/30blackbirds/resotone/internal/testfake"

// The fake people these tests use, from rockfaker via internal/testfake. Each name is the
// role or the address it replaced; the same index is the same person in every file here.
var (
	majaPerson     = testfake.Person(0)
	mPerson        = testfake.Person(1)
	newcomerPerson = testfake.Person(2)
	ownerPerson    = testfake.Person(3)
	takenPerson    = testfake.Person(5)
	nobodyPerson   = testfake.Person(6)
	otherPerson    = testfake.Person(10)
	ivyPerson      = testfake.Person(13)
	danPerson      = testfake.Person(17)
	oldPerson      = testfake.Person(19)
	erasedPerson   = testfake.Person(22)
)

// acme is the organisation the invitation tests create.
var acme = testfake.Organisation(0)
