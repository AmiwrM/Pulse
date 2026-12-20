package app

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"

	"pulse/internal/config"
	"pulse/internal/model"
	"pulse/internal/notify"
	"pulse/internal/util"
)

type notifyEvent struct {
	Trigger string
	Monitor *model.Monitor
	Agent   *model.Agent
	Force   bool
	Value   float64
	Extra   map[string]any
}

type notifyMessage struct {
	Title string
	Plain string
	HTML  string
	Link  string
}

func triggerSeverity(trigger string) string {
	switch trigger {
	case "down", "agent_offline":
		return "critical"
	case "up":
		return "success"
	case "degraded", "cert_expiring", "dns_mismatch", "cpu_high", "ram_high", "disk_high":
		return "warning"
	}
	return "info"
}

// Keep monitor credentials, request headers, subscription links, private
// agent notes and peer details out of notification channels.
func publicEvent(ev notifyEvent) notifyEvent {
	if m := ev.Monitor; m != nil {
		ev.Monitor = &model.Monitor{
			ID: m.ID, Name: m.Name, Type: m.Type, Target: util.PublicTarget(m.Target),
			Group: m.Group, Status: m.Status, LastError: m.LastError, LastCheckedAt: m.LastCheckedAt,
			LastLatencyMS: m.LastLatencyMS, LastStatusCode: m.LastStatusCode, SSLExpiresAt: m.SSLExpiresAt,
			DownSince: m.DownSince, ProbeAgentID: m.ProbeAgentID,
		}
	}
	if ag := ev.Agent; ag != nil {
		ev.Agent = &model.Agent{
			ID: ag.ID, Name: ag.Name, Hostname: ag.Hostname, LastSeen: ag.LastSeen,
			CPUPct: ag.CPUPct, RAMPct: ag.RAMPct, DiskPct: ag.DiskPct,
		}
	}
	return ev
}

func (a *App) dispatchEvent(ctx context.Context, ev notifyEvent) bool {
	ev = publicEvent(ev)
	if ev.Trigger == "" {
		return false
	}
	rules, err := a.db.ListRules()
	if err != nil {
		return false
	}
	conf := a.config()
	now := nowUnix()
	pushSender := a.pushSender()

	var pushSubs []model.PushSub
	pushLoaded := false
	loadPush := func() []model.PushSub {
		if !pushLoaded {
			pushSubs, _ = a.db.ListPushSubs()
			pushLoaded = true
		}
		return pushSubs
	}

	processedAny := false
	sentAny := false
	quiet := inQuietHours(conf, time.Now())
	critical := ev.Trigger == "down" || ev.Trigger == "agent_offline"
	if quiet && !(critical && conf.QuietAllowCritical) {
		return false
	}

	for _, rule := range rules {
		if !rule.Enabled || rule.Trigger != ev.Trigger {
			continue
		}
		if ev.Monitor != nil && rule.MonitorID != 0 && rule.MonitorID != ev.Monitor.ID {
			continue
		}
		if ev.Agent != nil && rule.MonitorID != 0 {
			continue
		}
		if !thresholdPass(rule, ev) {
			continue
		}
		entityKey := ruleEntityKey(rule, ev)
		channels := a.expandChannels(rule.Channels, conf, len(loadPush()) > 0)
		if len(channels) == 0 {
			continue
		}
		// Agent reports can arrive every second while delivery is in flight.
		// Reserve the cooldown before making network requests.
		a.notifyMu.Lock()
		start := time.Now()
		if !ev.Force && rule.CooldownSec > 0 && start.Before(a.notifyUntil[entityKey]) {
			a.notifyMu.Unlock()
			continue
		}
		until := start.Add(time.Duration(rule.CooldownSec) * time.Second)
		a.notifyUntil[entityKey] = until
		a.notifyMu.Unlock()
		base := a.buildMessage(ev, conf)
		severity := triggerSeverity(ev.Trigger)
		processedAny = true
		sentThisRule := false

		for _, channel := range channels {
			rendered := renderNotifyMessage(conf, ev, channel, base)
			var sendErr error
			switch channel {
			case "telegram":
				sendErr = notify.SendTelegram(ctx, conf.TelegramToken, conf.TelegramChatID, rendered.HTML)
				a.logNotification(&model.NotificationLog{
					At: now, Channel: "telegram", RuleName: rule.Name, Event: ev.Trigger,
					Title: rendered.Title, Body: rendered.Plain, OK: sendErr == nil, Error: errString(sendErr),
				})
			case "webpush":
				subs := loadPush()
				if len(subs) == 0 {
					if notifyLanguage(conf) == "en" {
						sendErr = fmt.Errorf("no browser is subscribed to Web Push")
					} else {
						sendErr = fmt.Errorf("هیچ مرورگری برای Web Push ثبت نشده است")
					}
				} else {
					okCount := 0
					var lastErr error
					for _, sub := range subs {
						err := pushSender.SendPush(ctx, sub, rendered.Title, pushBody(rendered.Plain), "pulse-"+ev.Trigger+"-"+eventID(ev), base.Link)
						if err == notify.ErrGone {
							_ = a.db.DeletePushSub(sub.Endpoint)
							continue
						}
						if err != nil {
							lastErr = err
						} else {
							okCount++
						}
					}
					if okCount == 0 {
						sendErr = lastErr
						if sendErr == nil {
							if notifyLanguage(conf) == "en" {
								sendErr = fmt.Errorf("delivery to every browser failed")
							} else {
								sendErr = fmt.Errorf("ارسال به هیچ مرورگری موفق نبود")
							}
						}
					}
				}
				a.logNotification(&model.NotificationLog{
					At: now, Channel: "webpush", RuleName: rule.Name, Event: ev.Trigger,
					Title: rendered.Title, Body: rendered.Plain, OK: sendErr == nil, Error: errString(sendErr),
				})
			case "webhook":
				payload := map[string]any{
					"event": ev.Trigger, "severity": severity, "title": rendered.Title, "body": rendered.Plain,
					"at": now, "value": ev.Value, "monitor": ev.Monitor, "agent": ev.Agent,
				}
				sendErr = notify.SendWebhook(ctx, conf.WebhookURL, conf.WebhookSecret, payload)
				a.logNotification(&model.NotificationLog{
					At: now, Channel: "webhook", RuleName: rule.Name, Event: ev.Trigger,
					Title: rendered.Title, Body: rendered.Plain, OK: sendErr == nil, Error: errString(sendErr),
				})
			}
			if sendErr == nil {
				sentThisRule = true
			}
		}
		if sentThisRule {
			_ = a.db.MarkRuleFired(rule.ID, now)
			sentAny = true
		} else if retry := time.Now().Add(30 * time.Second); retry.Before(until) {
			// A failed delivery should not suppress the next report for hours.
			a.notifyMu.Lock()
			if a.notifyUntil[entityKey] == until {
				a.notifyUntil[entityKey] = retry
			}
			a.notifyMu.Unlock()
		}
	}
	if processedAny {
		if sentAny && ev.Monitor != nil {
			_ = a.db.UpdateMonitorNotified(ev.Monitor.ID, now)
		}
		a.hub.broadcast("notification.sent", map[string]any{"event": ev.Trigger, "sent": sentAny})
	}
	return sentAny
}

