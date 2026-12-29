package content

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// The SQL the Postgres store builds, checked without a database: each filter
// adds its condition and its numbered argument, in order.
func TestListQuery(t *testing.T) {
	id := uuid.New()
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		f     ListFilter
		has   []string
		lacks []string
		args  int
	}{
		{"default", ListFilter{}, []string{"deleted_at is null", "order by created_at desc, id asc"}, []string{"limit", "offset"}, 0},
		{"type and status", ListFilter{Type: "page", Status: StatusPublished}, []string{"type = $1", "status = $2"}, nil, 2},
		{"only the bin", ListFilter{Deleted: DeletedOnly}, []string{"deleted_at is not null"}, nil, 0},
		{"bin and the rest", ListFilter{Deleted: DeletedInclude}, nil, []string{"deleted_at is"}, 0},
		{"by id", ListFilter{IDs: []uuid.UUID{id}}, []string{"id = any($1::uuid[])", "title, body, status"}, nil, 1},
		{"no body", ListFilter{NoBody: true}, []string{"title, '{}'::jsonb as body, status"}, []string{", body,"}, 0},
		{"page", ListFilter{Type: "post", Limit: 10, Offset: 20}, []string{"limit $2", "offset $3"}, nil, 3},
		{"published order", ListFilter{Order: OrderPublished}, []string{"published_at desc nulls last"}, nil, 0},
		{"after, created", ListFilter{After: &ListCursor{At: at, ID: id}}, []string{"(created_at < $2 or (created_at = $2 and id > $1))"}, nil, 2},
		{"after, published", ListFilter{Order: OrderPublished, After: &ListCursor{At: at, ID: id}}, []string{"published_at < $2", "or published_at is null)"}, nil, 2},
		{"after, among the unpublished", ListFilter{Order: OrderPublished, After: &ListCursor{ID: id}}, []string{"(published_at is null and id > $1)"}, nil, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q, args := listQuery(c.f)
			if !strings.HasPrefix(q, "select ") || !strings.Contains(q, "dataset = '"+DefaultDataset+"'") {
				t.Errorf("query = %s", q)
			}
			for _, s := range c.has {
				if !strings.Contains(q, s) {
					t.Errorf("query lacks %q: %s", s, q)
				}
			}
			for _, s := range c.lacks {
				if strings.Contains(q, s) {
					t.Errorf("query has %q: %s", s, q)
				}
			}
			if len(args) != c.args {
				t.Errorf("args = %v, want %d", args, c.args)
			}
		})
	}
}

func TestLikeEscape(t *testing.T) {
	if got := likeEscape(`50%_off\now`); got != `50\%\_off\\now` {
		t.Errorf("likeEscape = %q", got)
	}
}

func TestMapSlugViolation(t *testing.T) {
	if err := mapSlugViolation(&pgconn.PgError{Code: uniqueViolation}); !errors.Is(err, ErrSlugConflict) {
		t.Errorf("unique violation = %v", err)
	}
	other := errors.New("boom")
	if err := mapSlugViolation(other); !errors.Is(err, other) || errors.Is(err, ErrSlugConflict) {
		t.Errorf("other = %v", err)
	}
}
