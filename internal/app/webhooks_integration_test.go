//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// US-R153: on Postgres a removed navigation reaches the webhooks as one
// "deleted", through the queue the server wires to the component store.
func TestARemovedNavigationReachesTheWebhooks(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	app := testpg.AppPool(t, pool, dsn, "webhooks_it_app")
	docs, comps := content.NewPostgresStore(app), components.NewPostgresStore(app)
	hooks, _, err := newWebhookService("", app, docs, comps, &components.Registries{Store: comps}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	project := uuid.New()
	target, err := hooks.Create(ctx, project, webhooks.Input{Name: "n", URL: "https://hooks.example.org/x", Events: []string{webhooks.EventDeleted}, BodyMode: webhooks.BodyEmpty})
	if err != nil {
		t.Fatal(err)
	}
	svc, nav := &components.Service{Store: comps}, schema.NewNavigation("Header")
	c, err := svc.Create(ctx, project, nav.Name, nav.Kind, nav.Fields...)
	if err != nil {
		t.Fatal(err)
	}
	d, err := docs.Create(ctx, project, content.CreateInput{Type: "Header", Slug: "header", Title: "Header"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Publish(ctx, project, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveNavigation(ctx, project, c.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := hooks.Log(ctx, project, target.ID, 0)
	if err != nil || len(rows) != 1 || rows[0].Event.Type != webhooks.EventDeleted || rows[0].Event.DocumentID == nil || *rows[0].Event.DocumentID != d.ID {
		t.Fatalf("the log is %+v, %v; want one deleted for the menu", rows, err)
	}
}

// US-R334 AC-7: a call that failed is told in Studio alone. The whole server
// runs, with a mail server set and an owner who has an address, and nothing is
// put in the queue every mail goes through.
func TestAFailedWebhookMailsNobody(t *testing.T) {
	ctx := context.Background()
	base, _ := devEnv(t)
	pool, dsn := testpg.PoolDSN(t)
	for k, v := range map[string]string{
		"DATABASE_URL": dsn, "RESONANS_WEBHOOK_ALLOW_PRIVATE": "1",
		"RESONANS_SMTP_HOST": "127.0.0.1", "RESONANS_SMTP_PORT": "1", "RESONANS_SMTP_SECURITY": "none", "RESONANS_MAIL_FROM": studioPerson.Email,
	} {
		t.Setenv(k, v)
	}
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer down.Close()
	stop := start(t, ctx, base)
	defer func() { _ = stop() }()

	project, org, owner := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into resonans_app.organisations (id, name, slug) values ($1, $2, 'org')`, []any{org, testfake.Organisation(0).Name}},
		{`insert into resonans_app.projects (id, org_id, name, slug) values ($1, $2, $3, 'site')`, []any{project, org, testfake.Band(0).Name}},
		{`insert into resonans_app.people (id, issuer, sub, display_name, email) values ($1, 'test', 'owner', $2, $3)`, []any{owner, majaPerson.Name, majaPerson.Email}},
		{`insert into resonans_app.org_members (org_id, person_id, role, source) values ($1, $2, 'owner', 'manual')`, []any{org, owner}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	as := map[string]string{"X-Dev-Tenant": project.String()}
	hook, err := webhooks.NewService(webhooks.NewPostgresStore(pool), nil).Create(ctx, project, webhooks.Input{
		Name: "Build", URL: "https://hooks.example.org/build", Events: []string{webhooks.EventPublished}, BodyMode: webhooks.BodyEmpty,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update resonans_app.webhook_targets set url = $2 where id = $1`, hook.ID, down.URL); err != nil {
		t.Fatal(err)
	}
	if code, body := fetch(t, http.MethodPost, base+"/api/v1/webhooks/"+hook.ID.String()+"/run", as); code != http.StatusAccepted {
		t.Fatalf("run = %d %s", code, body)
	}
	count := func(from string) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `select count(*) from resonans_app.`+from).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for deadline := time.Now().Add(20 * time.Second); count(`activity where action = 'webhook.failed'`) == 0; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the call never failed")
		}
	}
	if n := count("mail_outbox"); n != 0 {
		t.Errorf("%d mails about it, want none", n)
	}
}
