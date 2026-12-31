package activity

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/csvfile"
)

// CSVHeader names the columns of the file Export gives (US-R346).
var CSVHeader = []string{"time", "person", "action", "type", "name", "status"}

// csvTime is ISO 8601 with the offset of the project's time zone.
const csvTime = "2006-01-02T15:04:05-07:00"

// someone is a person who is no longer a member, as the feed calls them.
const someone = "Someone"

// WriteCSV adds the rows of p to a file with CSVHeader. It writes what the feed
// shows of them and no more. The words are English, as the names of the actions
// are, so that a file is the same whoever takes it.
func (p Page) WriteCSV(w *csvfile.Writer, people map[uuid.UUID]string, things Things, zone *time.Location) error {
	for i := range p.Rows {
		v := p.Rows[i].view(people, things)
		if err := w.Write(v.At.In(zone).Format(csvTime), v.Actor.inWords(), v.Action, v.Target.Type, v.name(), v.status()); err != nil {
			return err
		}
	}
	return nil
}

// inWords is who made the change, and how when it was not by hand.
func (a ActorView) inWords() string {
	if a.Type == BySystem {
		return "The server"
	}
	name := someone
	if a.Person != nil {
		name = a.Person.Name
	}
	switch a.Type {
	case ByAPIKey:
		name += " (with an API key)"
	case BySchedule:
		name += " (by schedule)"
	}
	return name
}

// name is what the change was made to. A file has none: its name is not kept.
func (v *View) name() string {
	switch v.Target.Type {
	case MemberAdded.def.TargetType, MemberInvited.def.TargetType:
		if v.Target.Title == "" {
			return someone
		}
	}
	return v.Target.Title
}

// status is a page's today, as on its row in the feed, and what a failed call
// was answered.
func (v *View) status() string {
	switch {
	case v.Action == WebhookFailed.Name():
		var status int
		if json.Unmarshal(v.Details["status"], &status) != nil || status == 0 {
			return "no answer"
		}
		return strconv.Itoa(status)
	case v.Kind != Pages:
		return ""
	case v.Target.ScheduleFailed:
		return "schedule failed"
	case v.Target.ScheduledAt != nil:
		return "scheduled"
	}
	return v.Target.Status
}
