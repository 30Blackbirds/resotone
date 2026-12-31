package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/csvfile"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/tags"
	"github.com/30blackbirds/resotone/internal/users"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// activityRoutes are what the Activity overlay reads (US-R340 to US-R347).
// Everyone in the project may, and gets what their role may see. The files and
// the usage are for Admins.
func (h *Handlers) activityRoutes() []Route {
	const viewer = auth.RoleViewer
	return []Route{
		{"GET /api/v1/activity", viewer, h.activityFeed},
		{"GET /api/v1/activity.csv", auth.RoleAdmin, h.activityCSV},
		{"GET /api/v1/activity/summary", viewer, h.activitySummary},
		{"GET /api/v1/activity/waiting", viewer, h.waiting},
		{"GET /api/v1/usage", auth.RoleAdmin, h.usageReport},
		{"GET /api/v1/usage.csv", auth.RoleAdmin, h.usageCSV},
	}
}

// activityReader is the project and the person of a request for the feed, the
// summary or the usage. They name people and what they did, so they are for people: an
// API key is refused, whatever its role.
func (h *Handlers) activityReader(w http.ResponseWriter, r *http.Request) (uuid.UUID, auth.Actor, bool) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return tid, auth.Actor{}, false
	}
	actor, _ := auth.ActorFromContext(r.Context())
	if actor.IsAPIKey() {
		writeJSON(w, http.StatusForbidden, errBody("requires a signed-in person"))
		return tid, actor, false
	}
	if h.activity == nil || h.editorial == nil || h.settings == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("activity is not available"))
		return tid, actor, false
	}
	return tid, actor, true
}

// activityFeed is a week of what happened in the project, newest first.
//
// A kind the role may not see is an empty list and not a 403: the rows are what
// is kept from the role, as in the feed without a filter.
func (h *Handlers) activityFeed(w http.ResponseWriter, r *http.Request) {
	tid, actor, ok := h.activityReader(w, r)
	if !ok {
		return
	}
	q, names, ok := h.activityQuery(w, r, tid, actor)
	if !ok {
		return
	}
	page, things, err := h.activityPage(r.Context(), q, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	answer := page.Answer(names, things, q.Zone)
	answer.DaysKept = h.activityDays
	writeJSON(w, http.StatusOK, answer)
}

// activityQuery is what a request for the feed asks for, with the members by
// name. It answers one that asks for what there is not.
func (h *Handlers) activityQuery(w http.ResponseWriter, r *http.Request, tid uuid.UUID, actor auth.Actor) (q activity.Query, names map[uuid.UUID]string, ok bool) {
	v := r.URL.Query()
	q, err := activity.ParseQuery(v, activity.OfProject(tid, actor.Role))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return q, nil, false
	}
	names, err = h.members(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return q, nil, false
	}
	if _, member := names[q.Person]; q.Person != uuid.Nil && !member {
		writeJSON(w, http.StatusUnprocessableEntity, codedErr("unknown_member", activity.ErrUnknownMember.Error()))
		return q, nil, false
	}
	switch v.Get("scope") {
	case "", "everyone":
	case "mine":
		if actor.UserID == uuid.Nil || (q.Person != uuid.Nil && q.Person != actor.UserID) {
			q.Place = activity.Nothing(q.Place)
		}
		q.Person = actor.UserID
	default:
		writeJSON(w, http.StatusBadRequest, errBody("scope must be everyone or mine"))
		return q, nil, false
	}
	if q.Zone, err = settings.Zone(r.Context(), h.settings, tid); err != nil {
		h.writeErr(w, err)
		return q, nil, false
	}
	return q, names, true
}

// activityPage is a page of entries, with what is known today of their targets.
func (h *Handlers) activityPage(ctx context.Context, q activity.Query, tid uuid.UUID) (activity.Page, activity.Things, error) {
	page, err := h.activity.ReadProject(ctx, q)
	if err != nil {
		return page, nil, err
	}
	things, err := h.things(ctx, tid, page.Targets())
	return page, things, err
}

