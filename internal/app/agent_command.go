package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"pulse/internal/agentproto"
	"pulse/internal/model"
)

type agentCommandResult struct {
	AgentID       int64  `json:"agent_id"`
	Name          string `json:"name"`
	OK            bool   `json:"ok"`
	Error         string `json:"error,omitempty"`
	Sent          bool   `json:"sent,omitempty"`
	Message       string `json:"message,omitempty"`
	XrayAvailable bool   `json:"xray_available,omitempty"`
	XrayVersion   string `json:"xray_version,omitempty"`
}

func agentCommandForAction(action string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "restart":
		return agentproto.CommandRestart, true
	case "update":
		return agentproto.CommandUpdate, true
	case "xray_update":
		return agentproto.CommandXrayUpdate, true
	default:
		return "", false
	}
}

func (a *App) handleAgentCommand(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	command, ok := agentCommandForAction(action)
	if !ok {
		writeErr(w, http.StatusBadRequest, "عملیات ایجنت معتبر نیست")
		return
	}
	ag, err := a.db.GetAgent(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "دریافت سرور ناموفق بود")
		return
	}
	if ag == nil {
		writeErr(w, http.StatusNotFound, "سرور پیدا نشد")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), agentCommandTimeout(action))
	defer cancel()
	out, status := a.executeAgentCommand(ctx, *ag, action, command)
	if !out.OK {
		a.logFor("agent").Warn("agent command failed", "agent", ag.Name, "agent_id", ag.ID, "action", action, "error", out.Error)
		a.db.AddAudit("admin", "agent."+action+".failed", ag.Name+": "+out.Error)
		writeErr(w, status, out.Error)
		return
	}
	a.db.AddAudit("admin", "agent."+action, "فرمان "+action+" برای ایجنت "+ag.Name+" ارسال شد")
	a.logFor("agent").Info("agent command sent", "agent_id", id, "agent", ag.Name, "action", action)
	writeData(w, map[string]any{"sent": true, "action": action, "result": out})
}

func agentCommandTimeout(action string) time.Duration {
	if action == "xray_update" {
		return 4*time.Minute + 30*time.Second
	}
	return 20 * time.Second
}

func (a *App) executeAgentCommand(ctx context.Context, ag model.Agent, action, command string) (agentCommandResult, int) {
	out := agentCommandResult{AgentID: ag.ID, Name: ag.Name}
	if ctx.Err() != nil {
		out.Error = ctx.Err().Error()
		return out, http.StatusRequestTimeout
	}
	sess := a.links.get(ag.ID)
	if sess == nil {
		out.Error = "اتصال زندهٔ ایجنت برقرار نیست؛ ابتدا اتصال را بررسی کنید"
		return out, http.StatusConflict
	}
	if action == "xray_update" {
		if !sess.supportsCommand(agentproto.CommandXrayUpdate) {
			out.Error = "نسخهٔ ایجنت قدیمی است و از به‌روزرسانی Xray پشتیبانی نمی‌کند؛ ابتدا ایجنت را به‌روزرسانی کنید"
			return out, http.StatusConflict
		}
		res, err := sess.runCommand(ctx, &agentproto.PanelCommand{
			Type: command, Version: "latest",
		})
		if err != nil {
			out.Error = "به‌روزرسانی Xray روی ایجنت ناموفق بود: " + err.Error()
			return out, http.StatusBadGateway
		}
		out.XrayAvailable = res.XrayAvailable
		out.XrayVersion = res.XrayVersion
		out.Message = res.Message
		if !res.OK {
			out.Error = res.Error
			if strings.TrimSpace(out.Error) == "" {
				out.Error = "به‌روزرسانی Xray روی ایجنت ناموفق بود"
			}
			return out, http.StatusBadGateway
		}
		out.OK = true
		out.Sent = true
		return out, http.StatusOK
	}
	if err := sess.sendCommand(&agentproto.PanelCommand{Type: command}); err != nil {
		out.Error = "ارسال فرمان به ایجنت ناموفق بود: " + err.Error()
		return out, http.StatusBadGateway
	}
	out.OK = true
	out.Sent = true
	return out, http.StatusOK
}

func (a *App) handleBulkAgentCommand(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action   string  `json:"action"`
		AgentIDs []int64 `json:"agent_ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	command, ok := agentCommandForAction(action)
	if !ok {
		writeErr(w, http.StatusBadRequest, "عملیات ایجنت معتبر نیست")
		return
	}
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(body.AgentIDs))
	for _, id := range body.AgentIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		writeErr(w, http.StatusBadRequest, "حداقل یک سرور را انتخاب کنید")
		return
	}
	if len(ids) > 500 {
		writeErr(w, http.StatusBadRequest, "تعداد سرورهای انتخاب‌شده بیش از حد مجاز است")
		return
	}

	results := make([]agentCommandResult, len(ids))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, id := range ids {
		if r.Context().Err() != nil {
			results[i] = agentCommandResult{AgentID: id, Error: r.Context().Err().Error()}
			continue
		}
		ag, err := a.db.GetAgent(id)
		if err != nil {
			results[i] = agentCommandResult{AgentID: id, OK: false, Error: "دریافت اطلاعات سرور ناموفق بود"}
			continue
		}
		if ag == nil {
			results[i] = agentCommandResult{AgentID: id, OK: false, Error: "سرور پیدا نشد"}
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(index int, ag model.Agent) {
			defer wg.Done()
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(r.Context(), agentCommandTimeout(action))
			defer cancel()
			out, _ := a.executeAgentCommand(ctx, ag, action, command)
			results[index] = out
		}(i, *ag)
	}
	wg.Wait()

	succeeded := 0
	for _, res := range results {
		if res.OK {
			succeeded++
		} else {
			a.logFor("agent").Warn("bulk agent command failed", "agent_id", res.AgentID, "agent", res.Name, "action", action, "error", res.Error)
		}
	}
	failed := len(results) - succeeded
	summary := fmt.Sprintf("%s: %d/%d succeeded", action, succeeded, len(results))
	a.db.AddAudit("admin", "agent.bulk", summary)
	a.logFor("agent").Info("bulk agent command", "action", action, "total", len(results), "succeeded", succeeded, "failed", failed)
	writeData(w, map[string]any{
		"action":    action,
		"total":     len(results),
		"succeeded": succeeded,
		"failed":    failed,
		"results":   results,
	})
}
