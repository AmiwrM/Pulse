package app

import (
	"strings"
	"testing"

	"pulse/internal/config"
	"pulse/internal/model"
)

func TestNotifyChannelTemplatesLanguageAndVariables(t *testing.T) {
	conf := &config.Settings{
		Timezone:              "UTC",
		NotifyLanguage:        "en",
		PublicBaseURL:         "https://status.example.com",
		NotifyTitleTemplate:   "{emoji} {title}",
		NotifyBodyTemplate:    "global {monitor}",
		TelegramTitleTemplate: "TG {severity} {channel}",
		TelegramBodyTemplate:  "<b>{monitor}</b>\n{reason}\n<a href=\"{link}\">{date}</a> ({count})",
	}
	mon := &model.Monitor{Name: "A & <B>", Type: "proxy", Status: "down", LastError: "bad <script>"}
	ev := notifyEvent{
		Trigger: "down", Monitor: mon,
		Extra: map[string]any{"failed_configs": "DE-1: timeout\nUS-2: refused"},
	}
	base := notifyMessage{Title: "Service Down: A & <B>", Plain: "plain", HTML: "<b>plain</b>", Link: "/#/monitors"}
	rendered := renderNotifyMessage(conf, ev, "telegram", base)
	if !strings.Contains(rendered.Title, "critical") || !strings.Contains(rendered.Title, "telegram") {
		t.Fatalf("title template variables missing: %q", rendered.Title)
	}
	if strings.Contains(rendered.HTML, "<script>") || !strings.Contains(rendered.HTML, "bad &lt;script&gt;") {
		t.Fatalf("telegram HTML placeholder was not escaped: %q", rendered.HTML)
	}
	if !strings.Contains(rendered.HTML, "<b>A &amp; &lt;B&gt;</b>") {
		t.Fatalf("telegram markup or monitor escaping wrong: %q", rendered.HTML)
	}
	for _, want := range []string{"https://status.example.com/#/monitors", "(2)", "<a href="} {
		if !strings.Contains(rendered.HTML, want) {
			t.Fatalf("rendered HTML missing %q: %q", want, rendered.HTML)
		}
	}
	if strings.Contains(rendered.Plain, "<b>") || !strings.Contains(rendered.Plain, "A & <B>") {
		t.Fatalf("plain render wrong: %q", rendered.Plain)
	}

	// A channel without its own template must fall back to the global template.
	webhook := renderNotifyMessage(conf, ev, "webhook", base)
	if webhook.HTML != "global A &amp; &lt;B&gt;" {
		t.Fatalf("webhook fallback template failed: %q", webhook.HTML)
	}
}

func TestBuildMessageEnglishLanguage(t *testing.T) {
	conf := &config.Settings{Timezone: "UTC", NotifyLanguage: "en"}
	mon := &model.Monitor{Name: "Main", Target: "https://example.com", Type: "http", Status: "down", LastError: "timeout"}
	msg := (&App{}).buildMessage(notifyEvent{Trigger: "down", Monitor: mon}, conf)
	if !strings.Contains(msg.Title, "Service Down") || !strings.Contains(msg.Plain, "unreachable") || !strings.Contains(msg.HTML, "Service Down") {
		t.Fatalf("English monitor message was not localized: %+v", msg)
	}
	if strings.Contains(msg.Title+msg.Plain+msg.HTML, "قطع سرویس") {
		t.Fatalf("English message leaked Persian text: %+v", msg)
	}
	ag := &model.Agent{Name: "vps-1", Hostname: "vps-1", LastSeen: 1700000000}
	agentMsg := (&App{}).buildMessage(notifyEvent{Trigger: "agent_offline", Agent: ag}, conf)
	if !strings.Contains(agentMsg.Title, "Agent Offline") || !strings.Contains(agentMsg.Plain, "was lost") {
		t.Fatalf("English agent message was not localized: %+v", agentMsg)
	}
}

func TestNotifyPlaceholderRecoveryEnglishFallback(t *testing.T) {
	conf := &config.Settings{Timezone: "UTC", NotifyLanguage: "en", NotifyBodyTemplate: "reason={reason}"}
	mon := &model.Monitor{Name: "Main", Status: "up"}
	_, plain, _ := applyNotifyTemplate(conf, notifyEvent{Trigger: "up", Monitor: mon}, "Recovered", "Main is reachable again", "<b>ok</b>")
	if !strings.Contains(plain, "Service is healthy again") {
		t.Fatalf("English recovery fallback missing: %q", plain)
	}
}

func TestValidateSettingsNotificationLimits(t *testing.T) {
	s := &config.Settings{
		Timezone: "UTC", NotifyLanguage: "de",
		NotifyTitleTemplate: "{emoji} {title}", NotifyBodyTemplate: "{monitor}",
	}
	if err := validateSettings(s); err == nil {
		t.Fatal("invalid notification language must be rejected")
	}
	s.NotifyLanguage = "en"
	if err := validateSettings(s); err != nil {
		t.Fatalf("valid settings rejected: %v", err)
	}
	// Per-channel template limits are enforced individually.
	s.TelegramTitleTemplate = strings.Repeat("x", 201)
	if err := validateSettings(s); err == nil {
		t.Fatal("overlong channel title must be rejected")
	}
}
