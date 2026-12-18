package app

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"pulse/internal/xray"
)

const (
	panelXrayRequestPath = "/var/lib/pulse/xray-update-request"
	panelXrayRequestTmp  = "/var/lib/pulse/xray-update-request.tmp"
	panelXrayResultPath  = "/var/lib/pulse/xray-update-result.json"
	panelXrayHelperPath  = "/etc/systemd/system/pulse-xray.path"
)

var xrayReleaseVersionRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type xrayUpdateState struct {
	Updating  bool               `json:"updating"`
	StartedAt int64              `json:"started_at,omitempty"`
	Last      *xray.UpdateResult `json:"last,omitempty"`
}

func (a *App) xrayUpdateView() map[string]any {
	_, helperErr := os.Stat(panelXrayHelperPath)
	helper := helperErr == nil
	root := runtime.GOOS == "linux" && os.Geteuid() == 0
	a.xrayUpdateMu.Lock()
	state := a.xrayUpdate
	a.xrayUpdateMu.Unlock()
	return map[string]any{
		"supported":        helper || root,
		"helper_installed": helper,
		"root_mode":        root,
		"managed_path":     xray.ManagedTargetPath(),
		"updating":         state.Updating,
		"started_at":       state.StartedAt,
		"last":             state.Last,
	}
}

func (a *App) loadXrayUpdateResult() {
	raw, err := os.ReadFile(panelXrayResultPath)
	if err != nil || len(raw) == 0 {
		return
	}
	var res xray.UpdateResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return
	}
	a.xrayUpdateMu.Lock()
	a.xrayUpdate.Last = &res
	a.xrayUpdateMu.Unlock()
}

func (a *App) handleXrayStatus(w http.ResponseWriter, r *http.Request) {
	writeData(w, map[string]any{
		"status":    a.xray.Status(),
		"binary":    a.config().XrayBinary,
		"test_url":  a.config().XrayTestURL,
		"protocols": []string{"vmess", "vless", "trojan", "shadowsocks", "wireguard", "socks"},
		"test_mode": "real HTTP request through a temporary Xray core",
		"update":    a.xrayUpdateView(),
	})
}

func (a *App) handleXrayDetect(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	status := a.xray.Detect(ctx)
	a.logFor("xray").Info("xray detection", "available", status.Available, "version", status.Version, "path", status.Path, "error", status.Error)
	a.hub.broadcast("xray.status", status)
	writeData(w, map[string]any{
		"status":   status,
		"binary":   a.xray.Binary(),
		"test_url": a.config().XrayTestURL,
		"update":   a.xrayUpdateView(),
	})
}

func (a *App) handleXrayUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	version := strings.TrimSpace(body.Version)
	if version == "" {
		version = "latest"
	}
	if version != "latest" && !xrayReleaseVersionRE.MatchString(version) {
		writeErr(w, http.StatusBadRequest, "نسخهٔ Xray معتبر نیست")
		return
	}
	_, helperErr := os.Stat(panelXrayHelperPath)
	helper := helperErr == nil
	root := runtime.GOOS == "linux" && os.Geteuid() == 0
	if !helper && !root {
		writeErr(w, http.StatusBadRequest, "به‌روزرسانی Xray از داخل پنل روی این نصب فعال نیست. یک‌بار install.sh را دوباره اجرا کنید یا دستور «sudo pulse xray update» را بزنید.")
		return
	}

	a.xrayUpdateMu.Lock()
	if a.xrayUpdate.Updating {
		a.xrayUpdateMu.Unlock()
		writeErr(w, http.StatusConflict, "به‌روزرسانی Xray از قبل در حال اجراست")
		return
	}
	now := nowUnix()
	a.xrayUpdate = xrayUpdateState{Updating: true, StartedAt: now}
	a.xrayUpdateMu.Unlock()

	if helper {
		_ = os.Remove(panelXrayResultPath)
		if err := os.WriteFile(panelXrayRequestTmp, []byte(version), 0o640); err != nil {
			a.finishXrayUpdate(xray.UpdateResult{OK: false, At: nowUnix(), Error: "نوشتن درخواست به‌روزرسانی Xray ناموفق بود: " + err.Error()})
			writeErr(w, http.StatusInternalServerError, "نوشتن درخواست به‌روزرسانی Xray ناموفق بود: "+err.Error())
			return
		}
		if err := os.Rename(panelXrayRequestTmp, panelXrayRequestPath); err != nil {
			_ = os.Remove(panelXrayRequestTmp)
			a.finishXrayUpdate(xray.UpdateResult{OK: false, At: nowUnix(), Error: "ثبت درخواست به‌روزرسانی Xray ناموفق بود: " + err.Error()})
			writeErr(w, http.StatusInternalServerError, "ثبت درخواست به‌روزرسانی Xray ناموفق بود: "+err.Error())
			return
		}
		a.auditXrayUpdateRequest(version, "helper")
		go a.watchXrayHelperUpdate(now)
	} else {
		a.auditXrayUpdateRequest(version, "root")
		go a.runDirectXrayUpdate(version)
	}
	writeData(w, map[string]any{
		"started": true,
		"version": version,
		"message": "درخواست به‌روزرسانی Xray ثبت شد؛ نتیجه به‌زودی نمایش داده می‌شود.",
		"update":  a.xrayUpdateView(),
	})
}

