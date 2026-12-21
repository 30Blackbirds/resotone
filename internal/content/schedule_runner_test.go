package content

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type failingRun struct{ Editorial }

func (failingRun) RunDueSchedules(context.Context, time.Time, ScheduleCheck) (ScheduleRun, error) {
	return ScheduleRun{}, errors.New("db down")
}

func TestRunSchedulesPublishesAndStops(t *testing.T) {
	s := NewMemoryStore()
	d := edCreate(t, s, tenantE, "due")
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, time.Now().Add(50*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	RunSchedules(ctx, s, nil, 20*time.Millisecond, slog.New(slog.NewTextHandler(&buf, nil)))
	if ed, _ := s.Draft(ctxEd, tenantE, d.ID); ed.Status != StatusPublished {
		t.Errorf("status = %q", ed.Status)
	}
	if !strings.Contains(buf.String(), "document.schedule_ran") {
		t.Errorf("log = %s", buf.String())
	}
}

func TestRunSchedulesLogsAFailedPass(t *testing.T) {
	var buf bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	RunSchedules(ctx, failingRun{}, nil, 10*time.Millisecond, slog.New(slog.NewTextHandler(&buf, nil)))
	if !strings.Contains(buf.String(), "document.schedule_failed") {
		t.Errorf("log = %s", buf.String())
	}
}
