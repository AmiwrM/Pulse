package store

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidPurge marks a validation error for manual data cleanup.
var ErrInvalidPurge = errors.New("invalid purge request")

// PurgeCategories lists every table that the manual cleanup UI may target.
// Core configuration tables (users, settings, monitors, agents, rules, etc.)
// are intentionally absent and can never be purged through this API.
var PurgeCategories = []string{
	"app_logs",
	"notification_log",
	"audit_log",
	"checks",
	"agent_metrics",
	"monitor_daily",
	"incidents",
}

// PurgeRequest describes an explicit time-based cleanup action.
type PurgeRequest struct {
	Period     string   `json:"period"`
	Categories []string `json:"categories"`
}

// PurgeResult contains per-category deleted row counts.
type PurgeResult struct {
	Period     string           `json:"period"`
	Days       int              `json:"days"`
	Cutoff     int64            `json:"cutoff"`
	CutoffDay  string           `json:"cutoff_day"`
	Categories []string         `json:"categories"`
	Deleted    map[string]int64 `json:"deleted"`
	Total      int64            `json:"total"`
}

func purgeCategorySet() map[string]bool {
	set := make(map[string]bool, len(PurgeCategories))
	for _, c := range PurgeCategories {
		set[c] = true
	}
	return set
}

func parsePurgePeriod(period string) (days int, all bool, err error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "all" {
		return 0, true, nil
	}
	if !strings.HasSuffix(period, "d") {
		return 0, false, fmt.Errorf("%w: unsupported period", ErrInvalidPurge)
	}
	n, convErr := strconv.Atoi(strings.TrimSuffix(period, "d"))
	if convErr != nil || n < 1 || n > 3650 {
		return 0, false, fmt.Errorf("%w: unsupported period", ErrInvalidPurge)
	}
	return n, false, nil
}

// StorageCounts returns current row counts for every purgeable category.
func (s *Store) StorageCounts() (map[string]int64, error) {
	counts := make(map[string]int64, len(PurgeCategories))
	for _, category := range PurgeCategories {
		query := `SELECT COUNT(*) FROM ` + category
		if category == "incidents" {
			// Active incidents are never purgeable; count only closed rows.
			query = `SELECT COUNT(*) FROM incidents WHERE ended_at > 0`
		}
		var n int64
		if err := s.db.QueryRow(query).Scan(&n); err != nil {
			return nil, err
		}
		counts[category] = n
	}
	return counts, nil
}

// PurgeData deletes rows older than the selected period from the selected
// categories in one transaction. Active incidents (ended_at=0) are retained
// even for "all" so an ongoing outage is never hidden by log cleanup.
func (s *Store) PurgeData(req PurgeRequest) (PurgeResult, error) {
	defer s.statusEpoch.Add(1)
	days, all, err := parsePurgePeriod(req.Period)
	if err != nil {
		return PurgeResult{}, err
	}
	valid := purgeCategorySet()
	categories := make([]string, 0, len(req.Categories))
	seen := map[string]bool{}
	for _, c := range req.Categories {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "" || seen[c] {
			continue
		}
		if !valid[c] {
			return PurgeResult{}, fmt.Errorf("%w: unknown category %s", ErrInvalidPurge, c)
		}
		seen[c] = true
		categories = append(categories, c)
	}
	if len(categories) == 0 {
		return PurgeResult{}, fmt.Errorf("%w: select at least one category", ErrInvalidPurge)
	}

	now := time.Now()
	cutoff := int64(0)
	cutoffDay := ""
	if !all {
		cutoff = now.AddDate(0, 0, -days).Unix()
		cutoffDay = now.AddDate(0, 0, -days).UTC().Format("2006-01-02")
	}
	result := PurgeResult{
		Period:     strings.ToLower(strings.TrimSpace(req.Period)),
		Days:       days,
		Cutoff:     cutoff,
		CutoffDay:  cutoffDay,
		Categories: categories,
		Deleted:    map[string]int64{},
	}

	tx, err := s.db.Begin()
	if err != nil {
		return PurgeResult{}, err
	}
	defer tx.Rollback()
	for _, category := range categories {
		var query string
		var args []any
		if category == "agent_metrics" {
			if _, err := tx.Exec(`DELETE FROM status_activity WHERE ? OR end < ?`, all, cutoff); err != nil {
				return PurgeResult{}, err
			}
		}
		switch category {
		case "app_logs", "notification_log", "audit_log", "checks", "agent_metrics":
			if all {
				query = `DELETE FROM ` + category
			} else {
				query = `DELETE FROM ` + category + ` WHERE at < ?`
				args = []any{cutoff}
			}
		case "monitor_daily":
			if all {
				query = `DELETE FROM monitor_daily`
			} else {
				query = `DELETE FROM monitor_daily WHERE day < ?`
				args = []any{cutoffDay}
			}
		case "incidents":
			if all {
				query = `DELETE FROM incidents WHERE ended_at > 0`
			} else {
				query = `DELETE FROM incidents WHERE ended_at < ? AND ended_at > 0`
				args = []any{cutoff}
			}
		default:
			return PurgeResult{}, fmt.Errorf("%w: unknown category %s", ErrInvalidPurge, category)
		}
		res, err := tx.Exec(query, args...)
		if err != nil {
			return PurgeResult{}, err
		}
		n, _ := res.RowsAffected()
		result.Deleted[category] = n
		result.Total += n
	}
	if err := tx.Commit(); err != nil {
		return PurgeResult{}, err
	}
	return result, nil
}
