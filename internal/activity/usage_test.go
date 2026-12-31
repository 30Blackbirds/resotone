package activity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/csvfile"
)

var (
	quiet     = slog.New(slog.DiscardHandler)
	errAway   = errors.New("database away")
	farFuture = date(2100, 1, 1)
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func inUTC(context.Context, uuid.UUID) (*time.Location, error) { return time.UTC, nil }

// awayUsage is a store that is away when away says so of a day.
type awayUsage struct {
	activity.UsageStore
	away func(day time.Time) bool
}

func (s awayUsage) Add(ctx context.Context, project uuid.UUID, day time.Time, t activity.Tally) error {
	if s.away(day) {
		return errAway
	}
	return s.UsageStore.Add(ctx, project, day, t)
}

// usedOn is what the store has of a project, by date.
func usedOn(t *testing.T, s activity.UsageStore, project uuid.UUID) map[string]activity.Tally {
	t.Helper()
	days, _, err := s.Days(context.Background(), project, time.Time{}.AddDate(1, 0, 0), farFuture)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]activity.Tally{}
	for _, d := range days {
		out[d.Day.Format(time.DateOnly)] = d.Tally
	}
	return out
}

func wantUsed(t *testing.T, s activity.UsageStore, project uuid.UUID, want map[string]activity.Tally) {
	t.Helper()
	got := usedOn(t, s, project)
	same := len(got) == len(want)
	for day, n := range want {
		same = same && got[day] == n
	}
	if !same {
		t.Errorf("used = %v, want %v", got, want)
	}
}

// US-R347: many calls at once, written down while they are made, and none is
// lost or counted twice. Run with -race.
func TestUsageCountsEveryCall(t *testing.T) {
	const callers, calls = 50, 400
	ctx, store := context.Background(), activity.NewMemoryUsage()
	c := &activity.UsageCounter{Store: store, Zone: inUTC, Log: quiet, Now: func() time.Time { return date(2026, 12, 18) }}
	projects := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	var callersDone sync.WaitGroup
	for range callers {
		callersDone.Go(func() {
			for i := range calls {
				c.Count(projects[i%len(projects)], activity.Tally{Requests: 1, Sent: 10})
			}
		})
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = c.Flush(ctx)
			}
		}
	}()
	callersDone.Wait()
	close(stop)
	<-stopped
	if _, err := c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	var sum activity.Tally
	for _, p := range projects {
		got := usedOn(t, store, p)["2026-12-18"]
		sum.Requests, sum.Sent = sum.Requests+got.Requests, sum.Sent+got.Sent
	}
	if want := (activity.Tally{Requests: callers * calls, Sent: callers * calls * 10}); sum != want {
		t.Errorf("counted %+v, want %+v", sum, want)
	}
}