func (a *App) expandChannels(ruleChannels []string, conf *config.Settings, hasPushSubs bool) []string {
	set := map[string]bool{}
	add := func(c string) {
		switch c {
		case "telegram":
			if conf.TelegramEnabled && conf.TelegramToken != "" && conf.TelegramChatID != "" {
				set[c] = true
			}
		case "webpush":
			if conf.WebPushEnabled && conf.VAPIDPublic != "" && hasPushSubs {
				set[c] = true
			}
		case "webhook":
			if strings.TrimSpace(conf.WebhookURL) != "" {
				set[c] = true
			}
		}
	}
	for _, ch := range ruleChannels {
		ch = strings.ToLower(strings.TrimSpace(ch))
		if ch == "all" {
			add("telegram")
			add("webpush")
			add("webhook")
			continue
		}
		add(ch)
	}
	out := []string{}
	for _, c := range []string{"telegram", "webpush", "webhook"} {
		if set[c] {
			out = append(out, c)
		}
	}
	return out
}

func ruleEntityKey(rule model.Rule, ev notifyEvent) string {
	entity := "global"
	if ev.Monitor != nil {
		entity = "m" + fmt.Sprint(ev.Monitor.ID)
	} else if ev.Agent != nil {
		entity = "a" + fmt.Sprint(ev.Agent.ID)
	}
	return fmt.Sprintf("%d:%s:%s", rule.ID, ev.Trigger, entity)
}

func thresholdPass(rule model.Rule, ev notifyEvent) bool {
	switch ev.Trigger {
	case "cert_expiring":
		if ev.Value <= 0 {
			return false
		}
		if rule.Threshold > 0 {
			return ev.Value <= rule.Threshold
		}
		return ev.Value <= 14
	case "cpu_high", "ram_high", "disk_high":
		th := rule.Threshold
		if th <= 0 {
			th = 90
		}
		return ev.Value >= th
	}
	return true
}

