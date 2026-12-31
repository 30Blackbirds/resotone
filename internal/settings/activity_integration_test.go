//go:build integration

package settings

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestPostgresActivity(t *testing.T) {
	app, migrator := settingsStores(t)
	org, project := testfake.Organisation(0), uuid.New()
	if _, err := migrator.pool.Exec(context.Background(), `with o as (insert into resonans_app.organisations (name, slug) values ($1, 'org') returning id)
		insert into resonans_app.projects (id, org_id, name, slug) select $2, id, $1, 'project' from o`, org.Name, project); err != nil {
		t.Fatal(err)
	}
	runActivityContract(t, app, project, " "+org.Name, func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, migrator.pool, place) })
}

func TestPostgresAChangeAndItsEntryAreOne(t *testing.T) {
	app, migrator := settingsStores(t)
	changes := map[string]func() error{}
	for _, c := range settingChanges(context.Background(), app, uuid.New()) {
		changes[c.what] = c.make
	}
	activitytest.OneTransaction(t, migrator.pool, []string{"tenant_settings"}, changes)
}
