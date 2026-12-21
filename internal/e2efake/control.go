package e2efake

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// What Control can age.
const (
	AgeLinks       = "links"
	AgeInvitations = "invitations"
)

// Ager moves the expiry of what was sent to an address into the past and
// reports how many it moved.
type Ager interface {
	Age(ctx context.Context, what, email string) (int64, error)
}

// Control ages what a test cannot wait for: a mailed link that works for 15
// minutes or 24 hours, an invitation that works for days. It moves their
// expiry into the past, as the clock would.
type Control struct{ DB Ager }

// Handler serves POST /control/age/{links|invitations} with {"email": "..."};
// it answers {"aged": n}.
func (c *Control) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /control/age/{what}", func(w http.ResponseWriter, r *http.Request) {
		what := r.PathValue("what")
		var body struct {
			Email string `json:"email"`
		}
		if (what != AgeLinks && what != AgeInvitations) || json.NewDecoder(r.Body).Decode(&body) != nil || body.Email == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "POST /control/age/{links|invitations} {email}"})
			return
		}
		n, err := c.DB.Age(r.Context(), what, strings.ToLower(strings.TrimSpace(body.Email)))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"aged": n})
	})
	return mux
}

// PoolAger ages rows through Postgres. Row security applies to it as to the
// API, so it sets the same scopes the API's own queries set: the auth scope
// for links, and each organisation's scope for its invitations.
type PoolAger struct{ Pool *pgxpool.Pool }

const (
	ageLinks = `update resonans_app.auth_links set expires_at = now() - interval '1 second'
	            where lower(email) = $1 and used_at is null`
	openInvitation = `email = $1 and accepted_at is null and revoked_at is null
	                  and declined_at is null and closed_at is null`
	invitationOrgs = `select distinct org_id from resonans_app.org_invitations where ` + openInvitation
	ageInvitations = `update resonans_app.org_invitations set expires_at = now() - interval '1 second'
	                  where org_id = $2 and ` + openInvitation
)

// Age implements Ager in one transaction.
func (p PoolAger) Age(ctx context.Context, what, email string) (n int64, err error) {
	err = pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		if what == AgeLinks {
			return ageIn(ctx, tx, &n, "app.auth", "on", ageLinks, email)
		}
		if _, err := tx.Exec(ctx, `select set_config('app.person_email', $1, true)`, email); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, invitationOrgs, email)
		if err != nil {
			return err
		}
		orgs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ ID string }])
		if err != nil {
			return err
		}
		for _, org := range orgs {
			if err := ageIn(ctx, tx, &n, "app.org_id", org.ID, ageInvitations, email, org.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}

// ageIn sets one row security scope for the rest of tx, runs the statement and
// adds what it changed to n.
func ageIn(ctx context.Context, tx pgx.Tx, n *int64, scope, value, stmt string, args ...any) error {
	if _, err := tx.Exec(ctx, `select set_config($1, $2, true)`, scope, value); err != nil {
		return fmt.Errorf("scope %s: %w", scope, err)
	}
	tag, err := tx.Exec(ctx, stmt, args...)
	*n += tag.RowsAffected()
	return err
}