func notifyLanguage(conf *config.Settings) string {
	if conf != nil && strings.EqualFold(strings.TrimSpace(conf.NotifyLanguage), "en") {
		return "en"
	}
	return "fa"
}

func (a *App) buildMessage(ev notifyEvent, conf *config.Settings) notifyMessage {
	loc := loadLocation(conf.Timezone)
	stamp := util.FormatDateTime(nowUnix(), loc)
	en := notifyLanguage(conf) == "en"
	msg := notifyMessage{Link: "/#/dashboard"}
	if en {
		msg.Link = "/#/dashboard"
	}

	if ev.Monitor != nil {
		m := ev.Monitor
		msg.Link = "/#/monitors"
		name := html.EscapeString(m.Name)
		target := html.EscapeString(m.Target)
		errText := html.EscapeString(truncateRunes(m.LastError, 240))
		typeLabel := monitorTypeLabelLang(m.Type, notifyLanguage(conf))
		status := statusLabelLang(m.Status, notifyLanguage(conf))
		switch ev.Trigger {
		case "down":
			if en {
				msg.Title = "🔴 Service Down: " + m.Name
				msg.Plain = fmt.Sprintf("%s (%s) is unreachable.\nTarget: %s\nStatus: %s\nError: %s\nTime: %s",
					m.Name, typeLabel, m.Target, status, fallback(m.LastError, "No details"), stamp)
				msg.HTML = fmt.Sprintf("🔴 <b>Service Down</b>\n\n<b>%s</b>\n🎯 Type: %s\n🌐 Target: <code>%s</code>\n📄 Error: %s\n🕒 %s",
					name, typeLabel, target, errText, stamp)
			} else {
				msg.Title = "🔴 قطع سرویس: " + m.Name
				msg.Plain = fmt.Sprintf("%s (%s) از دسترس خارج شد.\nهدف: %s\nوضعیت: %s\nخطا: %s\nزمان: %s",
					m.Name, typeLabel, m.Target, status, fallback(m.LastError, "بدون جزئیات"), stamp)
				msg.HTML = fmt.Sprintf("🔴 <b>قطع سرویس</b>\n\n<b>%s</b>\n🎯 نوع: %s\n🌐 هدف: <code>%s</code>\n📄 خطا: %s\n🕒 %s",
					name, typeLabel, target, errText, stamp)
			}
		case "up":
			dur := ""
			if ev.Extra != nil {
				if sec, ok := ev.Extra["down_sec"].(int64); ok && sec > 0 {
					if en {
						dur = "\n⏳ Downtime: " + humanDurationLang(sec, true)
					} else {
						dur = "\n⏳ مدت قطعی: " + util.HumanDuration(sec)
					}
				}
			}
			if en {
				msg.Title = "🟢 Service Recovered: " + m.Name
				msg.Plain = fmt.Sprintf("%s is reachable again.\nTarget: %s%s\nTime: %s", m.Name, m.Target, stripTags(dur), stamp)
				msg.HTML = fmt.Sprintf("🟢 <b>Service Recovered</b>\n\n<b>%s</b>\n🌐 Target: <code>%s</code>%s\n🕒 %s",
					name, target, dur, stamp)
			} else {
				msg.Title = "🟢 بازیابی سرویس: " + m.Name
				msg.Plain = fmt.Sprintf("%s دوباره در دسترس است.\nهدف: %s%s\nزمان: %s", m.Name, m.Target, stripTags(dur), stamp)
				msg.HTML = fmt.Sprintf("🟢 <b>بازیابی سرویس</b>\n\n<b>%s</b>\n🌐 هدف: <code>%s</code>%s\n🕒 %s",
					name, target, dur, stamp)
			}
		case "degraded":
			warn := ""
			if ev.Extra != nil {
				if v, ok := ev.Extra["warn"].(string); ok {
					warn = v
				}
			}
			if warn == "" {
				warn = m.LastError
			}
			if en {
				msg.Title = "🟡 Service Warning: " + m.Name
				msg.Plain = fmt.Sprintf("%s is in a warning state.\nTarget: %s\nReason: %s\nTime: %s",
					m.Name, m.Target, fallback(warn, "No details"), stamp)
				msg.HTML = fmt.Sprintf("🟡 <b>Service Warning</b>\n\n<b>%s</b>\n🌐 Target: <code>%s</code>\n📄 Reason: %s\n🕒 %s",
					name, target, html.EscapeString(truncateRunes(warn, 500)), stamp)
			} else {
				msg.Title = "🟡 هشدار سرویس: " + m.Name
				msg.Plain = fmt.Sprintf("%s در وضعیت هشدار است.\nهدف: %s\nدلیل: %s\nزمان: %s",
					m.Name, m.Target, fallback(warn, "بدون جزئیات"), stamp)
				msg.HTML = fmt.Sprintf("🟡 <b>هشدار سرویس</b>\n\n<b>%s</b>\n🌐 هدف: <code>%s</code>\n📄 دلیل: %s\n🕒 %s",
					name, target, html.EscapeString(truncateRunes(warn, 500)), stamp)
			}
		case "cert_expiring":
			days := int(ev.Value)
			if en {
				msg.Title = fmt.Sprintf("📜 SSL certificate for %s is expiring", m.Name)
				msg.Plain = fmt.Sprintf("The SSL certificate for %s expires in %d days.\nTarget: %s\nTime: %s", m.Name, days, m.Target, stamp)
				msg.HTML = fmt.Sprintf("📜 <b>Certificate Expiry Warning</b>\n\n<b>%s</b>\n🌐 %s\n⏳ <b>%d days</b> until expiry\n🕒 %s",
					name, target, days, stamp)
			} else {
				msg.Title = fmt.Sprintf("📜 گواهی SSL %s رو به انقضاست", m.Name)
				msg.Plain = fmt.Sprintf("گواهی SSL %s تا %s روز دیگر منقضی می‌شود.\nهدف: %s\nزمان: %s", m.Name, util.FaDigits(fmt.Sprint(days)), m.Target, stamp)
				msg.HTML = fmt.Sprintf("📜 <b>هشدار انقضای گواهی</b>\n\n<b>%s</b>\n🌐 %s\n⏳ <b>%s روز</b> تا انقضا\n🕒 %s",
					name, target, util.FaDigits(fmt.Sprint(days)), util.FaDigits(stamp))
			}
		case "dns_mismatch":
			missing := ""
			if ev.Extra != nil {
				if v, ok := ev.Extra["missing"]; ok {
					if b, err := json.Marshal(v); err == nil {
						missing = string(b)
					}
				}
			}
			if en {
				msg.Title = "🌐 DNS Record Changed: " + m.Name
				msg.Plain = fmt.Sprintf("The DNS record for %s does not match the expected value.\nMissing value: %s\nTime: %s", m.Target, missing, stamp)
				msg.HTML = fmt.Sprintf("🌐 <b>DNS Record Mismatch</b>\n\n<b>%s</b>\n🌐 %s\n📄 Missing value: <code>%s</code>\n🕒 %s",
					name, target, html.EscapeString(missing), stamp)
			} else {
				msg.Title = "🌐 تغییر رکورد DNS: " + m.Name
				msg.Plain = fmt.Sprintf("رکورد DNS %s با مقدار انتظار مطابقت ندارد.\nمقدار ناموجود: %s\nزمان: %s", m.Target, missing, stamp)
				msg.HTML = fmt.Sprintf("🌐 <b>اختلاف رکورد DNS</b>\n\n<b>%s</b>\n🌐 %s\n📄 مقدار ناموجود: <code>%s</code>\n🕒 %s",
					name, target, html.EscapeString(missing), stamp)
			}
		case "cpu_high", "ram_high", "disk_high":
			label := resourceLabel(ev.Trigger, notifyLanguage(conf))
			if en {
				msg.Title = fmt.Sprintf("⚠️ High %s usage: %s", label, m.Name)
				msg.Plain = fmt.Sprintf("%s usage on %s reached %.1f%%.\nTime: %s", label, m.Name, ev.Value, stamp)
				msg.HTML = fmt.Sprintf("⚠️ <b>High %s Usage</b>\n\n<b>%s</b>\n📈 Value: <b>%.1f%%</b>\n🕒 %s",
					label, name, ev.Value, stamp)
			} else {
				msg.Title = fmt.Sprintf("⚠️ مصرف بالای %s: %s", label, m.Name)
				msg.Plain = fmt.Sprintf("مصرف %s در %s به %s درصد رسیده است.\nزمان: %s", label, m.Name, util.FaDigits(fmt.Sprintf("%.1f", ev.Value)), stamp)
				msg.HTML = fmt.Sprintf("⚠️ <b>مصرف بالای %s</b>\n\n<b>%s</b>\n📈 مقدار: <b>%s٪</b>\n🕒 %s",
					label, name, util.FaDigits(fmt.Sprintf("%.1f", ev.Value)), util.FaDigits(stamp))
			}
			msg.Link = "/#/servers"
		default:
			if en {
				msg.Title = "Event " + m.Name
			} else {
				msg.Title = "رویداد " + m.Name
			}
			msg.Plain = fmt.Sprintf("%s — %s", m.Name, m.Target)
			msg.HTML = fmt.Sprintf("<b>%s</b>\n%s", name, target)
		}
		return msg
	}

	if ev.Agent != nil {
		ag := ev.Agent
		msg.Link = "/#/servers"
		name := html.EscapeString(ag.Name)
		lastSeen := util.FormatDateTime(ag.LastSeen, loc)
		switch ev.Trigger {
		case "agent_offline":
			if en {
				msg.Title = "📡 Agent Offline: " + ag.Name
				msg.Plain = fmt.Sprintf("Connection to server %s was lost.\nLast report: %s\nHost: %s", ag.Name, lastSeen, ag.Hostname)
				msg.HTML = fmt.Sprintf("📡 <b>Agent Disconnected</b>\n\n<b>%s</b>\n🖥 %s\n🕒 Last report: %s",
					name, html.EscapeString(ag.Hostname), lastSeen)
			} else {
				msg.Title = "📡 ایجنت آفلاین شد: " + ag.Name
				msg.Plain = fmt.Sprintf("ارتباط سرور %s قطع شده است.\nآخرین گزارش: %s\nهاست: %s", ag.Name, lastSeen, ag.Hostname)
				msg.HTML = fmt.Sprintf("📡 <b>قطع ارتباط ایجنت</b>\n\n<b>%s</b>\n🖥 %s\n🕒 آخرین گزارش: %s",
					name, html.EscapeString(ag.Hostname), util.FaDigits(lastSeen))
			}
		case "cpu_high", "ram_high", "disk_high":
			label := resourceLabel(ev.Trigger, notifyLanguage(conf))
			if en {
				msg.Title = fmt.Sprintf("⚠️ High %s usage: %s", label, ag.Name)
				msg.Plain = fmt.Sprintf("%s usage on server %s reached %.1f%%.", label, ag.Name, ev.Value)
				msg.HTML = fmt.Sprintf("⚠️ <b>High %s Usage</b>\n\n<b>%s</b>\n🖥 %s\n📈 <b>%.1f%%</b>\n🕒 %s",
					label, name, html.EscapeString(ag.Hostname), ev.Value, stamp)
			} else {
				msg.Title = fmt.Sprintf("⚠️ مصرف بالای %s: %s", label, ag.Name)
				msg.Plain = fmt.Sprintf("مصرف %s سرور %s به %s درصد رسید.", label, ag.Name, util.FaDigits(fmt.Sprintf("%.1f", ev.Value)))
				msg.HTML = fmt.Sprintf("⚠️ <b>مصرف بالای %s</b>\n\n<b>%s</b>\n🖥 %s\n📈 <b>%s٪</b>\n🕒 %s",
					label, name, html.EscapeString(ag.Hostname), util.FaDigits(fmt.Sprintf("%.1f", ev.Value)), util.FaDigits(stamp))
			}
		default:
			if en {
				msg.Title = "Server event " + ag.Name
			} else {
				msg.Title = "رویداد سرور " + ag.Name
			}
			msg.Plain = ag.Name + " — " + ag.Hostname
			msg.HTML = html.EscapeString(msg.Plain)
		}
	}
	return msg
}

