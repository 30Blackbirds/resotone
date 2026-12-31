package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/csvfile"
	"github.com/30blackbirds/resotone/internal/media"
)

type failingUsage struct{ activity.UsageStore }

func (failingUsage) Days(context.Context, uuid.UUID, time.Time, time.Time) ([]activity.UsageDay, *time.Time, error) {
	return nil, nil, errStoreDown
}

func usageCall(d Deps, actor auth.Actor, path string) *httptest.ResponseRecorder {
	d.Verifier = fixedVerifier{actor}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/usage"+path, nil)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	NewRouter(d).ServeHTTP(w, r)
	return w
}

// US-R347: an Admin reads the project's own usage in its own time zone, and
// nobody else reads it.
func TestUsage(t *testing.T) {
	e, ctx := newActivityEnv(t), context.Background()
	var logged bytes.Buffer
	usage := activity.NewMemoryUsage()
	e.deps.Usage, e.deps.Logger = usage, slog.New(slog.NewTextHandler(&logged, nil))
	far, zone := "Pacific/Kiritimati", time.FixedZone("", 14*3600)
	if err := e.conf.SetTimeZone(ctx, e.tid, far); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Media.Add(ctx, e.tid, media.UploadInput{Filename: "tour.pdf", Data: []byte("%PDF-1.4 tour")}); err != nil {
		t.Fatal(err)
	}
	today := activity.DayOf(time.Now(), zone)
	for project, n := range map[uuid.UUID]int64{e.tid: 7, uuid.New(): 1000} {
		if err := usage.Add(ctx, project, today, activity.Tally{Requests: n, Sent: 10 * n}); err != nil {
			t.Fatal(err)
		}
	}

	w := usageCall(e.deps, anAdmin, "")
	wantStatus(t, w, http.StatusOK, "usage")
	var got struct {
		Period, TimeZone, To, CountedFrom, Unit string
		Files                                   int
		Requests, Traffic, Storage              struct{ Total, Before *int64 }
		Values                                  []struct{ Requests *int64 }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	day := today.Format(time.DateOnly)
	if got.Period != "this_month" || got.TimeZone != far || got.To != day || got.CountedFrom != day || got.Unit != "day" || got.Files != 1 {
		t.Errorf("usage = %s", w.Body)
	}
	if *got.Requests.Total != 7 || *got.Traffic.Total != 70 || *got.Storage.Total != 13 || got.Requests.Before != nil || len(got.Values) != today.Day() {
		t.Errorf("usage = %s", w.Body)
	}

	w = usageCall(e.deps, anAdmin, ".csv?period=last_12_months")
	wantStatus(t, w, http.StatusOK, "the file")
	if h := w.Header(); h.Get("Content-Type") != csvfile.ContentType || !strings.Contains(h.Get("Content-Disposition"), "usage.csv") {
		t.Errorf("headers = %v", h)
	}
	if body := w.Body.String(); !strings.HasSuffix(body, "\n"+today.Format("2006-01")+",7,70,13\n") {
		t.Errorf("file = %s", body)
	}
	if !strings.Contains(logged.String(), "usage.exported") || !strings.Contains(logged.String(), "period=last_12_months") {
		t.Errorf("log = %s", logged.String())
	}
	if n := len(e.log.Rows(e.tid)); n != 0 {
		t.Errorf("reading usage left %d entries in Activity", n)
	}

	key := auth.Actor{Sub: auth.APIKeySub(uuid.New()), Tenant: tenantA, Role: auth.RoleAdmin}
	for _, path := range []string{"", ".csv"} {
		wantStatus(t, usageCall(e.deps, anAdmin, path+"?period=last_week"), http.StatusBadRequest, "an unknown period")
		wantStatus(t, usageCall(e.deps, key, path), http.StatusForbidden, "an API key")
		for _, role := range []auth.Role{auth.RoleViewer, auth.RoleReviewer, auth.RoleEditor, auth.RolePublisher, auth.RoleDeveloper} {
			wantStatus(t, usageCall(e.deps, auth.Actor{Sub: "s", Tenant: tenantA, Role: role, UserID: admin}, path), http.StatusForbidden, role.String())
		}
		for name, fail := range map[string]func(*Deps){
			"usage":    func(d *Deps) { d.Usage = failingUsage{} },
			"settings": func(d *Deps) { d.Settings = failingSettings{} },
			"media": func(d *Deps) {
				d.Media = media.NewService(failingMedia{}, nil, media.NewURLBuilder("https://cdn.test"))
			},
		} {
			d := e.deps
			fail(&d)
			if w := usageCall(d, anAdmin, path); w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), errStoreDown.Error()) {
				t.Errorf("%s fails: %d %s", name, w.Code, w.Body)
			}
		}
		d := e.deps
		d.Usage = nil
		wantStatus(t, usageCall(d, anAdmin, path), http.StatusNotImplemented, "without a store")
	}
}
