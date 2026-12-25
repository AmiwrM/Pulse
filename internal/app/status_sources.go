package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"pulse/internal/checker"
	"pulse/internal/model"
)

func statusConfigKey(n checker.ProxyNode) string {
	raw, _ := json.Marshal([4]string{n.Protocol, n.Name, n.Address, n.SNI})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func resolveStatusConfig(nodes []checker.ProxyNode, key string) (checker.ProxyNode, bool) {
	var selected checker.ProxyNode
	found := false
	for _, n := range nodes {
		if statusConfigKey(n) != key {
			continue
		}
		if found {
			return checker.ProxyNode{}, false
		}
		selected, found = n, true
	}
	return selected, found
}

type statusMeta struct {
	Nodes      []checker.ProxyNode `json:"nodes"`
	ProbeInfra bool                `json:"probe_infra"`
}

func (a *App) statusCheck(m *model.Monitor) (model.Check, statusMeta, error) {
	c, err := a.db.LatestStatusCheck(m.ID, m.SourceRevision)
	var meta statusMeta
	if errors.Is(err, sql.ErrNoRows) {
		return model.Check{}, meta, nil
	}
	if err == nil && json.Unmarshal(c.Meta, &meta) != nil {
		return model.Check{}, statusMeta{}, nil
	}
	return c, meta, err
}

func (a *App) proxyChoices(m *model.Monitor) ([]checker.ProxyNode, error) {
	raw, err := a.db.LatestProxyCatalog(m.ID, m.SourceRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var meta statusMeta
	if json.Unmarshal(raw, &meta) != nil {
		return nil, nil
	}
	return meta.Nodes, nil
}

func (a *App) handleStatusSources(w http.ResponseWriter, r *http.Request) {
	monitors, err := a.db.ListMonitors()
	if err != nil {
		writeErr(w, 500, "خطای داخلی سرور")
		return
	}
	agents, err := a.db.ListAgents()
	if err != nil {
		writeErr(w, 500, "خطای داخلی سرور")
		return
	}
	sources := []map[string]any{}
	for _, m := range monitors {
		options := []map[string]string{}
		if m.Type == "proxy" {
			nodes, err := a.proxyChoices(&m)
			if err != nil {
				writeErr(w, 500, "خطای داخلی سرور")
				return
			}
			counts := map[string]int{}
			for _, n := range nodes {
				counts[statusConfigKey(n)]++
			}
			for _, n := range nodes {
				key := statusConfigKey(n)
				if counts[key] == 1 {
					options = append(options, map[string]string{"key": key, "name": n.Name, "address": n.Address, "protocol": n.Protocol, "sni": n.SNI})
				}
			}
		}
		sources = append(sources, map[string]any{"id": m.ID, "name": m.Name, "type": m.Type, "revision": m.SourceRevision, "configs": options})
	}
	names := map[int64]string{}
	for _, ag := range agents {
		names[ag.ID] = ag.Name
	}
	writeData(w, map[string]any{"monitors": sources, "agents": names})
}

func (a *App) validateStatusLayout(p *model.StatusPage) error {
	l := p.Layout
	invalid := errors.New("تنظیمات صفحهٔ وضعیت معتبر نیست")
	review := errors.New("منبع تغییر کرده است؛ انتخاب را بازبینی کنید")
	if len(l.Items) > 100 || len(l.History) > 50 || len(l.Nodes) > 200 || len(l.Hours) > 12 || len(l.History) > 0 && len(l.Hours) == 0 {
		return invalid
	}
	if len(l.HideTrafficLabels) > 3 {
		return invalid
	}
	for _, level := range l.HideTrafficLabels {
		if level != "light" && level != "normal" && level != "busy" {
			return invalid
		}
	}
	seen := map[int]bool{}
	for _, h := range l.Hours {
		if h < 1 || h > 365*24 || seen[h] {
			return invalid
		}
		seen[h] = true
	}
	if len(l.TrafficAgentIDs) > 50 {
		return invalid
	}
	trafficIDs := map[int64]bool{}
	for _, id := range l.TrafficAgentIDs {
		if id <= 0 || trafficIDs[id] {
			return invalid
		}
		trafficIDs[id] = true
		if ag, err := a.db.GetAgent(id); err != nil || ag == nil {
			return review
		}
	}
	for id, name := range l.Nodes {
		if !validStatusLabel(name) || id <= 0 {
			return invalid
		}
		if ag, err := a.db.GetAgent(id); err != nil || ag == nil {
			return review
		}
	}
	for _, item := range l.Items {
		if !validStatusLabel(item.Label) || !validStatusClassification(item.Group, item.Tags, item.Color) ||
			item.ViaColor != nil && *item.ViaColor != "" && !statusColor.MatchString(*item.ViaColor) ||
			item.DestinationColor != nil && *item.DestinationColor != "" && !statusColor.MatchString(*item.DestinationColor) {
			return invalid
		}
		if item.ViaID != 0 && (l.Nodes[item.ViaID] == "" || item.DestinationID == 0 || item.ViaID == item.DestinationID) || item.DestinationID != 0 && l.Nodes[item.DestinationID] == "" {
			return invalid
		}
		m, err := a.db.GetMonitor(item.MonitorID)
		if err != nil || m == nil || m.SourceRevision != item.SourceRevision {
			return review
		}
		if m.Type == "proxy" {
			nodes, err := a.proxyChoices(m)
			if err != nil {
				return review
			}
			if _, ok := resolveStatusConfig(nodes, item.ConfigKey); !ok {
				return review
			}
		} else if item.ConfigKey != "" {
			return invalid
		}
	}
	for _, h := range l.History {
		if !validStatusLabel(h.Label) || !validStatusClassification(h.Group, h.Tags, h.Color) || (h.MonitorID == 0) == (h.AgentID == 0) {
			return invalid
		}
		if h.AgentID != 0 {
			if ag, err := a.db.GetAgent(h.AgentID); err != nil || ag == nil {
				return review
			}
		} else {
			m, err := a.db.GetMonitor(h.MonitorID)
			if err != nil || m == nil || m.SourceRevision != h.SourceRevision {
				return review
			}
			if m.Type == "proxy" && !h.WholeProxy {
				return invalid
			}
		}
	}
	return nil
}
