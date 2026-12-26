package orgs

import (
	"net/http"
	"strconv"
)

// MaxPage is the most items one page of a list carries, and how many it
// carries when the caller does not say.
const MaxPage = 200

// Page is a part of a list: at most Limit items, after the first Offset.
type Page struct{ Limit, Offset int }

// pageOf is the part of all that page names.
func pageOf[T any](all []T, page Page) []T {
	from := min(page.Offset, len(all))
	return all[from:min(from+page.Limit, len(all))]
}

// queryPage reads ?limit= and ?offset=. A limit above MaxPage is MaxPage; it
// answers 400 itself for anything that is not a page.
func queryPage(w http.ResponseWriter, r *http.Request) (Page, bool) {
	page := Page{Limit: MaxPage}
	for name, to := range map[string]*int{"limit": &page.Limit, "offset": &page.Offset} {
		v := r.URL.Query().Get(name)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || (name == "limit" && n == 0) {
			writeJSON(w, http.StatusBadRequest, errBody("limit must be a whole number from 1 and offset one from 0"))
			return Page{}, false
		}
		*to = n
	}
	page.Limit = min(page.Limit, MaxPage)
	return page, true
}
