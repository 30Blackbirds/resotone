package activity

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/csvfile"
)

// Usage periods.
const (
	ThisMonth    = "this_month"
	LastMonth    = "last_month"
	Last12Months = "last_12_months"
)

// ErrUsagePeriod refuses a period that is not one of them.
var ErrUsagePeriod = errors.New("period must be this_month, last_month or last_12_months")

// span is the days from From to To, both included.
type span struct{ From, To time.Time }

// usagePeriod is a period as it is on one day, and what it is compared with: as
// many days of the period before, so that a month that has begun is not held
// against a whole one.
type usagePeriod struct {
	span
	before  span
	monthly bool
}

func firstOfMonth(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// sameDay is the day of month (its first day) with the number that day has, or
// the last one of a month that is shorter.
func sameDay(month, day time.Time) time.Time {
	d, last := month.AddDate(0, 0, day.Day()-1), month.AddDate(0, 1, -1)
	if d.After(last) {
		return last
	}
	return d
}

func periodOn(name string, today time.Time) (usagePeriod, error) {
	month := firstOfMonth(today)
	back := func(months int) time.Time { return month.AddDate(0, -months, 0) }
	switch name {
	case "", ThisMonth:
		return usagePeriod{span: span{month, today}, before: span{back(1), sameDay(back(1), today)}}, nil
	case LastMonth:
		return usagePeriod{span: span{back(1), month.AddDate(0, 0, -1)}, before: span{back(2), back(1).AddDate(0, 0, -1)}}, nil
	case Last12Months:
		return usagePeriod{span: span{back(11), today}, before: span{back(23), sameDay(back(12), today)}, monthly: true}, nil
	}
	return usagePeriod{}, ErrUsagePeriod
}

// Date is a day in JSON.
type Date time.Time

// MarshalJSON writes the date alone.
func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Time(d).Format(time.DateOnly) + `"`), nil
}

// UsageSpan is the first and the last day of a period.
type UsageSpan struct {
	From Date `json:"from"`
	To   Date `json:"to"`
}

func (s span) view() UsageSpan { return UsageSpan{Date(s.From), Date(s.To)} }

// UsageFigure is one number of a period, and the same for what it is compared
// with. Each is nil when it was not counted, or only in part.
type UsageFigure struct {
	Total  *int64 `json:"total"`
	Before *int64 `json:"before"`
}

// UsageValue is what was used on a day, or in the month that begins on it. Each
// is nil when it was not counted.
type UsageValue struct {
	Date     Date   `json:"date"`
	Requests *int64 `json:"requests"`
	Traffic  *int64 `json:"traffic"`
	Storage  *int64 `json:"storage"`
}

// UsageReport is the usage of a project in a period (US-R347). Traffic and
// storage are bytes. Storage is what there was at the end of the period, or is
// now.
type UsageReport struct {
	Period   string `json:"period"`
	TimeZone string `json:"timeZone"`
	UsageSpan
	Compared UsageSpan `json:"compared"`
	// CountedFrom is the first day that was counted in this project.
	CountedFrom Date        `json:"countedFrom"`
	Requests    UsageFigure `json:"requests"`
	Traffic     UsageFigure `json:"traffic"`
	Storage     UsageFigure `json:"storage"`
	// Files is how many files there are in Media now.
	Files int `json:"files"`
	// Unit is what each of Values is for: day or month.
	Unit   string       `json:"unit"`
	Values []UsageValue `json:"values"`
}

// Stored is what a project has in Media now.
type Stored struct {
	Files int
	Bytes int64
}

// ReadUsage is the usage of a project in the period called name, today being
// the day of now in zone.
func ReadUsage(ctx context.Context, s UsageStore, project uuid.UUID, name string, now time.Time, zone *time.Location, stored Stored) (UsageReport, error) {
	today := DayOf(now, zone)
	p, err := periodOn(name, today)
	if err != nil {
		return UsageReport{}, err
	}
	days, first, err := s.Days(ctx, project, p.before.From, p.To)
	if err != nil {
		return UsageReport{}, err
	}
	since := today
	if first != nil && first.Before(today) {
		since = *first
	}
	if name == "" {
		name = ThisMonth
	}
	used := usage{since: since, days: byDay(days, p, today, stored.Bytes)}
	out := UsageReport{
		Period: name, TimeZone: zone.String(), UsageSpan: p.view(), Compared: p.before.view(), CountedFrom: Date(since),
		Files: stored.Files, Unit: "day",
	}
	all, before := used.in(p.span), used.in(p.before)
	out.Requests.Total, out.Traffic.Total, out.Storage.Total = all.Requests, all.Traffic, all.Storage
	out.Storage.Before = before.Storage
	if !since.After(p.before.From) {
		out.Requests.Before, out.Traffic.Before = before.Requests, before.Traffic
	}
	step := func(d time.Time) time.Time { return d.AddDate(0, 0, 1) }
	if p.monthly {
		out.Unit, step = "month", func(d time.Time) time.Time { return d.AddDate(0, 1, 0) }
	}
	for from := p.From; !from.After(p.To); from = step(from) {
		out.Values = append(out.Values, used.in(span{from, step(from).AddDate(0, 0, -1)}))
	}
	return out, nil
}

// byDay is every day from the first of what is compared to the last of the
// period. A day without a measurement stores what the day before did: the
// server was not running. What is stored today is known, and not yet written.
func byDay(days []UsageDay, p usagePeriod, today time.Time, stored int64) map[time.Time]UsageDay {
	out := make(map[time.Time]UsageDay, len(days))
	for _, d := range days {
		out[d.Day] = d
	}
	var last *int64
	for day := p.before.From; !day.After(p.To); day = day.AddDate(0, 0, 1) {
		d := out[day]
		if day.Equal(today) {
			d.Stored = &stored
		}
		if d.Stored == nil {
			d.Stored = last
		}
		last = d.Stored
		out[day] = d
	}
	return out
}

type usage struct {
	since time.Time // the first day that was counted
	days  map[time.Time]UsageDay
}

// in is what was used in s, as far as it was counted.
func (u usage) in(s span) UsageValue {
	out := UsageValue{Date: Date(s.From)}
	if s.To.Before(u.since) {
		return out
	}
	var sum Tally
	for day := s.From; !day.After(s.To); day = day.AddDate(0, 0, 1) {
		d := u.days[day]
		sum = sum.plus(d.Tally)
		if d.Stored != nil {
			out.Storage = d.Stored
		}
	}
	out.Requests, out.Traffic = &sum.Requests, &sum.Sent
	return out
}

// UsageCSVHeader names the columns of the file Export gives.
var UsageCSVHeader = []string{"date", "requests", "traffic_bytes", "storage_bytes"}

// WriteCSV adds a row for each day, or month, to a file with UsageCSVHeader. A
// cell is empty when it was not counted.
func (r UsageReport) WriteCSV(w *csvfile.Writer) error {
	layout := time.DateOnly
	if r.Unit == "month" {
		layout = "2006-01"
	}
	cell := func(n *int64) string {
		if n == nil {
			return ""
		}
		return strconv.FormatInt(*n, 10)
	}
	for _, v := range r.Values {
		if err := w.Write(time.Time(v.Date).Format(layout), cell(v.Requests), cell(v.Traffic), cell(v.Storage)); err != nil {
			return err
		}
	}
	return w.Flush()
}
