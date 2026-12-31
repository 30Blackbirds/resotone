package activity_test

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// rig is a store under the contract: the memory store, or Postgres
// (postgres_integration_test.go).
type rig struct {
	store activity.Store
	// record writes entries of place in one change.
	record func(ctx context.Context, place uuid.UUID, entries ...activity.Entry) error
	rows   func(place uuid.UUID) []activity.Row
	// put adds rows as they are.
	put func(rows ...activity.Row)
	// age moves the entries of place back in time.
	age func(place uuid.UUID, d time.Duration)
}

// contract is what both stores do (US-R080).
func contract(t *testing.T, open func(t *testing.T) rig) {
	title := testfake.Album(0).Title
	person := uuid.New()
	mine := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})

	t.Run("an entry is stored whole", func(t *testing.T) {
		r := open(t)
		project, tag := uuid.New(), uuid.New()
		if err := r.record(mine, project, activity.TagDeleted.In(project, tag, title, activity.Count{Count: 4})); err != nil {
			t.Fatal(err)
		}
		got := r.rows(project)
		if len(got) != 1 {
			t.Fatalf("entries = %+v, want one", got)
		}
		row := got[0]
		if row.ID == uuid.Nil || time.Since(row.At).Abs() > time.Minute || compact(t, row.Details) != `{"count":4}` {
			t.Errorf("entry = %+v (%s)", row, row.Details)
		}
		row.ID, row.At, row.Details = uuid.Nil, time.Time{}, nil
		if want := (activity.Row{
			Project: project, Person: person, Actor: activity.ByPerson, Action: "tag.deleted",
			Kind: activity.Components, TargetType: "tag", Target: tag, Title: title,
		}); !same(row, want) {
			t.Errorf("entry = %+v, want %+v", row, want)
		}
	})

	t.Run("the entries of one change keep their order", func(t *testing.T) {
		r := open(t)
		project, page := uuid.New(), uuid.New()
		if err := r.record(mine, project,
			activity.DocumentRenamed.In(project, page, title, activity.None{}),
			activity.DocumentSlugChanged.In(project, page, title, activity.None{}),
			activity.DocumentPublished.In(project, page, title, activity.None{})); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, row := range r.rows(project) {
			names = append(names, row.Action)
		}
		if got := strings.Join(names, " "); got != "document.renamed document.slug_changed document.published" {
			t.Errorf("order = %s", got)
		}
	})

	t.Run("a long or odd title does not stop the change", func(t *testing.T) {
		r := open(t)
		project := uuid.New()
		fields := make([]string, 50)
		for i := range fields {
			fields[i] = strings.Repeat("å", 300) + "\x00"
		}
		if err := r.record(mine, project,
			activity.ProjectUpdated.In(project, project, strings.Repeat("ø", 5000), activity.Changed{Fields: fields}),
			activity.ProjectUpdated.In(project, project, "a\x00b\xffc", activity.Changed{})); err != nil {
			t.Fatal(err)
		}
		got := r.rows(project)
		if len(got) != 2 || len([]rune(got[0].Title)) != 200 || !strings.HasSuffix(got[0].Title, "ø…") || got[1].Title != "abc" {
			t.Fatalf("entries = %+v", got)
		}
		var d activity.Changed
		if err := json.Unmarshal(got[0].Details, &d); err != nil || len(d.Fields) != 20 || len([]rune(d.Fields[0])) != 100 {
			t.Errorf("details = %d fields, %v", len(d.Fields), err)
		}
	})

	t.Run("an entry without an action stops nothing", func(t *testing.T) {
		r := open(t)
		project := uuid.New()
		if err := r.record(mine, project, activity.Entry{}); err != nil {
			t.Errorf("the change fails: %v", err)
		}
		if got := r.rows(project); len(got) != 0 {
			t.Errorf("entries = %+v", got)
		}
	})

	t.Run("an organisation's entry is not in a project", func(t *testing.T) {
		r := open(t)
		org, project := uuid.New(), uuid.New()
		if err := r.record(mine, org, activity.ProjectDeleted.In(org, project, title, activity.None{})); err != nil {
			t.Fatal(err)
		}
		if got := r.rows(project); len(got) != 0 {
			t.Errorf("the project's entries = %+v", got)
		}
		got := r.rows(org)
		if len(got) != 1 || got[0].Org != org || got[0].Project != uuid.Nil || got[0].Target != project || got[0].Title != title {
			t.Errorf("the organisation's entries = %+v", got)
		}
	})

	t.Run("a moved project is an entry in each organisation, which does not name the other", func(t *testing.T) {
		r := open(t)
		from, to, project := uuid.New(), uuid.New(), uuid.New()
		for org, direction := range map[uuid.UUID]string{from: activity.MovedOut, to: activity.MovedIn} {
			if err := r.record(mine, org, activity.ProjectMoved.In(org, project, title, activity.Moved{Direction: direction})); err != nil {
				t.Fatal(err)
			}
		}
		for org, want := range map[uuid.UUID]string{from: `{"direction":"out"}`, to: `{"direction":"in"}`} {
			if got := r.rows(org); len(got) != 1 || got[0].Target != project || got[0].Title != title || compact(t, got[0].Details) != want {
				t.Errorf("entries = %+v, want one with %s", got, want)
			}
		}
	})

	t.Run("old entries go, the oldest first, a batch at a time", func(t *testing.T) {
		r := open(t)
		old, org, young := uuid.New(), uuid.New(), uuid.New()
		for range 3 {
			if err := r.record(mine, old, activity.TagCreated.In(old, uuid.New(), title, activity.None{})); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.record(mine, org, activity.OrganisationRenamed.In(org, org, title, activity.None{})); err != nil {
			t.Fatal(err)
		}
		if err := r.record(mine, young, activity.TagCreated.In(young, uuid.New(), title, activity.None{})); err != nil {
			t.Fatal(err)
		}
		day := 24 * time.Hour
		r.age(old, 92*day)
		r.age(org, 91*day)
		r.age(young, 10*day)
		before := time.Now().Add(-90 * day)
		for i, want := range []int{2, 2, 0} {
			if n, err := r.store.DeleteBefore(context.Background(), before, 2); err != nil || n != want {
				t.Fatalf("batch %d = %d, %v; want %d", i, n, err, want)
			}
			if i == 0 && (len(r.rows(old)) != 1 || len(r.rows(org)) != 1) {
				t.Errorf("after one batch: %d and %d entries, want the two oldest gone", len(r.rows(old)), len(r.rows(org)))
			}
		}
		if len(r.rows(old)) != 0 || len(r.rows(org)) != 0 || len(r.rows(young)) != 1 {
			t.Errorf("left: %d, %d, %d; want only the one of 10 days", len(r.rows(old)), len(r.rows(org)), len(r.rows(young)))
		}
	})

	// Who made a change, for a request to a project or an organisation alike:
	// both carry auth.Actor.
	t.Run("who", func(t *testing.T) {
		r := open(t)
		key := auth.Actor{Sub: auth.APIKeySub(uuid.New()), KeyOwner: person}
		for name, c := range map[string]struct {
			ctx  context.Context
			want activity.Actor
		}{
			"a person":            {mine, activity.Actor{Kind: activity.ByPerson, Person: person}},
			"an API key":          {auth.WithActor(context.Background(), key), activity.Actor{Kind: activity.ByAPIKey, Person: person}},
			"a key, maker unsure": {auth.WithActor(context.Background(), auth.Actor{Sub: key.Sub}), activity.Actor{Kind: activity.ByAPIKey}},
			"a schedule":          {activity.WithActor(mine, activity.Actor{Kind: activity.BySchedule, Person: key.KeyOwner}), activity.Actor{Kind: activity.BySchedule, Person: person}},
			"nobody":              {context.Background(), activity.Actor{Kind: activity.BySystem}},
		} {
			project := uuid.New()
			if err := r.record(c.ctx, project, activity.TagCreated.In(project, uuid.New(), title, activity.None{})); err != nil {
				t.Fatal(err)
			}
			if got := r.rows(project); len(got) != 1 || got[0].Actor != c.want.Kind || got[0].Person != c.want.Person {
				t.Errorf("%s: entries = %+v, want %+v", name, got, c.want)
			}
		}
	})
}

