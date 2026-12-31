package activity_test

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/csvfile"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// US-R346: what a row of activity.csv says, and that it says no more than the
// feed.
func TestWriteCSV(t *testing.T) {
	here, left, page, late, planned, hook := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	name, was, now := testfake.Person(0).Name, testfake.Album(0).Title, testfake.Album(1).Title
	at := time.Date(2026, 7, 1, 22, 30, 5, 0, time.UTC)
	soon := at.Add(time.Hour)
	row := func(d interface{ Name() string }, who uuid.UUID, by activity.ActorKind, target uuid.UUID, title, details string) activity.Group {
		all := activity.Actions()
		def := all[slices.IndexFunc(all, func(a activity.Definition) bool { return a.Name == d.Name() })]
		return activity.Group{Count: 1, Row: activity.Row{
			ID: uuid.New(), At: at, Person: who, Actor: by, Action: def.Name, Kind: def.Kind, TargetType: def.TargetType, Target: target, Title: title,
			Details: json.RawMessage(details),
		}}
	}
	p := activity.Page{Rows: []activity.Group{
		row(activity.DocumentPublished, here, activity.ByPerson, page, was, `{}`),
		row(activity.DocumentPublished, here, activity.BySchedule, late, was, `{}`),
		row(activity.DocumentScheduled, left, activity.ByPerson, planned, was, `{}`),
		row(activity.DocumentDeleted, here, activity.ByAPIKey, uuid.New(), "=1+1", `{}`),
		row(activity.DocumentRenamed, left, activity.ByAPIKey, uuid.New(), "-"+was, `{}`),
		row(activity.CommentCreated, here, activity.ByPerson, page, was, `{"comment":"`+uuid.NewString()+`"}`),
		row(activity.MediaUploaded, here, activity.ByPerson, uuid.New(), "", `{"type":"image"}`),
		row(activity.MemberAdded, here, activity.ByPerson, here, "", `{"role":"editor"}`),
		row(activity.MemberRemoved, here, activity.ByPerson, left, "", `{}`),
		row(activity.MemberInvited, here, activity.ByPerson, uuid.New(), "", `{"role":"editor"}`),
		row(activity.WebhookFailed, uuid.Nil, activity.BySystem, hook, "Site", `{"status":404,"count":1,"pages":["`+page.String()+`"]}`),
		row(activity.WebhookFailed, uuid.Nil, activity.BySystem, hook, "Site", `{"status":0,"count":1}`),
	}}
	things := activity.Things{"document": {
		page: {Now: now, Status: "changed"}, late: {Status: "draft", ScheduledAt: &soon, ScheduleFailed: true}, planned: {Status: "draft", ScheduledAt: &soon},
	}, "webhook": {hook: {Subtype: "empty"}}}
	people := map[uuid.UUID]string{here: name}
	var b strings.Builder
	w, err := csvfile.NewWriter(&b, activity.CSVHeader...)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(p.WriteCSV(w, people, things, time.FixedZone("test", 2*60*60)), w.Flush()); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(b.String(), csvfile.ByteOrderMark))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, r := range rows {
		if i > 0 && r[0] != "2026-07-02T00:30:05+02:00" {
			t.Errorf("the time is %q", r[0])
		}
		got = append(got, strings.Join(r[1:], "|"))
	}
	want := []string{
		"person|action|type|name|status",
		name + "|document.published|document|" + now + "|changed",
		name + " (by schedule)|document.published|document|" + was + "|schedule failed",
		"Someone|document.scheduled|document|" + was + "|scheduled",
		name + " (with an API key)|document.deleted|document|'=1+1|",
		"Someone (with an API key)|document.renamed|document|'-" + was + "|",
		name + "|comment.created|document|" + now + "|",
		name + "|media.uploaded|asset||",
		name + "|member.added|person|" + name + "|",
		name + "|member.removed|person|Someone|",
		name + "|member.invited|invitation|Someone|",
		"The server|webhook.failed|webhook|Site|404",
		"The server|webhook.failed|webhook|Site|no answer",
	}
	if !slices.Equal(got, want) {
		t.Errorf("file =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