func (a *App) auditXrayUpdateRequest(version, mode string) {
	a.db.AddAudit("admin", "xray.update", "درخواست به‌روزرسانی Xray ("+version+")")
	a.logFor("xray").Info("xray update requested", "version", version, "mode", mode)
}

func (a *App) runDirectXrayUpdate(version string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	res, err := xray.UpdateXray(ctx, xray.UpdateOptions{
		Version:    version,
		TargetPath: xray.ManagedTargetPath(),
	})
	if err != nil {
		res = xray.UpdateResult{OK: false, At: nowUnix(), Error: err.Error(), Message: err.Error()}
	}
	a.finishXrayUpdate(res)
}

func (a *App) watchXrayHelperUpdate(started int64) {
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		raw, err := os.ReadFile(panelXrayResultPath)
		if err != nil || len(raw) == 0 {
			continue
		}
		var res xray.UpdateResult
		if err := json.Unmarshal(raw, &res); err != nil {
			continue
		}
		if res.At > 0 && res.At < started {
			continue
		}
		a.finishXrayUpdate(res)
		return
	}
	a.finishXrayUpdate(xray.UpdateResult{
		OK: false, At: nowUnix(),
		Error: "زمان انتظار برای نتیجهٔ به‌روزرسانی Xray به پایان رسید؛ گزارش سرویس pulse-xray را بررسی کنید",
	})
}

func (a *App) finishXrayUpdate(res xray.UpdateResult) {
	if res.At == 0 {
		res.At = nowUnix()
	}
	a.xrayUpdateMu.Lock()
	a.xrayUpdate.Updating = false
	a.xrayUpdate.Last = &res
	a.xrayUpdateMu.Unlock()

	if res.OK {
		managedPath := xray.ManagedTargetPath()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		status := a.xray.Detect(ctx)
		managedEngine := xray.NewEngine(managedPath)
		managedStatus := managedEngine.Detect(ctx)
		conf := a.config()
		configured := strings.TrimSpace(conf.XrayBinary)
		if managedStatus.Available && (configured == "" || configured == "xray" || !status.Available || samePath(configured, managedPath)) {
			// Switch the running engine only; keep the persisted setting intact
			// so container/reinstall fallbacks to a PATH binary remain valid.
			a.xray.SetBinary(managedPath)
			status = a.xray.Detect(ctx)
		}
		cancel()
		a.logFor("xray").Info("xray updated", "version", res.Version, "path", res.Path, "previous", res.PreviousVersion)
		a.db.AddAudit("admin", "xray.update", "Xray به نسخهٔ "+res.Version+" به‌روزرسانی شد")
		a.hub.broadcast("xray.status", status)
	} else {
		a.logFor("xray").Warn("xray update failed", "error", res.Error)
		a.db.AddAudit("admin", "xray.update.failed", res.Error)
	}
	a.hub.broadcast("xray.update", map[string]any{"update": a.xrayUpdateView()})
}

func samePath(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return filepath.Clean(aa) == filepath.Clean(bb)
}