// activityCSV is every entry the filters of the feed keep, newest first, as a
// file (US-R346).
//
// It is read and sent a page at a time, so its size costs time and not memory,
// and a slow reader holds no connection to the database. The cursor keeps each
// entry in it once, whatever is written meanwhile. A store that fails before
// the first row is an ordinary error; after it, the connection is broken off,
// as a file that ends early would look whole.
func (h *Handlers) activityCSV(w http.ResponseWriter, r *http.Request) {
	tid, actor, ok := h.activityReader(w, r)
	if !ok {
		return
	}
	q, names, ok := h.activityQuery(w, r, tid, actor)
	if !ok {
		return
	}
	ctx := r.Context()
	q.Each, q.Before = true, nil
	page, things, err := h.activityPage(ctx, q, tid)
	if err == nil {
		err = h.activity.Exported(ctx, tid)
	}
	if err != nil {
		h.writeErr(w, err)
		return
	}
	attachment(w, csvfile.ContentType, "activity.csv")
	out, err := csvfile.NewWriter(w, activity.CSVHeader...)
	if err != nil {
		return // whoever asked has left
	}
	for rows := 0; ; {
		if errors.Join(page.WriteCSV(out, names, things, q.Zone), out.Flush()) != nil {
			return
		}
		rows += len(page.Rows)
		if q.Before = page.Next; q.Before == nil {
			h.auditEvent(r, "activity.exported", tid, "rows", rowBucket(rows))
			return
		}
		if page, things, err = h.activityPage(ctx, q, tid); err != nil {
			if ctx.Err() != nil {
				return
			}
			if h.log != nil {
				h.log.Error("activity_export_failed", "err", err)
			}
			panic(http.ErrAbortHandler)
		}
	}
}

// rowBucket is about how many rows a file has.
func rowBucket(n int) string {
	switch {
	case n == 0:
		return "0"
	case n <= 100:
		return "1-100"
	case n <= 1000:
		return "101-1000"
	case n <= 10_000:
		return "1001-10000"
	}
	return "over 10000"
}

// things looks up the targets of a page of the feed, with at most one read for
// each type there is. A person is looked up among the members, and an
// invitation leads to a list and not to itself.
func (h *Handlers) things(ctx context.Context, tid uuid.UUID, targets map[string][]uuid.UUID) (activity.Things, error) {
	look := map[string]func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error){
		"document": func(ids []uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.titledTree(ctx, tid, content.TreeFilter{IDs: ids})
			return byID(found, err, func(it content.TreeItem) (uuid.UUID, activity.Thing) {
				return it.ID, activity.Thing{Now: it.Title, Subtype: it.Type, Status: it.Status, ScheduledAt: it.ScheduledAt, ScheduleFailed: it.ScheduleFailed}
			})
		},
		"folder": func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.editorial.Folders(ctx, tid)
			return byID(found, err, func(f content.Folder) (uuid.UUID, activity.Thing) { return f.ID, activity.Thing{} })
		},
		"project": func(ids []uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			return byID(ids, nil, func(id uuid.UUID) (uuid.UUID, activity.Thing) { return id, activity.Thing{} })
		},
	}
	if h.media != nil {
		look["asset"] = func(ids []uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.media.List(ctx, tid, media.ListFilter{IDs: ids})
			return byID(found.Assets, err, func(a media.Asset) (uuid.UUID, activity.Thing) { return a.ID, activity.Thing{} })
		}
		look["media_folder"] = func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.media.Folders(ctx, tid)
			return byID(found, err, func(f media.Folder) (uuid.UUID, activity.Thing) { return f.ID, activity.Thing{} })
		}
	}
	if h.components != nil {
		look["component"] = func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.components.List(ctx, tid)
			return byID(found, err, func(c schema.Component) (uuid.UUID, activity.Thing) { return c.ID, activity.Thing{Name: c.Name} })
		}
		look["global"] = look["component"]
	}
	if h.lists != nil {
		look["list"] = func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.lists.Store.Lists(ctx, tid)
			return byID(found, err, func(l lists.List) (uuid.UUID, activity.Thing) { return l.ID, activity.Thing{Name: l.Name} })
		}
	}
	if h.tags != nil {
		look["tag"] = func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.tags.List(ctx, tid)
			return byID(found, err, func(t tags.Tag) (uuid.UUID, activity.Thing) { return t.ID, activity.Thing{Name: t.Name} })
		}
	}
	if h.webhooks != nil {
		look["webhook"] = func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.webhooks.List(ctx, tid)
			return byID(found, err, func(t webhooks.Target) (uuid.UUID, activity.Thing) { return t.ID, activity.Thing{Subtype: t.BodyMode} })
		}
	}
	if h.keys != nil {
		look["api_key"] = func([]uuid.UUID) (map[uuid.UUID]activity.Thing, error) {
			found, err := h.keys.ListKeys(ctx, tid)
			found = slices.DeleteFunc(found, func(k users.APIKey) bool { return k.RevokedAt != nil })
			return byID(found, err, func(k users.APIKey) (uuid.UUID, activity.Thing) { return k.ID, activity.Thing{} })
		}
	}
	out := activity.Things{}
	for typ, ids := range targets {
		if look[typ] == nil {
			continue
		}
		found, err := look[typ](ids)
		if err != nil {
			return nil, err
		}
		out[typ] = found
	}
	return out, nil
}

