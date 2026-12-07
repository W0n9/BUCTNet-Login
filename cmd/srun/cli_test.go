package main

import (
	"testing"
	"time"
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
