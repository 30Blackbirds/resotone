package httpapi

import "github.com/30blackbirds/resotone/internal/testfake"

// The fake people these tests use, from rockfaker via internal/testfake. Each name is the
// role or the address it replaced; the same index is the same person in every file here.
var (
	adaPerson          = testfake.Person(0)
	evePerson          = testfake.Person(1)
	aPerson            = testfake.Person(2)
	subjectPerson      = testfake.Person(3)
	photographerPerson = testfake.Person(4)
)

// A tag as an editor types it, from the same fixture.
var genreTag = testfake.Tag(0)
