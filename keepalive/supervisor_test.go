package keepalive

import (
	"context"
	"testing"
	"time"

	"github.com/W0n9/BUCTNet-Login/gateway"
)

func TestRetryDelay(t *testing.T) {
	cases := []struct {
		name     string
		base     time.Duration
		failures int
		want     time.Duration
	}{
		{"1 秒基准首次失败", time.Second, 1, 5 * time.Second},
		{"1 秒基准第二次失败", time.Second, 2, 10 * time.Second},
		{"1 秒基准第三次失败", time.Second, 3, 15 * time.Second},
		{"1 秒基准封顶 15 秒", time.Second, 4, 15 * time.Second},
		{"连续大量失败保持封顶", time.Second, 100, 15 * time.Second},
		{"3 秒基准首次失败", 3 * time.Second, 1, 5 * time.Second},
		{"3 秒基准第二次失败", 3 * time.Second, 2, 10 * time.Second},
		{"3 秒基准第三次失败", 3 * time.Second, 3, 15 * time.Second},
		{"20 秒基准不缩短", 20 * time.Second, 1, 20 * time.Second},
		{"20 秒基准保持上限", 20 * time.Second, 2, 20 * time.Second},
		{"30 秒基准不缩短", 30 * time.Second, 1, 30 * time.Second},
		{"30 秒基准保持上限", 30 * time.Second, 2, 30 * time.Second},
		{"failures 为 0 按首次处理", time.Second, 0, 5 * time.Second},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := retryDelay(tc.base, tc.failures); got != tc.want {
				t.Fatalf("retryDelay(%s, %d) = %s, want %s", tc.base, tc.failures, got, tc.want)
			}
		})
	}
}

func TestDecide(t *testing.T) {
	now := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)

	t.Run("在线重置失败计数", func(t *testing.T) {
		s := New(2*time.Second, nil, nil)
		_ = s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
		_ = s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
		d := s.Decide(gateway.Outcome{Kind: gateway.Online}, now)
		if d.Login || d.Delay != 2*time.Second {
			t.Fatalf("Online: Login=%v Delay=%s", d.Login, d.Delay)
		}
		d = s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
		if d.Delay != 5*time.Second {
			t.Fatalf("失败计数未重置: Delay=%s, want 5s", d.Delay)
		}
	})

	t.Run("连续网关不可用退避", func(t *testing.T) {
		s := New(2*time.Second, nil, nil)
		want := []time.Duration{5 * time.Second, 10 * time.Second, 15 * time.Second, 15 * time.Second}
		for i, w := range want {
			d := s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
			if d.Login {
				t.Fatalf("第 %d 次失败不应登录", i+1)
			}
			if d.Delay != w {
				t.Fatalf("第 %d 次失败: Delay=%s, want %s", i+1, d.Delay, w)
			}
		}
	})

	t.Run("离线触发登录", func(t *testing.T) {
		s := New(30*time.Second, nil, nil)
		d := s.Decide(gateway.Outcome{Kind: gateway.OfflineNeedsLogin}, now)
		if !d.Login || d.Delay != 30*time.Second {
			t.Fatalf("OfflineNeedsLogin: Login=%v Delay=%s", d.Login, d.Delay)
		}
	})

	t.Run("被拒绝暂停十分钟", func(t *testing.T) {
		s := New(30*time.Second, nil, nil)
		d := s.Decide(gateway.Outcome{Kind: gateway.Rejected}, now)
		if d.Login || d.Delay != 30*time.Second {
			t.Fatalf("Rejected: Login=%v Delay=%s", d.Login, d.Delay)
		}
		d = s.Decide(gateway.Outcome{Kind: gateway.OfflineNeedsLogin}, now.Add(9*time.Minute))
		if d.Login {
			t.Fatal("冷却期内不应登录")
		}
		d = s.Decide(gateway.Outcome{Kind: gateway.OfflineNeedsLogin}, now.Add(10*time.Minute))
		if !d.Login {
			t.Fatal("冷却到期后应允许登录")
		}
	})

	t.Run("被拒绝重置失败计数", func(t *testing.T) {
		s := New(2*time.Second, nil, nil)
		_ = s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
		_ = s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
		_ = s.Decide(gateway.Outcome{Kind: gateway.Rejected}, now)
		d := s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
		if d.Delay != 5*time.Second {
			t.Fatalf("失败计数未重置: Delay=%s, want 5s", d.Delay)
		}
	})

	t.Run("在线清除暂停", func(t *testing.T) {
		s := New(30*time.Second, nil, nil)
		_ = s.Decide(gateway.Outcome{Kind: gateway.Rejected}, now)
		d := s.Decide(gateway.Outcome{Kind: gateway.Online}, now.Add(time.Minute))
		if d.Login || d.Delay != 30*time.Second {
			t.Fatalf("Online: Login=%v Delay=%s", d.Login, d.Delay)
		}
		d = s.Decide(gateway.Outcome{Kind: gateway.OfflineNeedsLogin}, now.Add(2*time.Minute))
		if !d.Login {
			t.Fatal("在线后不应继续暂停")
		}
	})

	t.Run("登录结果按结局更新状态", func(t *testing.T) {
		s := New(2*time.Second, nil, nil)
		d := s.Decide(gateway.Outcome{Kind: gateway.OfflineNeedsLogin}, now)
		if !d.Login {
			t.Fatal("首次离线应允许登录")
		}
		// 登录被拒绝：进入冷却，下一次探测不登录
		d = s.Decide(gateway.Outcome{Kind: gateway.Rejected}, now)
		if d.Login || d.Delay != 2*time.Second {
			t.Fatalf("Rejected: Login=%v Delay=%s", d.Login, d.Delay)
		}
		d = s.Decide(gateway.Outcome{Kind: gateway.OfflineNeedsLogin}, now.Add(time.Minute))
		if d.Login {
			t.Fatal("登录被拒后冷却期内不应再次登录")
		}
		// 登录返回网关不可用：走退避
		s = New(2*time.Second, nil, nil)
		_ = s.Decide(gateway.Outcome{Kind: gateway.OfflineNeedsLogin}, now)
		d = s.Decide(gateway.Outcome{Kind: gateway.GatewayUnavailable}, now)
		if d.Login || d.Delay != 5*time.Second {
			t.Fatalf("GatewayUnavailable: Login=%v Delay=%s", d.Login, d.Delay)
		}
	})
}

func TestRunExecutesLoginOnOffline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var probes, logins int
	sup := New(time.Millisecond,
		func() gateway.Outcome {
			probes++
			return gateway.Outcome{Kind: gateway.OfflineNeedsLogin}
		},
		func() gateway.Outcome {
			logins++
			cancel() // 登录成功后立即让 Run 退出
			return gateway.Outcome{Kind: gateway.Online}
		},
	)

	sup.Run(ctx)

	if probes != 1 {
		t.Fatalf("probes = %d, want 1", probes)
	}
	if logins != 1 {
		t.Fatalf("logins = %d, want 1", logins)
	}
}

func TestRunDoesNotLoginOnGatewayUnavailable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	var probes int
	sup := New(time.Millisecond,
		func() gateway.Outcome {
			probes++
			return gateway.Outcome{Kind: gateway.GatewayUnavailable}
		},
		func() gateway.Outcome {
			t.Fatal("网关不可用时不应登录")
			return gateway.Outcome{}
		},
	)

	sup.Run(ctx)

	if probes != 1 {
		t.Fatalf("probes = %d, want 1", probes)
	}
}
