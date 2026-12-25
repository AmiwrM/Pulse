package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pulse/internal/config"
	"pulse/internal/model"
)

func TestStatusHTML(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	h := a.Handler()
	p := model.StatusPage{Title: "private", Slug: "draft", Language: "fa"}
	if err := a.db.SaveStatusPage(&p); err != nil {
		t.Fatal(err)
	}
	check := func(path string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		body := w.Body.String()
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(body, "app.js") || strings.Contains(body, "private") || want == 200 && !strings.Contains(body, "status.js") {
			t.Fatal(path, w.Code, w.Header())
		}
	}
	check("/status/draft", 404)
	check("/status/missing", 404)
	p.Published = true
	if err := a.db.SaveStatusPage(&p); err != nil {
		t.Fatal(err)
	}
	check("/status/draft", 200)
	if err := a.db.DeleteStatusPage(p.ID, p.Revision); err != nil {
		t.Fatal(err)
	}
	check("/status/draft", 404)
}

func TestStatusPrivacy(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	h := a.Handler()
	var cookie *http.Cookie
	request := func(method, path string, data any, want int) string {
		t.Helper()
		raw, _ := json.Marshal(data)
		r := httptest.NewRequest(method, "https://panel.test/api/"+path, strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil && !strings.HasPrefix(path, "public/") {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if path == "auth/setup" {
			cookie = w.Result().Cookies()[0]
		}
		return w.Body.String()
	}
	request("GET", "status-pages/sources", nil, 401)
	request("GET", "status-pages/1/preview", nil, 401)
	request("POST", "auth/setup", map[string]string{"setup_token": a.setupToken, "username": "admin", "password": "local-test-123"}, 200)
	m := model.Monitor{Name: "private", Target: "secret", Type: "proxy", Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	const meta = `{"nodes":[{"name":"hidden","address":"private:443","sni":"one.private","ok":true,"latency_ms":34},{"name":"hidden","address":"private:443","sni":"two.private","error":"secret","ok":false}]}`
	if err := a.db.CommitCheck(&m, &model.Check{At: nowUnix(), Meta: []byte(meta)}, false, false); err != nil {
		t.Fatal(err)
	}
	var configs statusMeta
	options := request("GET", "status-pages/sources", nil, 200)
	if !strings.Contains(options, "one.private") || !strings.Contains(options, "two.private") {
		t.Error("missing SNI in private selection")
	}
	if err := json.Unmarshal([]byte(meta), &configs); err != nil {
		t.Fatal(err)
	}
	for i, slug := range []string{"east", "west"} {
		p := model.StatusPage{Title: slug, Slug: slug, Language: "en", Layout: model.StatusLayout{
			Items:   []model.StatusItem{{Label: slug, MonitorID: m.ID, SourceRevision: m.SourceRevision, ShowLatency: i == 0, ConfigKey: statusConfigKey(configs.Nodes[i])}},
			Hours:   []int{24},
			History: []model.StatusHistory{{Label: slug, MonitorID: m.ID, SourceRevision: m.SourceRevision, WholeProxy: true, Group: "History", Tags: []string{"Monitored"}, Color: "#777777"}},
		}}
		if err := json.Unmarshal([]byte(`{"group":"Core","tags":["External"],"color":"#4055ab"}`), &p.Layout.Items[0]); err != nil {
			t.Fatal(err)
		}
		p.Layout.Items[0].Color = `red; background: url(example)`
		request("POST", "status-pages", p, 400)
		p.Layout.Items[0].Color = "#4055ab"
		request("POST", "status-pages", p, 200)
		request("POST", "status-pages", p, 409)
		path := fmt.Sprintf("status-pages/%d", i+1)
		request("GET", "public/status/"+slug, nil, 404)
		request("GET", path+"/preview", nil, 200)
		p.Revision = 1
		p.Published = true
		request("PUT", path, p, 400)
		request("PUT", path+"?confirm=1", p, 200)
	}
	for _, slug := range []string{"east", "west"} {
		raw := request("GET", "public/status/"+slug, nil, 200)
		for _, secret := range []string{"monitor_id", "source_revision", "private", "secret", "hidden", "second", "config_key", map[string]string{"east": "west", "west": "east"}[slug]} {
			if strings.Contains(raw, secret) {
				t.Fatal(raw)
			}
		}
		if !strings.Contains(raw, slug) || strings.Contains(raw, `"latency_ms":34`) != (slug == "east") {
			t.Fatal(raw)
		}
		for _, field := range []string{`"group":"Core"`, `"tags":["External"]`, `"color":"#4055ab"`, `"group":"History"`, `"tags":["Monitored"]`, `"color":"#777777"`, `"history_end":`} {
			if !strings.Contains(raw, field) {
				t.Errorf("missing %s", field)
			}
		}
	}
	request("GET", "public/status/east?hours=1", nil, 400)
	m.Target = "new"
	if err := a.db.UpdateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	if raw := request("GET", "public/status/east", nil, 200); !strings.Contains(raw, `"unknown":1`) || strings.Contains(raw, "latency_ms") {
		t.Fatal(raw)
	}
	request("PUT", "status-pages/1?unpublish=1", map[string]int{"revision": 2}, 200)
	request("GET", "public/status/east", nil, 404)
	request("DELETE", "status-pages/2?revision=2", nil, 200)
	request("GET", "public/status/west", nil, 404)
}

func TestStatusSelectedBandwidth(t *testing.T) {
	a, first, _ := newLinkTestApp(t)
	second, _, err := a.db.CreateAgent("aggregate-only")
	if err != nil {
		t.Fatal(err)
	}
	for id, report := range map[int64]model.AgentReport{
		first.ID:  {NetRx: 1200, NetTx: 100},
		second.ID: {NetRx: 300, NetTx: 200},
	} {
		if err := a.db.RecordAgentReport(id, report); err != nil {
			t.Fatal(err)
		}
	}
	p := &model.StatusPage{}
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"traffic_agent_ids":[%d,%d,%d], "show_destination_rates":true,
		"nodes":{"%d":"Public destination"}, "items":[{"destination_id":%d}]}`, first.ID, first.ID, second.ID, first.ID, first.ID)), &p.Layout); err != nil {
		t.Fatal(err)
	}
	check := func(want string) string {
		t.Helper()
		out, err := a.statusSnapshot(p, 0, nowUnix())
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(out)
		if err != nil || !strings.Contains(string(raw), want) || strings.Contains(string(raw), second.Name) {
			t.Fatalf("want %s, got %s (%v)", want, raw, err)
		}
		return string(raw)
	}
	if raw := check(`"rates":{"rx_bps":1500,"tx_bps":300}`); !strings.Contains(raw, `"destination_rates":{"rx_bps":1200,"tx_bps":100}`) {
		t.Fatal(raw)
	}
	p.Layout.ShowDestinationRates = false
	if raw := check(`"rates":{"rx_bps":1500,"tx_bps":300}`); strings.Contains(raw, `"destination_rates"`) {
		t.Fatal("destination rates require opt-in", raw)
	}
	p.Layout.ShowDestinationRates = true
	if _, err := a.db.DB().Exec("UPDATE agent_metrics SET at=at-600 WHERE agent_id=?", first.ID); err != nil {
		t.Fatal(err)
	}
	if raw := check(`"rates":{"rx_bps":300,"tx_bps":200},"partial":true`); strings.Contains(raw, `"destination_rates"`) {
		t.Fatal(raw)
	}
	if _, err := a.db.DB().Exec("UPDATE agent_metrics SET at=at-600 WHERE agent_id=?", second.ID); err != nil {
		t.Fatal(err)
	}
	check(`"bandwidth":{"rates":null,"partial":false}`)
}

func TestStatusTagLimits(t *testing.T) {
	for _, tags := range [][]string{{"a", "b", "c", "d"}, {"این‌تگ‌خیلی‌بلند‌است"}, {"<>-"}, {"one\ntwo"}} {
		if validStatusClassification("", tags, "") {
			t.Errorf("accepted %q", tags)
		}
	}
	if !validStatusClassification("", []string{"ایران", "Node-1", "پشتیبان‌۲"}, "") {
		t.Fatal("valid tags rejected")
	}
}

func TestStatusDisplayOptions(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	now := nowUnix()
	if err := a.db.RecordAgentReport(ag.ID, model.AgentReport{NetRx: 1000}); err != nil {
		t.Fatal(err)
	}
	m := model.Monitor{Type: "http", Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	if err := a.db.CommitCheck(&m, &model.Check{At: now, OK: true, LatencyMS: 25}, false, false); err != nil {
		t.Fatal(err)
	}
	var layout model.StatusLayout
	raw := fmt.Sprintf(`{"hide_latency":true,"hide_traffic_labels":["light"],"nodes":{"%d":"Public"},"items":[{"monitor_id":%d,"source_revision":%d,"destination_id":%d,"label":"Public","show_latency":true}]}`, ag.ID, m.ID, m.SourceRevision, ag.ID)
	if err := json.Unmarshal([]byte(raw), &layout); err != nil {
		t.Fatal(err)
	}
	page := &model.StatusPage{Layout: layout}
	if err := a.validateStatusLayout(page); err != nil {
		t.Fatal(err)
	}
	snapshot, err := a.statusSnapshot(page, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(snapshot.Items[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "latency_ms") || !strings.Contains(string(body), `"traffic":"light","hide_label":true`) {
		t.Fatalf("visibility not applied: %s", body)
	}
}

func TestStatusInheritedSettings(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	monitors := []model.Monitor{
		{Type: "dns", Enabled: true}, {Type: "proxy", Enabled: true},
		{Type: "dns", Config: []byte(`{"server":"9.9.9.9"}`)},
		{Type: "proxy", Config: []byte(`{"test_url":"https://example.com/"}`)},
		{Type: "http"},
	}
	for i := range monitors {
		if err := a.db.CreateMonitor(&monitors[i]); err != nil {
			t.Fatal(err)
		}
	}
	for _, body := range []string{`{"site_title":"New name"}`, `{"dns_resolver":"8.8.8.8:53","xray_test_url":"https://example.org/check"}`} {
		w := httptest.NewRecorder()
		a.handleUpdateSettings(w, httptest.NewRequest("PUT", "/api/settings", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for i, m := range monitors {
		current, err := a.db.GetMonitor(m.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := m.SourceRevision
		if i < 2 {
			want++
			if a.db.CommitCheck(&m, &model.Check{OK: true}, false, false) == nil {
				t.Errorf("accepted old %s result", m.Type)
			}
		}
		if current.SourceRevision != want {
			t.Errorf("source %d got %d want %d", i, current.SourceRevision, want)
		}
	}
}

func TestStatusDefaultDNSAfterRestart(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	w := httptest.NewRecorder()
	a.handleUpdateSettings(w, httptest.NewRequest("PUT", "/api/settings", strings.NewReader(`{"dns_resolver":""}`)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	cfg, err := config.Load(a.db, a.db)
	if err != nil || cfg.DNSResolver != a.probes.DNS() {
		t.Fatal("DNS changed across reload", err)
	}
}

func TestStatusSummary(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	now := nowUnix()
	p := &model.StatusPage{Layout: model.StatusLayout{Nodes: map[int64]string{ag.ID: "Node"}}}
	for i, state := range []string{"up", "down", "stopped", "unknown"} {
		m := model.Monitor{Name: state, Type: "http", Enabled: i != 2, Interval: 30}
		if err := a.db.CreateMonitor(&m); err != nil {
			t.Fatal(err)
		}
		if i != 3 {
			if err := a.db.CommitCheck(&m, &model.Check{At: now, OK: i == 0}, false, false); err != nil {
				t.Fatal(err)
			}
		}
		p.Layout.Items = append(p.Layout.Items, model.StatusItem{Label: state, MonitorID: m.ID, SourceRevision: m.SourceRevision, DestinationID: ag.ID})
	}
	snap, err := a.statusSnapshot(p, 0, now)
	if err != nil || snap.Summary.Up != 1 || snap.Summary.Down != 1 || snap.Summary.Stopped != 1 || snap.Summary.Unknown != 1 || snap.Summary.UnavailableNodes != 1 {
		t.Fatal(snap, err)
	}
	for _, enabled := range []bool{false, true} {
		if err := a.db.SetMonitorEnabled(p.Layout.Items[0].MonitorID, enabled); err != nil {
			t.Fatal(err)
		}
	}
	snap, err = a.statusSnapshot(p, 0, now)
	if err != nil || snap.Items[0].State != "unknown" {
		t.Fatal("resumed monitor reused pre-pause result", snap, err)
	}
}

func TestStatusLiveCacheSharedAcrossPeriods(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	if err := a.db.RecordAgentReport(ag.ID, model.AgentReport{NetRx: 1200}); err != nil {
		t.Fatal(err)
	}
	p := &model.StatusPage{ID: 9, Revision: 1, Layout: model.StatusLayout{TrafficAgentIDs: []int64{ag.ID}, Hours: []int{24, 168}}}
	now := nowUnix()
	first, err := a.statusSnapshot(p, 24, now)
	if err != nil || first.Bandwidth == nil || first.Bandwidth.Rates == nil {
		t.Fatal(first, err)
	}
	if err := a.db.RecordAgentReport(ag.ID, model.AgentReport{NetRx: 9999}); err != nil {
		t.Fatal(err)
	}
	second, err := a.statusSnapshot(p, 168, now+1)
	if err != nil || second.Bandwidth == nil || second.Bandwidth.Rates == nil {
		t.Fatal(second, err)
	}
	if *second.Bandwidth.Rates != *first.Bandwidth.Rates {
		t.Fatalf("period change recomputed live bandwidth: %+v != %+v", second.Bandwidth.Rates, first.Bandwidth.Rates)
	}
}

func TestStatusRecordedIncidentAndZoomSetting(t *testing.T) {
	a, dest, _ := newLinkTestApp(t)
	now := nowUnix()
	m := model.Monitor{Name: "Down", Type: "http", Enabled: true, Interval: 60}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	m.Status, m.DownSince, m.ConsecutiveFails = "down", now-30, 2
	if err := a.db.CommitCheck(&m, &model.Check{At: now, OK: false, Status: "down", Error: "timeout"}, true, false); err != nil {
		t.Fatal(err)
	}
	noIncident := model.Monitor{Name: "No incident", Type: "http", Enabled: true, Interval: 60}
	if err := a.db.CreateMonitor(&noIncident); err != nil {
		t.Fatal(err)
	}
	if err := a.db.CommitCheck(&noIncident, &model.Check{At: now, OK: false}, false, false); err != nil {
		t.Fatal(err)
	}
	p := &model.StatusPage{Layout: model.StatusLayout{
		DisableZoom: true,
		Nodes:       map[int64]string{dest.ID: "Destination"},
		Items: []model.StatusItem{
			{Label: "Down", MonitorID: m.ID, SourceRevision: m.SourceRevision, DestinationID: dest.ID},
			{Label: "No incident", MonitorID: noIncident.ID, SourceRevision: noIncident.SourceRevision, DestinationID: dest.ID},
		},
	}}
	snap, err := a.statusSnapshot(p, 0, now)
	if err != nil || len(snap.Items) != 2 || snap.Items[0].State != "down" || !snap.Items[0].Incident || !snap.DisableZoom {
		t.Fatalf("down incident or zoom option missing: %+v %v", snap, err)
	}
	if snap.Items[1].State != "down" || snap.Items[1].Incident {
		t.Fatalf("down monitor without a recorded incident was marked: %+v", snap.Items[1])
	}
}

func TestStatusSharedPathsAndTrafficSplit(t *testing.T) {
	a, dest, _ := newLinkTestApp(t)
	via, _, err := a.db.CreateAgent("via")
	if err != nil {
		t.Fatal(err)
	}
	for id, rate := range map[int64]float64{via.ID: 500e3, dest.ID: 2e6} {
		if err := a.db.RecordAgentReport(id, model.AgentReport{NetRx: rate}); err != nil {
			t.Fatal(err)
		}
	}
	m := model.Monitor{Name: "Site", Type: "http", Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	str := func(s string) *string { return &s }
	layout := model.StatusLayout{
		Nodes: map[int64]string{via.ID: "Route", dest.ID: "Dest"},
		Items: []model.StatusItem{
			{Label: "Direct", MonitorID: m.ID, SourceRevision: m.SourceRevision, DestinationID: dest.ID, Color: "#111111", DestinationColor: str("#222222")},
			{Label: "Tunnel", MonitorID: m.ID, SourceRevision: m.SourceRevision, ViaID: via.ID, DestinationID: dest.ID, Color: "#333333", ViaColor: str("#444444"), DestinationColor: str("#666666")},
		},
	}
	page := &model.StatusPage{Layout: layout}
	if err := a.validateStatusLayout(page); err != nil {
		t.Fatal(err)
	}
	snap, err := a.statusSnapshot(page, 0, nowUnix())
	if err != nil || len(snap.Items) != 2 {
		t.Fatal(snap, err)
	}
	direct, tunnel := snap.Items[0], snap.Items[1]
	if direct.Key != tunnel.Key || direct.Destination != tunnel.Destination || direct.Destination.Key != tunnel.Destination.Key {
		t.Fatal("shared source or destination was not deduplicated", direct, tunnel)
	}
	if direct.Destination.Color != "#222222" || tunnel.Via == nil || tunnel.Via.Color != "#444444" || tunnel.Via.Key == "" {
		t.Fatal("section colors or node keys missing", direct, tunnel)
	}
	if direct.DirectTraffic != "busy" || tunnel.TunnelTraffic != "normal" {
		t.Fatalf("traffic split wrong: direct=%q tunnel=%q", direct.DirectTraffic, tunnel.TunnelTraffic)
	}
	empty := ""
	clearPage := &model.StatusPage{Layout: model.StatusLayout{
		Nodes: map[int64]string{dest.ID: "Dest"},
		Items: []model.StatusItem{{Label: "Clear", MonitorID: m.ID, SourceRevision: m.SourceRevision, DestinationID: dest.ID, Color: "#111111", DestinationColor: &empty}},
	}}
	cleared, err := a.statusSnapshot(clearPage, 0, nowUnix())
	if err != nil || cleared.Items[0].Destination.Color != "" {
		t.Fatal("explicit empty destination color fell back", cleared, err)
	}
	page.Layout.Items[0].ViaColor = str("bad")
	if a.validateStatusLayout(page) == nil {
		t.Fatal("accepted invalid via color")
	}
}
