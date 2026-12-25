package app

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"pulse/internal/model"
)

type publicStatus struct {
	Bandwidth            *publicBandwidth   `json:"bandwidth,omitempty"`
	ShowDestinationRates bool               `json:"show_destination_rates,omitempty"`
	DisableZoom          bool               `json:"disable_zoom,omitempty"`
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
	Key              string       `json:"key"`
	Label            string       `json:"label"`
	Group            string       `json:"group"`
	Tags             []string     `json:"tags,omitempty"`
	Color            string       `json:"color,omitempty"`
	State            string       `json:"state"`
	Incident         bool         `json:"incident,omitempty"`
	ShowLatency      bool         `json:"show_latency,omitempty"`
	Latency          *int64       `json:"latency_ms,omitempty"`
	Via              *publicNode  `json:"via,omitempty"`
	Destination      *publicNode  `json:"destination,omitempty"`
	DestinationRates *statusRates `json:"destination_rates,omitempty"`
	TunnelTraffic    string       `json:"tunnel_traffic,omitempty"`
	DirectTraffic    string       `json:"direct_traffic,omitempty"`
}
type publicNode struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Color     string `json:"color,omitempty"`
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
	pages      map[[2]int64]cachedStatus
	references map[int64]cachedReference
}
type cachedReference struct {
	at   int64
	rate float64
}
type cachedHistory struct {
	rows []statusHistoryRow
	at   int64
}
type cachedStatus struct {
	live    publicStatus
	at      int64
	history map[int]cachedHistory
}

func (a *App) statusSnapshot(p *model.StatusPage, hours int, now int64) (publicStatus, error) {
	cache := &a.statusCache
	cache.Lock()
	defer cache.Unlock()
	epoch := a.db.StatusEpoch()
	if cache.pages == nil || cache.epoch != epoch || len(cache.pages) >= 64 {
		cache.pages = make(map[[2]int64]cachedStatus)
		cache.references = make(map[int64]cachedReference)
		cache.epoch = epoch
	}
	key := [2]int64{p.ID, p.Revision}
	old, hit := cache.pages[key]
	var out publicStatus
	if hit && now-old.at < 5 {
		out = old.live
	} else {
		var err error
		out, err = a.statusLive(p, now)
		if err != nil {
			return out, err
		}
		if old.history == nil {
			old.history = map[int]cachedHistory{}
		}
		old.live, old.at = out, now
	}
	out.Period = hours
	history, hitHistory := old.history[hours]
	if !hitHistory || now-history.at >= 60 {
		rows, err := a.statusHistory(p, hours, now)
		if err != nil {
			return out, err
		}
		history = cachedHistory{rows: rows, at: now}
		if old.history == nil {
			old.history = map[int]cachedHistory{}
		}
		old.history[hours] = history
	}
	out.History, out.HistoryEnd = history.rows, 0
	if len(out.History) > 0 {
		out.HistoryEnd = history.at
	}
	if p.ID != 0 {
		cache.pages[key] = old
	}
	return out, nil
}

type statusAgentInfo struct {
	rates *statusRates
	ref   float64
	fresh bool
}

func (i statusAgentInfo) rate() float64 {
	if i.rates == nil {
		return 0
	}
	return i.rates.RX + i.rates.TX
}

func statusValidColor(color string) string {
	if statusColor.MatchString(color) {
		return strings.ToLower(color)
	}
	return ""
}

func statusItemColor(value *string, fallback string) string {
	if value != nil {
		return statusValidColor(*value)
	}
	return statusValidColor(fallback)
}

