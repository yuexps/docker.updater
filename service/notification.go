package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"docker-updater/db"
	"docker-updater/utils"
)

const (
	NotifyActionUpdateCheck  = "可用版本更新提醒"
	NotifyActionUpdate       = "容器升级"
	maxWebhookLogBytes       = 2800
	webhookLogTruncateSuffix = "\n...(日志已截断，完整内容请在管理面板查看)"
)

// NotifyTarget 一条推送渠道。支持同时开启多条（如 Telegram + 企业微信应用）。
// 存于设置项 notify_targets（JSON 数组）。
type NotifyTarget struct {
	Platform      string `json:"platform"`       // email / wecomapp / wechat / telegram / bark / ...
	Enabled       bool   `json:"enabled"`        // 单条开关，默认 true
	URL           string `json:"url"`            // webhook 类渠道的地址
	Method        string `json:"method"`         // 默认 POST
	WecomCorpID   string `json:"wecom_corpid"`   // 企业微信应用
	WecomSecret   string `json:"wecom_secret"`   // 企业微信应用
	WecomAgentID  string `json:"wecom_agentid"`  // 企业微信应用
	Template      string `json:"template"`       // 升级场景 payload 模板
	TemplateCheck string `json:"template_check"` // 更新提醒场景 payload 模板
}

// LoadNotifyTargets 读取渠道列表；从未配置过时把旧版单渠道配置折算成一条，保证升级后不断推
func LoadNotifyTargets() []NotifyTarget {
	raw := db.GetSetting("notify_targets", "")
	if strings.TrimSpace(raw) != "" {
		var list []NotifyTarget
		// 存过空数组（用户把渠道全删了）也照实返回，只有从未配置过才走下面的兼容折算
		if err := json.Unmarshal([]byte(raw), &list); err == nil {
			for i := range list {
				if list[i].Method == "" {
					list[i].Method = "POST"
				}
			}
			return list
		}
	}

	legacyType := db.GetSetting("notify_type", "email")
	platform := legacyType
	if legacyType == "webhook" {
		platform = db.GetSetting("webhook_type", "custom")
		if platform == "" {
			platform = "custom"
		}
	}
	return []NotifyTarget{{
		Platform:      platform,
		Enabled:       true,
		URL:           db.GetSetting("webhook_url", ""),
		Method:        db.GetSetting("webhook_method", "POST"),
		WecomCorpID:   db.GetSetting("wecom_corpid", ""),
		WecomSecret:   db.GetSetting("wecom_corpsecret", ""),
		WecomAgentID:  db.GetSetting("wecom_agentid", ""),
		Template:      db.GetSetting("webhook_template_"+platform, ""),
		TemplateCheck: db.GetSetting("webhook_template_check_"+platform, ""),
	}}
}

// notifyDispatcher 通知发送函数变量，便于单元测试拦截
var notifyDispatcher = SendNotification

// SendNotification 发送统一通知报告（邮件 / 多渠道 Webhook）
func SendNotification(containerName, actionType, statusName, logContent string) {
	if db.GetSetting("notify_enabled", "false") != "true" {
		return
	}

	isCheck := actionType == NotifyActionUpdateCheck

	// 与原版一致：通知类型分「邮件通知 (SMTP)」与「Webhook 推送」两类
	if db.GetSetting("notify_type", "email") == "email" {
		go sendEmailNotification(containerName, actionType, statusName, logContent, isCheck)
		return
	}

	for _, target := range LoadNotifyTargets() {
		if target.Platform == "email" || !target.Enabled {
			continue
		}
		t := target
		go sendToTarget(t, containerName, actionType, statusName, logContent, isCheck)
	}
}