func byID[T any](found []T, err error, thing func(T) (uuid.UUID, activity.Thing)) (map[uuid.UUID]activity.Thing, error) {
	out := make(map[uuid.UUID]activity.Thing, len(found))
	for _, f := range found {
		id, t := thing(f)
		out[id] = t
	}
	return out, err
}

const (
	// summaryDays is the four weeks of the chart, today included, and of the
	// period it is compared with.
	summaryDays = 28
	dateOnly    = time.DateOnly
)

// dayCount is one bar of the chart.
type dayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// publishes is how often something was published in four weeks.
type publishes struct {
	Days  []dayCount `json:"days"`
	Total int        `json:"total"`
	// Before is the number of the four weeks before, nil when the installation
	// does not keep entries that long.
	Before *int `json:"before"`
}

// projectCounts is how much there is of each thing in the project, as its own
// list shows it to anybody in the project.
type projectCounts struct {
	Documents  int `json:"documents"`
	Media      int `json:"media"`
	Components int `json:"components"`
	Lists      int `json:"lists"`
	Members    int `json:"members"`
}

// activitySummary is the publishes per day and the size of the project
// (US-R345).
func (h *Handlers) activitySummary(w http.ResponseWriter, r *http.Request) {
	tid, _, ok := h.activityReader(w, r)
	if !ok {
		return
	}
	zone, err := settings.Zone(r.Context(), h.settings, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	published, err := h.publishes(r.Context(), tid, zone)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	counts, err := h.projectCounts(r, tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"timeZone": zone.String(), "publishes": published, "counts": counts})
}

func (h *Handlers) publishes(ctx context.Context, tid uuid.UUID, zone *time.Location) (publishes, error) {
	now := time.Now()
	starts := make([]time.Time, 0, 2*summaryDays+1)
	for i := 1 - 2*summaryDays; i <= 1; i++ {
		starts = append(starts, activity.Midnight(now, zone, i))
	}
	perDay, err := h.activity.Publishes(ctx, tid, starts)
	if err != nil {
		return publishes{}, err
	}
	out := publishes{Days: make([]dayCount, 0, summaryDays)}
	before := 0
	for i, n := range perDay {
		if i < summaryDays {
			before += n
			continue
		}
		out.Total += n
		out.Days = append(out.Days, dayCount{Date: starts[i].Format(dateOnly), Count: n})
	}
	if h.activityDays == 0 || h.activityDays >= 2*summaryDays {
		out.Before = &before
	}
	return out, nil
}

func (h *Handlers) projectCounts(r *http.Request, tid uuid.UUID) (projectCounts, error) {
	ctx := r.Context()
	var out projectCounts
	var err error
	if out.Documents, err = h.store.Count(ctx, tid, content.ListFilter{NotTypes: globalTypes(ctx)}); err != nil {
		return out, err
	}
	if h.media != nil {
		files, err := h.media.List(ctx, tid, media.ListFilter{Limit: 1})
		if err != nil {
			return out, err
		}
		out.Media = files.Total
	}
	if h.components != nil {
		all, err := h.components.List(ctx, tid)
		if err != nil {
			return out, err
		}
		out.Components = len(all)
	}
	if h.lists != nil {
		all, err := h.lists.Store.Lists(ctx, tid)
		if err != nil {
			return out, err
		}
		out.Lists = len(all)
	}
	members, err := h.people(r, tid)
	out.Members = len(members)
	return out, err
}