func applyNotifyTemplate(conf *config.Settings, ev notifyEvent, title, plain, htmlBody string) (string, string, string) {
	base := notifyMessage{Title: title, Plain: plain, HTML: htmlBody, Link: "/#/dashboard"}
	rendered := renderNotifyMessage(conf, ev, "", base)
	return rendered.Title, rendered.Plain, rendered.HTML
}

func channelTemplates(conf *config.Settings, channel string) (string, string) {
	var title, body string
	if conf != nil {
		switch channel {
		case "telegram":
			title, body = conf.TelegramTitleTemplate, conf.TelegramBodyTemplate
		case "webpush":
			title, body = conf.PushTitleTemplate, conf.PushBodyTemplate
		case "webhook":
			title, body = conf.WebhookTitleTemplate, conf.WebhookBodyTemplate
		}
		if strings.TrimSpace(title) == "" {
			title = conf.NotifyTitleTemplate
		}
		if strings.TrimSpace(body) == "" {
			body = conf.NotifyBodyTemplate
		}
	}
	return title, body
}

func renderNotifyMessage(conf *config.Settings, ev notifyEvent, channel string, base notifyMessage) notifyMessage {
	titleTpl, bodyTpl := channelTemplates(conf, channel)
	if strings.TrimSpace(titleTpl) == "" && strings.TrimSpace(bodyTpl) == "" {
		return base
	}
	values := notifyPlaceholders(conf, ev, channel, base)
	if strings.Contains(titleTpl, "{emoji}") || strings.Contains(bodyTpl, "{emoji}") {
		values["{title}"] = strings.TrimPrefix(base.Title, values["{emoji}"]+" ")
	}
	titleTpl, bodyTpl = util.FaDigits(titleTpl), util.FaDigits(bodyTpl)
	pairs := make([]string, 0, len(values)*2)
	pairsHTML := make([]string, 0, len(values)*2)
	for k, v := range values {
		if k != "{link}" && k != "{target}" {
			v = util.FaDigits(v)
		}
		pairs = append(pairs, k, v)
		pairsHTML = append(pairsHTML, k, html.EscapeString(v))
	}
	result := base
	if strings.TrimSpace(titleTpl) != "" {
		result.Title = strings.NewReplacer(pairs...).Replace(titleTpl)
	}
	if channel == "telegram" && titleTpl != "" && titleTpl != config.DefaultNotifyTitleTemplate() {
		// Insert only the template here. Substituted values must be escaped
		// exactly once and must never be evaluated as another template.
		if strings.Contains(bodyTpl, "{title}") {
			bodyTpl = strings.ReplaceAll(bodyTpl, "{emoji} <b>{title}</b>", "<b>{title}</b>")
			bodyTpl = strings.ReplaceAll(bodyTpl, "{title}", titleTpl)
		} else {
			bodyTpl = titleTpl + "\n\n" + bodyTpl
		}
	}
	if strings.TrimSpace(bodyTpl) != "" {
		htmlBody := strings.NewReplacer(pairsHTML...).Replace(bodyTpl)
		result.HTML = htmlBody
		result.Plain = html.UnescapeString(htmlTagRE.ReplaceAllString(htmlBody, ""))
	}
	return result
}

