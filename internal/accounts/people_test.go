package accounts

import "github.com/30blackbirds/resotone/internal/testfake"

// The fake people these tests use, from rockfaker via internal/testfake. Each name is the
// role or the address it replaced; the same index is the same person in every file here.
var (
	majaPerson     = testfake.Person(0)
	mPerson        = testfake.Person(1)
	newcomerPerson = testfake.Person(2)
	ownerPerson    = testfake.Person(3)
	xPerson        = testfake.Person(4)
	takenPerson    = testfake.Person(5)
	nobodyPerson   = testfake.Person(6)
	aPerson        = testfake.Person(7)
	nPerson        = testfake.Person(8)
	uPerson        = testfake.Person(9)
	otherPerson    = testfake.Person(10)
	pPerson        = testfake.Person(11)
	lPerson        = testfake.Person(12)
	ivyPerson      = testfake.Person(13)
	invitedPerson  = testfake.Person(14)
	erasedPerson   = testfake.Person(15)
	donePerson     = testfake.Person(16)
	pendingPerson  = testfake.Person(18)
	ignoredPerson  = testfake.Person(20)
	iPerson        = testfake.Person(21)
	cPerson        = testfake.Person(22)
	adaPerson      = testfake.Person(23)
)

// acme is the organisation invitations are mailed for.
var acme = testfake.Organisation(0)
