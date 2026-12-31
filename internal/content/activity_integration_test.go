//go:build integration

package content

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
)

// pgActivityWorld is the store as the app role: an entry is let in by the
// policy of the project it is about.
func pgActivityWorld(t *testing.T) (activityWorld, *PostgresStore, *PostgresStore) {
	t.Helper()
	app, migrator := stores(t)
	for _, tag := range []string{liveTag, pressTag} {
		if _, err := migrator.pool.Exec(context.Background(), `insert into resonans_app.tags (tenant_id, name, label) values ($1, $2, $2)`, tenantE, tag); err != nil {
			t.Fatal(err)
		}
	}
	rows := func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, migrator.pool, place) }
	return activityWorld{T: t, s: app, ctx: asPerson(writer), Watch: &activitytest.Watch{Rows: rows}}, app, migrator
}

func TestPostgresActivity(t *testing.T) {
	runActivityContract(t, func(t *testing.T) activityWorld {
		w, _, _ := pgActivityWorld(t)
		return w
	})
}

// A change and its entry are one transaction: when that fails after both were
// written, neither is there.
func TestPostgresAChangeAndItsEntryAreOne(t *testing.T) {
	w, app, migrator := pgActivityWorld(t)
	draft, live, gone := w.page("draft", "Draft"), w.page("live", "Live"), w.page("gone", "Gone")
	w.must(app.Publish(w.ctx, tenantE, live.ID))
	w.must(app.SaveDraft(w.ctx, tenantE, live.ID, DraftInput{Body: body(`{"h":"b"}`)}))
	w.must(app.SoftDelete(w.ctx, tenantE, gone.ID))
	folder, err := app.CreateFolder(w.ctx, tenantE, "Folder", nil)
	w.must(folder, err)
	reviewed := w.page("reviewed", "Reviewed")
	sent, err := app.SendForReview(w.ctx, tenantE, reviewed.ID, ReviewRequest{By: writer.String()})
	w.must(sent, err)
	planned := w.page("planned", "Planned")
	due := time.Now().Add(time.Hour)
	w.must(app.SetSchedule(w.ctx, tenantE, planned.ID, due))
	title := "Other"
	activitytest.OneTransaction(t, migrator.pool, []string{"documents", "document_drafts", "document_versions", "document_schedules", "document_reviews", "document_folders"}, map[string]func() error{
		"create": func() error {
			_, err := app.Create(w.ctx, tenantE, CreateInput{Type: "page", Slug: "new", Title: "New"})
			return err
		},
		"update": func() error { _, err := app.Update(w.ctx, tenantE, live.ID, UpdateInput{Title: &title}); return err },
		"save": func() error {
			_, err := app.SaveDraft(w.ctx, tenantE, draft.ID, DraftInput{Title: &title})
			return err
		},
		"publish": func() error {
			_, err := app.PublishDraft(w.ctx, tenantE, live.ID, nil, ActionPublished)
			return err
		},
		"unpublish": func() error { _, err := app.UnpublishDraft(w.ctx, tenantE, live.ID, nil); return err },
		"discard":   func() error { _, err := app.Discard(w.ctx, tenantE, live.ID, nil); return err },
		"restore a version": func() error {
			_, err := app.RestoreVersion(w.ctx, tenantE, live.ID, 1, nil)
			return err
		},
		"plan":   func() error { _, err := app.SetSchedule(w.ctx, tenantE, draft.ID, due); return err },
		"cancel": func() error { return app.CancelSchedule(w.ctx, tenantE, planned.ID) },
		"a planned publish": func() error {
			_, err := app.RunDueSchedules(context.Background(), due.Add(time.Second), nil)
			return err
		},
		"delete":        func() error { _, err := app.SoftDelete(w.ctx, tenantE, live.ID); return err },
		"restore":       func() error { _, err := app.Restore(w.ctx, tenantE, gone.ID, ""); return err },
		"purge":         func() error { return app.Purge(w.ctx, tenantE, gone.ID) },
		"purge the bin": func() error { _, err := app.PurgeBin(w.ctx, tenantE, time.Now().Add(time.Hour)); return err },
		"send for review": func() error {
			_, err := app.SendForReview(w.ctx, tenantE, live.ID, ReviewRequest{By: writer.String()})
			return err
		},
		"answer": func() error {
			_, err := app.AnswerReview(w.ctx, tenantE, reviewed.ID, ReviewAnswer{By: reviewer, Revision: sent.Revision, Approve: true})
			return err
		},
		"create a folder": func() error { _, err := app.CreateFolder(w.ctx, tenantE, "New", nil); return err },
		"rename a folder": func() error { _, err := app.RenameFolder(w.ctx, tenantE, folder.ID, "New"); return err },
		"delete a folder": func() error { return app.DeleteFolder(w.ctx, tenantE, folder.ID) },
	})
}

// Retention empties the bin as the server itself, one entry for each page. The
// pages of a component that is removed go without one.
func TestPostgresPurgesWriteTheirEntries(t *testing.T) {
	w, app, _ := pgActivityWorld(t)
	for _, slug := range []string{"a", "b"} {
		d := w.page(slug, slug)
		w.must(app.SoftDelete(w.ctx, tenantE, d.ID))
	}
	w.page("c", "c")
	w.New(tenantE)
	w.must(app.PurgeBin(context.Background(), tenantE, time.Now().Add(time.Hour)))
	w.By = activity.Actor{Kind: activity.BySystem}
	w.want("the bin", "document.purged a", "document.purged b")
	w.must(nil, app.inTx(w.ctx, tenantE, func(tx pgx.Tx) error { return PurgeType(w.ctx, tx, nil, "page") }))
	w.want("a component's pages")
}

// Who planned a publish is found from what the schedule kept: a person, a
// user id from before organisations, or a key.
func TestPostgresAPlannedPublishNamesThePlanner(t *testing.T) {
	w, app, migrator := pgActivityWorld(t)
	legacy, key := uuid.New(), uuid.New()
	for _, c := range []struct {
		sql  string
		args []any
	}{
		{`insert into resonans_app.people (id, issuer, sub) values ($1, 'test', 'planner')`, []any{writer}},
		{`insert into resonans_app.person_legacy_users (legacy_user_id, tenant_id, person_id) values ($1, $2, $3)`, []any{legacy, tenantE, writer}},
		{`insert into resonans_app.api_keys (id, tenant_id, name, role, secret_hash, key_hint, created_by) values ($1, $2, 'Site', 'publisher', decode(repeat('0', 64), 'hex'), 'hint', $3)`, []any{key, tenantE, writer}},
	} {
		if _, err := migrator.pool.Exec(context.Background(), c.sql, c.args...); err != nil {
			t.Fatal(err)
		}
	}
	due := time.Now().Add(time.Hour)
	for editor, want := range map[string]uuid.UUID{
		writer.String(): writer, legacy.String(): writer, "apikey:" + key.String(): writer, "somebody": uuid.Nil,
	} {
		d := w.page("p-"+uuid.NewString(), "P")
		w.must(app.SetSchedule(WithChange(context.Background(), Change{Editor: editor}), tenantE, d.ID, due))
		w.New(tenantE)
		w.must(app.RunDueSchedules(context.Background(), due.Add(time.Second), nil))
		w.By = activity.Actor{Kind: activity.BySchedule, Person: want}
		w.want("planned by "+editor, "document.published P")
	}
}
