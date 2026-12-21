package lists

import (
	"strings"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// The tags and list values these tests use come from rockfaker with seed 42
// (internal/testfake), named once here. Their alphabetical order is the one
// the tests assert: live < media < news < press, bebop < jazz < pop < rock,
// loppen < rust < vega.
var (
	bebopValue     = genreName(2)
	jazzValue      = genreName(7)
	popValue       = genreName(6)
	rockValue      = genreName(4)
	rocknrollValue = genreName(0)
	rockName       = testfake.Tag(4)
	loppenValue    = venueName(1)
	rustValue      = venueName(0)
	vegaValue      = venueName(3)
	loppenName     = testfake.Venue(1).Name
	rustName       = testfake.Venue(0).Name
	vegaName       = testfake.Venue(3).Name
)

// genreName is rockfaker genre i as a tag name or list value: "Viking Metal"
// is viking-metal. The indices used have no æ, ø or å.
func genreName(i int) string { return strings.ReplaceAll(strings.ToLower(testfake.Tag(i)), " ", "-") }

// venueName is rockfaker venue i as a list value: "Ekko Klub" is ekko-klub.
func venueName(i int) string {
	return strings.ReplaceAll(strings.ToLower(testfake.Venue(i).Name), " ", "-")
}
