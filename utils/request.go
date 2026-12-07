// utils 包提供 HTTP JSONP 请求、响应体排错日志，以及流量/时长等格式化工具。
package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/W0n9/BUCTNet-Login/logger"
)

// ErrNotOnline 表示网关没有返回 JSONP 响应：通常是未认证/掉线，或网关临时异常。
// 调用方应把它当作“离线”处理，而不是当作需要打印调用栈的致命错误。
var ErrNotOnline = errors.New("gateway response is not JSONP (offline)")

// GatewayResponseError 表示网关返回了非 JSONP 的响应，并携带 HTTP 状态码。
// 它同时满足 errors.Is(err, ErrNotOnline)，调用方可用 errors.As 区分网关 5xx。
type GatewayResponseError struct {
	StatusCode int
}

func (e *GatewayResponseError) Error() string {
	if e.StatusCode >= 500 {
		return fmt.Sprintf("gateway unavailable (HTTP %d)", e.StatusCode)
	}
	return fmt.Sprintf("gateway returned non-JSONP response (HTTP %d)", e.StatusCode)
}

// Unwrap 让 errors.Is(err, ErrNotOnline) 对非 JSONP 响应仍然成立。
func (e *GatewayResponseError) Unwrap() error { return ErrNotOnline }

var log = logger.GetLogger()

// maxLogBody 失败日志中单次打印响应体的最大长度，防止撑满磁盘
const maxLogBody = 2048

// requestTimeout 单次请求的最长耗时，避免网关无响应时卡住 keepalive 主循环
const requestTimeout = 10 * time.Second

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

// logURL 只保留协议、主机和路径，避免 callback、时间戳及登录参数进入日志
func logURL(u *url.URL) string {
	return u.Scheme + "://" + u.Host + u.Path
}

// genCallback 生成 JSONP 所需的 callback 参数名
func genCallback() string {
	return fmt.Sprintf("jsonp%d", int(time.Now().Unix()))
}

// DoRequest 发送 GET，自动附加 callback 与时间戳参数（校园网接口多为 JSONP）
func DoRequest(url string, params url.Values) (*http.Response, error) {
	params.Add("callback", genCallback())
	params.Add("_", fmt.Sprint(time.Now().UnixNano()))
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	req.URL.RawQuery = params.Encode()
	client := &http.Client{Timeout: requestTimeout}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// GetJson 请求 JSONP，剥去外层 `callback(...)` 后将内部 JSON 解到 res（res 为指向目标结构体的指针）。
// 网关没有返回 JSONP 时返回 *GatewayResponseError（可用 errors.Is 匹配 ErrNotOnline），
// 状态码与截断后的响应体会一并写进日志。
func GetJson(url string, data url.Values, res interface{}) (err error) {
	resp, err := DoRequest(url, data)
	if err != nil {
		log.Warnw("getjson request failed", "url", url, "err", err)
		return err
	}
	defer resp.Body.Close()
	reqURL := logURL(resp.Request.URL)

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Errorw("getjson read body failed", "url", reqURL, "status", resp.StatusCode, "err", err)
		return err
	}
	rawStr := string(raw)

	// 从 `xxx({...})` 中截取花括号 JSON 片段；找不到成对括号说明不是 JSONP（离线/网关异常）
	start := strings.Index(rawStr, "(")
	end := strings.LastIndex(rawStr, ")")
	if start == -1 || end == -1 || end <= start {
		log.Infow("gateway response is not JSONP, treating as offline",
			"url", reqURL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(rawStr)))
		return &GatewayResponseError{StatusCode: resp.StatusCode}
	}
	dt := rawStr[start+1 : end]

	if err := json.Unmarshal([]byte(dt), res); err != nil {
		log.Warnw("getjson unmarshal failed",
			"url", reqURL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(rawStr)), "err", err)
		return err
	}
	return nil
}
