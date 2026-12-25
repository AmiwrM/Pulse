package app

import (
	"math"
	"testing"

	"pulse/internal/model"
	"pulse/internal/store"
)

func TestStatusTraffic(t *testing.T) {
	samples := make([]float64, 30)
	for i := range samples {
		samples[i] = 3e6
	}
	samples[29] = 1e9
	for _, tt := range []struct {
		rate  float64
		n     int
		fresh bool
		want  string
	}{
		{1e6, 30, false, "unknown"}, {0, 30, true, "idle"}, {1e6, 29, true, "busy"},
		{999999, 30, true, "light"}, {1e6, 30, true, "normal"}, {3e6, 30, true, "busy"},
	} {
		if got := trafficLevel(tt.rate, trafficReference(samples[:tt.n]), tt.fresh); got != tt.want {
			t.Errorf("%v got %s", tt, got)
		}
	}
}

func TestStatusTrafficReference(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	now := nowUnix()
	if err := a.db.RecordAgentReport(ag.ID, model.AgentReport{NetRx: 1e6}); err != nil {
		t.Fatal(err)
	}
	p := &model.StatusPage{ID: 1, Revision: 1, Layout: model.StatusLayout{Items: []model.StatusItem{{DestinationID: ag.ID}}, Nodes: map[int64]string{ag.ID: "One"}}}
	level := func(at int64, want string) {
		t.Helper()
		snap, err := a.statusSnapshot(p, 0, at)
		if err != nil || snap.Items[0].Destination.Traffic != want {
			t.Fatal("traffic reference", snap.Items[0].Destination, err)
		}
	}
	level(now, "busy")
	for i := 1; i <= 30; i++ {
		if _, err := a.db.DB().Exec(`INSERT INTO agent_metrics(agent_id,at,net_tx_bps) VALUES (?,?,?)`, ag.ID, now-int64(i*10), 6e6); err != nil {
			t.Fatal(err)
		}
	}
	p.ID = 2
	level(now+5, "busy")
	level(now+60, "light")
}

