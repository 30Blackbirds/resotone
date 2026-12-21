package tags

import (
	"strings"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// The tags and list values these tests use come from rockfaker with seed 42
// (internal/testfake), named once here. Their alphabetical order is the one
// the tests assert: live < media < news < press, bebop < jazz < pop < rock,
// loppen < rust < vega.
var (
	liveTag    = genreName(2)
	mediaTag   = genreName(7)
	newsTag    = genreName(6)
	pressTag   = genreName(1)
	pressLabel = testfake.Tag(1)
)

// genreName is rockfaker genre i as a tag name or list value: "Viking Metal"
// is viking-metal. The indices used have no æ, ø or å.
func genreName(i int) string { return strings.ReplaceAll(strings.ToLower(testfake.Tag(i)), " ", "-") }
