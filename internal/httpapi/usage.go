package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/csvfile"
	"github.com/30blackbirds/resotone/internal/settings"
)

// usageReport is what the project uses on this installation (US-R347). What was
// counted in the last half minute may not be in it yet.
func (h *Handlers) usageReport(w http.ResponseWriter, r *http.Request) {
	if _, report, ok := h.readUsage(w, r); ok {
		writeJSON(w, http.StatusOK, report)
	}
}

// usageCSV is the values of usageReport as a file.
func (h *Handlers) usageCSV(w http.ResponseWriter, r *http.Request) {
	tid, report, ok := h.readUsage(w, r)
	if !ok {
		return
	}
	attachment(w, csvfile.ContentType, "usage.csv")
	out, err := csvfile.NewWriter(w, activity.UsageCSVHeader...)
	if err == nil {
		err = report.WriteCSV(out)
	}
	if err != nil {
		return // whoever asked has left
	}
	h.auditEvent(r, "usage.exported", tid, "period", report.Period)
}

func (h *Handlers) readUsage(w http.ResponseWriter, r *http.Request) (tid uuid.UUID, report activity.UsageReport, ok bool) {
	tid, _, ok = h.activityReader(w, r)
	if !ok {
		return tid, report, false
	}
	if h.usage == nil || h.media == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("usage is not available"))
		return tid, report, false
	}
	ctx := r.Context()
	zone, err := settings.Zone(ctx, h.settings, tid)
	if err != nil {
		h.writeErr(w, err)
		return tid, report, false
	}
	var stored activity.Stored
	if stored.Files, stored.Bytes, err = h.media.Stored(ctx, tid); err != nil {
		h.writeErr(w, err)
		return tid, report, false
	}
	report, err = activity.ReadUsage(ctx, h.usage, tid, r.URL.Query().Get("period"), time.Now(), zone, stored)
	switch {
	case errors.Is(err, activity.ErrUsagePeriod):
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
	case err != nil:
		h.writeErr(w, err)
	}
	return tid, report, err == nil
}
