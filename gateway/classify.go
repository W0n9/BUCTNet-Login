package gateway

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/W0n9/BUCTNet-Login/logger"
	"github.com/W0n9/BUCTNet-Login/model"
)

// maxLogBody 失败日志中单次打印响应体的最大长度，防止撑满磁盘
const maxLogBody = 2048

// sanitizeForLog 去掉 NUL 等控制字符，避免网关错误页把日志撑大
func sanitizeForLog(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t':
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// truncateForLog 裁剪过长文本，便于排错时人工阅读
func truncateForLog(s string) string {
	if len(s) <= maxLogBody {
		return s
	}
	return s[:maxLogBody] + "…(truncated)"
}

// jsonpPayload 从 `callback({...})` 中截取 JSON 片段。
// 只有前缀是合法回调名、且内部以 `{` 或 `[` 开头时才认定为 JSONP；
// 任意 HTML 里的一对括号不会被误判成 JSONP。
func jsonpPayload(body []byte) ([]byte, bool) {
	s := strings.TrimSpace(string(body))
	open := strings.IndexByte(s, '(')
	if open <= 0 {
		return nil, false
	}
	end := strings.LastIndexByte(s, ')')
	if end <= open {
		return nil, false
	}
	if !isCallbackName(strings.TrimSpace(s[:open])) {
		return nil, false
	}
	payload := strings.TrimSpace(s[open+1 : end])
	if payload == "" || (payload[0] != '{' && payload[0] != '[') {
		return nil, false
	}
	return []byte(payload), true
}

// isCallbackName 判断前缀是否为合法的回调名（如 jQuery123_456）。
func isCallbackName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '$' || r == '_' || r == '.':
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// ClassifyInfo 判定在线信息查询（rad_user_info）的结局。
func ClassifyInfo(resp Response) Outcome {
	if resp.StatusCode >= 500 {
		err := fmt.Errorf("gateway unavailable (HTTP %d)", resp.StatusCode)
		logger.Warnw("gateway unavailable",
			"url", resp.URL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(string(resp.Body))))
		return Outcome{Kind: GatewayUnavailable, StatusCode: resp.StatusCode, Err: err}
	}
	if resp.StatusCode >= 400 {
		reason := fmt.Sprintf("HTTP %d", resp.StatusCode)
		logger.Warnw("gateway rejected info request",
			"url", resp.URL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(string(resp.Body))))
		return Outcome{
			Kind:       Rejected,
			StatusCode: resp.StatusCode,
			Reason:     reason,
			Err:        fmt.Errorf("gateway rejected request (%s)", reason),
		}
	}

	payload, ok := jsonpPayload(resp.Body)
	if !ok {
		logger.Infow("gateway response is not JSONP, treating as offline",
			"url", resp.URL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(string(resp.Body))))
		return Outcome{Kind: OfflineNeedsLogin, StatusCode: resp.StatusCode}
	}

	var info model.InfoResp
	if err := json.Unmarshal(payload, &info); err != nil {
		logger.Warnw("gateway response is not valid JSON",
			"url", resp.URL, "status", resp.StatusCode,
			"body", truncateForLog(sanitizeForLog(string(resp.Body))), "err", err)
		return Outcome{Kind: GatewayUnavailable, StatusCode: resp.StatusCode, Err: err}
	}
	if strings.TrimSpace(info.UserName) == "" {
		return Outcome{Kind: OfflineNeedsLogin, StatusCode: resp.StatusCode}
	}
	return Outcome{Kind: Online, StatusCode: resp.StatusCode, Info: &info}
}

// ClassifyLogin 判定登录提交（srun_portal）的结局。
func ClassifyLogin(resp Response) Outcome {
	if resp.StatusCode >= 500 {
		err := fmt.Errorf("gateway unavailable (HTTP %d)", resp.StatusCode)
		logger.Warnw("gateway unavailable",
			"url", resp.URL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(string(resp.Body))))
		return Outcome{Kind: GatewayUnavailable, StatusCode: resp.StatusCode, Err: err}
	}
	if resp.StatusCode >= 400 {
		reason := fmt.Sprintf("HTTP %d", resp.StatusCode)
		logger.Warnw("gateway rejected login request",
			"url", resp.URL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(string(resp.Body))))
		return Outcome{
			Kind:       Rejected,
			StatusCode: resp.StatusCode,
			Reason:     reason,
			Err:        fmt.Errorf("gateway rejected request (%s)", reason),
		}
	}

	payload, ok := jsonpPayload(resp.Body)
	if !ok {
		logger.Warnw("login response is not JSONP",
			"url", resp.URL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(string(resp.Body))))
		return Outcome{
			Kind:       GatewayUnavailable,
			StatusCode: resp.StatusCode,
			Err:        fmt.Errorf("login response is not JSONP (HTTP %d)", resp.StatusCode),
		}
	}

	var action model.ActionResp
	if err := json.Unmarshal(payload, &action); err != nil {
		logger.Warnw("login response is not valid JSON",
			"url", resp.URL, "status", resp.StatusCode,
			"body", truncateForLog(sanitizeForLog(string(resp.Body))), "err", err)
		return Outcome{Kind: GatewayUnavailable, StatusCode: resp.StatusCode, Err: err}
	}
	if action.Res != "ok" {
		reason := action.ErrorMsg
		if reason == "" {
			reason = action.Error
		}
		if reason == "" {
			reason = action.Res
		}
		logger.Warnw("login rejected", "res", action.Res, "error", action.Error, "error_msg", action.ErrorMsg)
		return Outcome{
			Kind:       Rejected,
			StatusCode: resp.StatusCode,
			Reason:     reason,
			Err:        fmt.Errorf("login rejected: %s", reason),
		}
	}
	return Outcome{Kind: Online, StatusCode: resp.StatusCode}
}
