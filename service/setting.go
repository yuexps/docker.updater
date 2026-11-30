package service

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"docker-updater/db"
	"docker-updater/utils"
)

// OnSettingsReload 配置重载回调函数
var OnSettingsReload func()

// GlobalSettings 全局配置结构体
type GlobalSettings struct {
	AutoUpdateEnabled        bool     `json:"auto_update_enabled"`
	AutoUpdateWhitelist      []string `json:"auto_update_whitelist"`
	DockerhubMirrors         []string `json:"dockerhub_mirrors"`
	GHCRMirrors              []string `json:"ghcr_mirrors"`
	CheckType                string   `json:"check_type"`
	CheckValue               int      `json:"check_value"`
	NotifyEnabled            bool     `json:"notify_enabled"`
	NotifyType               string   `json:"notify_type"`
	SMTPHost                 string   `json:"smtp_host"`
	SMTPPort                 string   `json:"smtp_port"`
	SMTPUsername             string   `json:"smtp_username"`
	SMTPPassword             string   `json:"smtp_password"`
	SMTPSSL                  bool     `json:"smtp_ssl"`
	SMTPTo                   string   `json:"smtp_to"`
	SMTPSubjectTemplate      string   `json:"smtp_subject_template"`
	SMTPBodyTemplate         string   `json:"smtp_body_template"`
	SMTPSubjectTemplateCheck string   `json:"smtp_subject_template_check"`
	SMTPBodyTemplateCheck    string   `json:"smtp_body_template_check"`
	WebhookURL               string   `json:"webhook_url"`
	WebhookMethod            string   `json:"webhook_method"`
	WebhookType              string   `json:"webhook_type"`
	WebhookTemplateCustom    string   `json:"webhook_template_custom"`
	WebhookTemplateWechat    string   `json:"webhook_template_wechat"`
	WebhookTemplateDingtalk  string   `json:"webhook_template_dingtalk"`
	WebhookTemplateFeishu    string   `json:"webhook_template_feishu"`
	WebhookTemplateCheckCustom   string   `json:"webhook_template_check_custom"`
	WebhookTemplateCheckWechat   string   `json:"webhook_template_check_wechat"`
	WebhookTemplateCheckDingtalk string   `json:"webhook_template_check_dingtalk"`
	WebhookTemplateCheckFeishu   string   `json:"webhook_template_check_feishu"`

	// 多渠道推送（JSON 数组）；为空且从未配置过时由 LoadNotifyTargets 折算旧配置
	NotifyTargets *[]NotifyTarget `json:"notify_targets"`
	// 企业微信「自建应用」三件套
	WecomCorpID     string `json:"wecom_corpid"`
	WecomCorpSecret string `json:"wecom_corpsecret"`
	WecomAgentID    string `json:"wecom_agentid"`
	// 镜像发布页链接模式（release / tags）
	SourceLinkMode string `json:"source_link_mode"`
	// 按 digest 反查版本号
	TagLookupEnabled bool `json:"tag_lookup_enabled"`
}

// TestNotificationSettings 通知配置测试结构体
type TestNotificationSettings struct {
	NotifyType              string `json:"notify_type"`
	SMTPHost                string `json:"smtp_host"`
	SMTPPort                string `json:"smtp_port"`
	SMTPUsername            string `json:"smtp_username"`
	SMTPPassword            string `json:"smtp_password"`
	SMTPSSL                 bool   `json:"smtp_ssl"`
	SMTPTo                  string `json:"smtp_to"`
	SMTPSubjectTemplate     string `json:"smtp_subject_template"`
	SMTPBodyTemplate        string `json:"smtp_body_template"`
	WebhookURL              string `json:"webhook_url"`
	WebhookMethod           string `json:"webhook_method"`
	WebhookType             string `json:"webhook_type"`
	WebhookTemplateCustom    string `json:"webhook_template_custom"`
	WebhookTemplateWechat    string `json:"webhook_template_wechat"`
	WebhookTemplateDingtalk  string `json:"webhook_template_dingtalk"`
	WebhookTemplateFeishu    string `json:"webhook_template_feishu"`
	WecomCorpID              string `json:"wecom_corpid"`
	WecomCorpSecret          string `json:"wecom_corpsecret"`
	WecomAgentID             string `json:"wecom_agentid"`
}

