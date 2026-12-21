//go:build integration

package app

import "github.com/30blackbirds/resotone/internal/testfake"

// The fake people these tests use, from rockfaker via internal/testfake. Each name is the
// role or the address it replaced; the same index is the same person in every file here.
var (
	majaPerson   = testfake.Person(0)
	studioPerson = testfake.Person(1)
)

// agency is the organisation the admin one-shot tests create.
var agency = testfake.Organisation(1)
