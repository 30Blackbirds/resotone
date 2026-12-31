//go:build integration

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/internal/users"
)

// The server as an operator runs it: what it answered is in the database when
// it has stopped, on the project's own day, and a second start adds to it. It
// measures Media as it starts, so a project that nobody calls has a day too.
func TestRunWritesUsageWhenItStops(t *testing.T) {
	ctx := context.Background()
	base, _ := devEnv(t)
	admin, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, admin); err != nil {
		t.Fatal(err)
	}
	pool := testpg.AppPool(t, admin, scopedDSN, "app_it_usage")
	t.Setenv("DATABASE_URL", pool.Config().ConnString())
	t.Setenv("NODE_ENV", "production")
	t.Setenv("RESONANS_DEV_AUTH", "")
	t.Setenv("PUBLIC_URL", base)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	called, quiet := uuid.New(), uuid.New()
	projects, docs := orgs.NewStore(pool), content.NewPostgresStore(pool)
	for _, p := range []uuid.UUID{called, quiet} {
		_, err := projects.EnsureProject(ctx, p)
		must(err)
	}
	const far = "Pacific/Kiritimati"
	must(settings.NewPostgresStore(pool).SetTimeZone(ctx, called, far))
	files := media.NewPostgresStore(pool)
	_, err := files.Create(ctx, quiet, media.Asset{Kind: media.KindFile, StorageKey: quiet.String() + "/rider.pdf", Filename: "rider.pdf", Mime: "application/pdf", SizeBytes: 1234})
	must(err)
	_, key, err := users.NewPostgresStore(pool).CreateKey(ctx, called, users.NewAPIKey{Name: testfake.Venue(0).Name, Access: auth.DeliveryPublished})
	must(err)
	d, err := docs.Create(ctx, called, content.CreateInput{Type: "page", Slug: "tour", Title: testfake.Tour(0).Name, Body: json.RawMessage(`{}`)})
	must(err)
	_, err = docs.Publish(ctx, called, d.ID)
	must(err)

	zone, err := time.LoadLocation(far)
	must(err)
	store := activity.NewPostgresUsage(pool)
	sum := func(project uuid.UUID, in *time.Location) (total activity.Tally, stored *int64) {
		t.Helper()
		today := activity.DayOf(time.Now(), in)
		// From yesterday: the test may run over midnight.
		days, _, err := store.Days(ctx, project, today.AddDate(0, 0, -1), today)
		must(err)
		for _, d := range days {
			total.Requests, total.Sent, stored = total.Requests+d.Requests, total.Sent+d.Sent, d.Stored
		}
		return total, stored
	}
	var want activity.Tally
	for range 2 {
		stop := start(t, ctx, base)
		for range 3 {
			code, body := fetch(t, http.MethodGet, base+"/delivery/v1/page/tour", map[string]string{"Authorization": "Bearer " + key})
			if code != http.StatusOK {
				t.Fatalf("delivery = %d %s", code, body)
			}
			want.Requests, want.Sent = want.Requests+1, want.Sent+int64(len(body))
		}
		must(stop())
		if got, _ := sum(called, zone); got != want {
			t.Errorf("used = %+v, want %+v", got, want)
		}
	}
	if got, stored := sum(quiet, time.UTC); got != (activity.Tally{}) || stored == nil || *stored != 1234 {
		t.Errorf("the project that nobody called = %+v, %v", got, stored)
	}
}
