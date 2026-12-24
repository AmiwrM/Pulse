package store

import (
	"path/filepath"
	"testing"

	"pulse/internal/model"
)

func TestStatusSourceRevision(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "pulse.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m := model.Monitor{Name: "A", Type: "http", Target: "a", Enabled: true}
	if err := s.CreateMonitor(&m); err != nil {
		t.Fatal(err)
	}
	original := m
	m.Name = "renamed"
	if err := s.UpdateMonitor(&m); err != nil || m.SourceRevision != original.SourceRevision {
		t.Fatal("rename changed source", err)
	}
	if err := s.CommitCheck(&m, &model.Check{OK: true}, false, false); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(){func() { m.Target = "b" }, func() { m.Target = "a" }, func() { m.Type = "tcp" }, func() { m.Config = []byte(`{"tls":true}`) }, func() { m.ProbeAgentID = 1 }, func() { m.Timeout = 5000 }} {
		prev := m.SourceRevision
		edit()
		if err := s.UpdateMonitor(&m); err != nil || m.SourceRevision != prev+1 {
			t.Fatal("source generation", err, m.SourceRevision)
		}
	}
	if err := s.CommitCheck(&original, &model.Check{OK: true}, false, false); err == nil {
		t.Fatal("late old result accepted")
	}
	if _, err := s.LatestStatusCheck(m.ID, m.SourceRevision); err == nil {
		t.Fatal("exposed old result")
	}
}

func TestStatusPageDrafts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p := model.StatusPage{Title: "First", Slug: "one", Language: "fa", Published: true}
	if err := s.SaveStatusPage(&p); err != nil || p.Published || p.Revision != 1 {
		t.Fatalf("draft %+v: %v", p, err)
	}
	stale := p
	p.Title = "Updated"
	if err := s.SaveStatusPage(&p); err != nil {
		t.Fatal(err)
	}
	if s.SaveStatusPage(&stale) == nil || s.DeleteStatusPage(stale.ID, stale.Revision) == nil {
		t.Fatal("accepted stale edit")
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- s.SaveStatusPage(&model.StatusPage{Slug: "two", Title: "Next", Language: "en"}) }()
	}
	if (<-results == nil) == (<-results == nil) {
		t.Fatal("expected exactly one successful insert")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pages, err := s.ListStatusPages()
	if err != nil || len(pages) != 2 || pages[0].Title != "Updated" || pages[1].Published {
		t.Fatalf("persisted: %+v %v", pages, err)
	}
	if err := s.DeleteStatusPage(p.ID, p.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StatusPage(p.ID); err == nil {
		t.Fatal("deleted page returned")
	}
}
