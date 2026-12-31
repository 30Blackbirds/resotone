//go:build integration

package users

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestPostgresKeyActivity(t *testing.T) {
	app, admin := stores(t)
	runKeyActivityContract(t, app, func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, admin, place) })
}

func TestPostgresAKeyAndItsEntryAreOne(t *testing.T) {
	ctx, project := context.Background(), uuid.New()
	app, admin := stores(t)
	in := NewAPIKey{Name: testfake.Venue(0).Name, Role: auth.RoleViewer}
	k, _, err := app.CreateKey(ctx, project, in)
	if err != nil {
		t.Fatal(err)
	}
	activitytest.OneTransaction(t, admin, []string{"api_keys"}, map[string]func() error{
		"create": func() error { _, _, err := app.CreateKey(ctx, project, in); return err },
		"revoke": func() error { _, err := app.RevokeKey(ctx, project, k.ID); return err },
	})
}