func notifyPlaceholders(conf *config.Settings, ev notifyEvent, channel string, base notifyMessage) map[string]string {
	lang := notifyLanguage(conf)
	loc := loadLocation(conf.Timezone)
	now := nowUnix()
	name, target, hostname := "", "", ""
	typeLabel, status := "", ""
	reason, details, failedConfigs := "", "", ""
	severity := triggerSeverity(ev.Trigger)
	emoji := triggerEmoji(ev.Trigger)
	if ev.Monitor != nil {
		m := ev.Monitor
		name, target = m.Name, m.Target
		typeLabel = monitorTypeLabelLang(m.Type, lang)
		status = statusLabelLang(m.Status, lang)
		reason = m.LastError
		details = m.LastError
	}
	if ev.Agent != nil {
		ag := ev.Agent
		name, hostname = ag.Name, ag.Hostname
		if ev.Trigger != "agent_offline" {
			status = "آنلاین"
			if lang == "en" {
				status = "Online"
			}
		} else if lang == "en" {
			status = "Offline"
			reason = "Last report: " + util.FormatDateTime(ag.LastSeen, loc)
		} else {
			status = "آفلاین"
			reason = "آخرین گزارش: " + util.FormatDateTime(ag.LastSeen, loc)
		}
		details = reason
	}
	countValue := ""
	if ev.Extra != nil {
		if v, ok := ev.Extra["count"]; ok {
			countValue = scalarString(v)
		}
		if v, ok := ev.Extra["warn"].(string); ok && strings.TrimSpace(v) != "" {
			reason = v
			details = v
		}
		if v, ok := ev.Extra["reason"].(string); ok && strings.TrimSpace(v) != "" {
			reason = v
		}
		if v, ok := ev.Extra["details"].(string); ok && strings.TrimSpace(v) != "" {
			details = v
		}
		if v, ok := ev.Extra["failed_configs"].(string); ok {
			failedConfigs = v
			if details == "" {
				details = v
			}
			if countValue == "" {
				lines := 0
				for _, line := range strings.Split(v, "\n") {
					if strings.TrimSpace(line) != "" {
						lines++
					}
				}
				if lines > 0 {
					countValue = fmt.Sprint(lines)
				}
			}
		}
	}
	if countValue == "" {
		countValue = "0"
	}
	if strings.TrimSpace(reason) == "" {
		switch ev.Trigger {
		case "up":
			if lang == "en" {
				reason = "Service is healthy again"
			} else {
				reason = "سرویس دوباره سالم شد"
			}
		case "cert_expiring":
			if lang == "en" {
				reason = fmt.Sprintf("%d days until certificate expiry", int(ev.Value))
			} else {
				reason = fmt.Sprintf("%d روز تا انقضای گواهی", int(ev.Value))
			}
		case "dns_mismatch":
			if lang == "en" {
				reason = "The DNS value differs from the expected value"
			} else {
				reason = "مقدار DNS با مقدار مورد انتظار تفاوت دارد"
			}
		case "cpu_high", "ram_high", "disk_high":
			label := resourceLabel(ev.Trigger, lang)
			if lang == "en" {
				reason = fmt.Sprintf("%s usage reached %.1f%%", label, ev.Value)
			} else {
				reason = fmt.Sprintf("مصرف %s به %.1f%% رسیده است", label, ev.Value)
			}
		default:
			reason = strings.TrimSpace(base.Plain)
		}
	}
	if strings.TrimSpace(details) == "" {
		details = strings.TrimSpace(base.Plain)
	}
	link := base.Link
	if strings.TrimSpace(link) == "" {
		link = "/#/dashboard"
	}
	linkValue := link
	if public := strings.TrimRight(strings.TrimSpace(conf.PublicBaseURL), "/"); public != "" && strings.HasPrefix(link, "/") {
		linkValue = public + link
	}
	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = "pulse"
	}
	date := time.Unix(now, 0).In(loc).Format("2006-01-02")
	return map[string]string{
		"{event}": ev.Trigger, "{trigger}": ev.Trigger, "{title}": base.Title, "{emoji}": emoji,
		"{monitor}": name, "{agent}": name, "{hostname}": hostname,
		"{type}": typeLabel, "{target}": target, "{status}": status,
		"{reason}": reason, "{details}": details, "{failed_configs}": failedConfigs,
		"{message}": base.Plain, "{link}": linkValue, "{channel}": channelName,
		"{severity}": severity, "{date}": date, "{count}": countValue,
		"{value}": fmt.Sprintf("%.1f", ev.Value), "{time}": util.FormatDateTime(now, loc),
	}
}

