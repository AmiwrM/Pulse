package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pulse/internal/agentproto"
)

func TestExecuteAgentXrayUpdateWaitsForCommandResult(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var sess *agentSession
	sess = a.newAgentSession(ctx, ag, "gRPC", "127.0.0.1", func(cmd *agentproto.PanelCommand) error {
		if cmd.Type == agentproto.CommandXrayUpdate {
			go func() {
				time.Sleep(5 * time.Millisecond)
				sess.handleEvent(&agentproto.AgentEvent{
					Type: agentproto.EventCommandResult,
					Command: &agentproto.CommandResult{
						RequestID: cmd.RequestID, Command: cmd.Type, OK: true,
						XrayAvailable: true, XrayVersion: "26.12.1", Message: "updated",
					},
				})
			}()
		}
		return nil
	}, nil)
	sess.hello = agentproto.Hello{CanCheck: true, Commands: []string{agentproto.CommandXrayUpdate}}
	a.links.register(sess)

	res, status := a.executeAgentCommand(context.Background(), *ag, "xray_update", agentproto.CommandXrayUpdate)
	if status != http.StatusOK || !res.OK || res.XrayVersion != "26.12.1" {
		t.Fatalf("unexpected xray update result: status=%d result=%+v", status, res)
	}
}

func TestExecuteAgentXrayUpdateRejectsOldAgent(t *testing.T) {
	a, ag, _ := newLinkTestApp(t)
	sess := a.newAgentSession(context.Background(), ag, "gRPC", "127.0.0.1", func(*agentproto.PanelCommand) error { return nil }, nil)
	// Old agents have no Commands capability list.
	sess.hello = agentproto.Hello{CanCheck: true}
	a.links.register(sess)
	res, status := a.executeAgentCommand(context.Background(), *ag, "xray_update", agentproto.CommandXrayUpdate)
	if status != http.StatusConflict || res.OK || !strings.Contains(res.Error, "قدیمی") {
		t.Fatalf("old agent should be rejected: status=%d result=%+v", status, res)
	}
}

func TestHandleBulkAgentCommandResultsAndAudit(t *testing.T) {
	a, live, _ := newLinkTestApp(t)
	offline, _, err := a.db.CreateAgent("offline-probe")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var sess *agentSession
	sess = a.newAgentSession(ctx, live, "gRPC", "127.0.0.1", func(cmd *agentproto.PanelCommand) error {
		if cmd.Type == agentproto.CommandXrayUpdate {
			go func() {
				time.Sleep(5 * time.Millisecond)
				sess.handleEvent(&agentproto.AgentEvent{
					Type: agentproto.EventCommandResult,
					Command: &agentproto.CommandResult{
						RequestID: cmd.RequestID, Command: cmd.Type, OK: true,
						XrayAvailable: true, XrayVersion: "26.12.1",
					},
				})
			}()
		}
		return nil
	}, nil)
	sess.hello = agentproto.Hello{CanCheck: true, Commands: []string{agentproto.CommandRestart, agentproto.CommandUpdate, agentproto.CommandXrayUpdate}}
	a.links.register(sess)

	body := `{"action":"xray_update","agent_ids":[` + jsonInt(live.ID) + `,` + jsonInt(offline.ID) + `,` + jsonInt(live.ID) + `]}`
	req := httptest.NewRequest(http.MethodPost, "/api/agents/bulk-command", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.handleBulkAgentCommand(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk status=%d body=%s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Total     int                  `json:"total"`
			Succeeded int                  `json:"succeeded"`
			Failed    int                  `json:"failed"`
			Results   []agentCommandResult `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || envelope.Data.Total != 2 || envelope.Data.Succeeded != 1 || envelope.Data.Failed != 1 {
		t.Fatalf("unexpected bulk response: %+v", envelope)
	}
	if len(envelope.Data.Results) != 2 || !envelope.Data.Results[0].OK || envelope.Data.Results[1].OK {
		t.Fatalf("unexpected per-agent results: %+v", envelope.Data.Results)
	}
	audit, err := a.db.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range audit {
		if item.Action == "agent.bulk" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("bulk audit entry was not recorded: %+v", audit)
	}
}

func jsonInt(v int64) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
