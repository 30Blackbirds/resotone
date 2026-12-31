package activity_test

import (
	"context"
	"encoding/json"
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