func scalarString(v any) string {
	switch n := v.(type) {
	case int:
		return fmt.Sprint(n)
	case int64:
		return fmt.Sprint(n)
	case float64:
		if n == float64(int64(n)) {
			return fmt.Sprint(int64(n))
		}
		return fmt.Sprintf("%.1f", n)
	case string:
		return n
	}
	return fmt.Sprint(v)
}

var htmlTagRE = regexp.MustCompile(`<[^>]*>`)

func triggerEmoji(trigger string) string {
	switch trigger {
	case "down":
		return "🔴"
	case "up":
		return "🟢"
	case "degraded":
		return "🟡"
	case "cert_expiring":
		return "📜"
	case "agent_offline":
		return "📡"
	case "cpu_high", "ram_high", "disk_high":
		return "⚠️"
	case "dns_mismatch":
		return "🌐"
	}
	return "🔔"
}

func (a *App) logNotification(n *model.NotificationLog) {
	_ = a.db.InsertNotification(n)
	if n.OK {
		a.logFor("notify").Info("notification sent", "channel", n.Channel, "event", n.Event, "rule", n.RuleName)
	} else {
		a.logFor("notify").Warn("notification failed", "channel", n.Channel, "event", n.Event, "rule", n.RuleName, "error", n.Error)
	}
}

