package app

import (
	"slices"

	"pulse/internal/model"
)

func trafficReference(samples []float64) float64 {
	if len(samples) < 30 {
		return 1e6
	}
	slices.Sort(samples)
	return max(1e6, samples[(9*len(samples)-1)/10])
}

func trafficLevel(rate, ref float64, fresh bool) string {
	if !fresh {
		return "unknown"
	}
	if rate <= 0 {
		return "idle"
	}
	if rate < ref/3 {
		return "light"
	}
	if rate < ref {
		return "normal"
	}
	return "busy"
}

const statusBins = 48

type statusHistoryRow struct {
	Label       string             `json:"label"`
	Group       string             `json:"group,omitempty"`
	Tags        []string           `json:"tags,omitempty"`
	Color       string             `json:"color,omitempty"`
	Kind        string             `json:"kind"`
	Percent     *float64           `json:"percent"`
	Coverage    float64            `json:"-"`
	Bars        [statusBins]string `json:"bars"`
	BarCoverage [statusBins]int    `json:"-"`
}

type statusCounts struct{ up, total [statusBins]int64 }

func (c *statusCounts) addSpan(from, to, start, width int64, up bool) {
	for at := max(start, from); at < to; {
		i := (at - start) / width
		next := min(to, start+(i+1)*width)
		if up {
			c.up[i] += next - at
		}
		c.total[i] += next - at
		at = next
	}
}

func (a *App) statusHistory(p *model.StatusPage, hours int, now int64) ([]statusHistoryRow, error) {
	out := []statusHistoryRow{}
	if hours <= 0 || !slices.Contains(p.Layout.Hours, hours) {
		return out, nil
	}
	duration := int64(hours) * 3600
	start, width := now-duration, duration/statusBins
	activity, err := a.db.StatusActivity(start, now)
	if err != nil {
		return nil, err
	}
	after := max(60, int64(a.config().AgentOfflineAfterSec))
	for _, h := range p.Layout.History {
		row := statusHistoryRow{Label: h.Label, Group: h.Group, Tags: publicStatusTags(h.Tags), Color: h.Color, Kind: "service"}
		var counts statusCounts
		var ok, total, covered int64
		if h.AgentID != 0 {
			row.Kind = "node"
			var cursor int64
			gap := func(to int64) {
				if cursor == 0 {
					return
				}
				for _, span := range activity {
					counts.addSpan(max(cursor, span[0]), min(to, span[1]), start, width, false)
				}
			}
			err = a.db.StatusReports(h.AgentID, start, now, func(at int64) {
				if at > cursor {
					gap(at)
				}
				cursorEnd := min(now, at+after)
				counts.addSpan(max(cursor, at), cursorEnd, start, width, true)
				cursor = cursorEnd
			})
			gap(now)
		} else {
			m, e := a.db.GetMonitor(h.MonitorID)
			if e != nil {
				return nil, e
			}
			if m != nil && m.SourceRevision == h.SourceRevision && (m.Type != "proxy" || h.WholeProxy) {
				interval := max(1, int64(m.Interval))
				var previousAt int64
				var previousOK bool
				// Percentages count checks; bar coverage counts observed seconds.
				err = a.db.StatusChecks(m.ID, h.SourceRevision, start, now, func(at int64, success bool) {
					if previousAt != 0 {
						counts.addSpan(previousAt, min(at, previousAt+interval), start, width, previousOK)
					}
					previousAt, previousOK = at, success
					total++
					if success {
						ok++
					}
				})
				if previousAt != 0 {
					counts.addSpan(previousAt, min(now, previousAt+interval), start, width, previousOK)
				}
			}
		}
		if err != nil {
			return nil, err
		}
		for i, n := range counts.total {
			if h.AgentID != 0 {
				ok += counts.up[i]
				total += n
			}
			observed := min(width, n)
			covered += observed
			row.BarCoverage[i] = int(observed * 100 / width)
			switch {
			case n == 0:
				row.Bars[i] = "unknown"
			case counts.up[i] == n:
				row.Bars[i] = "up"
			case counts.up[i] == 0:
				row.Bars[i] = "down"
			default:
				row.Bars[i] = "mixed"
			}
		}
		if total > 0 {
			pct := 100 * float64(ok) / float64(total)
			row.Percent = &pct
			row.Coverage = 100 * float64(covered) / float64(duration)
		}
		out = append(out, row)
	}
	return out, nil
}
