package delivery

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/query"
	"github.com/30blackbirds/resotone/internal/schema"
)

// maxOffset bounds ?offset. A page deep into a list costs the database the rows
// it skips, so an offset is capped where a consumer would more sensibly narrow
// the list with a filter.
const maxOffset = 100000

// listQuery is what a catalog request asks for beyond limit and cursor.
type listQuery struct {
	where  *query.Filter
	sort   *query.Sort
	offset int
	total  bool
	// tags keeps documents carrying every one of them (?tag=a&tag=b or
	// ?tag=a,b). A tag the project does not have matches nothing: an empty
	// list, not an error (US-R263).
	tags []string
}

// sorted reports whether the list is paged by position (offset) rather than by
// cursor: a cursor is a position in the default order only.
func (q listQuery) positional() bool { return q.sort != nil || q.offset > 0 }

// listParams reads ?filter, ?sort, ?offset and ?total for a list of type typ. A
// bad value is a message for a 400, never a silent default: a filter that is
// ignored would answer with every document.
func (h *Handlers) listParams(r *http.Request, typ string) (listQuery, string) {
	var lq listQuery
	v := r.URL.Query()
	for _, name := range []string{"filter", "sort", "offset", "total"} {
		if len(v[name]) > 1 {
			return lq, fmt.Sprintf("%s was sent more than once; send it once (join filters with and)", name)
		}
	}
	if s := v.Get("filter"); s != "" {
		expr, err := query.Parse(s)
		if err == nil {
			lq.where, err = query.Bind(schema.FromContext(r.Context()), typ, expr)
		}
		if err != nil {
			return lq, queryMsg(err)
		}
	}
	if s := v.Get("sort"); s != "" {
		terms, err := query.ParseSort(s)
		if err == nil {
			lq.sort, err = query.BindSort(schema.FromContext(r.Context()), typ, terms)
		}
		if err != nil {
			return lq, queryMsg(err)
		}
	}
	if s := v.Get("offset"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > maxOffset {
			return lq, fmt.Sprintf("offset must be a whole number from 0 to %d", maxOffset)
		}
		lq.offset = n
	}
	for _, raw := range v["tag"] {
		for _, t := range strings.Split(raw, ",") {
			t = strings.TrimSpace(t)
			if !content.ValidTagName(t) {
				return lq, fmt.Sprintf("tag %q is not a tag name: lowercase a-z, 0-9, '-' and '_'", t)
			}
			lq.tags = append(lq.tags, t)
		}
	}
	switch v.Get("total") {
	case "", "false", "0":
	case "true", "1":
		lq.total = true
	default:
		return lq, "total must be true or false"
	}
	if lq.positional() && v.Get("cursor") != "" {
		return lq, "cursor cannot be combined with sort or offset: a cursor is a position in the default order; page a sorted list with offset"
	}
	return lq, ""
}

func queryMsg(err error) string {
	var qe *query.Error
	if errors.As(err, &qe) {
		return qe.Msg
	}
	return "invalid query"
}
