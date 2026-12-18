package app

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"pulse/internal/store"
)

func (a *App) handleSystemStorage(w http.ResponseWriter, r *http.Request) {
	counts, err := a.db.StorageCounts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "دریافت آمار فضای ذخیره‌سازی ناموفق بود")
		return
	}
	_, _, _, dbBytes, _ := a.db.Stats()
	writeData(w, map[string]any{
		"categories": counts,
		"db_bytes":   dbBytes,
		"periods":    []string{"1d", "7d", "30d", "90d", "180d", "365d", "all"},
	})
}

func (a *App) handleSystemPurge(w http.ResponseWriter, r *http.Request) {
	var req store.PurgeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := a.db.PurgeData(req)
	if err != nil {
		if errors.Is(err, store.ErrInvalidPurge) {
			writeErr(w, http.StatusBadRequest, "بازه یا دسته‌بندی انتخاب‌شده برای پاک‌سازی معتبر نیست")
			return
		}
		writeErr(w, http.StatusInternalServerError, "پاک‌سازی داده‌ها ناموفق بود")
		a.logFor("panel").Error("data purge failed", "error", err)
		return
	}
	parts := make([]string, 0, len(res.Deleted))
	for category, n := range res.Deleted {
		parts = append(parts, fmt.Sprintf("%s=%d", category, n))
	}
	sort.Strings(parts)
	detail := fmt.Sprintf("period=%s deleted=%d (%s)", res.Period, res.Total, strings.Join(parts, ", "))
	a.db.AddAudit("admin", "system.purge", detail)
	a.logFor("panel").Info("data purged", "period", res.Period, "total", res.Total, "deleted", detail)
	writeData(w, res)
}