// sendToTarget 按渠道类型分发一次推送
func sendToTarget(t NotifyTarget, containerName, actionType, statusName, logContent string, isCheck bool) {
	if t.Platform == "wecomapp" {
		tpl := t.Template
		if isCheck {
			tpl = t.TemplateCheck
		}
		if tpl == "" {
			tpl = utils.GetDefaultWebhookTemplate("wecomapp", isCheck)
		}
		content := renderTemplate(tpl, containerName, actionType, statusName, logContent, false)
		corpID, secret, agentID := t.WecomCorpID, t.WecomSecret, t.WecomAgentID
		if corpID == "" {
			corpID = db.GetSetting("wecom_corpid", "")
		}
		if secret == "" {
			secret = db.GetSetting("wecom_corpsecret", "")
		}
		if agentID == "" {
			agentID = db.GetSetting("wecom_agentid", "")
		}
		_, _ = utils.SendWecomApp(corpID, secret, agentID, content)
		return
	}

	tpl := t.Template
	if isCheck {
		tpl = t.TemplateCheck
	}
	if tpl == "" {
		tpl = utils.GetDefaultWebhookTemplate(t.Platform, isCheck)
	}
	// 与上游一致：Webhook 日志按上限截断，避免超出各平台消息体限制
	logs := logContent
	if len(logs) > maxWebhookLogBytes {
		logs = truncateUTF8(logs, maxWebhookLogBytes, webhookLogTruncateSuffix)
	}
	payload := renderTemplate(tpl, containerName, actionType, statusName, logs, true)
	method := t.Method
	if method == "" {
		method = "POST"
	}
	_, _ = utils.SendWebhookNotification(t.URL, method, payload, t.Platform)
}

// sendEmailNotification 邮件渠道（SMTP 全局共用一套配置）
func sendEmailNotification(containerName, actionType, statusName, logContent string, isCheck bool) {
	var subjectTpl, bodyTpl string
	if isCheck {
		subjectTpl = db.GetSetting("smtp_subject_template_check", utils.DefaultSMTPSubjectCheck)
		bodyTpl = db.GetSetting("smtp_body_template_check", utils.DefaultSMTPBodyCheck)
	} else {
		subjectTpl = db.GetSetting("smtp_subject_template", utils.DefaultSMTPSubject)
		bodyTpl = db.GetSetting("smtp_body_template", utils.DefaultSMTPBody)
	}

	subject := renderTemplate(subjectTpl, containerName, actionType, statusName, logContent, false)
	body := renderTemplate(bodyTpl, containerName, actionType, statusName, logContent, false)

	cfg := utils.SMTPConfig{
		Host:     db.GetSetting("smtp_host", ""),
		Port:     db.GetSetting("smtp_port", "465"),
		Username: db.GetSetting("smtp_username", ""),
		Password: db.GetSetting("smtp_password", ""),
		SSL:      db.GetSetting("smtp_ssl", "true") == "true",
		To:       db.GetSetting("smtp_to", ""),
	}
	_ = utils.SendNotificationEmail(cfg, subject, body)
}

// escapeJSONString 转义 JSON 中的特殊字符、换行符与控制字符
func escapeJSONString(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\\':
			sb.WriteString(`\\`)
		case '"':
			sb.WriteString(`\"`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		default:
			if r < 0x20 {
				sb.WriteString(fmt.Sprintf(`\u%04x`, r))
			} else {
				sb.WriteRune(r)
			}
		}
	}
	return sb.String()
}

// truncateUTF8 按最大字节数安全截断 UTF-8 字符串并附加提示后缀
func truncateUTF8(s string, maxBytes int, suffix string) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	limit := maxBytes - len(suffix)
	if limit <= 0 {
		limit = maxBytes
		suffix = ""
	}
	cut := 0
	for idx, r := range s {
		runeLen := utf8.RuneLen(r)
		if runeLen < 0 {
			runeLen = 1
		}
		if idx+runeLen > limit {
			break
		}
		cut = idx + runeLen
	}
	return s[:cut] + suffix
}

// renderTemplate 渲染通知模板
func renderTemplate(tpl, containerName, actionType, statusName, logContent string, escapeJSON bool) string {
	logs := logContent
	if escapeJSON {
		logs = truncateUTF8(logs, maxWebhookLogBytes, webhookLogTruncateSuffix)
		containerName = escapeJSONString(containerName)
		actionType = escapeJSONString(actionType)
		statusName = escapeJSONString(statusName)
		logs = escapeJSONString(logs)
	}
	r := strings.NewReplacer(
		"{container_name}", containerName,
		"{action_type}", actionType,
		"{status}", statusName,
		"{time}", time.Now().Local().Format("2006-01-02 15:04:05"),
		"{logs}", logs,
	)
	return r.Replace(tpl)
}

