package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"pulse/internal/model"
)

var ErrStatusConflict = errors.New("status page changed or address in use")

// LatestProxyCatalog is for editor choices only. Live health always uses the latest check.
func (s *Store) LatestProxyCatalog(id, revision int64) (json.RawMessage, error) {
	var meta string
	err := s.db.QueryRow(`SELECT meta FROM checks WHERE monitor_id=? AND source_revision=?
		AND CASE WHEN json_valid(meta) THEN json_array_length(meta,'$.nodes') > 0 END
		ORDER BY at DESC,id DESC LIMIT 1`, id, revision).Scan(&meta)
	return json.RawMessage(meta), err
}

func (s *Store) LatestStatusCheck(id, revision int64) (model.Check, error) {
	var c model.Check
	var meta string
	err := s.db.QueryRow(`SELECT at,ok,status,latency_ms,meta FROM checks WHERE monitor_id=? AND source_revision=? ORDER BY at DESC,id DESC LIMIT 1`, id, revision).Scan(&c.At, &c.OK, &c.Status, &c.LatencyMS, &meta)
	c.Meta = json.RawMessage(meta)
	return c, err
}

const statusColumns = `id,revision,slug,title,language,published,layout`

func (s *Store) StatusEpoch() uint64 { return s.statusEpoch.Load() }

func (s *Store) PublishedStatusPage(slug string) (*model.StatusPage, error) {
	return scanStatusPage(s.db.QueryRow(`SELECT `+statusColumns+` FROM status_pages WHERE slug=? AND published=1`, slug))
}

func (s *Store) StillPublished(id, revision int64) bool {
	var exists bool
	return s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM status_pages WHERE id=? AND revision=? AND published=1)`, id, revision).Scan(&exists) == nil && exists
}

func scanStatusPage(row rowScanner) (*model.StatusPage, error) {
	var p model.StatusPage
	var layout []byte
	if err := row.Scan(&p.ID, &p.Revision, &p.Slug, &p.Title, &p.Language, &p.Published, &layout); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(layout, &p.Layout); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) StatusPage(id int64) (*model.StatusPage, error) {
	return scanStatusPage(s.db.QueryRow(`SELECT `+statusColumns+` FROM status_pages WHERE id=?`, id))
}

func (s *Store) ListStatusPages() ([]model.StatusPage, error) {
	rows, err := s.db.Query(`SELECT ` + statusColumns + ` FROM status_pages ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pages := []model.StatusPage{}
	for rows.Next() {
		p, err := scanStatusPage(rows)
		if err != nil {
			return nil, err
		}
		pages = append(pages, *p)
	}
	return pages, rows.Err()
}

func (s *Store) SaveStatusPage(p *model.StatusPage) error {
	layout, err := json.Marshal(p.Layout)
	if err != nil {
		return err
	}
	if p.ID == 0 {
		p.Published = false
		err = s.db.QueryRow(`INSERT INTO status_pages(slug,title,language,layout) VALUES (?,?,?,?) RETURNING id,revision`, p.Slug, p.Title, p.Language, string(layout)).Scan(&p.ID, &p.Revision)
	} else {
		err = s.db.QueryRow(`UPDATE status_pages SET slug=?,title=?,language=?,layout=?,published=?,revision=revision+1 WHERE id=? AND revision=? RETURNING revision`,
			p.Slug, p.Title, p.Language, string(layout), p.Published, p.ID, p.Revision).Scan(&p.Revision)
	}
	if err != nil && (errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), "UNIQUE constraint failed: status_pages.slug")) {
		return ErrStatusConflict
	}
	return err
}

func (s *Store) DeleteStatusPage(id, revision int64) error {
	res, err := s.db.Exec(`DELETE FROM status_pages WHERE id=? AND revision=?`, id, revision)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrStatusConflict
	}
	return err
}
