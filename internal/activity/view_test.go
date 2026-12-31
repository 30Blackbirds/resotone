package activity_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestParseQuery(t *testing.T) {
	project, org, member := activity.OfProject(uuid.New(), auth.RoleAdmin), activity.OfOrganisation(uuid.New()), uuid.New()
	cursor := activity.Cursor{At: time.Now().UTC(), ID: uuid.New()}
	q, err := activity.ParseQuery(url.Values{"kind": {"pages"}, "member": {member.String()}, "cursor": {cursor.String()}}, project)
	if err != nil || q.Kind != activity.Pages || q.Person != member || q.Before == nil || *q.Before != cursor {
		t.Errorf("query = %+v, %v", q, err)
	}
	if q, err := activity.ParseQuery(url.Values{}, project); err != nil || q.Kind != "" || q.Person != uuid.Nil || q.Before != nil {
		t.Errorf("no filters = %+v, %v", q, err)
	}
	for name, c := range map[string]struct {
		place activity.Place
		key   string
		value string
	}{
		"an unknown kind":           {project, "kind", "songs"},
		"an organisation's kind":    {project, "kind", "projects"},
		"a project's kind":          {org, "kind", "pages"},
		"a member without an id":    {project, "member", "someone"},
		"nobody":                    {project, "member", uuid.Nil.String()},
		"a cursor that is not ours": {project, "cursor", "abc"},
		"a cursor of nothing":       {project, "cursor", "!"},
	} {
		if _, err := activity.ParseQuery(url.Values{c.key: {c.value}}, c.place); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}

// What the API answers for a page of entries.
func TestAnswer(t *testing.T) {
	left, here, page, gone, hook := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	was, now, name := testfake.Album(0).Title, testfake.Album(1).Title, testfake.Person(0).Name
	at := time.Now().UTC()
	planned := at.Add(time.Hour)
	row := func(action, typ string, target, person uuid.UUID, details string) activity.Group {
		return activity.Group{Count: 1, Row: activity.Row{
			ID: uuid.New(), At: at, Person: person, Actor: activity.ByPerson, Action: action, TargetType: typ, Target: target, Title: was,
			Details: json.RawMessage(details),
		}}
	}
	p := activity.Page{Next: &activity.Cursor{At: at, ID: page}, Rows: []activity.Group{
		row("document.published", "document", page, here, `{}`),
		row("document.deleted", "document", gone, left, `{}`),
		row("member.added", "person", here, here, `{"role":"editor"}`),
		row("member.removed", "person", left, here, `{}`),
		row("webhook.failed", "webhook", hook, uuid.Nil, `{"status":500,"count":3,"pages":["`+gone.String()+`","`+page.String()+`"]}`),
	}}
	targets := p.Targets()
	if len(targets["document"]) != 2 || len(targets["person"]) != 2 || len(targets["webhook"]) != 1 {
		t.Errorf("targets = %v", targets)
	}
	out := p.Answer(map[uuid.UUID]string{here: name}, activity.Things{
		"document": {page: {Now: now, Status: "published", ScheduledAt: &planned}}, "webhook": {hook: {}},
	}, time.UTC)
	if out.TimeZone != "UTC" || out.NextCursor == nil || len(out.Entries) != 5 {
		t.Fatalf("answer = %+v", out)
	}
	for i, want := range []struct {
		person, title string
		exists        bool
	}{{name, now, true}, {"", was, false}, {name, name, true}, {name, "", false}, {"", was, true}} {
		v := out.Entries[i]
		person := ""
		if v.Actor.Person != nil {
			person = v.Actor.Person.Name
		}
		if person != want.person || v.Target.Title != want.title || v.Target.Exists != want.exists {
			t.Errorf("%s: by %q, %+v; want %+v", v.Action, person, v.Target, want)
		}
	}
	if got := out.Entries[0].Target; got.Status != "published" || got.ScheduledAt != &planned {
		t.Errorf("a page = %+v", got)
	}
	failed := out.Entries[4]
	if len(failed.Pages) != 1 || failed.Pages[0] != (activity.PageName{ID: page, Title: now}) || string(failed.Details["count"]) != "3" || failed.Details["pages"] != nil {
		t.Errorf("a failed call = %+v", failed)
	}
	if text, err := json.Marshal(out); err != nil || strings.Contains(string(text), gone.String()+`","title":""`) || strings.Contains(string(text), left.String()+`","name"`) {
		t.Errorf("answer = %s, %v", text, err)
	}
	if text, _ := json.Marshal(activity.Page{}.Answer(nil, nil, time.UTC)); string(text) != `{"entries":[],"nextCursor":null,"timeZone":"UTC","daysKept":0}` {
		t.Errorf("nothing = %s", text)
	}
}