func resourceLabel(trigger, lang string) string {
	label := map[string]string{"cpu_high": "CPU", "ram_high": "RAM", "disk_high": "دیسک"}[trigger]
	if lang == "en" && trigger == "disk_high" {
		return "Disk"
	}
	if lang == "fa" && trigger == "disk_high" {
		return "دیسک"
	}
	return label
}

func monitorTypeLabelLang(t, lang string) string {
	if lang == "en" {
		switch t {
		case "http":
			return "HTTP / Website"
		case "tcp":
			return "TCP Port"
		case "ping":
			return "ICMP Ping"
		case "dns":
			return "DNS Record"
		case "ssl":
			return "SSL Certificate"
		case "proxy":
			return "Proxy Config"
		}
		return t
	}
	switch t {
	case "http":
		return "HTTP / وب‌سایت"
	case "tcp":
		return "پورت TCP"
	case "ping":
		return "پینگ ICMP"
	case "dns":
		return "رکورد DNS"
	case "ssl":
		return "گواهی SSL"
	case "proxy":
		return "کانفیگ پروکسی"
	}
	return t
}

func statusLabelLang(s, lang string) string {
	if lang == "en" {
		switch s {
		case "up":
			return "Up"
		case "down":
			return "Down"
		case "paused":
			return "Paused"
		case "degraded":
			return "Warning"
		}
		return "Unknown"
	}
	switch s {
	case "up":
		return "سالم"
	case "down":
		return "قطع"
	case "paused":
		return "متوقف"
	case "degraded":
		return "هشدار"
	}
	return "نامشخص"
}

func monitorTypeLabel(t string) string { return monitorTypeLabelLang(t, "fa") }

func statusLabel(s string) string { return statusLabelLang(s, "fa") }