func (a *App) statusLive(p *model.StatusPage, now int64) (publicStatus, error) {
	out := publicStatus{Title: p.Title, Language: p.Language, Hours: p.Layout.Hours, Items: []publicService{}}
	out.ShowDestinationRates = p.Layout.ShowDestinationRates
	out.DisableZoom = p.Layout.DisableZoom
	rates := map[int64]*statusRates{}
	var incidentMonitors map[int64]bool
	loadRates := func(id int64) (*statusRates, error) {
		if r, ok := rates[id]; ok {
			return r, nil
		}
		r, err := a.statusAgentRates(id, now)
		rates[id] = r
		return r, err
	}
	infos := map[int64]statusAgentInfo{}
	loadInfo := func(id int64) (statusAgentInfo, error) {
		if info, ok := infos[id]; ok {
			return info, nil
		}
		r, err := loadRates(id)
		if err != nil {
			return statusAgentInfo{}, err
		}
		info := statusAgentInfo{rates: r}
		if r != nil {
			ref, err := a.statusReference(id, now)
			if err != nil {
				return statusAgentInfo{}, err
			}
			info.ref, info.fresh = ref, true
		}
		infos[id] = info
		return info, nil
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
	viaNodes, destNodes := map[int64]*publicNode{}, map[int64]*publicNode{}
	unknownNodes := map[int64]bool{}
	viaCount, destCount := 0, 0
	makeNode := func(id int64, key, color string, cache map[int64]*publicNode) (*publicNode, error) {
		if n := cache[id]; n != nil {
			return n, nil
		}
		info, err := loadInfo(id)
		if err != nil {
			return nil, err
		}
		n := &publicNode{Key: key, Label: p.Layout.Nodes[id], Color: color, Traffic: "unknown"}
		if info.fresh {
			n.Traffic = trafficLevel(info.rate(), info.ref, true)
		}
		n.HideLabel = slices.Contains(p.Layout.HideTrafficLabels, n.Traffic)
		cache[id] = n
		if n.Traffic == "unknown" && !unknownNodes[id] {
			out.Summary.UnavailableNodes++
			unknownNodes[id] = true
		}
		return n, nil
	}
	type sourceKey struct {
		monitor  int64
		revision int64
		config   string
	}
	sourceKeys := map[sourceKey]string{}
	sourceCount := 0
	type source struct {
		m    *model.Monitor
		c    model.Check
		meta statusMeta
	}
	sources := map[int64]source{}
	for _, item := range p.Layout.Items {
		var via, dest *publicNode
		var err error
		if item.ViaID != 0 {
			color := statusItemColor(item.ViaColor, item.Color)
			if via = viaNodes[item.ViaID]; via == nil {
				viaCount++
				via, err = makeNode(item.ViaID, "v"+strconv.Itoa(viaCount), color, viaNodes)
				if err != nil {
					return out, err
				}
			} else if via.Color == "" {
				via.Color = color
			}
		}
		if item.DestinationID != 0 {
			color := statusItemColor(item.DestinationColor, item.Color)
			if dest = destNodes[item.DestinationID]; dest == nil {
				destCount++
				dest, err = makeNode(item.DestinationID, "d"+strconv.Itoa(destCount), color, destNodes)
				if err != nil {
					return out, err
				}
			} else if dest.Color == "" {
				dest.Color = color
			}
		}
		sk := sourceKey{item.MonitorID, item.SourceRevision, item.ConfigKey}
		svcKey, ok := sourceKeys[sk]
		if !ok {
			sourceCount++
			svcKey = "s" + strconv.Itoa(sourceCount)
			sourceKeys[sk] = svcKey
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
		service := publicService{Key: svcKey, Label: item.Label, Group: item.Group, Tags: publicStatusTags(item.Tags), Color: statusValidColor(item.Color), State: "unknown", Via: via, Destination: dest}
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
		if service.State == "down" {
			if incidentMonitors == nil {
				incidentMonitors, err = a.db.RecordedIncidentMonitors()
				if err != nil {
					return out, err
				}
			}
			service.Incident = incidentMonitors[item.MonitorID]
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
	split := statusPathTraffic(p.Layout.Items, infos)
	for i := range out.Items {
		item := p.Layout.Items[i]
		if item.DestinationID == 0 {
			continue
		}
		if item.ViaID != 0 {
			out.Items[i].TunnelTraffic = split.tunnel[statusPath{item.ViaID, item.DestinationID}]
		} else {
			out.Items[i].DirectTraffic = split.direct[item.DestinationID]
		}
	}
	return out, nil
}

type statusPath struct{ via, dest int64 }
type statusSplit struct {
	tunnel map[statusPath]string
	direct map[int64]string
}

// statusPathTraffic splits each destination's traffic into tunnel and direct shares.
// A tunnel's share is estimated from the intermediate agent's rate, weighted across
// the destinations it serves; the destination's remaining rate is direct.
func statusPathTraffic(items []model.StatusItem, nodes map[int64]statusAgentInfo) statusSplit {
	out := statusSplit{tunnel: map[statusPath]string{}, direct: map[int64]string{}}
	tunnelVias, viaDests, directDests, destinations := map[int64]map[int64]bool{}, map[int64]map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
	for _, item := range items {
		if item.DestinationID == 0 {
			continue
		}
		destinations[item.DestinationID] = true
		if item.ViaID == 0 {
			directDests[item.DestinationID] = true
			continue
		}
		if tunnelVias[item.DestinationID] == nil {
			tunnelVias[item.DestinationID] = map[int64]bool{}
		}
		tunnelVias[item.DestinationID][item.ViaID] = true
		if viaDests[item.ViaID] == nil {
			viaDests[item.ViaID] = map[int64]bool{}
		}
		viaDests[item.ViaID][item.DestinationID] = true
	}
	contrib := map[statusPath]float64{}
	knownVia := map[int64]bool{}
	for via, dests := range viaDests {
		info, ok := nodes[via]
		if !ok || !info.fresh {
			continue
		}
		knownVia[via] = true
		weights := map[int64]float64{}
		totalWeight := 0.0
		for dest := range dests {
			w := 1.0
			if di, ok := nodes[dest]; ok && di.fresh && di.rate() > 0 {
				w = di.rate()
			}
			weights[dest] = w
			totalWeight += w
		}
		for dest, w := range weights {
			contrib[statusPath{via, dest}] = info.rate() * w / totalWeight
		}
	}
	for dest := range destinations {
		di, ok := nodes[dest]
		vias := make([]int64, 0, len(tunnelVias[dest]))
		for via := range tunnelVias[dest] {
			vias = append(vias, via)
		}
		slices.Sort(vias)
		if !ok || !di.fresh || di.rates == nil {
			for _, via := range vias {
				out.tunnel[statusPath{via, dest}] = "unknown"
			}
			if directDests[dest] {
				out.direct[dest] = "unknown"
			}
			continue
		}
		rd, hasDirect := di.rate(), directDests[dest]
		if len(vias) == 0 {
			out.direct[dest] = trafficLevel(rd, di.ref, true)
			continue
		}
		ready := true
		for _, via := range vias {
			if !knownVia[via] {
				ready = false
			}
		}
		if !ready {
			for _, via := range vias {
				out.tunnel[statusPath{via, dest}] = "unknown"
			}
			if hasDirect {
				out.direct[dest] = "unknown"
			}
			continue
		}
		rawTotal := 0.0
		for _, via := range vias {
			rawTotal += contrib[statusPath{via, dest}]
		}
		if !hasDirect {
			for _, via := range vias {
				share := rd / float64(len(vias))
				if rawTotal > 0 {
					share = rd * contrib[statusPath{via, dest}] / rawTotal
				}
				out.tunnel[statusPath{via, dest}] = trafficLevel(share, di.ref, true)
			}
			continue
		}
		tunnelTotal := min(rd, rawTotal)
		out.direct[dest] = trafficLevel(rd-tunnelTotal, di.ref, true)
		for _, via := range vias {
			share := 0.0
			if rawTotal > 0 {
				share = tunnelTotal * contrib[statusPath{via, dest}] / rawTotal
			}
			out.tunnel[statusPath{via, dest}] = trafficLevel(share, di.ref, true)
		}
	}
	return out
}

// statusReference is called under the snapshot cache lock.
func (a *App) statusReference(id, now int64) (float64, error) {
	ref, ok := a.statusCache.references[id]
	if !ok || now-ref.at >= 60 {
		metrics, err := a.db.AgentMetrics(id, now-86400)
		if err != nil {
			return 0, err
		}
		rates := make([]float64, len(metrics))
		for i, m := range metrics {
			rates[i] = m.NetRx + m.NetTx
		}
		ref = cachedReference{now, trafficReference(rates)}
		a.statusCache.references[id] = ref
	}
	return ref.rate, nil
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
