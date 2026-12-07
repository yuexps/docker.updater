package utils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// SendWecomApp 企业微信「自建应用」推送。
// 与「群机器人」不同：需要 corpid + corpsecret 换 access_token，再按 agentid 发给应用可见范围。
// 两步都走 qyapi.weixin.qq.com，返回体里 errcode != 0 视为失败。
func SendWecomApp(corpID, corpSecret, agentID, content string) (string, error) {
	if corpID == "" || corpSecret == "" || agentID == "" {
		return "", fmt.Errorf("企业微信应用配置不完整：corpid / corpsecret / agentid 均为必填")
	}
	aid, err := strconv.Atoi(agentID)
	if err != nil {
		return "", fmt.Errorf("agentid 必须是数字：%s", agentID)
	}

	client := &http.Client{Timeout: 10 * time.Second}

	// 1. 换 access_token
	tokenURL := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=%s&corpsecret=%s",
		url.QueryEscape(corpID), url.QueryEscape(corpSecret))
	resp, err := client.Get(tokenURL)
	if err != nil {
		LogError("企业微信获取 access_token 失败: %s", err.Error())
		return "", err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	var tokenResp struct {
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return string(body), fmt.Errorf("企业微信 token 响应解析失败: %w", err)
	}
	if tokenResp.ErrCode != 0 || tokenResp.AccessToken == "" {
		LogError("企业微信 token 返回错误: errcode=%d errmsg=%s", tokenResp.ErrCode, tokenResp.ErrMsg)
		return string(body), fmt.Errorf("企业微信 token 获取失败 (errcode=%d): %s", tokenResp.ErrCode, tokenResp.ErrMsg)
	}

	// 2. 发应用消息
	payload := map[string]interface{}{
		"touser":  "@all",
		"msgtype": "text",
		"agentid": aid,
		"text":    map[string]string{"content": content},
	}
	reqBody, _ := json.Marshal(payload)
	sendURL := "https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token=" + url.QueryEscape(tokenResp.AccessToken)

	resp2, err := client.Post(sendURL, "application/json; charset=utf-8", bytes.NewReader(reqBody))
	if err != nil {
		LogError("企业微信应用消息发送失败: %s", err.Error())
		return "", err
	}
	body2, _ := io.ReadAll(io.LimitReader(resp2.Body, 4096))
	resp2.Body.Close()

	var sendResp struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	_ = json.Unmarshal(body2, &sendResp)
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		return string(body2), fmt.Errorf("企业微信返回 HTTP %s", resp2.Status)
	}
	if sendResp.ErrCode != 0 {
		LogError("企业微信应用消息报错: errcode=%d errmsg=%s", sendResp.ErrCode, sendResp.ErrMsg)
		return string(body2), fmt.Errorf("企业微信报错 (errcode=%d): %s", sendResp.ErrCode, sendResp.ErrMsg)
	}

	LogInfo("企业微信应用消息发送成功 (agentid=%d)", aid)
	return string(body2), nil
}
