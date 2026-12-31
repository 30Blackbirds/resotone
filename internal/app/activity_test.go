package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/users"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// senders are the actors of a token each: activitytest.ProjectRoutes' people, who
// are in the list of people, and an API key that somebody else made.
type senders map[string]auth.Actor

func (s senders) Verify(_ context.Context, token string) (auth.Actor, error) { return s[token], nil }

func sendersOf(project uuid.UUID) senders {
	out := senders{}
	for name, role := range map[string]auth.Role{
		activitytest.AnAdmin: auth.RoleAdmin, activitytest.AReviewer: auth.RoleReviewer, activitytest.AViewer: auth.RoleViewer,
		"editor": auth.RoleEditor, "publisher": auth.RolePublisher, "developer": auth.RoleDeveloper,
	} {
		out[name] = auth.Actor{Sub: name, UserID: uuid.New(), Tenant: project.String(), Role: role}
	}
	out[activitytest.AKey] = auth.Actor{Sub: auth.APIKeySub(uuid.New()), KeyOwner: uuid.New(), Tenant: project.String(), Role: auth.RolePublisher}
	return out
}

// people lists the senders, for the names a review is answered with.
type people struct {
	users.Admin
	senders senders
}

func (p people) List(context.Context, uuid.UUID) (out []users.User, err error) {
	for name, a := range p.senders {
		if a.UserID != uuid.Nil {
			out = append(out, users.User{ID: a.UserID, DisplayName: name, Status: "active", Role: a.Role.String()})
		}
	}
	return out, nil
}

const webhookTestKey = "0123456789abcdef0123456789abcdef-not-a-real-key"

// projectAPI is the API of one project on Postgres, or with a nil pool on the
// memory stores that write to log, wired as Run wires them.
func projectAPI(t *testing.T, pool *pgxpool.Pool, log *activity.MemoryStore, who senders) (f *activitytest.Feed, failCalls func()) {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	d := httpapi.Deps{Verifier: who, UserAdmin: people{senders: who}, DefaultLocale: "da", Activity: log, ActivityDays: 90, Logger: logger}
	var files media.Store
	var comps components.Store
	if pool != nil {
		files, comps, d.Activity = media.NewPostgresStore(pool), components.NewPostgresStore(pool), activity.NewPostgresStore(pool)
		d.Store, d.Comments, d.Settings, d.Keys = content.NewPostgresStore(pool), comments.NewPostgresStore(pool), settings.NewPostgresStore(pool), users.NewPostgresStore(pool)
	} else {
		docs, mem, conf, keys := content.NewMemoryStore(), media.NewMemoryStore(), settings.NewMemoryStore(), users.NewMemoryStore()
		talk := comments.NewMemoryStore(docs.Binned)
		docs.SetActivity(log)
		mem.SetActivity(log)
		conf.SetActivity(log)
		keys.SetActivity(log)
		talk.SetActivity(log, docs.Title)
		files, comps = mem, components.NewMemoryStore(docs)
		d.Store, d.Comments, d.Settings, d.Keys = docs, talk, conf, keys
	}
	registries := &components.Registries{Store: comps}
	d.Schemas, d.Components = registries, &components.Service{Store: comps, Changed: registries.Invalidate}
	d.Media = media.NewService(files, media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.example.com"))
	d.Lists, d.Tags = taxonomy(pool, d.Store, files, d.Components, log, logger)
	var queue webhooks.Queue
	var err error
	if d.Webhooks, queue, err = newWebhookService(webhookTestKey, pool, d.Store, comps, registries, log, logger); err != nil {
		t.Fatal(err)
	}
	api := httpapi.NewRouter(d)
	failCalls = func() {
		dispatcher := webhooks.NewDispatcher(queue, d.Webhooks, serverError{}, webhooks.Policy{MaxAttempts: 1}, logger)
		if _, err := dispatcher.RunOnce(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return &activitytest.Feed{
		T: t,
		Call: func(as, method, path string, _ uuid.UUID, body any) activitytest.Answer {
			t.Helper()
			payload, kind := encode(t, body)
			r := httptest.NewRequest(method, path, payload)
			r.Header.Set("Authorization", "Bearer "+as)
			r.Header.Set("Content-Type", kind)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			return activitytest.Answer{Code: w.Code, Body: w.Body.Bytes()}
		},
		Who: func(as string) activity.Actor {
			if a := who[as]; a.IsAPIKey() {
				return activity.Actor{Kind: activity.ByAPIKey, Person: a.KeyOwner}
			}
			return activity.Actor{Kind: activity.ByPerson, Person: who[as].UserID}
		},
	}, failCalls
}

// serverError is a receiver of webhooks that answers 500.
type serverError struct{}

func (serverError) Send(*http.Request) (int, error) { return http.StatusInternalServerError, nil }

func encode(t *testing.T, body any) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	switch b := body.(type) {
	case nil:
	case activitytest.Upload:
		form := multipart.NewWriter(&buf)
		part, err := form.CreateFormFile("file", b.Name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(b.Data)
		_ = form.Close()
		return &buf, form.FormDataContentType()
	default:
		if err := json.NewEncoder(&buf).Encode(b); err != nil {
			t.Fatal(err)
		}
	}
	return &buf, "application/json"
}

// US-R341: every route that changes something in a project writes what it
// changed, once, by the person or the API key that asked, and nothing when it is
// refused. The routes about people and organisations have theirs in
// internal/orgs, on Postgres.
func TestProjectRoutesAndActivity(t *testing.T) {
	for _, as := range []string{activitytest.AnAdmin, activitytest.AKey} {
		t.Run(as, func(t *testing.T) {
			project, log := uuid.New(), activity.NewMemoryStore()
			f, failCalls := projectAPI(t, nil, log, sendersOf(project))
			f.Rows = func() []activity.Row { return log.Rows(project) }
			activitytest.ProjectRoutes(f, activitytest.Site{ID: project, ByKey: as == activitytest.AKey, FailCalls: failCalls})
		})
	}
}
