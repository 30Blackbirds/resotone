package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestMemoryKeyActivity(t *testing.T) {
	log := activity.NewMemoryStore()
	s := NewMemoryStore()
	s.SetActivity(log)
	runKeyActivityContract(t, s, log.Rows)
}

// runKeyActivityContract is what both stores write in Activity about API keys
// (US-R341): the name a key was given, and nothing of the key.
func runKeyActivityContract(t *testing.T, s KeyAdmin, rows func(uuid.UUID) []activity.Row) {
	t.Helper()
	project, person, name := uuid.New(), uuid.New(), testfake.Venue(0).Name
	ctx := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	watch := activitytest.Watch{Rows: rows, By: activity.Actor{Kind: activity.ByPerson, Person: person}}
	k, secret, err := s.CreateKey(ctx, project, NewAPIKey{Name: name, Access: auth.DeliveryPublished, CreatedBy: person})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows(project) {
		if r.Target != k.ID || strings.Contains(string(r.Details), "key") || strings.Contains(secret, r.Title) {
			t.Errorf("entry = %+v", r)
		}
	}
	watch.Expect(t, "create", project, "apikey.created "+name)
	if _, _, err := s.CreateKey(ctx, project, NewAPIKey{Name: name, Access: auth.DeliveryPublished}); !errors.Is(err, ErrKeyNameTaken) {
		t.Fatalf("a taken name = %v", err)
	}
	watch.Expect(t, "a taken name", project)
	for _, want := range [][]string{{"apikey.revoked " + name}, nil} {
		if got, err := s.RevokeKey(ctx, project, k.ID); err != nil || got.RevokedAt == nil {
			t.Fatalf("revoke = %+v, %v", got, err)
		}
		watch.Expect(t, "revoke", project, want...)
	}
	if _, err := s.RevokeKey(ctx, project, uuid.New()); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("revoke another = %v", err)
	}
	watch.Expect(t, "a key that is not there", project)
}