// A day is the project's own, also for what waited over midnight, and a write
// that fails is made later, once.
func TestUsageIsWrittenOnItsOwnDay(t *testing.T) {
	ctx, store := context.Background(), activity.NewMemoryUsage()
	copenhagen, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		t.Fatal(err)
	}
	home, away := uuid.New(), uuid.New()
	zoneDown := false
	now, down := time.Date(2026, 12, 18, 22, 59, 30, 0, time.UTC), func(time.Time) bool { return false }
	c := &activity.UsageCounter{
		Store: awayUsage{store, func(d time.Time) bool { return down(d) }}, Log: quiet, Now: func() time.Time { return now },
		Zone: func(_ context.Context, p uuid.UUID) (*time.Location, error) {
			switch {
			case zoneDown:
				return nil, errAway
			case p == home:
				return copenhagen, nil
			}
			return time.UTC, nil
		},
	}
	flush := func(wantFailed int) {
		t.Helper()
		if failed, err := c.Flush(ctx); failed != wantFailed || (err != nil) != (wantFailed > 0) {
			t.Fatalf("flush = %d, %v; want %d to fail", failed, err, wantFailed)
		}
	}
	count := func(n int64) {
		for _, p := range []uuid.UUID{home, away} {
			c.Count(p, activity.Tally{Requests: n, Sent: n})
		}
	}
	n := func(i int64) activity.Tally { return activity.Tally{Requests: i, Sent: i} }

	flush(0) // the clock starts
	count(1) // 23:59:30 in Copenhagen
	now = now.Add(30*time.Second + time.Millisecond)
	flush(0)
	count(2) // just after midnight there
	now = now.Add(30 * time.Second)
	flush(0)
	wantUsed(t, store, home, map[string]activity.Tally{"2026-12-18": n(1), "2026-12-19": n(2)})
	wantUsed(t, store, away, map[string]activity.Tally{"2026-12-18": n(3)})

	// The database is away over midnight UTC, first whole and then for one day.
	down = func(time.Time) bool { return true }
	now = time.Date(2026, 12, 18, 23, 59, 0, 0, time.UTC)
	flush(0)
	count(4)
	now = now.Add(30 * time.Second)
	flush(2)
	now = now.Add(31 * time.Second)
	flush(2)
	count(8)
	now = now.Add(30 * time.Second)
	flush(2)
	down = func(d time.Time) bool { return d.Equal(date(2026, 12, 19)) }
	flush(2)
	wantUsed(t, store, home, map[string]activity.Tally{"2026-12-18": n(1), "2026-12-19": n(2)})
	wantUsed(t, store, away, map[string]activity.Tally{"2026-12-18": n(7)})
	down, zoneDown = func(time.Time) bool { return false }, true
	flush(2)
	zoneDown = false
	flush(0)
	flush(0)
	wantUsed(t, store, home, map[string]activity.Tally{"2026-12-18": n(1), "2026-12-19": n(14)})
	wantUsed(t, store, away, map[string]activity.Tally{"2026-12-18": n(7), "2026-12-19": n(8)})
}

// However long the database is away, what waits takes no more than so much
// room, and nothing of it is dropped.
func TestUsageThatWaitsIsBounded(t *testing.T) {
	ctx, store, project := context.Background(), activity.NewMemoryUsage(), uuid.New()
	now, down := date(2026, 12, 1), true
	c := &activity.UsageCounter{Store: awayUsage{store, func(time.Time) bool { return down }}, Zone: inUTC, Log: quiet, Now: func() time.Time { return now }}
	_, _ = c.Flush(ctx)
	const quarters = 10 * 24 * 4
	for range quarters {
		c.Count(project, activity.Tally{Requests: 1})
		now = now.Add(15 * time.Minute)
		_, _ = c.Flush(ctx)
	}
	down = false
	if _, err := c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	wantUsed(t, store, project, map[string]activity.Tally{"2026-12-01": {Requests: 96}, "2026-12-02": {Requests: quarters - 96}})
}

func TestUsageIsWrittenBeforeEachPossibleMidnight(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.TimeOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v.AddDate(2026, 0, 0)
	}
	for now, want := range map[string]time.Duration{"12:00:00": 30 * time.Second, "12:14:50": 10 * time.Second, "18:29:59": time.Second, "23:50:00": 30 * time.Second} {
		if got := activity.NextUsageWrite(at(now)); got != want {
			t.Errorf("at %s, the next write is in %v, want %v", now, got, want)
		}
	}
}

// Run writes a last time when it is told to stop, and says when that failed.
func TestUsageIsWrittenAtShutdown(t *testing.T) {
	for name, away := range map[string]bool{"written": false, "lost": true} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			store, project := activity.NewMemoryUsage(), uuid.New()
			c := &activity.UsageCounter{Store: awayUsage{store, func(time.Time) bool { return away }}, Zone: inUTC, Log: slog.New(slog.NewTextHandler(&log, nil))}
			ctx, stop := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				c.Run(ctx)
			}()
			c.Count(project, activity.Tally{Requests: 1, Sent: 5})
			stop()
			<-done
			if got := len(usedOn(t, store, project)); (got == 0) != away {
				t.Errorf("%d days were written", got)
			}
			if lost := strings.Contains(log.String(), "usage_lost projects=1"); lost != away {
				t.Errorf("log = %s", log.String())
			}
		})
	}
}

