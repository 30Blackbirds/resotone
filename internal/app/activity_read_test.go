package app

import (
	"encoding/csv"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/csvfile"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestReadingActivity(t *testing.T) {
	mine, other, log := uuid.New(), uuid.New(), activity.NewMemoryStore()
	readActivity(t, func(who senders) (*activitytest.Feed, func()) { return projectAPI(t, nil, log, who) }, mine, sendersOf(mine), other, sendersOf(other))
}

type (
	object = map[string]any
	titled struct {
		ID    uuid.UUID
		Title string
	}
	edits struct {
		Count    int
		Document *titled
		Next     *time.Time
	}
	waitingAnswer struct {
		Builds []struct {
			ID     uuid.UUID
			Name   string
			At     time.Time
			Status *int
			Action string
		}
		Changed, Scheduled edits
	}
	summaryAnswer struct {
		Publishes struct {
			Days   []struct{ Count int }
			Total  int
			Before *int
		}
		Counts map[string]int
	}
)

// readActivity is what Activity shows each role of one project (US-R340 to
// US-R346), over the stores as Run wires them.
func readActivity(t *testing.T, open func(senders) (*activitytest.Feed, func()), project uuid.UUID, who senders, other uuid.UUID, others senders) {
	f, failCalls := open(who)
	call := func(as, method, path string, body any, want int) activitytest.Answer {
		t.Helper()
		a := f.Call(as, method, "/api/v1/"+path, project, body)
		if a.Code != want {
			t.Fatalf("%s %s as %s = %d %s, want %d", method, path, as, a.Code, a.Body, want)
		}
		return a
	}
	make := func(as, path string, body any) uuid.UUID {
		t.Helper()
		var made struct {
			ID        uuid.UUID
			Component *struct{ ID uuid.UUID }
		}
		call(as, http.MethodPost, path, body, http.StatusCreated).JSON(t, &made)
		if made.Component != nil {
			return made.Component.ID
		}
		return made.ID
	}
	feed := func(as, query string) (out activity.Answer) {
		t.Helper()
		call(as, http.MethodGet, "activity?"+query, nil, http.StatusOK).JSON(t, &out)
		return out
	}
	actions := func(a activity.Answer) string {
		var out []string
		for i := range a.Entries {
			name := a.Entries[i].Action
			if n := a.Entries[i].Count; n > 1 {
				name += " x" + strconv.Itoa(n)
			}
			out = append(out, name)
		}
		return strings.Join(out, " ")
	}
	expect := func(as, query, want string) activity.Answer {
		t.Helper()
		a := feed(as, query)
		if got := actions(a); got != want {
			t.Errorf("%s, %q = %s, want %s", as, query, got, want)
		}
		return a
	}
	waiting := func(as string) (out waitingAnswer) {
		t.Helper()
		call(as, http.MethodGet, "activity/waiting", nil, http.StatusOK).JSON(t, &out)
		return out
	}
	tree := func(status string) int {
		t.Helper()
		var out struct{ Documents []titled }
		call("editor", http.MethodGet, "documents/tree?status="+status, nil, http.StatusOK).JSON(t, &out)
		return len(out.Documents)
	}

	component := make("admin", "components", object{"name": "page", "kind": "content_type"})
	call("admin", http.MethodPost, "components/"+component.String()+"/fields", object{"name": "title", "type": "string"}, http.StatusCreated)
	build := object{"name": "Build", "url": "https://build.example.com/hook", "events": []string{"published"}}
	hook := make("developer", "webhooks", build)
	first, second := testfake.Album(0).Title, testfake.Album(1).Title
	page := func(slug, title string) uuid.UUID {
		t.Helper()
		return make("editor", "documents", object{"type": "page", "slug": slug, "title": title, "body": object{"title": title}})
	}
	home, tour := page("home", first), page("tour", second)
	publish := func(id uuid.UUID) {
		t.Helper()
		call("publisher", http.MethodPost, "documents/"+id.String()+"/publish", object{}, http.StatusOK)
	}
	save := func(id uuid.UUID, title string) {
		t.Helper()
		call("editor", http.MethodPut, "documents/"+id.String()+"/draft", object{"title": title, "body": object{"title": title}}, http.StatusOK)
	}

	t.Run("nothing waits yet", func(t *testing.T) {
		if w := waiting("admin"); w.Builds == nil || len(w.Builds) != 0 || w.Changed.Count != 0 || w.Scheduled.Count != 0 {
			t.Errorf("waiting = %+v", w)
		}
	})

	publish(home)
	failCalls()
	// A build hook's own call waits a minute for more publishes.
	build["bodyMode"] = "empty"
	call("developer", http.MethodPut, "webhooks/"+hook.String(), build, http.StatusOK)
	renamed := testfake.Album(2).Title
	save(home, first+" 2")
	save(home, renamed)
	soon := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second)
	call("publisher", http.MethodPost, "documents/"+tour.String()+"/schedule", object{"publishAt": soon}, http.StatusCreated)

	const pages = "document.scheduled document.draft_saved x2 document.published document.created x1 document.created"
	t.Run("everybody sees the pages, by the titles of today", func(t *testing.T) {
		want := strings.ReplaceAll(pages, " x1", "")
		for _, as := range []string{"viewer", "reviewer", "editor", "publisher", "developer", "admin"} {
			a := expect(as, "kind=pages", want)
			saved := a.Entries[1]
			if saved.Target.Title != renamed || !saved.Target.Exists || saved.Target.Status != "changed" || saved.Actor.Person.Name != "editor" || saved.Actor.Type != "person" {
				t.Errorf("%s: saved = %+v by %+v", as, saved.Target, saved.Actor)
			}
			if a.Entries[0].Target.ScheduledAt == nil || a.DaysKept != 90 || a.TimeZone != "UTC" || a.NextCursor != nil {
				t.Errorf("%s: %+v", as, a)
			}
		}
	})

	t.Run("a role gets what it may see", func(t *testing.T) {
		viewers := strings.ReplaceAll(pages, " x1", "") + " field.added component.created"
		failed := strings.Replace(viewers, "document.published", "webhook.failed document.published", 1)
		developers := strings.Replace(strings.Replace(failed, " field.added", " webhook.created field.added", 1), "webhook.failed", "webhook.updated webhook.failed", 1)
		for as, want := range map[string]string{"viewer": viewers, "reviewer": viewers, "editor": viewers, "publisher": failed, "developer": developers, "admin": developers} {
			expect(as, "", want)
			if as == "viewer" || as == "reviewer" || as == "editor" {
				expect(as, "kind=webhooks", "")
				expect(as, "kind=people", "")
			}
		}
		for as, want := range map[string]string{"publisher": "webhook.failed", "developer": "webhook.updated webhook.failed webhook.created"} {
			rows := expect(as, "kind=webhooks", want).Entries
			row := rows[len(rows)/2]
			if _, has := row.Details["status"]; has != (as == "developer") || string(row.Details["count"]) != "1" || row.Details["pages"] != nil {
				t.Errorf("%s: details = %v", as, row.Details)
			}
			if len(row.Pages) != 1 || row.Pages[0].ID != home || row.Pages[0].Title != renamed || row.Actor.Person != nil || row.Actor.Type != "system" {
				t.Errorf("%s: after publishing %+v by %+v", as, row.Pages, row.Actor)
			}
		}
	})

	t.Run("filters", func(t *testing.T) {
		editor, publisher := who["editor"].UserID.String(), who["publisher"].UserID.String()
		expect("editor", "scope=mine", "document.draft_saved x2 document.created document.created")
		expect("editor", "scope=mine&member="+editor+"&kind=pages", "document.draft_saved x2 document.created document.created")
		expect("editor", "scope=mine&member="+publisher, "")
		expect("editor", "scope=everyone&member="+publisher, "document.scheduled document.published")
		expect("viewer", "member="+publisher+"&kind=components", "")
		for query, want := range map[string]int{
			"scope=all": 400, "kind=songs": 400, "kind=projects": 400, "member=me": 400, "cursor=x": 400,
			"member=" + uuid.NewString(): 422,
		} {
			call("admin", http.MethodGet, "activity?"+query, nil, want)
		}
	})

	t.Run("a file of what the filters keep, for an Admin", func(t *testing.T) {
		file := func(query string) [][]string {
			t.Helper()
			text, marked := strings.CutPrefix(string(call("admin", http.MethodGet, "activity.csv?"+query, nil, http.StatusOK).Body), csvfile.ByteOrderMark)
			rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
			if err != nil || !marked || len(rows) == 0 || !slices.Equal(rows[0], activity.CSVHeader) {
				t.Fatalf("%q = %q, %v", query, text, err)
			}
			for _, row := range rows[1:] {
				if at, err := time.Parse(time.RFC3339, row[0]); err != nil || time.Since(at) > time.Hour || !strings.HasSuffix(row[0], "+00:00") {
					t.Errorf("%q: the time %q, %v", query, row[0], err)
				}
			}
			return rows[1:]
		}
		lines := func(rows [][]string) string {
			var out []string
			for _, row := range rows {
				out = append(out, strings.Join(row[1:], "|"))
			}
			return strings.Join(out, "\n")
		}
		// The two saves that are one row in the feed are two here.
		saved := "editor|document.draft_saved|document|" + renamed + "|changed"
		tours := "|document|" + second + "|scheduled"
		mine := saved + "\n" + saved + "\neditor|document.created" + tours + "\neditor|document.created|document|" + renamed + "|changed"
		if got := lines(file("kind=webhooks&cursor=" + (activity.Cursor{At: time.Now().AddDate(0, 0, -1), ID: home}).String())); got != "developer|webhook.updated|webhook|Build|\nThe server|webhook.failed|webhook|Build|500\ndeveloper|webhook.created|webhook|Build|" {
			t.Errorf("webhooks =\n%s", got)
		}
		if got := lines(file("member=" + who["editor"].UserID.String())); got != mine {
			t.Errorf("the editor's =\n%s\nwant\n%s", got, mine)
		}
		if got := lines(file("scope=mine")); !strings.HasPrefix(got, "admin|activity.exported|project|") || strings.Contains(got, "editor|") || !strings.HasSuffix(got, "\nadmin|component.created|component|page|") {
			t.Errorf("the admin's own =\n%s", got)
		}
		if got := file("kind=media"); len(got) != 0 {
			t.Errorf("nothing of a kind = %v", got)
		}
		everything := file("")
		if len(everything) < 12 {
			t.Errorf("no filter = %v", everything)
		}
		for query, want := range map[string]int{
			"scope=mentions": 400, "kind=songs": 400, "member=me": 400, "member=" + uuid.NewString(): 422,
		} {
			call("admin", http.MethodGet, "activity.csv?"+query, nil, want)
		}
		for _, as := range []string{"viewer", "reviewer", "editor", "publisher", "developer", "key"} {
			call(as, http.MethodGet, "activity.csv", nil, http.StatusForbidden)
		}
		// Each file is an entry, and a refusal is none.
		if n := len(file("kind=settings")); n != len(everything)-11+1 {
			t.Errorf("%d entries of settings after %d in all", n, len(everything))
		}
	})

	t.Run("what waits, for whoever can act on it", func(t *testing.T) {
		for _, as := range []string{"viewer", "reviewer"} {
			if w := waiting(as); len(w.Builds) != 0 || w.Changed.Count != 0 || w.Scheduled.Count != 0 || w.Changed.Document != nil || w.Scheduled.Next != nil {
				t.Errorf("%s: waiting = %+v", as, w)
			}
		}
		for as, action := range map[string]string{"editor": "", "publisher": "run", "developer": "retry", "admin": "retry"} {
			w := waiting(as)
			if w.Changed.Count != 1 || w.Changed.Count != tree("changed") || w.Changed.Document.ID != home || w.Changed.Document.Title != renamed || w.Changed.Next != nil {
				t.Errorf("%s: changed = %+v", as, w.Changed)
			}
			if w.Scheduled.Count != 1 || w.Scheduled.Count != tree("scheduled") || w.Scheduled.Document.ID != tour || !w.Scheduled.Next.Equal(soon) {
				t.Errorf("%s: scheduled = %+v", as, w.Scheduled)
			}
			if action == "" {
				if len(w.Builds) != 0 {
					t.Errorf("%s: builds = %+v", as, w.Builds)
				}
				continue
			}
			if len(w.Builds) != 1 || w.Builds[0].ID != hook || w.Builds[0].Name != "Build" || w.Builds[0].Action != action || (w.Builds[0].Status != nil) != (action == "retry") {
				t.Errorf("%s: builds = %+v", as, w.Builds)
			}
		}
		save(tour, second+" 2")
		publish(tour)
		save(tour, second)
		if w := waiting("editor"); w.Changed.Count != 2 || w.Changed.Document != nil || w.Changed.Count != tree("changed") || w.Scheduled.Count != 1 {
			t.Errorf("two pages: %+v, %+v", w.Changed, w.Scheduled)
		}
		call("publisher", http.MethodPost, "webhooks/"+hook.String()+"/run", object{}, http.StatusAccepted)
		if w := waiting("developer"); len(w.Builds) != 0 {
			t.Errorf("a build that was run waits: %+v", w.Builds)
		}
	})

	t.Run("the summary counts what the lists show", func(t *testing.T) {
		for _, as := range []string{"viewer", "admin"} {
			var s summaryAnswer
			call(as, http.MethodGet, "activity/summary", nil, http.StatusOK).JSON(t, &s)
			if len(s.Publishes.Days) != 28 || s.Publishes.Days[27].Count != 2 || s.Publishes.Total != 2 || s.Publishes.Before == nil || *s.Publishes.Before != 0 {
				t.Errorf("%s: publishes = %+v", as, s.Publishes)
			}
			for what, want := range map[string]int{"documents": 2, "media": 0, "components": 1, "lists": 0, "members": 6} {
				if s.Counts[what] != want {
					t.Errorf("%s: %s = %d, want %d", as, what, s.Counts[what], want)
				}
			}
		}
	})

	t.Run("what is gone", func(t *testing.T) {
		tag, list := make("admin", "tags", object{"name": "press"}), make("admin", "lists", object{"name": "genres", "label": "Genres"})
		folder := make("editor", "document-folders", object{"name": "Tours"})
		look := func(want ...uuid.UUID) {
			t.Helper()
			for _, row := range feed("admin", "").Entries {
				id := row.Target.ID
				if row.Target.Exists == slices.Contains(want, id) {
					t.Errorf("%s %q exists: %t", row.Action, row.Target.Title, row.Target.Exists)
				}
				if (id == tag && row.Target.Exists && row.Target.Name != "press") || (id == list && row.Target.Name != "genres") {
					t.Errorf("%s has the name %q", row.Action, row.Target.Name)
				}
			}
		}
		look()
		for _, path := range []string{"documents/" + home.String(), "webhooks/" + hook.String(), "tags/press", "document-folders/" + folder.String()} {
			if a := f.Call("admin", http.MethodDelete, "/api/v1/"+path, project, nil); a.Code/100 != 2 {
				t.Fatalf("DELETE %s = %d %s", path, a.Code, a.Body)
			}
		}
		look(home, hook, tag, folder)
		for _, row := range feed("admin", "kind=webhooks").Entries {
			if slices.ContainsFunc(row.Pages, func(p activity.PageName) bool { return p.ID == home }) {
				t.Errorf("%s names a page that is gone: %+v", row.Action, row.Pages)
			}
		}
		for _, row := range feed("admin", "kind=pages").Entries {
			if row.Action == "document.deleted" && row.Target.Title == "" {
				t.Error("a page that is gone has lost its title")
			}
		}
	})

	t.Run("an API key is nobody", func(t *testing.T) {
		call("key", http.MethodGet, "activity", nil, http.StatusForbidden)
		call("key", http.MethodGet, "activity/summary", nil, http.StatusForbidden)
		if w := waiting("key"); len(w.Builds) != 0 || w.Changed.Count != 0 || w.Scheduled.Count != 0 {
			t.Errorf("waiting = %+v", w)
		}
		page := make("key", "documents", object{"type": "page", "slug": "by-key", "title": first})
		row := feed("viewer", "kind=pages").Entries[0]
		if row.Target.ID != page || row.Actor.Type != "api_key" || row.Actor.Person != nil {
			t.Errorf("made by a key: %+v by %+v", row.Target, row.Actor)
		}
	})

	t.Run("somebody who left", func(t *testing.T) {
		left := who["editor"]
		delete(who, "editor")
		defer func() { who["editor"] = left }()
		a := feed("viewer", "kind=pages")
		for _, row := range a.Entries {
			if row.Actor.Person != nil && row.Actor.Person.ID == left.UserID {
				t.Errorf("%s is by %+v", row.Action, row.Actor.Person)
			}
		}
		call("viewer", http.MethodGet, "activity?member="+left.UserID.String(), nil, http.StatusUnprocessableEntity)
	})

	t.Run("another project has none of it", func(t *testing.T) {
		theirs, _ := open(others)
		for _, path := range []string{"activity", "activity/waiting", "activity/summary"} {
			a := theirs.Call("admin", http.MethodGet, "/api/v1/"+path, other, nil)
			if a.Code != http.StatusOK || strings.Contains(string(a.Body), home.String()) || strings.Contains(string(a.Body), tour.String()) {
				t.Errorf("%s = %d %s", path, a.Code, a.Body)
			}
		}
		if a := theirs.Call("admin", http.MethodGet, "/api/v1/activity", other, nil); !strings.HasPrefix(string(a.Body), `{"entries":[],"nextCursor":null`) {
			t.Errorf("another project's feed = %s", a.Body)
		}
	})
}
