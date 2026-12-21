package components

import (
	"strings"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// The list values these tests use come from rockfaker's genres with seed 42
// (internal/testfake), named once here.
var (
	jazzValue = genreName(7)
	popValue  = genreName(6)
	rockValue = genreName(4)
)

// genreName is rockfaker genre i as a list value: "Viking Metal" is
// viking-metal. The indices used have no æ, ø or å.
func genreName(i int) string { return strings.ReplaceAll(strings.ToLower(testfake.Tag(i)), " ", "-") }
