package orgs

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/users"
)

type fakeKeys struct {
	users.KeyAdmin
	actor auth.Actor
	list  []users.APIKey
	err   error
}

func (k fakeKeys) ListKeys(context.Context, uuid.UUID) ([]users.APIKey, error) {
	return k.list, k.err
}

func (k fakeKeys) VerifyKey(context.Context, string) (auth.Actor, error) { return k.actor, k.err }

func (k fakeKeys) VerifyDeliveryKey(context.Context, string) (auth.Actor, error) {
	return k.actor, k.err
}

type fakeDeleted struct {
	deleted bool
	names   map[uuid.UUID]string // nil: the project has no row
	err     error
}

func (f fakeDeleted) Deleted(context.Context, uuid.UUID) (bool, error) { return f.deleted, f.err }

func (f fakeDeleted) MemberNames(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]string, bool, error) {
	return f.names, f.names != nil, f.err
}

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
		keys := LiveKeys{KeyAdmin: c.keys, Projects: c.projects}
		for kind, verify := range map[string]func(context.Context, string) (auth.Actor, error){"script": keys.VerifyKey, "delivery": keys.VerifyDeliveryKey} {
			got, err := verify(ctx, "k")
			if !errors.Is(err, c.want) || (c.want == nil && got.Tenant != project) {
				t.Errorf("%s, %s key: %+v, %v; want %v", c.name, kind, got, err, c.want)
			}
		}
	}
}

// A listed key names a creator who is a member, marks one who is not, and says
// nothing for a key without a creator or a project without an organisation.
func TestLiveKeysSayWhoMadeThem(t *testing.T) {
	member, former := uuid.New(), uuid.New()
	creatorName := testfake.Person(0).Name
	list := func() []users.APIKey {
		return []users.APIKey{{Name: "member", CreatedBy: &member}, {Name: "former", CreatedBy: &former}, {Name: "seeded"}}
	}
	names := map[uuid.UUID]string{member: creatorName}
	boom := errors.New("boom")
	for _, c := range []struct {
		name     string
		keys     fakeKeys
		projects fakeDeleted
		creator  string
		former   []bool
		want     error
	}{
		{"members known", fakeKeys{list: list()}, fakeDeleted{names: names}, creatorName, []bool{false, true, false}, nil},
		{"no organisation", fakeKeys{list: list()}, fakeDeleted{}, "", []bool{false, false, false}, nil},
		{"keys fail", fakeKeys{err: boom}, fakeDeleted{names: names}, "", nil, boom},
		{"members fail", fakeKeys{list: list()}, fakeDeleted{err: boom}, "", []bool{false, false, false}, boom},
		{"no creators", fakeKeys{list: list()[2:]}, fakeDeleted{err: boom}, "", []bool{false}, nil},
	} {
		got, err := LiveKeys{KeyAdmin: c.keys, Projects: c.projects}.ListKeys(context.Background(), uuid.New())
		if !errors.Is(err, c.want) || len(got) != len(c.former) {
			t.Errorf("%s: %d keys, %v; want %d, %v", c.name, len(got), err, len(c.former), c.want)
			continue
		}
		for i, k := range got {
			if k.CreatorFormerMember != c.former[i] {
				t.Errorf("%s: %s: former member = %t", c.name, k.Name, k.CreatorFormerMember)
			}
		}
		if len(got) > 0 && got[0].CreatorName != c.creator {
			t.Errorf("%s: creator = %q, want %q", c.name, got[0].CreatorName, c.creator)
		}
	}
}
