package app

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"sync"

	"pulse/internal/model"
)

type publicStatus struct {
	Bandwidth            *publicBandwidth   `json:"bandwidth,omitempty"`
	ShowDestinationRates bool               `json:"show_destination_rates,omitempty"`
	Title                string             `json:"title"`
	Language             string             `json:"language"`
	Summary              statusSummary      `json:"summary"`
	Items                []publicService    `json:"items"`
	Hours                []int              `json:"hours"`
	Period               int                `json:"period"`
	HistoryEnd           int64              `json:"history_end,omitempty"`
	History              []statusHistoryRow `json:"history"`
}
type statusSummary struct {
	Up               int `json:"up"`
	Down             int `json:"down"`
	Unknown          int `json:"unknown"`
	Stopped          int `json:"stopped"`
	UnavailableNodes int `json:"unavailable_nodes"`
}
type publicService struct {
	Label            string       `json:"label"`
	Group            string       `json:"group"`
	Tags             []string     `json:"tags,omitempty"`
	Color            string       `json:"color,omitempty"`
	State            string       `json:"state"`
	ShowLatency      bool         `json:"show_latency,omitempty"`
	Latency          *int64       `json:"latency_ms,omitempty"`
	Via              *publicNode  `json:"via,omitempty"`
	Destination      *publicNode  `json:"destination,omitempty"`
	DestinationRates *statusRates `json:"destination_rates,omitempty"`
}
type publicNode struct {
	Label     string `json:"label"`
	Traffic   string `json:"traffic"`
	HideLabel bool   `json:"hide_label,omitempty"`
}
type publicBandwidth struct {
	Rates   *statusRates `json:"rates"`
	Partial bool         `json:"partial"`
}
type statusRates struct {
	RX float64 `json:"rx_bps"`
	TX float64 `json:"tx_bps"`
}

func publicStatusTags(tags []string) []string {
	var out []string
	for _, tag := range tags {
		if statusTag.MatchString(tag) {
			out = append(out, tag)
			if len(out) == 3 {
				break
			}
		}
	}
	return out
}

type statusCache struct {
	sync.Mutex
	epoch      uint64
	pages      map[[3]int64]cachedStatus
	references map[int64]cachedReference
}
type cachedReference struct {
	at   int64
	rate float64
}
type cachedStatus struct {
	result    publicStatus
	at        int64
	historyAt int64
}

func (a *App) statusSnapshot(p *model.StatusPage, hours int, now int64) (publicStatus, error) {
	cache := &a.statusCache
	cache.Lock()
	defer cache.Unlock()
	epoch := a.db.StatusEpoch()
	if cache.pages == nil || cache.epoch != epoch || len(cache.pages) >= 64 {
		cache.pages = make(map[[3]int64]cachedStatus)
		cache.references = make(map[int64]cachedReference)
		cache.epoch = epoch
	}
	key := [3]int64{p.ID, p.Revision, int64(hours)}
	old, hit := cache.pages[key]
	if hit && now-old.at < 5 {
		return old.result, nil
	}
	out := publicStatus{Title: p.Title, Language: p.Language, Hours: p.Layout.Hours, Period: hours, Items: []publicService{}}
	out.ShowDestinationRates = p.Layout.ShowDestinationRates
	rates := map[int64]*statusRates{}
	loadRates := func(id int64) (*statusRates, error) {
		if r, ok := rates[id]; ok {
			return r, nil
		}
		r, err := a.statusAgentRates(id, now)
		rates[id] = r
		return r, err
	}
	if len(p.Layout.TrafficAgentIDs) > 0 {
		out.Bandwidth = &publicBandwidth{}
		var total statusRates
		var available int
		ids := map[int64]bool{}
		for _, id := range p.Layout.TrafficAgentIDs {
			if ids[id] {
				continue
			}
			ids[id] = true
			r, err := loadRates(id)
			if err != nil {
				return out, err
			}
			if r == nil {
				continue
			}
			total.RX += r.RX
			total.TX += r.TX
			available++
		}
		if available > 0 {
			out.Bandwidth.Rates = &total
			out.Bandwidth.Partial = available < len(ids)
		}
	}
	if !hit || now-old.historyAt >= 60 {
		var err error
		out.History, err = a.statusHistory(p, hours, now)
		if err != nil {
			return out, err
		}
		old.historyAt = now
	} else {
		out.History = old.result.History
	}
	if len(out.History) > 0 {
		out.HistoryEnd = old.historyAt
	}
	nodes := map[int64]*publicNode{}
	type source struct {
		m    *model.Monitor
		c    model.Check
		meta statusMeta
	}
	sources := map[int64]source{}
	for _, item := range p.Layout.Items {
		for _, id := range []int64{item.ViaID, item.DestinationID} {
			if id == 0 || nodes[id] != nil {
				continue
			}
			r, err := loadRates(id)
			if err != nil {
				return out, err
			}
			n, err := a.statusNode(id, p.Layout.Nodes[id], now, r)
			if err != nil {
				return out, err
			}
			n.HideLabel = slices.Contains(p.Layout.HideTrafficLabels, n.Traffic)
			nodes[id] = n
			if n.Traffic == "unknown" {
				out.Summary.UnavailableNodes++
			}
		}
		s, ok := sources[item.MonitorID]
		if !ok {
			var err error
			s.m, err = a.db.GetMonitor(item.MonitorID)
			if err != nil {
				return out, err
			}
			if s.m != nil {
				s.c, s.meta, err = a.statusCheck(s.m)
				if err != nil {
					return out, err
				}
			}
			sources[item.MonitorID] = s
		}
		service := publicService{Label: item.Label, Group: item.Group, Tags: publicStatusTags(item.Tags), Color: item.Color, State: "unknown", Via: nodes[item.ViaID], Destination: nodes[item.DestinationID]}
		service.ShowLatency = item.ShowLatency && !p.Layout.HideLatency
		if out.ShowDestinationRates && item.DestinationID != 0 {
			service.DestinationRates = rates[item.DestinationID]
		}
		if s.m != nil && s.m.SourceRevision == item.SourceRevision {
			window := max(60, 2*s.m.Interval+(s.m.Timeout+999)/1000)
			if s.m.Type == "proxy" {
				window = max(window, 2*s.m.Interval+210)
			}
			if !s.m.Enabled {
				service.State = "stopped"
			} else if s.m.LastCheckedAt > 0 && s.c.At > 0 && now-s.c.At <= int64(window) && !s.meta.ProbeInfra {
				valid, up, latency := true, s.c.OK, s.c.LatencyMS
				if s.m.Type == "proxy" {
					n, found := resolveStatusConfig(s.meta.Nodes, item.ConfigKey)
					valid, up, latency = found, n.OK, n.LatencyMS
				}
				if valid {
					service.State = "down"
					if up {
						service.State = "up"
					}
					if service.ShowLatency && latency > 0 {
						service.Latency = &latency
					}
				}
			}
		}
		switch service.State {
		case "up":
			out.Summary.Up++
		case "down":
			out.Summary.Down++
		case "stopped":
			out.Summary.Stopped++
		default:
			out.Summary.Unknown++
		}
		out.Items = append(out.Items, service)
	}
	if p.ID != 0 {
		cache.pages[key] = cachedStatus{out, now, old.historyAt}
	}
	return out, nil
}

