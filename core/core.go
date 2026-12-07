// core 封装校园网门户 HTTP 流程：准备 ac_id、challenge、登录/注销/查询。
package core

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/W0n9/BUCTNet-Login/config"
	"github.com/W0n9/BUCTNet-Login/gateway"
	"github.com/W0n9/BUCTNet-Login/hash"
	"github.com/W0n9/BUCTNet-Login/logger"
	"github.com/W0n9/BUCTNet-Login/model"
)

// Portal 是校园网门户的调用面；配置与 HTTP client 在构造时注入。
type Portal struct {
	cfg      *config.Config
	client   *gateway.Client
	redirect *gateway.Client
}

// New 构造 Portal；cfg 为 nil 时使用默认配置。
func New(cfg *config.Config) *Portal {
	if cfg == nil {
		cfg = config.GetConfig()
	}
	timeout := cfg.APITimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Portal{
		cfg:      cfg,
		client:   gateway.NewClient(timeout),
		redirect: gateway.NewNoRedirectClient(timeout),
	}
}

// Prepare 跟随门户重定向，从最终 URL 解析出 ac_id。
func (p *Portal) Prepare() (int, error) {
	base, err := url.Parse(p.cfg.BaseURL)
	if err != nil {
		return 1, fmt.Errorf("解析门户地址失败: %w", err)
	}

	status, firstLoc, err := p.redirect.Location(base.String())
	if err != nil {
		return 1, fmt.Errorf("请求门户首页失败: %w", err)
	}
	if status >= 500 {
		return 1, fmt.Errorf("门户首页返回 HTTP %d，网关可能不可用", status)
	}
	if firstLoc == "" {
		return 1, fmt.Errorf("门户首页未返回重定向地址（HTTP %d）", status)
	}
	secondURL, err := base.Parse(firstLoc)
	if err != nil {
		return 1, fmt.Errorf("解析门户跳转地址失败: %w", err)
	}

	status, target, err := p.redirect.Location(secondURL.String())
	if err != nil {
		return 1, fmt.Errorf("请求门户跳转页失败: %w", err)
	}
	if status >= 500 {
		return 1, fmt.Errorf("门户跳转页返回 HTTP %d，网关可能不可用", status)
	}
	if target == "" {
		return 1, fmt.Errorf("门户跳转页未返回重定向地址（HTTP %d）", status)
	}

	query, err := base.Parse(target)
	if err != nil {
		return 1, fmt.Errorf("解析门户跳转地址失败: %w", err)
	}
	acid := query.Query().Get("ac_id")
	if acid == "" {
		return 1, fmt.Errorf("门户跳转地址缺少 ac_id: %s", target)
	}
	acID, err := strconv.Atoi(acid)
	if err != nil {
		return 1, fmt.Errorf("解析 ac_id 失败: %w", err)
	}
	return acID, nil
}

// Login 门户登录：解析 ac_id → 取 challenge/token → 带加密 info/chksum 提交表单。
// 成功时返回 Online，并写回 account 的 token/acid；被网关明确拒绝时返回 Rejected。
func (p *Portal) Login(account *model.Account) gateway.Outcome {
	logger.Debugw("Login", "username", account.Username)

	// 跟随门户跳转，得到当前线路的 ac_id
	acid, err := p.Prepare()
	if err != nil {
		logger.Debugw("prepare error", "err", err)
		return gateway.Outcome{Kind: gateway.GatewayUnavailable, Err: err}
	}

	username := account.Username

	// 创建登录表单
	formLogin := model.Login(username, account.Password, acid)

	rc, err := p.getChallenge(username)
	if err != nil {
		logger.Debugw("get challenge error", "err", err)
		return gateway.Outcome{Kind: gateway.GatewayUnavailable, Err: err}
	}

	// challenge 同时作为后续 HMAC / XEncode 的密钥
	token := rc.Challenge
	ip := rc.ClientIp
	if strings.TrimSpace(token) == "" {
		return gateway.Outcome{Kind: gateway.GatewayUnavailable, Err: fmt.Errorf("获取 challenge 失败: token 为空")}
	}
	// XEncode 按 32 位分组读取密钥；过短的 challenge 会越界。
	if len(token) < 16 {
		return gateway.Outcome{Kind: gateway.GatewayUnavailable, Err: fmt.Errorf("challenge 长度异常: %d", len(token))}
	}

	formLogin.Set("ip", ip)
	formLogin.Set("info", hash.GenInfo(formLogin, token))
	formLogin.Set("password", hash.PwdHmd5("", token))
	formLogin.Set("chksum", hash.Checksum(formLogin, token))

	resp, err := p.client.Fetch(p.cfg.BaseURL+p.cfg.PortalURL, formLogin)
	if err != nil {
		logger.Debugw("request error", "err", err)
		return gateway.Outcome{Kind: gateway.GatewayUnavailable, Err: err}
	}

	outcome := gateway.ClassifyLogin(resp)
	if outcome.Kind == gateway.Rejected {
		outcome.Err = loginError(outcome.Reason)
	}
	if outcome.Kind == gateway.Online {
		account.AccessToken = token
		account.Acid = acid
	}
	return outcome
}

// loginError 把网关的拒绝原因翻译成用户可读的错误。
func loginError(reason string) error {
	switch {
	case strings.Contains(reason, "Arrearage users"):
		return errors.New("已欠费")
	case strings.Contains(reason, "Password is error"):
		return errors.New("密码错误")
	case strings.Contains(reason, "Username is error"):
		return errors.New("用户名错误")
	default:
		return fmt.Errorf("登录失败: %s", reason)
	}
}

// Info 查询在线用户信息（成功页 JSONP），返回网关结局；Online 时 Info 非空。
func (p *Portal) Info() gateway.Outcome {
	resp, err := p.client.Fetch(p.cfg.BaseURL+p.cfg.SucceedURL, url.Values{})
	if err != nil {
		logger.Debugw("info request error", "err", err)
		return gateway.Outcome{Kind: gateway.GatewayUnavailable, Err: err}
	}
	return gateway.ClassifyInfo(resp)
}

// Logout 调用注销接口并清空本地 Account 中的 token/acid。
func (p *Portal) Logout(account *model.Account) (err error) {
	defer func() {
		account.AccessToken = ""
		account.Acid = 0
	}()

	q := model.Logout(account.Username)
	var ra model.ActionResp
	if err = p.client.GetJSON(p.cfg.BaseURL+p.cfg.PortalURL, q, &ra); err != nil {
		logger.Debugw("logout error", "err", err)
		err = ErrRequest
		return
	}
	if ra.Error != "ok" {
		logger.Debugw("logout response", "resp", ra)
		err = ErrRequest
	}
	return
}

// getChallenge 请求网关下发 challenge 与客户端 IP。
func (p *Portal) getChallenge(username string) (res model.ChallengeResp, err error) {
	qc := model.Challenge(username)
	err = p.client.GetJSON(p.cfg.BaseURL+p.cfg.ChallengeURL, qc, &res)
	return
}
