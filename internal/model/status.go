package model

// StatusPage is private configuration. Public responses have their own types.
type StatusPage struct {
	ID        int64        `json:"id"`
	Revision  int64        `json:"revision"`
	Slug      string       `json:"slug"`
	Title     string       `json:"title"`
	Language  string       `json:"language"`
	Published bool         `json:"published"`
	Layout    StatusLayout `json:"layout"`
}

type StatusLayout struct {
	HideLatency          bool             `json:"hide_latency,omitempty"`
	HideTrafficLabels    []string         `json:"hide_traffic_labels,omitempty"`
	TrafficAgentIDs      []int64          `json:"traffic_agent_ids,omitempty"`
	ShowDestinationRates bool             `json:"show_destination_rates,omitempty"`
	DisableZoom          bool             `json:"disable_zoom,omitempty"`
	Items                []StatusItem     `json:"items"`
	Nodes                map[int64]string `json:"nodes"`
	Hours                []int            `json:"hours"`
	History              []StatusHistory  `json:"history"`
}

type StatusItem struct {
	Group            string   `json:"group"`
	Tags             []string `json:"tags,omitempty"`
	Color            string   `json:"color,omitempty"`
	ViaColor         *string  `json:"via_color,omitempty"`
	DestinationColor *string  `json:"destination_color,omitempty"`
	Label            string   `json:"label"`
	MonitorID        int64    `json:"monitor_id"`
	SourceRevision   int64    `json:"source_revision"`
	ConfigKey        string   `json:"config_key"`
	ShowLatency      bool     `json:"show_latency"`
	ViaID            int64    `json:"via_id"`
	DestinationID    int64    `json:"destination_id"`
}

type StatusHistory struct {
	Group          string   `json:"group,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Color          string   `json:"color,omitempty"`
	Label          string   `json:"label"`
	MonitorID      int64    `json:"monitor_id"`
	SourceRevision int64    `json:"source_revision"`
	AgentID        int64    `json:"agent_id"`
	WholeProxy     bool     `json:"whole_proxy"`
}
