package auth

import (
	"context"
	"log/slog"
	"net/http"
	"slices"

	"github.com/lestrrat-go/jwx/v2/jwt"

	"github.com/30blackbirds/resotone/internal/observability"
)

// The second sign-in step (US-R015): when the operator requires it, a person
// may use a powerful role only after a second step in this sign-in, such as a
// code from an app. This file says which project roles that is and how a token
// tells; the organisation roles are beside theirs, in orgs.OrgRole.

// NeedsSecondStep reports whether a project role is one of those the
// installation can require a second step for. Take a role out here and it no
// longer needs one, anywhere.
func (r Role) NeedsSecondStep() bool {
	switch r {
	case RolePublisher, RoleDeveloper, RoleAdmin:
		return true
	}
	return false
}

// SecondStepCode is the stable code of the refusal, for clients.
const SecondStepCode = "second_step_required"

// SecondStep says whether a sign-in used a second step. The zero value is that
// it did not, so whatever forgets to say is refused.
type SecondStep int

const (
	// SecondStepMissing: not used in this sign-in; the person can use it now.
	SecondStepMissing SecondStep = iota
	// SecondStepUsed: used in this sign-in.
	SecondStepUsed
	// SecondStepUnavailable: this way of signing in has none to use.
	SecondStepUnavailable
)

func (s SecondStep) String() string {
	switch s {
	case SecondStepUsed:
		return "used"
	case SecondStepUnavailable:
		return "unavailable"
	}
	return "missing"
}

// LacksSecondStep reports whether the actor may not use the roles that need a
// second step. An API key and the dev header are no person's sign-in and lack
// nothing.
func (a Actor) LacksSecondStep() bool {
	return a.SecondStepRequired && a.SecondStep != SecondStepUsed
}

// SecondStepRefusal is what a refused actor is told.
func (a Actor) SecondStepRefusal() string {
	if a.SecondStep == SecondStepUnavailable {
		return "this role needs a second sign-in step, and Resotone's own accounts do not have one yet"
	}
	return "this role needs a second sign-in step"
}

// LogSecondStepRefused records a refusal: who, by id, and the route. Never the
// path, which can hold a link's token.
func LogSecondStepRefused(logger *slog.Logger, r *http.Request, a Actor) {
	if logger != nil {
		logger.WarnContext(r.Context(), "second_step_refused", "tenant", a.Tenant, "user", a.UserID.String(),
			"route", observability.RouteOf(r.Pattern), "state", a.SecondStep.String())
	}
}

type refusalLoggerKey struct{}

// withRefusalLogger hands RequireRole the logger of the middleware in front.
func withRefusalLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, refusalLoggerKey{}, logger)
}

func refusalLogger(ctx context.Context) *slog.Logger {
	l, _ := ctx.Value(refusalLoggerKey{}).(*slog.Logger)
	return l
}

// SecondStepClaims is how the provider's token says that the second step was
// used. Each named claim must agree; with none named no token says so.
type SecondStepClaims struct {
	// Time names a claim with the time of the step in unix seconds, absent when
	// it was not used in this sign-in.
	Time string
	// Method names a claim with the method, a string or an array such as the
	// standard amr.
	Method string
	// Methods are the values of Method that count.
	Methods []string
}

// read is the state a verified token gives.
func (c SecondStepClaims) read(tok jwt.Token) SecondStep {
	if c.Time == "" && c.Method == "" {
		return SecondStepMissing
	}
	if c.Time != "" {
		raw, _ := tok.Get(c.Time)
		if at, ok := raw.(float64); !ok || at <= 0 {
			return SecondStepMissing
		}
	}
	if c.Method != "" && !slices.ContainsFunc(stringsClaim(tok, c.Method), func(m string) bool { return slices.Contains(c.Methods, m) }) {
		return SecondStepMissing
	}
	return SecondStepUsed
}
