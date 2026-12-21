package media

import "github.com/30blackbirds/resotone/internal/testfake"

// The fake people these tests use, from rockfaker via internal/testfake. Each name is the
// role it plays; the same index is the same person in every file here.
var (
	subjectPerson      = testfake.Person(0)
	photographerPerson = testfake.Person(1)
	// nordicPerson has æ, ø or å in the name, for the accent-blind search.
	nordicPerson = testfake.Nordic()
	// musician is a band member with an instrument, for alt text.
	musician = testfake.Band(0).Members[0]
)

// Tags as an editor types them, from the same fixture.
var (
	genreTag      = testfake.Tag(0)
	otherGenreTag = testfake.Tag(4)
	nordicTag     = testfake.Tag(3) // has ø
)
