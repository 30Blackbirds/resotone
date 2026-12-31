package activitytest

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// Entries are the new entries of some projects and organisations, each as Line
// writes it, in order.
type Entries map[uuid.UUID][]string

// Answer is what the API answered.
type Answer struct {
	Code int
	Body []byte
}

// JSON reads the body into dst.
func (a Answer) JSON(t testing.TB, dst any) {
	t.Helper()
	if err := json.Unmarshal(a.Body, dst); err != nil {
		t.Fatalf("read %s: %v", a.Body, err)
	}
}

// Change is one request that changes something.
type Change struct {
	Route string
	// Path fills in the route's {names}, in their order; what is left is added
	// at the end.
	Path    []string
	Project uuid.UUID
	Body    any
	// Refused is the path of a request that is refused also to who may, for a
	// route that needs no role.
	Refused []string
	// Then does the job that the request asked for.
	Then func()
	// Nobody is set when nobody is told who it was.
	Nobody bool
	Want   Entries
	// WantNew is Want for a change whose answer tells where it was made.
	WantNew func(Answer) Entries
}

// Feed makes changes over the API and compares what each writes in Activity
// (US-R341), wherever it writes it.
type Feed struct {
	T *testing.T
	// Call sends a request as somebody.
	Call func(as, method, path string, project uuid.UUID, body any) Answer
	// Rows are all entries there are, oldest first.
	Rows func() []activity.Row
	// Who is what an entry says of a change somebody made.
	Who func(as string) activity.Actor
	// Others are refused every change.
	Others []string
	// Written has the actions that the changes of each route wrote.
	Written map[string][]string
	seen    map[uuid.UUID]bool
}

// fresh are the entries since the last call.
func (f *Feed) fresh() []activity.Row {
	if f.seen == nil {
		f.seen, f.Written = map[uuid.UUID]bool{}, map[string][]string{}
	}
	var out []activity.Row
	for _, r := range f.Rows() {
		if !f.seen[r.ID] {
			f.seen[r.ID] = true
			out = append(out, r)
		}
	}
	return out
}

// Settle forgets the entries there are, after changes that only prepare.
func (f *Feed) Settle() { f.fresh() }

// Expect fails the test unless the entries since the last look are want and no
// more, all by one actor. It returns their actions.
func (f *Feed) Expect(what string, by activity.Actor, want Entries) []string {
	f.T.Helper()
	places := map[uuid.UUID][]activity.Row{}
	var actions []string
	for _, r := range f.fresh() {
		place := r.Project
		if place == uuid.Nil {
			place = r.Org
		}
		places[place] = append(places[place], r)
		actions = append(actions, r.Action)
	}
	for place := range want {
		if _, ok := places[place]; !ok {
			places[place] = nil
		}
	}
	for place, rows := range places {
		w := Watch{Rows: func(uuid.UUID) []activity.Row { return rows }, By: by}
		w.Expect(f.T, what, place, want[place]...)
	}
	return actions
}

var pathName = regexp.MustCompile(`\{[^}]+\}`)

func (f *Feed) send(as string, c Change, path []string) Answer {
	f.T.Helper()
	method, url, _ := strings.Cut(c.Route, " ")
	url = pathName.ReplaceAllStringFunc(url, func(string) string {
		if len(path) == 0 {
			f.T.Fatalf("%s: a name has no value", c.Route)
		}
		next := path[0]
		path = path[1:]
		return next
	})
	return f.Call(as, method, url+strings.Join(path, ""), c.Project, c.Body)
}

func (f *Feed) refuse(as string, c Change, path []string) {
	f.T.Helper()
	if a := f.send(as, c, path); a.Code < 400 || a.Code >= 500 {
		f.T.Fatalf("%s as %q = %d %s, want a refusal", c.Route, as, a.Code, a.Body)
	}
	if n := len(f.fresh()); n > 0 {
		f.T.Fatalf("%s: a refused attempt wrote %d entries", c.Route, n)
	}
}

// Make makes a change as somebody: first refused to the others, then for real.
func (f *Feed) Make(as string, c Change) Answer {
	f.T.Helper()
	f.Settle()
	if c.Refused != nil {
		f.refuse(as, c, c.Refused)
	} else {
		for _, other := range f.Others {
			f.refuse(other, c, c.Path)
		}
	}
	a := f.send(as, c, c.Path)
	if a.Code/100 != 2 {
		f.T.Fatalf("%s as %q = %d %s", c.Route, as, a.Code, a.Body)
	}
	if c.Then != nil {
		c.Then()
	}
	if c.WantNew != nil {
		c.Want = c.WantNew(a)
	}
	by := f.Who(as)
	if c.Nobody {
		by.Person = uuid.Nil
	}
	f.Written[c.Route] = append(f.Written[c.Route], f.Expect(c.Route, by, c.Want)...)
	return a
}

// Same makes a request that is allowed and changes nothing.
func (f *Feed) Same(as string, c Change) Answer {
	f.T.Helper()
	f.Settle()
	a := f.send(as, c, c.Path)
	if a.Code/100 != 2 {
		f.T.Fatalf("%s as %q = %d %s", c.Route, as, a.Code, a.Body)
	}
	if n := len(f.fresh()); n > 0 {
		f.T.Errorf("%s wrote %d entries for no change", c.Route, n)
	}
	return a
}

// HoldsNone fails the test when an entry holds one of texts, in any column.
func (f *Feed) HoldsNone(texts ...string) {
	f.T.Helper()
	for _, r := range f.Rows() {
		all, err := json.Marshal(r)
		if err != nil {
			f.T.Fatal(err)
		}
		all = append(all, r.Details...)
		for _, s := range texts {
			if s == "" || strings.Contains(string(all), s) {
				f.T.Errorf("the entry %s holds %q", all, s)
			}
		}
	}
}
