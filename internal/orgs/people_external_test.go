//go:build integration

package orgs_test

import (
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// The fake people these tests use, from rockfaker via internal/testfake. Each name is the
// handle or the address it replaced; the same index is the same person in every file here.
var (
	adaPerson       = testfake.Person(0)
	boPerson        = testfake.Person(1)
	cyPerson        = testfake.Person(2)
	deePerson       = testfake.Person(3)
	diPerson        = testfake.Person(4)
	evePerson       = testfake.Person(5)
	malPerson       = testfake.Person(6)
	newbiePerson    = testfake.Person(7)
	opsPerson       = testfake.Person(8)
	zedPerson       = testfake.Person(9)
	oneMorePerson   = testfake.Person(10)
	ePerson         = testfake.Person(11)
	zPerson         = testfake.Person(12)
	fayPerson       = testfake.Person(13)
	oldPerson       = testfake.Person(14)
	newcomerPerson  = testfake.Person(15)
	newcomer2Person = testfake.Person(16)
	newcomer3Person = testfake.Person(17)
	lastPerson      = testfake.Person(18)
)

// handles maps the bearer token a test signs in with to the person behind it: the verifier
// gives that person's name, and person() their address, to a token seen for the first time.
var handles = map[string]testfake.PersonData{
	"ada": adaPerson, "bo": boPerson, "cy": cyPerson, "dee": deePerson, "di": diPerson,
	"eve": evePerson, "mal": malPerson, "newbie": newbiePerson, "ops": opsPerson, "zed": zedPerson,
}

// The organisations these tests create. acmeSlug is the address Resotone derives from acme's
// name; SlugFromName has its own unit test (policy_test.go), so using it here is not circular.
var (
	acme   = testfake.Organisation(0)
	agency = testfake.Organisation(1)
	label  = testfake.Organisation(2)
	// Rockfaker has three organisations; further ones take a band's and a
	// venue's name.
	festival = testfake.OrganisationData{Name: testfake.Band(0).Name}
	studio   = testfake.OrganisationData{Name: testfake.Venue(0).Name}
	acmeSlug = orgs.SlugFromName(acme.Name)
)
