package store

// Only adjacent observations prove continuous panel activity.
func (s *Store) RecordStatusActivity(start, end int64) error {
	_, err := s.db.Exec(`INSERT INTO status_activity(start,end)
		VALUES(COALESCE((SELECT start FROM status_activity WHERE end=? LIMIT 1),?),?)
		ON CONFLICT(start) DO UPDATE SET end=excluded.end`, start, start, end)
	return err
}

func (s *Store) StatusActivity(start, end int64) ([][2]int64, error) {
	rows, err := s.db.Query(`SELECT max(start,?),min(end,?) FROM status_activity WHERE end>? AND start<? ORDER BY start`, start, end, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var spans [][2]int64
	for rows.Next() {
		var span [2]int64
		if err := rows.Scan(&span[0], &span[1]); err != nil {
			return nil, err
		}
		spans = append(spans, span)
	}
	return spans, rows.Err()
}

func (s *Store) StatusChecks(id, revision, start, end int64, visit func(int64, bool)) error {
	rows, err := s.db.Query(`SELECT at,ok FROM checks WHERE monitor_id=? AND source_revision=? AND at BETWEEN ? AND ?
		AND CASE WHEN json_valid(meta) THEN coalesce(json_extract(meta,'$.probe_infra'),0)=0 ELSE 0 END ORDER BY at,id`, id, revision, start, end)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var at int64
		var ok bool
		if err := rows.Scan(&at, &ok); err != nil {
			return err
		}
		visit(at, ok)
	}
	return rows.Err()
}

func (s *Store) LatestMetricAt(id int64) (int64, error) {
	var at int64
	err := s.db.QueryRow(`SELECT coalesce(max(at),0) FROM agent_metrics WHERE agent_id=?`, id).Scan(&at)
	return at, err
}

func (s *Store) StatusReports(id, start, end int64, visit func(int64)) error {
	// A retained report before the window distinguishes an outage from a new node.
	rows, err := s.db.Query(`SELECT at FROM agent_metrics WHERE agent_id=? AND at BETWEEN
		coalesce((SELECT max(at) FROM agent_metrics WHERE agent_id=? AND at<?),?) AND ? ORDER BY at`, id, id, start, start, end)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var at int64
		if err := rows.Scan(&at); err != nil {
			return err
		}
		visit(at)
	}
	return rows.Err()
}