func (a *App) statusAgentRates(id, now int64) (*statusRates, error) {
	ag, err := a.db.GetAgent(id)
	if err != nil || ag == nil {
		return nil, err
	}
	presence := a.enrichAgents([]model.Agent{*ag})[0]
	at, err := a.db.LatestMetricAt(id)
	if err != nil {
		return nil, err
	}
	// An interface cannot report more than the largest 64-bit byte counter per second.
	if !presence.Connected || at == 0 || at < presence.ConnectedAt || now-at > int64(a.config().AgentOfflineAfterSec) ||
		math.IsNaN(ag.NetRx+ag.NetTx) || ag.NetRx < 0 || ag.NetTx < 0 || ag.NetRx+ag.NetTx > math.MaxUint64 {
		return nil, nil
	}
	return &statusRates{RX: ag.NetRx, TX: ag.NetTx}, nil
}

func (a *App) statusNode(id int64, label string, now int64, rates *statusRates) (*publicNode, error) {
	node := &publicNode{Label: label, Traffic: "unknown"}
	if rates == nil {
		return node, nil
	}
	// Called under the snapshot lock. Share the daily baseline across pages.
	ref, ok := a.statusCache.references[id]
	if !ok || now-ref.at >= 60 {
		metrics, err := a.db.AgentMetrics(id, now-86400)
		if err != nil {
			return nil, err
		}
		rates := make([]float64, len(metrics))
		for i, m := range metrics {
			rates[i] = m.NetRx + m.NetTx
		}
		ref = cachedReference{now, trafficReference(rates)}
		a.statusCache.references[id] = ref
	}
	node.Traffic = trafficLevel(rates.RX+rates.TX, ref.rate, true)
	return node, nil
}

func (a *App) handleStatusSnapshot(w http.ResponseWriter, r *http.Request) {
	var p *model.StatusPage
	var err error
	public := r.PathValue("slug") != ""
	if public {
		p, err = a.db.PublishedStatusPage(r.PathValue("slug"))
	} else {
		id, e := pathID(r)
		if e != nil {
			writeErr(w, 400, e.Error())
			return
		}
		p, err = a.db.StatusPage(id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, 404, "صفحه پیدا نشد")
		return
	}
	if err != nil {
		writeErr(w, 500, "خطای داخلی سرور")
		return
	}
	hours := 0
	if len(p.Layout.Hours) > 0 {
		hours = p.Layout.Hours[0]
	}
	if r.URL.Query().Has("hours") {
		hours, err = strconv.Atoi(r.URL.Query().Get("hours"))
		if err != nil || !slices.Contains(p.Layout.Hours, hours) {
			writeErr(w, 400, "بازه معتبر نیست")
			return
		}
	}
	epoch := a.db.StatusEpoch()
	out, err := a.statusSnapshot(p, hours, nowUnix())
	if err != nil || epoch != a.db.StatusEpoch() {
		writeErr(w, 503, "داده در دسترس نیست")
		return
	}
	if public && !a.db.StillPublished(p.ID, p.Revision) {
		writeErr(w, 404, "صفحه پیدا نشد")
		return
	}
	writeData(w, out)
}