// feedContract is what both stores answer to a reader (US-R340, US-R341,
// US-R345, US-R346, US-R348).
func feedContract(t *testing.T, open func(t *testing.T) rig) {
	title, other := testfake.Album(0).Title, testfake.Album(1).Title
	person, colleague := uuid.New(), uuid.New()
	mine := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	theirs := auth.WithActor(context.Background(), auth.Actor{Sub: "t", UserID: colleague})
	const day = 24 * time.Hour

	// feed writes entries, the oldest first, and lets time pass after each.
	type feed struct {
		rig
		project uuid.UUID
	}
	start := func(t *testing.T) feed { return feed{open(t), uuid.New()} }
	write := func(t *testing.T, f feed, ctx context.Context, then time.Duration, entries ...activity.Entry) {
		t.Helper()
		if err := f.record(ctx, f.project, entries...); err != nil {
			t.Fatal(err)
		}
		f.age(f.project, then)
	}
	read := func(t *testing.T, f feed, q activity.Query) activity.Page {
		t.Helper()
		p, err := f.store.ReadProject(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	names := func(p activity.Page) string {
		var out []string
		for _, g := range p.Rows {
			name := g.Action
			if g.Count > 1 {
				name += " x" + strconv.Itoa(g.Count)
			}
			out = append(out, name)
		}
		return strings.Join(out, " ")
	}
	expect := func(t *testing.T, what string, p activity.Page, want string, more bool) {
		t.Helper()
		if got := names(p); got != want || (p.Next != nil) != more {
			t.Errorf("%s = %q, more %t; want %q, more %t", what, got, p.Next != nil, want, more)
		}
	}
	admin := func(f feed) activity.Place { return activity.OfProject(f.project, auth.RoleAdmin) }
	tag := func(f feed) activity.Entry {
		return activity.TagCreated.In(f.project, uuid.New(), title, activity.None{})
	}

	t.Run("a page is a week, and an empty week is skipped", func(t *testing.T) {
		f := start(t)
		write(t, f, mine, 40*day, activity.TagRenamed.In(f.project, uuid.New(), title, activity.None{}))
		write(t, f, mine, 8*day, activity.TagDeleted.In(f.project, uuid.New(), title, activity.Count{}))
		write(t, f, mine, 5*day, activity.DocumentPublished.In(f.project, uuid.New(), title, activity.None{}))
		write(t, f, mine, 0, tag(f))
		q := activity.Query{Place: admin(f)}
		p := read(t, f, q)
		expect(t, "the first week", p, "tag.created document.published", true)
		q.Before = p.Next
		p = read(t, f, q)
		expect(t, "the week before", p, "tag.deleted", true)
		q.Before = p.Next
		expect(t, "after five empty weeks", read(t, f, q), "tag.renamed", false)
	})

	t.Run("nothing at all", func(t *testing.T) {
		f := start(t)
		expect(t, "an empty project", read(t, f, activity.Query{Place: admin(f)}), "", false)
	})

	t.Run("a busy week takes several pages, with nothing lost or twice", func(t *testing.T) {
		f := start(t)
		var entries []activity.Entry
		for range 1200 {
			entries = append(entries, tag(f))
		}
		write(t, f, mine, 0, entries...)
		q := activity.Query{Place: admin(f)}
		seen := map[uuid.UUID]bool{}
		var sizes []int
		for {
			p := read(t, f, q)
			sizes = append(sizes, len(p.Rows))
			for i, g := range p.Rows {
				if seen[g.ID] {
					t.Fatalf("%s is shown twice", g.ID)
				}
				seen[g.ID] = true
				if i > 0 && g.At.After(p.Rows[i-1].At) {
					t.Fatal("not newest first")
				}
			}
			if p.Next == nil {
				break
			}
			q.Before = p.Next
		}
		if len(seen) != 1200 || !slices.Equal(sizes, []int{500, 500, 200}) {
			t.Errorf("%d entries in pages of %v", len(seen), sizes)
		}
	})

	t.Run("a file has every entry once, whatever is written meanwhile", func(t *testing.T) {
		f := start(t)
		page := uuid.New()
		save := activity.DocumentDraftSaved.In(f.project, page, title, activity.None{})
		write(t, f, mine, 40*day, save, save)
		entries := make([]activity.Entry, 1100)
		for i := range entries {
			entries[i] = save
		}
		write(t, f, mine, day, entries...)
		write(t, f, theirs, 0, save, tag(f))
		all := f.rows(f.project)
		slices.Reverse(all)
		q := activity.Query{Place: admin(f), Each: true}
		var got []uuid.UUID
		var sizes []int
		for {
			p := read(t, f, q)
			sizes = append(sizes, len(p.Rows))
			for _, g := range p.Rows {
				if g.Count != 1 {
					t.Fatalf("%s stands for %d entries", g.Action, g.Count)
				}
				got = append(got, g.ID)
			}
			if q.Before = p.Next; q.Before == nil {
				break
			}
			if err := f.record(mine, f.project, save, tag(f)); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(sizes, []int{500, 500, 104}) {
			t.Errorf("pages of %v", sizes)
		}
		if len(got) != len(all) || !slices.EqualFunc(got, all, func(id uuid.UUID, r activity.Row) bool { return id == r.ID }) {
			t.Errorf("%d entries are not the %d there were, newest first", len(got), len(all))
		}
	})

	t.Run("filters combine", func(t *testing.T) {
		f := start(t)
		write(t, f, mine, time.Minute, tag(f))
		write(t, f, theirs, time.Minute, tag(f), activity.DocumentPublished.In(f.project, uuid.New(), title, activity.None{}))
		write(t, f, mine, 0, activity.DocumentUnpublished.In(f.project, uuid.New(), title, activity.None{}))
		for what, c := range map[string]struct {
			kind   activity.Kind
			person uuid.UUID
			want   string
		}{
			"everything":        {"", uuid.Nil, "document.unpublished document.published tag.created tag.created"},
			"a kind":            {activity.Pages, uuid.Nil, "document.unpublished document.published"},
			"a person":          {"", colleague, "document.published tag.created"},
			"both":              {activity.Components, person, "tag.created"},
			"nothing of a kind": {activity.Media, person, ""},
			"somebody else":     {"", uuid.New(), ""},
		} {
			expect(t, what, read(t, f, activity.Query{Place: admin(f), Kind: c.kind, Person: c.person}), c.want, false)
		}
	})

	t.Run("saves in a row are one row", func(t *testing.T) {
		f := start(t)
		page, second := uuid.New(), uuid.New()
		save := func(id uuid.UUID) activity.Entry {
			return activity.DocumentDraftSaved.In(f.project, id, title, activity.None{})
		}
		write(t, f, mine, 25*time.Hour, save(page))
		write(t, f, mine, 0, save(page), save(page), save(second), save(page))
		write(t, f, theirs, 0, save(page))
		write(t, f, mine, 0, save(page), save(page), save(page))
		p := read(t, f, activity.Query{Place: admin(f), Zone: noonNow()})
		const saved = "document.draft_saved"
		expect(t, "saves", p, saved+" x3 "+saved+" "+saved+" "+saved+" "+saved+" x2 "+saved, false)
		rows := f.rows(f.project)
		if len(p.Rows) > 0 && p.Rows[0].ID != rows[len(rows)-1].ID {
			t.Error("a row is not its newest entry")
		}
	})

	t.Run("uploads close together are one row", func(t *testing.T) {
		f := start(t)
		file := func(kind string) activity.Entry {
			return activity.MediaUploaded.In(f.project, uuid.New(), activity.File{Type: kind})
		}
		write(t, f, mine, 11*time.Minute, file("image"), file("document"))
		write(t, f, mine, 9*time.Minute, file("image"))
		write(t, f, mine, 0, file("image"))
		p := read(t, f, activity.Query{Place: admin(f), Zone: noonNow()})
		expect(t, "uploads", p, "media.uploaded x2 media.uploaded x2", false)
		if len(p.Rows) == 2 && (compact(t, p.Rows[0].Details) != `{"type":"image"}` || compact(t, p.Rows[1].Details) != `{}`) {
			t.Errorf("types = %s and %s, want images and files", p.Rows[0].Details, p.Rows[1].Details)
		}
	})

	t.Run("days are the zone's", func(t *testing.T) {
		f := start(t)
		page := uuid.New()
		write(t, f, mine, time.Hour, activity.DocumentDraftSaved.In(f.project, page, title, activity.None{}))
		write(t, f, mine, 0, activity.DocumentDraftSaved.In(f.project, page, title, activity.None{}))
		expect(t, "at noon", read(t, f, activity.Query{Place: admin(f), Zone: noonNow()}), "document.draft_saved x2", false)
		expect(t, "over midnight", read(t, f, activity.Query{Place: admin(f), Zone: zoneAt(30 * time.Minute)}), "document.draft_saved document.draft_saved", false)
	})

	t.Run("a role gets the rows and the details it may see", func(t *testing.T) {
		f := start(t)
		write(t, f, mine, 0, activity.WebhookFailed.In(f.project, uuid.New(), title, activity.CallFailed{Status: 500, Count: 3}),
			activity.MemberAdded.In(f.project, colleague, activity.Role{Role: "editor"}), tag(f))
		for role, want := range map[auth.Role][2]string{
			auth.RoleViewer:    {"tag.created", ""},
			auth.RoleEditor:    {"tag.created", ""},
			auth.RolePublisher: {"tag.created webhook.failed", `{"count":3}`},
			auth.RoleDeveloper: {"tag.created webhook.failed", `{"count":3,"status":500}`},
			auth.RoleAdmin:     {"tag.created member.added webhook.failed", `{"count":3,"status":500}`},
		} {
			p := read(t, f, activity.Query{Place: activity.OfProject(f.project, role)})
			expect(t, role.String(), p, want[0], false)
			if n := len(p.Rows); want[1] != "" && n > 0 && compact(t, p.Rows[n-1].Details) != want[1] {
				t.Errorf("%s: details = %s, want %s", role, p.Rows[n-1].Details, want[1])
			}
		}
		expect(t, "a kind the role may not see", read(t, f, activity.Query{Place: activity.OfProject(f.project, auth.RoleViewer), Kind: activity.People}), "", false)
		expect(t, "nothing", read(t, f, activity.Query{Place: activity.Nothing(admin(f))}), "", false)
	})

	// Every action there is, for every role, with and without its kind.
	t.Run("every action and every role", func(t *testing.T) {
		f := start(t)
		at := time.Now().UTC().Truncate(time.Microsecond)
		var rows []activity.Row
		for i, d := range activity.Actions() {
			if d.Scope != activity.InProject {
				continue
			}
			details := map[string]int{}
			for _, detail := range d.Details {
				details[detail.Name] = 1
			}
			raw, err := json.Marshal(details)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, activity.Row{
				ID: uuid.New(), Project: f.project, At: at.Add(time.Duration(i) * time.Millisecond), Actor: activity.BySystem,
				Action: d.Name, Kind: d.Kind, TargetType: d.TargetType, Target: uuid.New(), Details: raw,
			})
		}
		f.put(rows...)
		for _, role := range []auth.Role{auth.RoleNone, auth.RoleViewer, auth.RoleReviewer, auth.RoleEditor, auth.RolePublisher, auth.RoleDeveloper, auth.RoleAdmin} {
			for _, kind := range append(activity.Kinds(activity.InProject), "") {
				got := map[string]string{}
				for _, g := range read(t, f, activity.Query{Place: activity.OfProject(f.project, role), Kind: kind}).Rows {
					got[g.Action] = compact(t, g.Details)
				}
				for _, d := range activity.Actions() {
					details, there := got[d.Name]
					want := d.Scope == activity.InProject && (kind == "" || d.Kind == kind) && d.See.Includes(role)
					if there != want {
						t.Errorf("%s, kind %q: %s is there: %t, want %t", role, kind, d.Name, there, want)
					}
					for _, detail := range d.Details {
						if has := strings.Contains(details, `"`+detail.Name+`"`); there && has != detail.See.Includes(role) {
							t.Errorf("%s: detail %s of %s is there: %t", role, detail.Name, d.Name, has)
						}
					}
				}
			}
		}
	})

	t.Run("another project's entries are not there", func(t *testing.T) {
		f := start(t)
		write(t, f, mine, 0, tag(f))
		expect(t, "another project", read(t, f, activity.Query{Place: activity.OfProject(uuid.New(), auth.RoleAdmin)}), "", false)
	})

	t.Run("publishes per day", func(t *testing.T) {
		f := start(t)
		publish := activity.DocumentPublished.In(f.project, uuid.New(), other, activity.None{})
		write(t, f, mine, 2*day, publish)
		write(t, f, mine, day, publish, activity.GlobalPublished.In(f.project, uuid.New(), other, activity.None{}))
		write(t, f, mine, 0, publish, tag(f), activity.DocumentUnpublished.In(f.project, uuid.New(), other, activity.None{}))
		var days []time.Time
		for i := -3; i <= 1; i++ {
			days = append(days, activity.Midnight(time.Now(), noonNow(), i))
		}
		got, err := f.store.Publishes(context.Background(), f.project, days)
		if err != nil || !slices.Equal(got, []int{1, 0, 2, 1}) {
			t.Errorf("publishes = %v, %v", got, err)
		}
		if got, err := f.store.Publishes(context.Background(), uuid.New(), days); err != nil || !slices.Equal(got, []int{0, 0, 0, 0}) {
			t.Errorf("another project's = %v, %v", got, err)
		}
	})
}

// zoneAt is a time zone where the day began since ago.
func zoneAt(since time.Duration) *time.Location {
	now := time.Now().UTC()
	at := time.Duration(now.Hour())*time.Hour + time.Duration(now.Minute())*time.Minute + time.Duration(now.Second())*time.Second
	return time.FixedZone("test", int((since - at).Seconds()))
}

// noonNow is a time zone where it is noon, so that a test's minutes stay in one
// day whenever it runs.
func noonNow() *time.Location { return zoneAt(12 * time.Hour) }

func same(a, b activity.Row) bool {
	return a.Project == b.Project && a.Org == b.Org && a.Person == b.Person && a.Actor == b.Actor && a.Action == b.Action &&
		a.Kind == b.Kind && a.TargetType == b.TargetType && a.Target == b.Target && a.Title == b.Title
}

func compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