// Run goes on writing, and a failure is tried again at the next time. The clock
// stands just before a quarter of an hour, so each wait is short.
func TestUsageIsWrittenNowAndThen(t *testing.T) {
	store, project := activity.NewMemoryUsage(), uuid.New()
	tried := make(chan struct{}, 100)
	tries := 0
	c := &activity.UsageCounter{
		Store: awayUsage{store, func(time.Time) bool {
			tries++
			tried <- struct{}{}
			return tries < 3
		}},
		Zone: inUTC, Log: quiet, Now: func() time.Time { return date(2026, 12, 18).Add(-time.Millisecond) },
	}
	c.Count(project, activity.Tally{Requests: 1})
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx)
	}()
	for range 3 {
		<-tried
	}
	stop()
	<-done
	wantUsed(t, store, project, map[string]activity.Tally{"2026-12-17": {Requests: 1}})
}

// usageContract is what both stores do.
func usageContract(t *testing.T, s activity.UsageStore, newProject func() uuid.UUID) {
	ctx, project, other := context.Background(), newProject(), newProject()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	day := func(d int) time.Time { return date(2026, 12, d) }
	if days, first, err := s.Days(ctx, project, day(1), day(31)); err != nil || len(days) != 0 || first != nil {
		t.Fatalf("a new project has %v, %v, %v", days, first, err)
	}
	must(s.Add(ctx, project, day(3), activity.Tally{Requests: 2, Sent: 1 << 40}))
	must(s.Add(ctx, project, day(3), activity.Tally{Requests: 3, Sent: 1}))
	must(s.Measure(ctx, project, day(3), 700))
	must(s.Measure(ctx, project, day(3), 500))
	must(s.Add(ctx, project, day(3), activity.Tally{Requests: 1}))
	must(s.Add(ctx, project, day(2), activity.Tally{Requests: 1}))
	must(s.Measure(ctx, project, day(4), 0))
	must(s.Add(ctx, other, day(3), activity.Tally{Requests: 9}))
	days, first, err := s.Days(ctx, project, day(3), day(4))
	if err != nil || len(days) != 2 || first == nil || !first.Equal(day(2)) {
		t.Fatalf("days = %+v, first = %v, %v", days, first, err)
	}
	if d := days[0]; !d.Day.Equal(day(3)) || d.Tally != (activity.Tally{Requests: 6, Sent: 1<<40 + 1}) || d.Stored == nil || *d.Stored != 500 {
		t.Errorf("the third = %+v", d)
	}
	if d := days[1]; d.Tally != (activity.Tally{}) || d.Stored == nil || *d.Stored != 0 {
		t.Errorf("a day without a call = %+v", d)
	}
	if days, _, err := s.Days(ctx, project, day(2), day(2)); err != nil || len(days) != 1 || days[0].Stored != nil {
		t.Errorf("a day that was not measured = %+v, %v", days, err)
	}

	// 25 months are kept, counted from the first of a month, and one project's
	// clean-up leaves the others.
	must(s.Add(ctx, project, date(2024, 10, 31), activity.Tally{Requests: 1}))
	must(s.Add(ctx, project, date(2024, 11, 1), activity.Tally{Requests: 1}))
	must(s.Add(ctx, other, date(2024, 10, 31), activity.Tally{Requests: 1}))
	must(s.Measure(ctx, project, day(31), 0))
	if _, first, _ := s.Days(ctx, project, day(1), day(1)); first == nil || !first.Equal(date(2024, 11, 1)) {
		t.Errorf("the first day that is kept = %v", first)
	}
	if _, first, _ := s.Days(ctx, other, day(1), day(1)); first == nil || !first.Equal(date(2024, 10, 31)) {
		t.Errorf("the other project's first day = %v", first)
	}
}

