package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/W0n9/BUCTNet-Login/logger"
)

// requestTimeout 单次请求的最长耗时，避免网关无响应时卡住 keepalive 主循环
const requestTimeout = 10 * time.Second

// client 复用连接，所有门户请求共用同一套超时策略
var client = &http.Client{Timeout: requestTimeout}

// Response 是网关的一次原始响应。
type Response struct {
	StatusCode int
	Body       []byte
	URL        string
}

// genCallback 生成 JSONP 所需的 callback 参数名
func genCallback() string {
	return fmt.Sprintf("jsonp%d", int(time.Now().Unix()))
}

// logURL 只保留协议、主机和路径，避免 callback、时间戳及登录参数进入日志
func logURL(u *url.URL) string {
	return u.Scheme + "://" + u.Host + u.Path
}

// Fetch 发送 JSONP GET，返回状态码与原始 body；网络层错误原样返回。
func Fetch(rawURL string, params url.Values) (Response, error) {
	if params == nil {
		params = url.Values{}
	}
	params.Add("callback", genCallback())
	params.Add("_", fmt.Sprint(time.Now().UnixNano()))
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return Response{}, err
	}
	req.URL.RawQuery = params.Encode()

	resp, err := client.Do(req)
	if err != nil {
		logger.Warnw("gateway request failed", "url", rawURL, "err", err)
		return Response{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		logger.Errorw("gateway read body failed", "url", logURL(resp.Request.URL), "status", resp.StatusCode, "err", err)
		return Response{}, err
	}
	return Response{
		StatusCode: resp.StatusCode,
		Body:       body,
		URL:        logURL(resp.Request.URL),
	}, nil
}

// GetJSON 发送请求并把 JSONP 内部的 JSON 解到 dest；用于 challenge、logout 等需要具体 DTO 的调用。
func GetJSON(rawURL string, params url.Values, dest interface{}) error {
	resp, err := Fetch(rawURL, params)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 500 {
		return fmt.Errorf("gateway unavailable (HTTP %d)", resp.StatusCode)
	}
	payload, ok := jsonpPayload(resp.Body)
	if !ok {
		logger.Warnw("gateway response is not JSONP",
			"url", resp.URL, "status", resp.StatusCode, "body", truncateForLog(sanitizeForLog(string(resp.Body))))
		return fmt.Errorf("gateway response is not JSONP (HTTP %d)", resp.StatusCode)
	}
	if err := json.Unmarshal(payload, dest); err != nil {
		logger.Warnw("gateway response is not valid JSON",
			"url", resp.URL, "status", resp.StatusCode,
			"body", truncateForLog(sanitizeForLog(string(resp.Body))), "err", err)
		return err
	}
	return nil
}