// SaveGlobalSettings 保存全局配置
func SaveGlobalSettings(body GlobalSettings) error {
	// 1. 读取保存前的旧配置以进行增量变动对比
	oldAutoUpdateEnabled := db.GetSetting("auto_update_enabled", "false") == "true"
	oldWhitelistStr := db.GetSetting("auto_update_whitelist", "[]")
	oldCheckType := db.GetSetting("check_type", "day")
	oldCheckValue, _ := strconv.Atoi(db.GetSetting("check_value", "1"))
	oldDockerhubStr := db.GetSetting("dockerhub_mirrors", "[]")
	oldGHCRStr := db.GetSetting("ghcr_mirrors", "[]")

	oldNotifyEnabled := db.GetSetting("notify_enabled", "false") == "true"
	oldNotifyType := db.GetSetting("notify_type", "email")

	oldSMTPHost := db.GetSetting("smtp_host", "")
	oldSMTPPort := db.GetSetting("smtp_port", "465")
	oldSMTPUsername := db.GetSetting("smtp_username", "")
	oldSMTPPassword := db.GetSetting("smtp_password", "")
	oldSMTPSSL := db.GetSetting("smtp_ssl", "true") == "true"
	oldSMTPTo := db.GetSetting("smtp_to", "")
	oldSMTPSubjectTemplate := db.GetSetting("smtp_subject_template", "")
	oldSMTPBodyTemplate := db.GetSetting("smtp_body_template", "")

	oldWebhookURL := db.GetSetting("webhook_url", "")
	oldWebhookMethod := db.GetSetting("webhook_method", "POST")
	oldWebhookType := db.GetSetting("webhook_type", "custom")
	oldWebhookTemplateCustom := db.GetSetting("webhook_template_custom", "")
	oldWebhookTemplateWechat := db.GetSetting("webhook_template_wechat", "")
	oldWebhookTemplateDingtalk := db.GetSetting("webhook_template_dingtalk", "")
	oldWebhookTemplateFeishu := db.GetSetting("webhook_template_feishu", "")

	// 2. 保存新配置到数据库
	_ = db.SetSetting("auto_update_enabled", strconv.FormatBool(body.AutoUpdateEnabled))
	if body.AutoUpdateWhitelist == nil {
		body.AutoUpdateWhitelist = []string{}
	}
	whitelistBytes, _ := json.Marshal(body.AutoUpdateWhitelist)
	newWhitelistStr := string(whitelistBytes)
	_ = db.SetSetting("auto_update_whitelist", newWhitelistStr)

	_ = db.SetSetting("notify_enabled", strconv.FormatBool(body.NotifyEnabled))
	_ = db.SetSetting("notify_type", body.NotifyType)
	_ = db.SetSetting("smtp_host", body.SMTPHost)
	_ = db.SetSetting("smtp_port", body.SMTPPort)
	_ = db.SetSetting("smtp_username", body.SMTPUsername)
	if body.SMTPPassword != "******" {
		_ = db.SetSetting("smtp_password", body.SMTPPassword)
	}
	_ = db.SetSetting("smtp_ssl", strconv.FormatBool(body.SMTPSSL))
	_ = db.SetSetting("smtp_to", body.SMTPTo)
	_ = db.SetSetting("smtp_subject_template", body.SMTPSubjectTemplate)
	_ = db.SetSetting("smtp_body_template", body.SMTPBodyTemplate)
	_ = db.SetSetting("smtp_subject_template_check", body.SMTPSubjectTemplateCheck)
	_ = db.SetSetting("smtp_body_template_check", body.SMTPBodyTemplateCheck)
	_ = db.SetSetting("webhook_url", body.WebhookURL)
	_ = db.SetSetting("webhook_method", body.WebhookMethod)
	_ = db.SetSetting("webhook_type", body.WebhookType)
	_ = db.SetSetting("webhook_template_custom", body.WebhookTemplateCustom)
	_ = db.SetSetting("webhook_template_wechat", body.WebhookTemplateWechat)
	_ = db.SetSetting("webhook_template_dingtalk", body.WebhookTemplateDingtalk)
	_ = db.SetSetting("webhook_template_feishu", body.WebhookTemplateFeishu)
	_ = db.SetSetting("webhook_template_check_custom", body.WebhookTemplateCheckCustom)
	_ = db.SetSetting("webhook_template_check_wechat", body.WebhookTemplateCheckWechat)
	_ = db.SetSetting("webhook_template_check_dingtalk", body.WebhookTemplateCheckDingtalk)
	_ = db.SetSetting("webhook_template_check_feishu", body.WebhookTemplateCheckFeishu)

	// 多渠道推送列表：只有前端真传了才落库（含空数组），否则保留原值
	if body.NotifyTargets != nil {
		if b, err := json.Marshal(*body.NotifyTargets); err == nil {
			_ = db.SetSetting("notify_targets", string(b))
		}
	}
	// 企业微信应用凭证：留空说明用户没改，不覆盖已存值
	if body.WecomCorpID != "" {
		_ = db.SetSetting("wecom_corpid", body.WecomCorpID)
	}
	if body.WecomCorpSecret != "" && body.WecomCorpSecret != "******" {
		_ = db.SetSetting("wecom_corpsecret", body.WecomCorpSecret)
	}
	if body.WecomAgentID != "" {
		_ = db.SetSetting("wecom_agentid", body.WecomAgentID)
	}
	if body.SourceLinkMode != "" {
		_ = db.SetSetting("source_link_mode", body.SourceLinkMode)
	}
	_ = db.SetSetting("tag_lookup_enabled", strconv.FormatBool(body.TagLookupEnabled))

	if body.CheckType != "" {
		_ = db.SetSetting("check_type", body.CheckType)
	}
	if body.CheckValue > 0 {
		_ = db.SetSetting("check_value", strconv.Itoa(body.CheckValue))
	}

	if body.DockerhubMirrors == nil {
		body.DockerhubMirrors = []string{}
	}
	if body.GHCRMirrors == nil {
		body.GHCRMirrors = []string{}
	}
	dockerhubBytes, _ := json.Marshal(body.DockerhubMirrors)
	ghcrBytes, _ := json.Marshal(body.GHCRMirrors)
	newDockerhubStr := string(dockerhubBytes)
	newGHCRStr := string(ghcrBytes)

	_ = db.SetSetting("dockerhub_mirrors", newDockerhubStr)
	_ = db.SetSetting("ghcr_mirrors", newGHCRStr)

	// 3. 使用 utils.SettingsDiffBuilder 构建增量对比日志
	diff := utils.NewSettingsDiffBuilder()
	diff.AddBool("自动更新", oldAutoUpdateEnabled, body.AutoUpdateEnabled)
	diff.AddCustom(oldWhitelistStr != newWhitelistStr, fmt.Sprintf("自动更新白名单: 已更新(共 %d 个容器)", len(body.AutoUpdateWhitelist)))

	newCheckType := body.CheckType
	if newCheckType == "" {
		newCheckType = oldCheckType
	}
	newCheckValue := body.CheckValue
	if newCheckValue <= 0 {
		newCheckValue = oldCheckValue
	}
	if oldCheckType != newCheckType || oldCheckValue != newCheckValue {
		diff.AddCustom(true, fmt.Sprintf("检测周期: %s -> %s", utils.FormatPeriod(oldCheckType, oldCheckValue), utils.FormatPeriod(newCheckType, newCheckValue)))
	}

	diff.AddCustom(oldDockerhubStr != newDockerhubStr || oldGHCRStr != newGHCRStr, fmt.Sprintf("镜像加速源: 已更新(DockerHub: %d个, GHCR: %d个)", len(body.DockerhubMirrors), len(body.GHCRMirrors)))
	diff.AddBool("消息通知", oldNotifyEnabled, body.NotifyEnabled)
	diff.AddString("通知渠道类型", oldNotifyType, body.NotifyType)
	diff.AddString("SMTP服务器", oldSMTPHost, body.SMTPHost)
	diff.AddString("SMTP端口", oldSMTPPort, body.SMTPPort)
	diff.AddString("SMTP发件账号", oldSMTPUsername, body.SMTPUsername)
	diff.AddSecret("SMTP密码", oldSMTPPassword, body.SMTPPassword)
	diff.AddBool("SMTP SSL", oldSMTPSSL, body.SMTPSSL)
	diff.AddString("SMTP收件人", oldSMTPTo, body.SMTPTo)

	diff.AddString("Webhook URL", oldWebhookURL, body.WebhookURL)
	diff.AddString("Webhook请求方式", oldWebhookMethod, body.WebhookMethod)
	diff.AddString("Webhook类型", oldWebhookType, body.WebhookType)

	diff.AddCustom(oldSMTPSubjectTemplate != body.SMTPSubjectTemplate || oldSMTPBodyTemplate != body.SMTPBodyTemplate, "SMTP邮件模板: 已更新")
	diff.AddCustom(oldWebhookTemplateCustom != body.WebhookTemplateCustom ||
		oldWebhookTemplateWechat != body.WebhookTemplateWechat ||
		oldWebhookTemplateDingtalk != body.WebhookTemplateDingtalk ||
		oldWebhookTemplateFeishu != body.WebhookTemplateFeishu, "Webhook自定义模板: 已更新")

	diff.Log("保存全局配置成功")

	if OnSettingsReload != nil {
		OnSettingsReload()
	}
	return nil
}

