package app

import (
	"fmt"
	"slices"
	"testing"

	"pulse/internal/checker"
	"pulse/internal/model"
)

func TestStatusConfigSelection(t *testing.T) {
	var nodes []checker.ProxyNode
	var keys []string
	for i := range 10 {
		n := checker.ProxyNode{Name: "same", Protocol: "tcp", Address: fmt.Sprintf("example.org:%d", i)}
		nodes = append(nodes, n)
		if i < 5 {
			keys = append(keys, statusConfigKey(n))
		}
	}
	slices.Reverse(nodes)
	for i, key := range keys {
		if n, ok := resolveStatusConfig(nodes, key); !ok || n.Address != fmt.Sprintf("example.org:%d", i) {
			t.Fatal(i, n)
		}
	}
	if _, ok := resolveStatusConfig(nodes[:9], keys[0]); ok {
		t.Fatal("missing node")
	}
	if _, ok := resolveStatusConfig(append(nodes, nodes[9]), keys[0]); ok {
		t.Fatal("duplicate node")
	}
}

func TestStatusLayout(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	m := model.Monitor{Name: "Private", Type: "proxy", Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	row := model.StatusHistory{MonitorID: m.ID, SourceRevision: m.SourceRevision, Label: "Public"}
	p := model.StatusPage{Layout: model.StatusLayout{History: []model.StatusHistory{row}, Hours: []int{24}}}
	if a.validateStatusLayout(&p) == nil {
		t.Fatal("aggregate proxy history needs opt-in")
	}
	p.Layout.History[0].WholeProxy = true
	if err := a.validateStatusLayout(&p); err != nil {
		t.Fatal(err)
	}
	p.Layout.Items = []model.StatusItem{{Label: "Test", MonitorID: m.ID, SourceRevision: m.SourceRevision, ViaID: ag.ID}}
	if a.validateStatusLayout(&p) == nil {
		t.Fatal("missing destination")
	}
	p.Layout.Items[0].ViaID = 0
	if a.validateStatusLayout(&p) == nil {
		t.Fatal("proxy needs specific config")
	}
}

func TestProxyChoicesSurviveEmptyCheck(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	m := model.Monitor{Name: "proxy", Type: "proxy", Enabled: true}
	if err := a.db.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	now := nowUnix()
	for i, meta := range []string{`{"nodes":[{"name":"one","ok":true}]}`, `{"probe_infra":true}`} {
		if err := a.db.CommitCheck(&m, &model.Check{At: now - 1 + int64(i), Meta: []byte(meta)}, false, false); err != nil {
			t.Fatal(err)
		}
	}
	item := model.StatusItem{Label: "Public", MonitorID: m.ID, SourceRevision: m.SourceRevision, ConfigKey: statusConfigKey(checker.ProxyNode{Name: "one"})}
	p := &model.StatusPage{Layout: model.StatusLayout{Items: []model.StatusItem{item}}}
	if err := a.validateStatusLayout(p); err != nil {
		t.Fatal(err)
	}
	live, err := a.statusLive(p, now)
	if err != nil || len(live.Items) != 1 || live.Items[0].State != "unknown" {
		t.Fatalf("stale result shown as live: %v %v", live, err)
	}
}
