// Package keepalive 实现 keepalive 的探测—判定—重连状态机。
package keepalive

import (
	"context"
	"time"

	"github.com/W0n9/BUCTNet-Login/gateway"
	"github.com/W0n9/BUCTNet-Login/logger"
)

const (
	defaultInterval  = 30 * time.Second
	minRetryInterval = 5 * time.Second
	maxRetryInterval = 15 * time.Second
	// rejectedCooldown 是网关明确拒绝后暂停自动重登的时长。
	rejectedCooldown = 10 * time.Minute
)

// Decision 是一次探测后的决定：是否尝试重新登录，以及下一次探测前等待多久。
type Decision struct {
	Login bool
	Delay time.Duration
}

// Supervisor 持有 keepalive 的状态：连续失败计数与重登暂停截止时间。
type Supervisor struct {
	interval    time.Duration
	probe       func() gateway.Outcome
	login       func() gateway.Outcome
	failures    int
	pausedUntil time.Time
}

// New 创建 supervisor；probe 与 login 通常接 core.Info / core.Login，测试可接假结局。
func New(interval time.Duration, probe, login func() gateway.Outcome) *Supervisor {
	if interval <= 0 {
		interval = defaultInterval
	}
	return &Supervisor{interval: interval, probe: probe, login: login}
}

// Decide 根据一次网关结局更新状态并返回下一步决定。它不做 I/O。
func (s *Supervisor) Decide(outcome gateway.Outcome, now time.Time) Decision {
	switch outcome.Kind {
	case gateway.Online:
		s.failures = 0
		s.pausedUntil = time.Time{}
		return Decision{Delay: s.interval}
	case gateway.GatewayUnavailable:
		s.failures++
		return Decision{Delay: retryDelay(s.interval, s.failures)}
	case gateway.Rejected:
		s.failures = 0
		s.pausedUntil = now.Add(rejectedCooldown)
		return Decision{Delay: s.interval}
	case gateway.OfflineNeedsLogin:
		if now.Before(s.pausedUntil) {
			return Decision{Delay: s.interval}
		}
		s.pausedUntil = time.Time{}
		return Decision{Login: true, Delay: s.interval}
	default:
		s.failures++
		return Decision{Delay: retryDelay(s.interval, s.failures)}
	}
}

// Run 循环执行「探测 → 决定 → 登录 → 等待」，直到 ctx 取消。
func (s *Supervisor) Run(ctx context.Context) {
	outcome := s.probe()
	for {
		now := time.Now()
		decision := s.Decide(outcome, now)
		s.logDecision(outcome, decision, now)

		if decision.Login {
			logger.Info("检测到网络离线，尝试重新登录...")
			result := s.login()
			outcome = result
			decision = s.Decide(outcome, time.Now())
			switch result.Kind {
			case gateway.Online:
				logger.Info("重新登录成功")
			case gateway.Rejected:
				logger.Warnf("重新登录被拒绝，暂停自动重登 %s: %v", rejectedCooldown, result.Err)
			default:
				logger.Warnf("重新登录失败，%s 后重试: %v", decision.Delay, result.Err)
			}
		}

		timer := time.NewTimer(decision.Delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			outcome = s.probe()
		}
	}
}

func (s *Supervisor) logDecision(outcome gateway.Outcome, decision Decision, now time.Time) {
	switch outcome.Kind {
	case gateway.Online:
		logger.Debug("网络在线，无需重连")
	case gateway.GatewayUnavailable:
		logger.Warnf("网关暂时不可用，%s 后重试: %v", decision.Delay, outcome.Err)
	case gateway.Rejected:
		logger.Warnf("网关拒绝请求，暂停自动重登 %s: %v", rejectedCooldown, outcome.Err)
	case gateway.OfflineNeedsLogin:
		if !decision.Login && !s.pausedUntil.IsZero() {
			logger.Debugf("自动重登暂停中，%s 后重试", s.pausedUntil.Sub(now).Round(time.Second))
		}
	}
}

// RetryLimit 返回有效退避上限；正常检查间隔本身更长时以正常间隔为准。
func RetryLimit(base time.Duration) time.Duration {
	if base > maxRetryInterval {
		return base
	}
	return maxRetryInterval
}

// retryDelay 返回连续失败 failures 次后的下一次检查间隔。
func retryDelay(base time.Duration, failures int) time.Duration {
	if base < minRetryInterval {
		base = minRetryInterval
	}
	if failures < 1 {
		failures = 1
	}
	limit := RetryLimit(base)
	d := base
	for i := 1; i < failures; i++ {
		d *= 2
		if d >= limit {
			return limit
		}
	}
	return d
}
