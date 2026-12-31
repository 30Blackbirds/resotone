//go:build integration

package webhooks

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
)

func TestPostgresActivity(t *testing.T) {
	q, _, admin := pgQueue(t)
	rows := func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, admin, place) }
	runActivityContract(t, q, rows)
	runFailedCallContract(t, q, rows)
	runTriesContract(t, q, rows)
}

func TestPostgresAChangeAndItsEntryAreOne(t *testing.T) {
	ctx, project := context.Background(), uuid.New()
	q, _, admin := pgQueue(t)
	build := func(in *Input) { in.BodyMode = BodyEmpty }
	signed, idle, broken := mustTarget(t, q.svc, project, nil), mustTarget(t, q.svc, project, build), mustTarget(t, q.svc, project, build)
	give := func(state string) func() error {
		return func() error {
			rows, err := q.Log(ctx, project, broken.ID, 1)
			if err != nil {
				return err
			}
			return q.Finish(ctx, project, rows[0].ID, Result{State: state})
		}
	}
	if _, err := q.svc.Run(ctx, project, broken.ID, "e"); err != nil {
		t.Fatal(err)
	}
	other := validInput()
	other.Name = "Other"
	tables := []string{"webhook_targets", "webhook_events", "webhook_deliveries"}
	activitytest.OneTransaction(t, admin, tables, map[string]func() error{
		"create": func() error { _, err := q.svc.Create(ctx, project, validInput()); return err },
		"update": func() error { _, err := q.svc.Update(ctx, project, signed.ID, other); return err },
		"renew":  func() error { _, err := q.svc.RenewSecret(ctx, project, signed.ID); return err },
		"delete": func() error { return q.svc.Delete(ctx, project, signed.ID) },
		"run":    func() error { _, err := q.svc.Run(ctx, project, idle.ID, "e"); return err },
		"fail":   give(StateFailed),
	})
	if err := give(StateFailed)(); err != nil {
		t.Fatal(err)
	}
	q.later(t, project, time.Minute)
	activitytest.OneTransaction(t, admin, tables, map[string]func() error{
		"retry": func() error { _, err := q.svc.Retry(ctx, project, broken.ID); return err },
	})
}