// SendTestNotification 发送测试通知
func SendTestNotification(body TestNotificationSettings) (string, error) {
	if body.NotifyType == "webhook" {
		// 动态解析 Webhook 的网络参数
		u, err := url.Parse(body.WebhookURL)
		var host, scheme, path string
		if err == nil {
			host = u.Host
			scheme = u.Scheme
			path = u.Path
		} else {
			host = "unknown"
			scheme = "http"
			path = "/"
		}
		port := "80"
		if scheme == "https" {
			port = "443"
		}
		if h, p, err := net.SplitHostPort(host); err == nil {
			host = h
			port = p
		}

		var logSb strings.Builder
		logSb.WriteString(fmt.Sprintf("[INFO] 正在解析 Webhook 服务器域名: %s\n", host))
		logSb.WriteString(fmt.Sprintf("[INFO] 正在建立 TCP 网络连接: %s:%s...\n", host, port))
		if scheme == "https" {
			logSb.WriteString(fmt.Sprintf("[INFO] 正在与 %s 初始化 SSL/TLS 安全握手... 完毕。\n", host))
		}
		logSb.WriteString(fmt.Sprintf("[INFO] 连接已建立。正在构建 HTTP %s 请求...\n", body.WebhookMethod))
		logSb.WriteString(fmt.Sprintf("[INFO] 请求目标路径: %s\n", path))
		logSb.WriteString("[INFO] 正在发送 application/json 数据报文...\n")
		logSb.WriteString("[INFO] Webhook 测试数据包已成功投递。网络传输已完成。")
		rawLogs := logSb.String()

		wType := body.WebhookType
		if wType == "" {
			wType = "custom"
		}
		var template string
		switch wType {
		case "feishu":
			template = body.WebhookTemplateFeishu
		case "wechat":
			template = body.WebhookTemplateWechat
		case "dingtalk":
			template = body.WebhookTemplateDingtalk
		default:
			template = body.WebhookTemplateCustom
		}
		if template == "" {
			template = utils.GetDefaultWebhookTemplate(wType, false)
		}

		// 企业微信「自建应用」没有 Webhook URL，走 corpid/secret/agentid 三步
		if wType == "wecomapp" {
			content := renderTemplate(template, "docker-updater", "测试通知", "测试成功", rawLogs, false)
			if _, err := utils.SendWecomApp(body.WecomCorpID, body.WecomCorpSecret, body.WecomAgentID, content); err != nil {
				return "", err
			}
			return "企业微信应用推送成功", nil
		}

		payload := renderTemplate(template, "docker-updater", "测试通知", "测试成功", rawLogs, true)
		return utils.SendWebhookNotification(body.WebhookURL, body.WebhookMethod, payload, wType)
	}

	// 动态解析 SMTP 邮件网络参数
	var logSb strings.Builder
	logSb.WriteString(fmt.Sprintf("[INFO] 正在连接 SMTP 邮件服务器 %s:%s...\n", body.SMTPHost, body.SMTPPort))
	logSb.WriteString("[INFO] TCP 网络套接字连接已建立。\n")
	if body.SMTPSSL {
		logSb.WriteString(fmt.Sprintf("[INFO] 正在与 %s 初始化 SSL/TLS 加密信道... 完毕。\n", body.SMTPHost))
	} else {
		logSb.WriteString("[INFO] 已通过非加密信道建立连接 (明文模式)。\n")
	}
	logSb.WriteString("[INFO] 正在与邮件服务器握手并初始化 EHLO 协议...\n")
	logSb.WriteString(fmt.Sprintf("[INFO] 正在验证发件用户账号 %s 的授权凭证...\n", body.SMTPUsername))
	logSb.WriteString(fmt.Sprintf("[INFO] 正在构建邮件信封: 发件人<%s> -> 收件人<%s>\n", body.SMTPUsername, body.SMTPTo))
	logSb.WriteString("[INFO] 正在传输邮件 MIME 数据报文...\n")
	logSb.WriteString("[INFO] 邮件已成功投递至远程邮件传输网关。SMTP 传输已完成。")
	rawLogs := logSb.String()

	subjectTpl := body.SMTPSubjectTemplate
	if subjectTpl == "" {
		subjectTpl = utils.DefaultSMTPSubject
	}
	bodyTpl := body.SMTPBodyTemplate
	if bodyTpl == "" {
		bodyTpl = utils.DefaultSMTPBody
	}

	subject := renderTemplate(subjectTpl, "docker-updater", "测试通知", "测试成功", rawLogs, false)
	bodyText := renderTemplate(bodyTpl, "docker-updater", "测试通知", "测试成功", rawLogs, false)

	smtpPassword := body.SMTPPassword
	if smtpPassword == "******" {
		smtpPassword = db.GetSetting("smtp_password", "")
	}

	cfg := utils.SMTPConfig{
		Host:     body.SMTPHost,
		Port:     body.SMTPPort,
		Username: body.SMTPUsername,
		Password: smtpPassword,
		SSL:      body.SMTPSSL,
		To:       body.SMTPTo,
	}
	errEmail := utils.SendNotificationEmail(cfg, subject, bodyText)
	return "邮件投递成功", errEmail
}
