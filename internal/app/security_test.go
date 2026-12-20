package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pulse/internal/agentproto"
	"pulse/internal/config"
	"pulse/internal/model"
	"pulse/internal/store"
)

func TestSetupAndSessionLifecycle(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	h := a.Handler()
	request := func(path, data string, cookie *http.Cookie, want int) *http.Response {
		t.Helper()
		method := "POST"
		if data == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, "https://panel.test/api/"+path, strings.NewReader(data))
		r.Header.Set("Origin", "https://panel.test")
		r.Header.Set("Content-Type", "application/json; charset=UTF-8")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: status %d, want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Result()
	}
	const login = `{"username":"admin","password":"local-test-123"}`
	request("auth/setup", login, nil, 403)
	path := a.cfg.DBPath + ".setup-token"
	code, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"username":"admin","password":"local-test-123","setup_token":%q}`, strings.TrimSpace(string(code)))
	first := request("auth/setup", body, nil, 200).Cookies()[0]
	if !first.Secure || !first.HttpOnly || first.SameSite != http.SameSiteLaxMode {
		t.Fatal("missing cookie protections")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("setup file should be removed")
	}
	request("auth/setup", body, nil, 409)
	second := request("auth/login", login, nil, 200).Cookies()[0]
	if first.Value == second.Value {
		t.Fatal("sessions must be independent")
	}
	stream := httptest.NewServer(h)
	defer stream.Close()
	streamReq, err := http.NewRequestWithContext(t.Context(), "GET", stream.URL+"/api/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	streamReq.AddCookie(first)
	resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(streamReq)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("stream status: %d", resp.StatusCode)
	}
	request("auth/logout", "{}", first, 200)
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatalf("revoked session stream did not close: %v", err)
	}
	request("settings", "", first, 401)
	request("settings", "", second, 200)
	request("settings", "", nil, 401)
	u, err := a.db.GetUser("admin")
	if err != nil || u == nil {
		t.Fatal("missing user")
	}
	if err := a.db.CreateSession([]byte("expired"), u.Username, u.PasswordHash, nowUnix()-1); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.db.SessionUser([]byte("expired")); ok {
		t.Fatal("expired session accepted")
	}
	next := request("auth/password", `{"current_password":"local-test-123","new_password":"next-local-test-456"}`, second, 200).Cookies()[0]
	request("settings", "", second, 401)
	request("settings", "", next, 200)
	if err := a.db.CreateSession([]byte("stale"), u.Username, u.PasswordHash, time.Now().Add(time.Hour).Unix()); err == nil {
		t.Fatal("stale login was accepted after a password change")
	}
	request("system/purge", `{}`, nil, 401)
	request("agents/bulk-command", `{}`, nil, 401)
	request("xray/update", `{}`, nil, 401)
}

func TestSetupSingleAccount(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			err := a.db.CreateUser(fmt.Sprintf("user%d", i), "test-hash")
			if err != nil && !errors.Is(err, store.ErrAlreadySetup) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n, err := a.db.CountUsers(); err != nil || n != 1 {
		t.Fatalf("users=%d, err=%v", n, err)
	}
}

func TestProxyTrustAndRequestValidation(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	a.proxies, _ = parseProxies("192.0.2.10, 10.0.0.0/24")
	r := httptest.NewRequest("POST", "http://panel.test/api/auth/login", strings.NewReader("{}"))
	r.RemoteAddr = "192.0.2.8:1000"
	r.Header.Set("X-Forwarded-For", "198.51.100.9, 203.0.113.7, 10.0.0.5")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-Host", "other.test")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://other.test")
	if clientIP(r) != "192.0.2.8" || requestIsHTTPS(r) || sameHost("other.test", r) {
		t.Fatal("forwarded headers accepted from an untrusted peer")
	}
	check := func(want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		a.forwardedHeaders(a.csrfGuard(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if clientIP(req) != "203.0.113.7" || !requestIsHTTPS(req) {
				t.Error("incorrect proxy chain handling")
			}
			w.WriteHeader(204)
		}))).ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("status %d, want %d", rec.Code, want)
		}
	}
	check(403)
	r.RemoteAddr = "192.0.2.10:1000"
	check(204)
	r.Header.Set("Origin", "http://other.test")
	check(403)
	r.Header.Set("Origin", "https://other.test")
	r.ContentLength = -1
	r.Header.Set("Content-Type", "application/json-extra")
	check(415)
	for _, body := range []string{"{} {}", "{}" + strings.Repeat(" ", 2<<20)} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		if decodeJSON(req, &struct{}{}) == nil {
			t.Fatal("trailing or oversized input accepted")
		}
	}
	for i := range 9 {
		if a.auth.allow("192.0.2.8") != (i < 8) {
			t.Fatalf("unexpected login limit at %d", i)
		}
	}
}

func TestNotificationAndExportPrivacy(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	m := &model.Monitor{Name: "example", Type: "http", Target: "https://demo:PRIVATE@example.test/PRIVATE?key=PRIVATE",
		Config: json.RawMessage(`{"headers":{"Authorization":"PRIVATE"},"basic_pass":"PRIVATE","api_pass":"PRIVATE","slow_ms":200}`)}
	if err := a.db.CreateMonitor(m); err != nil {
		t.Fatal(err)
	}
	next := *a.config()
	next.WebhookURL = "https://example.test/PRIVATE"
	a.setConfig(&next)
	rec := httptest.NewRecorder()
	a.handleBackup(rec, httptest.NewRequest("GET", "/api/backup", nil))
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "PRIVATE") || !strings.Contains(rec.Body.String(), "slow_ms") {
		t.Fatal("export did not protect private fields or lost public options")
	}
	ev := publicEvent(notifyEvent{Monitor: m})
	if ev.Monitor.Target != "https://example.test" || ev.Monitor.Config != nil || !strings.Contains(m.Target, "PRIVATE") {
		t.Fatal("notification leaked private data or modified the monitor")
	}
	conf := &config.Settings{NotifyLanguage: "en", TelegramTitleTemplate: "Alert {agent}", TelegramBodyTemplate: "{status}: {reason}"}
	alert := renderNotifyMessage(conf, notifyEvent{Agent: &model.Agent{Name: "A&B \u06f3"}, Trigger: "cpu_high", Value: 96}, "telegram", notifyMessage{})
	if !strings.Contains(alert.HTML, "Alert A&amp;B 3") || !strings.Contains(alert.HTML, "Online") || !strings.Contains(alert.HTML, "96.0%") {
		t.Fatalf("incorrect Telegram message: %s", alert.HTML)
	}
}

func TestUnmatchedCommandResultIgnored(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	s := a.newAgentSession(t.Context(), ag, "gRPC", "", nil, nil)
	s.resolveCommand(agentproto.CommandResult{RequestID: "old", Command: agentproto.CommandXrayUpdate, OK: true, XrayAvailable: true})
	if _, available, _ := s.capabilities(); available {
		t.Fatal("stale result changed agent capabilities")
	}
}

func TestAgentRotationDuringHandshake(t *testing.T) {
	a, ag, token := newLinkTestApp(t)
	open := func() *agentSession {
		return a.newAgentSession(t.Context(), ag, "gRPC", "", nil, nil)
	}
	current, waiting := open(), open()
	if err := a.registerAgentLink(current, token); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/", nil)
	req.SetPathValue("id", fmt.Sprint(ag.ID))
	rec := httptest.NewRecorder()
	a.handleRotateAgent(rec, req)
	if rec.Code != http.StatusOK || current.ctx.Err() == nil {
		t.Fatal("rotation did not revoke the live connection")
	}
	if a.registerAgentLink(waiting, token) == nil || a.links.live(ag.ID) {
		t.Fatal("revoked token registered a delayed connection")
	}
	waiting.shutdown(nil)
}

func TestAgentTelemetry(t *testing.T) {
	a, ag, token := newLinkTestApp(t)
	if !validReport(*testReport()) {
		t.Fatal("valid agent metrics were rejected")
	}
	for _, body := range []string{`{"cpu_pct":101}`, `{"ram_pct":-1}`, `{"services":[null]}`, `{"wireguard":[{"peers":{}}]}`, `{"disk_total":18446744073709551615}`} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("X-Agent-Token", token)
		rec := httptest.NewRecorder()
		a.handleAgentReport(rec, req)
		if rec.Code != 400 {
			t.Fatalf("invalid report: status %d", rec.Code)
		}
	}
	if err := a.db.TouchAgent(ag.ID, nowUnix()); err != nil {
		t.Fatal(err)
	}
	if a.db.ClaimAgentOffline(ag.ID, ag.LastSeen) {
		t.Fatal("stale offline claim accepted after a fresh report")
	}
}

func TestSettingsConcurrentPartialUpdates(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	var wg sync.WaitGroup
	for _, body := range []string{`{"site_title":"Updated"}`, `{"check_retention_days":45}`} {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			a.handleUpdateSettings(rec, httptest.NewRequest("PUT", "/", strings.NewReader(body)))
			if rec.Code != 200 {
				t.Errorf("update: %s", rec.Body.String())
			}
		})
	}
	wg.Wait()
	got, err := config.Load(a.db, a.db)
	if err != nil || got.SiteTitle != "Updated" || got.CheckRetentionDays != 45 {
		t.Fatalf("partial settings update lost: %v", err)
	}
}

func TestNotificationCooldownWhileSending(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	var count atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.WriteHeader(503)
	}))
	defer hook.Close()
	next := *a.config()
	next.WebhookURL = hook.URL
	a.setConfig(&next)
	// Stay below the built-in 90% rule to isolate this delivery.
	rule := model.Rule{Name: "resource", Enabled: true, Trigger: "cpu_high", Threshold: 75, Channels: []string{"webhook"}, CooldownSec: 3600}
	if err := a.db.CreateRule(&rule); err != nil {
		t.Fatal(err)
	}
	ev := notifyEvent{Agent: ag, Trigger: "cpu_high", Value: 80}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { a.dispatchEvent(t.Context(), ev) })
	}
	wg.Wait()
	after := time.Until(a.notifyUntil[ruleEntityKey(rule, ev)])
	if count.Load() != 1 || after <= 0 || after > 30*time.Second {
		t.Fatalf("unexpected failed delivery attempts=%d, retry in %v", count.Load(), after)
	}
}
