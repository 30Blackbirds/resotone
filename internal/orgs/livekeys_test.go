package orgs

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/users"
)

type fakeKeys struct {
	users.KeyAdmin
	actor auth.Actor
	err   error
}

func (k fakeKeys) VerifyKey(context.Context, string) (auth.Actor, error) { return k.actor, k.err }

type fakeDeleted struct {
	deleted bool
	err     error
}

func (f fakeDeleted) Deleted(context.Context, uuid.UUID) (bool, error) { return f.deleted, f.err }

func TestLiveKeys(t *testing.T) {
	ctx := context.Background()
	project := uuid.NewString()
	live := auth.Actor{Tenant: project}
	boom := errors.New("boom")
	for _, c := range []struct {
		name     string
		keys     fakeKeys
		projects fakeDeleted
		want     error
	}{
		{"live project", fakeKeys{actor: live}, fakeDeleted{}, nil},
		{"deleted project", fakeKeys{actor: live}, fakeDeleted{deleted: true}, auth.ErrInvalidKey},
		{"bad key", fakeKeys{err: auth.ErrInvalidKey}, fakeDeleted{}, auth.ErrInvalidKey},
		{"tenant not a project id", fakeKeys{actor: auth.Actor{Tenant: "x"}}, fakeDeleted{}, auth.ErrInvalidKey},
		{"state unknown", fakeKeys{actor: live}, fakeDeleted{err: boom}, boom},
	} {
		got, err := LiveKeys{KeyAdmin: c.keys, Projects: c.projects}.VerifyKey(ctx, "k")
		if !errors.Is(err, c.want) || (c.want == nil && got.Tenant != project) {
			t.Errorf("%s: %+v, %v; want %v", c.name, got, err, c.want)
		}
	}
}