func humanDurationLang(seconds int64, en bool) string {
	if !en {
		return util.HumanDuration(seconds)
	}
	if seconds < 0 {
		seconds = 0
	}
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	hours := minutes / 60
	minutes %= 60
	if hours < 24 {
		if minutes == 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	days := hours / 24
	hours %= 24
	if hours == 0 {
		return fmt.Sprintf("%dd", days)
	}
	return fmt.Sprintf("%dd %dh", days, hours)
}

func fallback(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func stripTags(s string) string {
	return strings.NewReplacer("<br>", "\n", "<br/>", "\n", "<b>", "", "</b>", "").Replace(s)
}

func pushBody(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, 3)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	body := strings.Join(out, " · ")
	return truncateRunes(body, 180)
}

func eventID(ev notifyEvent) string {
	if ev.Monitor != nil {
		return fmt.Sprint(ev.Monitor.ID)
	}
	if ev.Agent != nil {
		return fmt.Sprint(ev.Agent.ID)
	}
	return "0"
}

func inQuietHours(conf *config.Settings, now time.Time) bool {
	if !conf.QuietHoursEnabled {
		return false
	}
	loc := loadLocation(conf.Timezone)
	t := now.In(loc)
	start, ok1 := parseClock(conf.QuietStart)
	end, ok2 := parseClock(conf.QuietEnd)
	if !ok1 || !ok2 || start == end {
		return false
	}
	cur := t.Hour()*60 + t.Minute()
	if start < end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}

func parseClock(s string) (int, bool) {
	var h, m int
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d:%d", &h, &m); err != nil {
		return 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func manualTestRuleName(lang string) string {
	if lang == "en" {
		return "Manual test"
	}
	return "تست دستی"
}

func testNotifyBase(conf *config.Settings) (notifyEvent, notifyMessage) {
	lang := notifyLanguage(conf)
	loc := loadLocation(conf.Timezone)
	stamp := util.FormatDateTime(nowUnix(), loc)
	base := notifyMessage{Link: "/#/notifications"}
	if lang == "en" {
		base.Title = "Pulse connection is working"
		base.Plain = "This is a test notification from Pulse monitoring."
		base.HTML = fmt.Sprintf("✅ <b>%s</b>\n\n%s\n🕒 %s", base.Title, base.Plain, stamp)
	} else {
		base.Title = "اتصال پالس برقرار است"
		base.Plain = "این یک پیام آزمایشی از سامانه پایش پالس است."
		base.HTML = fmt.Sprintf("✅ <b>%s</b>\n\n%s\n🕒 %s", base.Title, base.Plain, stamp)
	}
	return notifyEvent{Trigger: "test"}, base
}

// handleTestTelegram sends a test message with the current settings and the
// selected channel template/language.
func (a *App) handleTestTelegram(w http.ResponseWriter, r *http.Request) {
	conf := a.config()
	ev, base := testNotifyBase(conf)
	rendered := renderNotifyMessage(conf, ev, "telegram", base)
	if err := notify.SendTelegram(r.Context(), conf.TelegramToken, conf.TelegramChatID, rendered.HTML); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	a.logNotification(&model.NotificationLog{
		At: nowUnix(), Channel: "telegram", RuleName: manualTestRuleName(notifyLanguage(conf)), Event: "test",
		Title: rendered.Title, Body: rendered.Plain, OK: true,
	})
	writeData(w, map[string]any{"ok": true})
}

func (a *App) handleTestWebhook(w http.ResponseWriter, r *http.Request) {
	conf := a.config()
	ev, base := testNotifyBase(conf)
	rendered := renderNotifyMessage(conf, ev, "webhook", base)
	err := notify.SendWebhook(r.Context(), conf.WebhookURL, conf.WebhookSecret, map[string]any{
		"event": "test", "severity": "info", "title": rendered.Title, "body": rendered.Plain, "at": nowUnix(),
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	a.logNotification(&model.NotificationLog{
		At: nowUnix(), Channel: "webhook", RuleName: manualTestRuleName(notifyLanguage(conf)), Event: "test",
		Title: rendered.Title, Body: rendered.Plain, OK: true,
	})
	writeData(w, map[string]any{"ok": true})
}

func (a *App) handleNotifications(w http.ResponseWriter, r *http.Request) {
	items, err := a.db.ListNotifications(queryInt(r, "limit", 50))
	if err != nil {
		writeErr(w, 500, "دریافت اعلان‌ها ناموفق بود")
		return
	}
	writeData(w, map[string]any{"notifications": items})
}

func (a *App) handleAudit(w http.ResponseWriter, r *http.Request) {
	items, err := a.db.ListAudit(queryInt(r, "limit", 50))
	if err != nil {
		writeErr(w, 500, "دریافت لاگ ناموفق بود")
		return
	}
	writeData(w, map[string]any{"audit": items})
}
