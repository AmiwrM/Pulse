package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"pulse/internal/model"
)

func TestAgentListOrderIsStable(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "pulse.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	names := []string{"zeta", "alpha", "middle"}
	ids := make([]int64, 0, len(names))
	for _, name := range names {
		ag, _, err := db.CreateAgent(name)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ag.ID)
	}
	// Simulate status/telemetry updates that used to reshuffle a name-sorted list.
	if err := db.TouchAgent(ids[2], nowUnix()); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordAgentReport(ids[1], model.AgentReport{Hostname: "alpha", Version: "1.10.0"}); err != nil {
		t.Fatal(err)
	}
	agents, err := db.ListAgents()
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != len(names) {
		t.Fatalf("expected %d agents, got %d", len(names), len(agents))
	}
	for i, ag := range agents {
		if ag.ID != ids[i] {
			t.Fatalf("agent order changed at %d: got id=%d name=%s, want id=%d name=%s", i, ag.ID, ag.Name, ids[i], names[i])
		}
	}
}

func TestStorageCountsAndPurgeData(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "pulse.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()
	old := now.AddDate(0, 0, -45).Unix()
	oldDay := now.AddDate(0, 0, -45).UTC().Format("2006-01-02")
	newDay := now.UTC().Format("2006-01-02")
	recent := now.AddDate(0, 0, -2).Unix()

	ag, _, err := db.CreateAgent("server-1")
	if err != nil {
		t.Fatal(err)
	}
	m := &model.Monitor{
		Name: "main", Type: "http", Target: "https://example.com", Enabled: true,
		Interval: 60, Timeout: 5000, FailThreshold: 2, RecoverThreshold: 1,
		Config: []byte(`{}`),
	}
	if err := db.CreateMonitor(m); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO checks(monitor_id,at,ok,status) VALUES(?,?,?,?),(?,?,?,?)`, m.ID, old, 0, "down", m.ID, recent, 1, "up"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO monitor_daily(monitor_id,day,total,ok) VALUES(?,?,?,?),(?,?,?,?)`, m.ID, oldDay, 1, 0, m.ID, newDay, 1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO incidents(monitor_id,started_at,ended_at,cause) VALUES(?,?,?,?),(?,?,?,?),(?,?,?,?)`,
		m.ID, old, old+60, "old closed", m.ID, old, 0, "still active", m.ID, old, recent+60, "recently resolved"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO agent_metrics(agent_id,at,cpu,ram,disk) VALUES(?,?,?,?,?),(?,?,?,?,?)`,
		ag.ID, old, 1, 2, 3, ag.ID, recent, 4, 5, 6); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO notification_log(at,channel,title,body,ok) VALUES(?,?,?,?,?),(?,?,?,?,?)`,
		old, "telegram", "old", "body", 1, recent, "telegram", "new", "body", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO audit_log(at,actor,action,detail) VALUES(?,?,?,?),(?,?,?,?)`,
		old, "admin", "old", "", recent, "admin", "new", ""); err != nil {
		t.Fatal(err)
	}
	if err := db.AddLog(model.LogEntry{At: old, Level: "info", Category: "panel", Message: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := db.AddLog(model.LogEntry{At: recent, Level: "info", Category: "panel", Message: "new"}); err != nil {
		t.Fatal(err)
	}

	counts, err := db.StorageCounts()
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range PurgeCategories {
		if counts[category] <= 0 {
			t.Fatalf("expected non-zero count for %s, got %d", category, counts[category])
		}
	}

	if _, err := db.PurgeData(PurgeRequest{Period: "bad", Categories: []string{"app_logs"}}); !errors.Is(err, ErrInvalidPurge) {
		t.Fatalf("bad period should be rejected, got %v", err)
	}
	if _, err := db.PurgeData(PurgeRequest{Period: "30d", Categories: []string{"users"}}); !errors.Is(err, ErrInvalidPurge) {
		t.Fatalf("core table must not be purgeable, got %v", err)
	}

	res, err := db.PurgeData(PurgeRequest{Period: "30d", Categories: []string{"app_logs", "notification_log", "audit_log", "checks", "agent_metrics", "monitor_daily", "incidents"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range PurgeCategories {
		if res.Deleted[category] != 1 {
			t.Fatalf("expected exactly one old %s row deleted, got %d (%+v)", category, res.Deleted[category], res)
		}
	}
	if res.Total != int64(len(PurgeCategories)) {
		t.Fatalf("unexpected total deleted: %+v", res)
	}
	// Configuration and active incident must survive.
	if got, _ := db.GetMonitor(m.ID); got == nil {
		t.Fatal("monitor was deleted by purge")
	}
	if got, _ := db.GetAgent(ag.ID); got == nil {
		t.Fatal("agent was deleted by purge")
	}
	var active int
	if err := db.DB().QueryRow(`SELECT COUNT(*) FROM incidents WHERE ended_at=0`).Scan(&active); err != nil || active != 1 {
		t.Fatalf("active incident should be preserved, count=%d err=%v", active, err)
	}
	counts, _ = db.StorageCounts()
	if counts["checks"] != 1 || counts["agent_metrics"] != 1 || counts["monitor_daily"] != 1 || counts["incidents"] != 1 {
		t.Fatalf("recent rows were not preserved: %+v", counts)
	}

	// "all" removes every closed row but still keeps active incidents.
	all, err := db.PurgeData(PurgeRequest{Period: "all", Categories: []string{"incidents", "checks"}})
	if err != nil {
		t.Fatal(err)
	}
	if all.Deleted["incidents"] != 1 || all.Deleted["checks"] != 1 {
		t.Fatalf("unexpected all purge result: %+v", all)
	}
	if err := db.DB().QueryRow(`SELECT COUNT(*) FROM incidents WHERE ended_at=0`).Scan(&active); err != nil || active != 1 {
		t.Fatalf("active incident must survive purge all, count=%d err=%v", active, err)
	}
}
