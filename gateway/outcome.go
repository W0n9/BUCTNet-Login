// Package gateway 封装校园网门户的 HTTP 出口、JSONP 解析与网关结局判定。
package gateway

import "github.com/W0n9/BUCTNet-Login/model"

// Kind 是网关对一次门户请求的可判定结果。
type Kind int

const (
	// Online 表示网关确认当前会话有效。
	Online Kind = iota
	// OfflineNeedsLogin 表示网关明确未认证，应触发重新登录。
	OfflineNeedsLogin
	// GatewayUnavailable 表示网关暂不可用，应退避重试且不得重新登录。
	GatewayUnavailable
	// Rejected 表示网关明确拒绝请求，不得自动重复登录。
	Rejected
)

// String 返回结局的可读名称。
func (k Kind) String() string {
	switch k {
	case Online:
		return "online"
	case OfflineNeedsLogin:
		return "offline (needs login)"
	case GatewayUnavailable:
		return "gateway unavailable"
	case Rejected:
		return "rejected"
	default:
		return "unknown"
	}
}

// Outcome 是一次门户请求的结局；Info 仅在 Online 时非空。
type Outcome struct {
	Kind       Kind
	StatusCode int
	Info       *model.InfoResp
	Reason     string
	Err        error
}
