package httpapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
)

// allRoutes is every route of the API, by pattern.
func allRoutes() []string {
	h := &Handlers{}
	var out []string
	for _, rt := range slices.Concat(h.Routes(), h.PersonRoutes(), h.SignedInRoutes(), h.PublicRoutes()) {
		out = append(out, rt.Pattern)
	}
	return out
}

// Every route that can change something says what it writes in Activity, or why
// it writes nothing: a route nobody thought about fails here, and so does one
// that is listed and gone. A route that is listed without a case fails
// activitytest.Covered, for a project in internal/app and for people,
// organisations and whole projects in internal/orgs.
func TestEveryWritingRouteSaysWhatItWritesInActivity(t *testing.T) {
	all := allRoutes()
	for _, pattern := range all {
		w, listed := activitytest.Routes[pattern]
		if !listed {
			if !strings.HasPrefix(pattern, "GET ") {
				t.Errorf("%s can change something: name its actions in activitytest.Routes, or why it writes none", pattern)
			}
			continue
		}
		if (len(w.Actions) == 0) == (w.Why == "") {
			t.Errorf("%s: want actions, or why there are none, and not both", pattern)
		}
	}
	for pattern := range activitytest.Routes {
		if !slices.Contains(all, pattern) {
			t.Errorf("%s is in activitytest.Routes and is no route", pattern)
		}
	}
}

// Every action in the list is written by something.
func TestEveryActionHasSomethingThatWritesIt(t *testing.T) {
	written := map[string]bool{}
	for _, w := range activitytest.Routes {
		for _, a := range w.Actions {
			written[a] = true
		}
	}
	for _, d := range activity.Actions() {
		if _, server := activitytest.NotFromARoute[d.Name]; written[d.Name] == server {
			t.Errorf("%s: want a route in activitytest.Routes or a reason in activitytest.NotFromARoute, and not both", d.Name)
		}
	}
}
