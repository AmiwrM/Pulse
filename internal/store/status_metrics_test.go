package store

import (
	"path/filepath"
	"testing"
)

func TestStatusActivity(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "pulse.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, span := range [][2]int64{{10, 40}, {10, 70}, {120, 150}} {
		if err := s.RecordStatusActivity(span[0], span[1]); err != nil {
			t.Fatal(err)
		}
	}
	spans, err := s.StatusActivity(60, 140)
	if err != nil || len(spans) != 2 || spans[0] != [2]int64{60, 70} || spans[1] != [2]int64{120, 140} {
		t.Fatal(spans, err)
	}
	if _, err := s.PurgeData(PurgeRequest{Period: "all", Categories: []string{"agent_metrics"}}); err != nil {
		t.Fatal(err)
	}
	if spans, err = s.StatusActivity(0, 200); err != nil || len(spans) != 0 {
		t.Fatal(spans, err)
	}
}
