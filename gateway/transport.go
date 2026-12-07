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

// Response 是网关的一次原始响应。
type Response struct {
	StatusCode int
	Body       []byte
	URL        string
}

// Client 是门户请求的 transport seam：超时与重定向策略在构造时确定。
type Client struct {
	httpClient *http.Client
}

// NewClient 创建会跟随重定向的客户端。
func NewClient(timeout time.Duration) *Client {
	return &Client{httpClient: &http.Client{Timeout: timeout}}
}

// NewNoRedirectClient 创建不跟随重定向的客户端，用于读取门户首页的 Location。
func NewNoRedirectClient(timeout time.Duration) *Client {
	return &Client{httpClient: &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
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
func (c *Client) Fetch(rawURL string, params url.Values) (Response, error) {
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

	resp, err := c.httpClient.Do(req)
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
func (c *Client) GetJSON(rawURL string, params url.Values, dest interface{}) error {
	resp, err := c.Fetch(rawURL, params)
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

// Location 发送一次不附加 JSONP 参数的 GET，返回状态码与 Location 头。
// 配合 NewNoRedirectClient 使用，可以逐跳读取门户重定向而不自动跟随。
func (c *Client) Location(rawURL string) (int, string, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		logger.Warnw("gateway location request failed", "url", rawURL, "err", err)
		return 0, "", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), nil
}
