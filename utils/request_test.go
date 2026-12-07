package utils

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type testInfo struct {
	UserName string `json:"user_name"`
	Error    string `json:"error"`
}

func TestGetJson(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		wantOffline bool
		wantStatus  int
		wantErr     bool
		wantName    string
	}{
		{
			name:     "有效 JSONP",
			status:   http.StatusOK,
			body:     `jsonp1({"user_name":"alice","error":"ok"})`,
			wantName: "alice",
		},
		{
			name:        "纯文本 not_online",
			status:      http.StatusOK,
			body:        "not_online",
			wantOffline: true,
			wantStatus:  http.StatusOK,
		},
		{
			name:        "空响应体",
			status:      http.StatusOK,
			body:        "",
			wantOffline: true,
			wantStatus:  http.StatusOK,
		},
		{
			name:        "502 错误页（无括号）",
			status:      http.StatusBadGateway,
			body:        "<html><body>502 Bad Gateway</body></html>",
			wantOffline: true,
			wantStatus:  http.StatusBadGateway,
		},
		{
			name:    "含括号的 HTML 不应误判为离线",
			status:  http.StatusOK,
			body:    `<html><script>top.location.href=foo(bar)</script></html>`,
			wantErr: true,
		},
		{
			name:    "jQuery 回调但非标准 JSON",
			status:  http.StatusOK,
			body:    `jQuery1_1776844570754({client_ip: "10.12.125.45", ecode: 0})`,
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			var got testInfo
			err := GetJson(srv.URL, url.Values{}, &got)

			switch {
			case tc.wantOffline:
				if !errors.Is(err, ErrNotOnline) {
					t.Fatalf("want ErrNotOnline, got %v", err)
				}
				var gwErr *GatewayResponseError
				if !errors.As(err, &gwErr) {
					t.Fatalf("want *GatewayResponseError, got %T", err)
				}
				if gwErr.StatusCode != tc.wantStatus {
					t.Fatalf("status = %d, want %d", gwErr.StatusCode, tc.wantStatus)
				}
			case tc.wantErr:
				if err == nil {
					t.Fatal("want error, got nil")
				}
				if errors.Is(err, ErrNotOnline) {
					t.Fatalf("want a parse error, got ErrNotOnline")
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got.UserName != tc.wantName {
					t.Fatalf("user_name = %q, want %q", got.UserName, tc.wantName)
				}
			}
		})
	}
}

func TestSanitizeForLog(t *testing.T) {
	in := "Internal Server Error\x00\x00\nsecond\x01line"
	want := "Internal Server Error\nsecondline"
	if got := sanitizeForLog(in); got != want {
		t.Fatalf("sanitizeForLog(%q) = %q, want %q", in, got, want)
	}
}