func TestMemoryUsage(t *testing.T) { usageContract(t, activity.NewMemoryUsage(), uuid.New) }

func readUsage(t *testing.T, s activity.UsageStore, project uuid.UUID, period string, now time.Time, zone *time.Location, stored int64) activity.UsageReport {
	t.Helper()
	r, err := activity.ReadUsage(context.Background(), s, project, period, now, zone, activity.Stored{Files: 3, Bytes: stored})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Which days each period has and is compared with, at the ends of months too.
func TestUsagePeriods(t *testing.T) {
	west := time.FixedZone("west", -8*3600)
	for _, c := range []struct {
		name, period string
		now          time.Time
		zone         *time.Location
		want         string // from to, compared from to, number of values
	}{
		{"in a month", "this_month", date(2026, 12, 18), time.UTC, "2026-12-01 2026-12-18, 2026-11-01 2026-11-18, 18 day"},
		{"no period named", "", date(2026, 12, 18), time.UTC, "2026-12-01 2026-12-18, 2026-11-01 2026-11-18, 18 day"},
		{"the first", "this_month", date(2027, 1, 1), time.UTC, "2027-01-01 2027-01-01, 2026-12-01 2026-12-01, 1 day"},
		{"the first here is the last there", "this_month", date(2027, 1, 1), west, "2026-12-01 2026-12-31, 2026-11-01 2026-11-30, 31 day"},
		{"the month before is shorter", "this_month", date(2027, 3, 30), time.UTC, "2027-03-01 2027-03-30, 2027-02-01 2027-02-28, 30 day"},
		{"last month", "last_month", date(2027, 3, 31), time.UTC, "2027-02-01 2027-02-28, 2027-01-01 2027-01-31, 28 day"},
		{"last month, in January", "last_month", date(2027, 1, 15), time.UTC, "2026-12-01 2026-12-31, 2026-11-01 2026-11-30, 31 day"},
		{"twelve months", "last_12_months", date(2026, 12, 18), time.UTC, "2026-01-01 2026-12-18, 2025-01-01 2025-12-18, 12 month"},
		{"twelve months, a leap day", "last_12_months", date(2028, 2, 29), time.UTC, "2027-03-01 2028-02-29, 2026-03-01 2027-02-28, 12 month"},
	} {
		r := readUsage(t, activity.NewMemoryUsage(), uuid.New(), c.period, c.now, c.zone, 0)
		var out struct {
			From, To, Unit string
			Compared       struct{ From, To string }
			Values         []struct{ Date string }
		}
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		got := out.From + " " + out.To + ", " + out.Compared.From + " " + out.Compared.To + ", " + strconv.Itoa(len(out.Values)) + " " + out.Unit
		if got != c.want || out.Values[0].Date != out.From {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if _, err := activity.ReadUsage(context.Background(), activity.NewMemoryUsage(), uuid.New(), "last_week", time.Now(), time.UTC, activity.Stored{}); !errors.Is(err, activity.ErrUsagePeriod) {
		t.Errorf("an unknown period = %v", err)
	}
	if _, err := activity.ReadUsage(context.Background(), brokenUsage{}, uuid.New(), "", time.Now(), time.UTC, activity.Stored{}); !errors.Is(err, errAway) {
		t.Errorf("a store that is away = %v", err)
	}
}

type brokenUsage struct{ activity.UsageStore }

func (brokenUsage) Days(context.Context, uuid.UUID, time.Time, time.Time) ([]activity.UsageDay, *time.Time, error) {
	return nil, nil, errAway
}

func show(n *int64) any {
	if n == nil {
		return "not counted"
	}
	return *n
}

// The figures, what they are compared with, and what was not counted.
func TestUsageReport(t *testing.T) {
	ctx, s, project := context.Background(), activity.NewMemoryUsage(), uuid.New()
	for _, d := range []struct {
		day            time.Time
		requests, sent int64
		stored         int64 // -1: not measured
	}{
		{date(2026, 10, 30), 1, 1, 50},
		{date(2026, 11, 1), 10, 100, 60},
		{date(2026, 11, 18), 20, 200, 70},
		{date(2026, 11, 19), 1000, 1000, 80}, // after the days that are compared
		{date(2026, 12, 1), 5, 50, -1},
		{date(2026, 12, 18), 40, 400, 90}, // today, and measured a while ago
	} {
		if err := s.Add(ctx, project, d.day, activity.Tally{Requests: d.requests, Sent: d.sent}); err != nil {
			t.Fatal(err)
		}
		if d.stored >= 0 {
			if err := s.Measure(ctx, project, d.day, d.stored); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(what string, got activity.UsageFigure, total, before any) {
		t.Helper()
		if show(got.Total) != total || show(got.Before) != before {
			t.Errorf("%s = %v before %v, want %v before %v", what, show(got.Total), show(got.Before), total, before)
		}
	}
	const none = "not counted"
	now := date(2026, 12, 18).Add(12 * time.Hour)

	r := readUsage(t, s, project, "this_month", now, time.UTC, 95)
	check("requests", r.Requests, int64(45), int64(30))
	check("traffic", r.Traffic, int64(450), int64(300))
	check("storage", r.Storage, int64(95), int64(70))
	if r.Files != 3 || time.Time(r.CountedFrom) != date(2026, 10, 30) {
		t.Errorf("files %d, counted from %v", r.Files, time.Time(r.CountedFrom))
	}
	if first, last := r.Values[1], r.Values[17]; show(first.Requests) != int64(0) || show(first.Storage) != int64(80) || show(last.Storage) != int64(95) {
		t.Errorf("a day without a row = %v and %v, today = %v", show(first.Requests), show(first.Storage), show(last.Storage))
	}

	// October was counted from the 30th only: nothing to compare its sums with.
	r = readUsage(t, s, project, "last_month", now, time.UTC, 95)
	check("November's requests", r.Requests, int64(1030), none)
	check("November's storage", r.Storage, int64(80), int64(50))

	r = readUsage(t, s, project, "last_12_months", now, time.UTC, 95)
	check("the year's requests", r.Requests, int64(1076), none)
	check("the year's storage", r.Storage, int64(95), none)
	if sept, oct, dec := r.Values[8], r.Values[9], r.Values[11]; show(sept.Requests) != none || show(oct.Requests) != int64(1) || show(oct.Storage) != int64(50) || show(dec.Requests) != int64(45) {
		t.Errorf("September %v, October %v and %v, December %v", show(sept.Requests), show(oct.Requests), show(oct.Storage), show(dec.Requests))
	}
	var file bytes.Buffer
	w, err := csvfile.NewWriter(&file, activity.UsageCSVHeader...)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.WriteCSV(w); err != nil {
		t.Fatal(err)
	}
	if got := file.String(); !strings.HasPrefix(got, csvfile.ByteOrderMark+"date,requests,traffic_bytes,storage_bytes\n2026-01,,,\n") || !strings.HasSuffix(got, "2026-10,1,1,50\n2026-11,1030,1300,80\n2026-12,45,450,95\n") {
		t.Errorf("file = %s", got)
	}

	// Counting began today: last month was not counted, which is not zero.
	r = readUsage(t, activity.NewMemoryUsage(), project, "last_month", now, time.UTC, 95)
	check("before counting began", r.Requests, none, none)
	if time.Time(r.CountedFrom) != date(2026, 12, 18) {
		t.Errorf("counted from %v", time.Time(r.CountedFrom))
	}
	r = readUsage(t, activity.NewMemoryUsage(), project, "this_month", now, time.UTC, 95)
	check("the first day", r.Requests, int64(0), none)
	file.Reset()
	if w, err = csvfile.NewWriter(&file); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteCSV(w); err != nil || !strings.HasSuffix(file.String(), "2026-12-17,,,\n2026-12-18,0,0,95\n") {
		t.Errorf("file = %s, %v", file.String(), err)
	}
}
