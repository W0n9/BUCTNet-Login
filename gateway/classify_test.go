package gateway

import (
	"net/http"
	"testing"
)

func jsonpBody(inner string) []byte {
	return []byte("jQuery123_456(" + inner + ")")
}

func TestJSONPPayload(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
		ok   bool
	}{
		{"标准 JSONP", `jQuery1({"a":1})`, `{"a":1}`, true},
		{"带空白", "  jQuery1({ \"a\": 1 })  ", `{ "a": 1 }`, true},
		{"HTML 含括号", `<html><script>top.location.href=foo(bar)</script></html>`, "", false},
		{"HTML 带点前缀", `<script>window.x(y)</script>`, "", false},
		{"无括号", `not jsonp`, "", false},
		{"括号内不是 JSON", `jQuery1(not-json)`, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := jsonpPayload([]byte(tc.body))
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v (payload %q)", ok, tc.ok, string(got))
			}
			if string(got) != tc.want {
				t.Fatalf("payload = %q, want %q", string(got), tc.want)
			}
		})
	}
}

func TestClassifyInfo(t *testing.T) {
	cases := []struct {
		name     string
		resp     Response
		want     Kind
		wantName string
	}{
		{
			name:     "在线",
			resp:     Response{StatusCode: http.StatusOK, Body: jsonpBody(`{"user_name":"alice"}`)},
			want:     Online,
			wantName: "alice",
		},
		{
			name: "JSONP 但 user_name 为空",
			resp: Response{StatusCode: http.StatusOK, Body: jsonpBody(`{"user_name":""}`)},
			want: OfflineNeedsLogin,
		},
		{
			name: "200 非 JSONP 页面",
			resp: Response{StatusCode: http.StatusOK, Body: []byte("<html>login</html>")},
			want: OfflineNeedsLogin,
		},
		{
			name: "200 非 JSONP 且含括号",
			resp: Response{
				StatusCode: http.StatusOK,
				Body:       []byte(`<html><script>top.location.href=foo(bar)</script></html>`),
			},
			want: OfflineNeedsLogin,
		},
		{
			name: "502 错误页（无括号）",
			resp: Response{StatusCode: http.StatusBadGateway, Body: []byte("<html>bad gateway</html>")},
			want: GatewayUnavailable,
		},
		{
			name: "502 错误页（含括号）",
			resp: Response{StatusCode: http.StatusBadGateway, Body: []byte(`<html>foo(bar)</html>`)},
			want: GatewayUnavailable,
		},
		{
			name: "200 JSONP 但无法解析",
			resp: Response{StatusCode: http.StatusOK, Body: []byte(`jQuery1({client_ip: "10.0.0.1"})`)},
			want: GatewayUnavailable,
		},
		{
			name: "4xx",
			resp: Response{StatusCode: http.StatusForbidden, Body: []byte("forbidden")},
			want: Rejected,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyInfo(tc.resp)
			if got.Kind != tc.want {
				t.Fatalf("Kind = %s, want %s", got.Kind, tc.want)
			}
			switch tc.want {
			case Online:
				if got.Info == nil || got.Info.UserName != tc.wantName {
					t.Fatalf("Info = %+v, want user_name %q", got.Info, tc.wantName)
				}
			case GatewayUnavailable, Rejected:
				if got.Err == nil {
					t.Fatalf("expected Err for %s", tc.want)
				}
			}
		})
	}
}

func TestClassifyLogin(t *testing.T) {
	cases := []struct {
		name       string
		resp       Response
		want       Kind
		wantReason string
	}{
		{
			name: "登录成功",
			resp: Response{StatusCode: http.StatusOK, Body: jsonpBody(`{"res":"ok"}`)},
			want: Online,
		},
		{
			name:       "被拒绝",
			resp:       Response{StatusCode: http.StatusOK, Body: jsonpBody(`{"res":"speed_limit_error","error":"speed_limit_error"}`)},
			want:       Rejected,
			wantReason: "speed_limit_error",
		},
		{
			name:       "欠费",
			resp:       Response{StatusCode: http.StatusOK, Body: jsonpBody(`{"res":"failed","error_msg":"Arrearage users"}`)},
			want:       Rejected,
			wantReason: "Arrearage users",
		},
		{
			name: "502 含括号",
			resp: Response{StatusCode: http.StatusBadGateway, Body: []byte(`<html>foo(bar)</html>`)},
			want: GatewayUnavailable,
		},
		{
			name: "200 非 JSONP",
			resp: Response{StatusCode: http.StatusOK, Body: []byte("<html>login</html>")},
			want: GatewayUnavailable,
		},
		{
			name: "200 JSONP 但无法解析",
			resp: Response{StatusCode: http.StatusOK, Body: []byte(`jQuery1({res: ok})`)},
			want: GatewayUnavailable,
		},
		{
			name:       "4xx",
			resp:       Response{StatusCode: http.StatusUnauthorized, Body: []byte("unauthorized")},
			want:       Rejected,
			wantReason: "HTTP 401",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyLogin(tc.resp)
			if got.Kind != tc.want {
				t.Fatalf("Kind = %s, want %s", got.Kind, tc.want)
			}
			if tc.wantReason != "" && got.Reason != tc.wantReason {
				t.Fatalf("Reason = %q, want %q", got.Reason, tc.wantReason)
			}
			if (tc.want == GatewayUnavailable || tc.want == Rejected) && got.Err == nil {
				t.Fatalf("expected Err for %s", tc.want)
			}
		})
	}
}
