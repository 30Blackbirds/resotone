package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/settings"
)

// The files this server serves itself are traffic of their project, and no
// requests: as much as was sent, and nothing for what was not (US-R347).
func TestServedFilesAreTraffic(t *testing.T) {
	project := uuid.New()
	conf := settings.NewMemoryStore()
	u := newUsage(nil, nil, conf, media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("")), nil)
	mux := http.NewServeMux()
	mux.Handle("GET "+media.AssetPath+"{key...}", u.files(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("as") {
		case "part":
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(make([]byte, 5))
		case "same":
			w.WriteHeader(http.StatusNotModified)
		case "none":
			http.Error(w, "no such file", http.StatusNotFound)
		default:
			_, _ = w.Write(make([]byte, 100))
		}
	})))
	stop := u.run(context.Background())
	for _, path := range []string{"", "?as=part", "?as=same", "?as=none"} {
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, media.AssetPath+project.String()+"/x.png"+path, nil))
	}
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodHead, media.AssetPath+project.String()+"/x.png", nil))
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, media.AssetPath+"t/x.png", nil))
	u.delivered(project, 7)
	stop()
	today := activity.DayOf(time.Now(), time.UTC)
	days, _, err := u.store.Days(context.Background(), project, today.AddDate(0, 0, -1), today)
	if err != nil || len(days) != 1 || days[0].Tally != (activity.Tally{Requests: 1, Sent: 112}) {
		t.Errorf("used = %+v, %v", days, err)
	}
}
