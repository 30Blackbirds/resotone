package activity

import (
	"context"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// ActorKind is what made a change.
type ActorKind string

// The kinds of actor.
const (
	ByPerson ActorKind = "person"
	// ByAPIKey is a change made with an API key; the person is who made the key.
	ByAPIKey ActorKind = "api_key"
	// BySchedule is a planned change; the person is who planned it.
	BySchedule ActorKind = "schedule"
	// BySystem is the server itself, or an operator on the command line.
	BySystem ActorKind = "system"
)

// Actor is who made a change.
type Actor struct {
	Kind   ActorKind
	Person uuid.UUID
}

type actorKey struct{}

// WithActor names who makes the changes in ctx, for work no request asked for:
// a planned publish, a job, a webhook's last failure.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

type quietKey struct{}

// Quiet is ctx for giving a new project what it begins with: its components and
// lists are a part of making it, which is one entry in its organisation.
func Quiet(ctx context.Context) context.Context { return context.WithValue(ctx, quietKey{}, true) }

// actorOf is who makes the changes in ctx: the one WithActor named, else the
// sender of the request (auth.ActorFromContext, which the same middleware sets
// for project and organisation routes), else the system.
func actorOf(ctx context.Context) Actor {
	if a, ok := ctx.Value(actorKey{}).(Actor); ok {
		return a
	}
	sender, ok := auth.ActorFromContext(ctx)
	switch {
	case !ok:
		return Actor{Kind: BySystem}
	case sender.IsAPIKey():
		return Actor{Kind: ByAPIKey, Person: sender.KeyOwner}
	default:
		return Actor{Kind: ByPerson, Person: sender.UserID}
	}
}
