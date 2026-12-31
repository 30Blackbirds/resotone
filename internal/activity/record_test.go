package activity_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/30blackbirds/resotone/internal/activity"
)

// statements stands in for a transaction: it notes the scope that is set and
// how many entries are written, and fails the statement fail (from 1).
type statements struct {
	list []string
	fail int
}

var errLost = errors.New("the connection is lost")

func (s *statements) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	var line string
	if strings.HasPrefix(sql, "insert into") {
		line = fmt.Sprintf("%d entries", len(args[3].([]string)))
	} else {
		line = "scope"
		for _, v := range args[1].([]string) {
			if v != "" {
				line += " " + v
			}
		}
	}
	s.list = append(s.list, line)
	if len(s.list) == s.fail {
		return pgconn.CommandTag{}, errLost
	}
	return pgconn.CommandTag{}, nil
}

// Each place's entries are one statement, in the scope of that place alone.
func TestRecordScoped(t *testing.T) {
	org, project := uuid.New(), uuid.New()
	entries := []activity.Entry{
		activity.OrgMemberLeft.In(org, uuid.New(), activity.None{}),
		activity.MemberLeft.In(project, uuid.New(), activity.None{}),
		activity.ProjectRenamed.In(org, project, "Site", activity.None{}),
	}
	want := []string{"scope " + org.String(), "2 entries", "scope " + project.String(), "1 entries"}
	tx := &statements{}
	if err := activity.RecordScoped(t.Context(), tx, entries...); err != nil || !slices.Equal(tx.list, want) {
		t.Errorf("statements = %q, %v; want %q", tx.list, err, want)
	}
	for n := range want {
		tx := &statements{fail: n + 1}
		if err := activity.RecordScoped(t.Context(), tx, entries...); !errors.Is(err, errLost) || len(tx.list) != n+1 {
			t.Errorf("statement %d fails: %v after %q", n+1, err, tx.list)
		}
	}
	tx = &statements{}
	if err := activity.RecordScoped(t.Context(), tx); err != nil || len(tx.list) != 0 {
		t.Errorf("no entries = %q, %v", tx.list, err)
	}
}

// What a new project begins with is not told of.
func TestQuiet(t *testing.T) {
	tx, log, project := &statements{}, activity.NewMemoryStore(), uuid.New()
	e := activity.TagCreated.In(project, uuid.New(), "press", activity.None{})
	ctx := activity.Quiet(t.Context())
	log.Record(ctx, e)
	if err := activity.Record(ctx, tx, e); err != nil || len(tx.list) != 0 || len(log.Rows(project)) != 0 {
		t.Errorf("statements = %q, %v, rows = %v; want none", tx.list, err, log.Rows(project))
	}
}