// globalTypes are the types whose one document is a global setting, which the
// page tree does not show.
func globalTypes(ctx context.Context) []string {
	var out []string
	for _, dt := range schema.FromContext(ctx).DocTypes() {
		if dt.Singleton {
			out = append(out, dt.Type)
		}
	}
	return out
}

// waitingComments is the comments for the signed-in person: how many, and the
// one that has waited longest.
type waitingComments struct {
	Count int          `json:"count"`
	First *mentionView `json:"first,omitempty"`
}

// failedBuild is a build hook whose call failed and that nobody has dealt with.
type failedBuild struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	// Status is for Developers: 0 is no answer.
	Status *int `json:"status,omitempty"`
	// Action is what this person may do about it: retry or run.
	Action string `json:"action"`
}

// waitingEdits is pages that are not live as they are: how many, and which when
// it is one.
type waitingEdits struct {
	Count    int      `json:"count"`
	Document *pageRef `json:"document,omitempty"`
	// Next is when the first of the planned ones is published.
	Next *time.Time `json:"next,omitempty"`
}

// waitingAnswer is what waits for the signed-in person. What they cannot act on
// is not there: it counts 0.
type waitingAnswer struct {
	Comments  waitingComments `json:"comments"`
	Reviews   waitingPages    `json:"reviews"`
	SentBack  waitingPages    `json:"sentBack"`
	Builds    []failedBuild   `json:"builds"`
	Changed   waitingEdits    `json:"changed"`
	Scheduled waitingEdits    `json:"scheduled"`
}

// waiting is what waits for the signed-in person (Activity › Waiting, US-R344).
// An API key is nobody, so nothing waits for it.
func (h *Handlers) waiting(w http.ResponseWriter, r *http.Request) {
	tid, user, ok := h.me(w, r)
	if !ok {
		return
	}
	out := waitingAnswer{Builds: []failedBuild{}}
	if user != uuid.Nil {
		found, err := h.comments.Waiting(r.Context(), tid, user)
		if err != nil {
			h.writeCommentErr(w, err)
			return
		}
		if found.First != nil {
			first, err := h.onPages(r, tid, []comments.Comment{*found.First})
			if err != nil {
				h.writeCommentErr(w, err)
				return
			}
			if len(first) > 0 {
				out.Comments = waitingComments{Count: found.Count, First: &first[0]}
			}
		}
		if out.Reviews, out.SentBack, err = h.waitingReviews(r, tid, user); err != nil {
			h.writeErr(w, err)
			return
		}
	}
	if actor, _ := auth.ActorFromContext(r.Context()); !actor.IsAPIKey() {
		if err := h.waitingForRole(r.Context(), tid, actor.Role, &out); err != nil {
			h.writeErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// waitingForRole adds what waits for anybody with the role to act on it.
func (h *Handlers) waitingForRole(ctx context.Context, tid uuid.UUID, role auth.Role, out *waitingAnswer) error {
	if role.AtLeast(auth.RolePublisher) && h.webhooks != nil {
		failed, err := h.webhooks.FailedBuilds(ctx, tid)
		if err != nil {
			return err
		}
		for _, t := range failed {
			b := failedBuild{ID: t.ID, Name: t.Name, At: t.FailedCall.At, Action: "run"}
			if role.AtLeast(auth.RoleDeveloper) {
				b.Status, b.Action = &t.FailedCall.Status, "retry"
			}
			out.Builds = append(out.Builds, b)
		}
	}
	if !role.AtLeast(auth.RoleEditor) {
		return nil
	}
	for status, edits := range map[string]*waitingEdits{content.StatusChanged: &out.Changed, content.StatusScheduled: &out.Scheduled} {
		pages, err := h.pageTree(ctx, tid, content.TreeFilter{Status: status}, false)
		if err != nil {
			return err
		}
		edits.Count = len(pages)
		if len(pages) == 1 {
			edits.Document = &pageRef{ID: pages[0].ID, Type: pages[0].Type, Title: pages[0].Title}
		}
		for i := range pages {
			if at := pages[i].ScheduledAt; status == content.StatusScheduled && (edits.Next == nil || at.Before(*edits.Next)) {
				edits.Next = at
			}
		}
	}
	return nil
}