func TestStatusHistory(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	m := model.Monitor{Name: "Site", Type: "http", Interval: 60, Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	page := &model.StatusPage{Layout: model.StatusLayout{Hours: []int{1}, History: []model.StatusHistory{{MonitorID: m.ID, SourceRevision: m.SourceRevision}, {AgentID: ag.ID}}}}
	now := nowUnix()
	history := func() []statusHistoryRow {
		t.Helper()
		out, err := a.statusHistory(page, 1, now)
		if err != nil || len(out) != 2 {
			t.Fatal(out, err)
		}
		return out
	}
	for _, row := range history() {
		if row.Percent != nil || row.Coverage != 0 {
			t.Fatal("missing data", row)
		}
	}
	for i, c := range []model.Check{{OK: true}, {Meta: []byte(`{"probe_infra":true}`)}, {}} {
		c.At = now - 300 + int64(i*100)
		if err := a.db.CommitCheck(&m, &c, false, false); err != nil {
			t.Fatal(err)
		}
	}
	after := int64(a.config().AgentOfflineAfterSec)
	if _, err := a.db.DB().Exec(`INSERT INTO agent_metrics(agent_id,at) VALUES (?,?)`, ag.ID, now-4*after); err != nil {
		t.Fatal(err)
	}
	if err := a.db.RecordStatusActivity(now-4*after, now-2*after); err != nil {
		t.Fatal(err)
	}
	rows := history()
	if rows[0].BarCoverage[44] != 80 || rows[0].BarCoverage[0] != 0 {
		t.Fatal("missing partial check coverage", rows[0])
	}
	for _, row := range rows {
		if row.Percent == nil || *row.Percent != 50 || row.Coverage <= 0 || row.Coverage >= 100 {
			t.Fatal("expected 50% and partial coverage", row)
		}
	}
	if _, err := a.db.PurgeData(store.PurgeRequest{Period: "all", Categories: []string{"agent_metrics", "checks"}}); err != nil {
		t.Fatal(err)
	}
	for _, row := range history() {
		if row.Percent != nil {
			t.Fatal("purged data visible")
		}
	}
	if _, err := a.db.DB().Exec(`INSERT INTO agent_metrics(agent_id,at) VALUES (?,?)`, ag.ID, now-7200); err != nil {
		t.Fatal(err)
	}
	if err := a.db.RecordStatusActivity(now-3600, now); err != nil {
		t.Fatal(err)
	}
	offline := history()[1]
	if offline.Percent == nil || *offline.Percent != 0 || offline.Coverage != 100 {
		t.Fatal("offline throughout window with earlier retained report", offline)
	}
}

func TestStatusHistoryPercentUsesSelectedRange(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	m := model.Monitor{Type: "http", Interval: 60, Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	now := nowUnix()
	for _, c := range []model.Check{
		{At: now - 120, OK: true},
		{At: now - 60, OK: true},
		{At: now - 2*86400, OK: false},
	} {
		if err := a.db.CommitCheck(&m, &c, false, false); err != nil {
			t.Fatal(err)
		}
	}
	p := &model.StatusPage{Layout: model.StatusLayout{
		Hours:   []int{24, 168},
		History: []model.StatusHistory{{MonitorID: m.ID, SourceRevision: m.SourceRevision}},
	}}
	for hours, want := range map[int]float64{24: 100, 168: 200.0 / 3} {
		rows, err := a.statusHistory(p, hours, now)
		if err != nil || len(rows) != 1 || rows[0].Percent == nil || math.Abs(*rows[0].Percent-want) > 1e-9 {
			t.Fatalf("%dh: got %v (%v), want %.2f", hours, rows, err, want)
		}
	}
}

func TestStatusSnapshotPercentPerPeriod(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	m := model.Monitor{Type: "http", Interval: 60, Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	now := nowUnix()
	for _, c := range []model.Check{{At: now - 120, OK: true}, {At: now - 60, OK: true}, {At: now - 2*86400, OK: false}} {
		if err := a.db.CommitCheck(&m, &c, false, false); err != nil {
			t.Fatal(err)
		}
	}
	p := &model.StatusPage{ID: 77, Revision: 1, Layout: model.StatusLayout{
		Hours:   []int{24, 168},
		History: []model.StatusHistory{{MonitorID: m.ID, SourceRevision: m.SourceRevision}},
	}}
	for hours, want := range map[int]float64{24: 100, 168: 200.0 / 3} {
		snap, err := a.statusSnapshot(p, hours, now)
		if err != nil || len(snap.History) != 1 || snap.History[0].Percent == nil || math.Abs(*snap.History[0].Percent-want) > 1e-9 {
			t.Fatalf("%dh: got %+v (%v), want %.2f", hours, snap.History, err, want)
		}
	}
}

func TestStatusHistoryUsesNewerCheckImmediately(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	m := model.Monitor{Type: "http", Interval: 60, Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	start := nowUnix() - 3600
	for _, c := range []model.Check{{At: start + 60, OK: true}, {At: start + 70, OK: false}} {
		if err := a.db.CommitCheck(&m, &c, false, false); err != nil {
			t.Fatal(err)
		}
	}
	p := &model.StatusPage{Layout: model.StatusLayout{Hours: []int{1}, History: []model.StatusHistory{{MonitorID: m.ID, SourceRevision: m.SourceRevision}}}}
	rows, err := a.statusHistory(p, 1, start+3600)
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Bars[0] != "mixed" || rows[0].BarCoverage[0] != 20 {
		t.Fatalf("first interval: %s, %d%%, want mixed, 20%%", rows[0].Bars[0], rows[0].BarCoverage[0])
	}
	if rows[0].Percent == nil || math.Abs(*rows[0].Percent-100.0/7) > 1e-9 {
		t.Fatal("expected 10 seconds up out of 70 observed seconds")
	}
	if err := a.db.CommitCheck(&m, &model.Check{At: start - 30, OK: true}, false, false); err != nil {
		t.Fatal(err)
	}
	rows, err = a.statusHistory(p, 1, start+3600)
	if err != nil || rows[0].Percent == nil || *rows[0].Percent != 40 {
		t.Fatal("expected only 30 additional seconds inside the selected period", err)
	}
}

func TestStatusRegularCoverage(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	m := model.Monitor{Type: "http", Interval: 60, Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	p := &model.StatusPage{Layout: model.StatusLayout{Hours: []int{1}, History: []model.StatusHistory{{MonitorID: m.ID, SourceRevision: m.SourceRevision}}}}
	now := nowUnix()
	for i := range 60 {
		if err := a.db.CommitCheck(&m, &model.Check{At: now - 3600 + int64(i)*60, OK: true}, false, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []float64{100, 90} {
		rows, err := a.statusHistory(p, 1, now)
		if err != nil || len(rows) != 1 {
			t.Fatal(err)
		}
		if rows[0].Coverage != want {
			t.Errorf("got coverage %v want %v", rows[0].Coverage, want)
		}
		if _, err := a.db.DB().Exec("DELETE FROM checks WHERE at<?", now-3240); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStatusReconnect(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	if err := a.db.RecordAgentReport(ag.ID, model.AgentReport{NetRx: 2e6}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.DB().Exec(`UPDATE agent_metrics SET at=at-600`); err != nil {
		t.Fatal(err)
	}
	if err := a.db.TouchAgent(ag.ID, nowUnix()); err != nil {
		t.Fatal(err)
	}
	p := &model.StatusPage{Layout: model.StatusLayout{Items: []model.StatusItem{{DestinationID: ag.ID}}}}
	snap, err := a.statusSnapshot(p, 0, nowUnix())
	if err != nil || snap.Items[0].Destination.Traffic != "unknown" {
		t.Fatal("reconnect reused stale traffic", err)
	}
}
