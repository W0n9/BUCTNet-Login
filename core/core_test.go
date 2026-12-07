package core

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/W0n9/BUCTNet-Login/config"
	"github.com/W0n9/BUCTNet-Login/gateway"
	"github.com/W0n9/BUCTNet-Login/model"
)

func testConfig(baseURL string) *config.Config {
	return &config.Config{
		BaseURL:      baseURL,
		APITimeout:   2 * time.Second,
		ChallengeURL: "/challenge",
		PortalURL:    "/portal",
		SucceedURL:   "/info",
	}
}

// testToken 使用真实的 32 位 challenge 长度；XEncode 的密钥需要至少 4 个 32 位分组。
const testToken = "0123456789abcdef0123456789abcdef"

func newFakePortal(t *testing.T, portalBody string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/step2", http.StatusFound)
	})
	mux.HandleFunc("/step2", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/portal?ac_id=7", http.StatusFound)
	})
	mux.HandleFunc("/challenge", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`jQuery1({"challenge":"` + testToken + `","client_ip":"10.0.0.1"})`))
	})
	mux.HandleFunc("/portal", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(portalBody))
	})
	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`jQuery1({"user_name":"alice"})`))
	})
	return httptest.NewServer(mux)
}

func TestPrepare(t *testing.T) {
	srv := newFakePortal(t, `jQuery1({"res":"ok"})`)
	defer srv.Close()

	acid, err := New(testConfig(srv.URL)).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if acid != 7 {
		t.Fatalf("ac_id = %d, want 7", acid)
	}
}

func TestInfoOutcomes(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   gateway.Kind
	}{
		{"在线", http.StatusOK, `jQuery1({"user_name":"alice"})`, gateway.Online},
		{"离线", http.StatusOK, `<html>login</html>`, gateway.OfflineNeedsLogin},
		{"网关不可用", http.StatusBadGateway, `oops`, gateway.GatewayUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			got := New(testConfig(srv.URL)).Info()
			if got.Kind != tc.want {
				t.Fatalf("Kind = %s, want %s", got.Kind, tc.want)
			}
			if tc.want == gateway.Online && (got.Info == nil || got.Info.UserName != "alice") {
				t.Fatalf("Info = %+v, want user_name alice", got.Info)
			}
		})
	}
}

func TestLoginSuccess(t *testing.T) {
	srv := newFakePortal(t, `jQuery1({"res":"ok"})`)
	defer srv.Close()

	account := &model.Account{Username: "alice", Password: "secret"}
	outcome := New(testConfig(srv.URL)).Login(account)
	if outcome.Kind != gateway.Online {
		t.Fatalf("Kind = %s, want online", outcome.Kind)
	}
	if account.AccessToken != testToken {
		t.Fatalf("AccessToken = %q, want %q", account.AccessToken, testToken)
	}
	if account.Acid != 7 {
		t.Fatalf("Acid = %d, want 7", account.Acid)
	}
}

func TestLoginRejected(t *testing.T) {
	srv := newFakePortal(t, `jQuery1({"res":"failed","error_msg":"Password is error"})`)
	defer srv.Close()

	outcome := New(testConfig(srv.URL)).Login(&model.Account{Username: "alice", Password: "wrong"})
	if outcome.Kind != gateway.Rejected {
		t.Fatalf("Kind = %s, want rejected", outcome.Kind)
	}
	if outcome.Err == nil || outcome.Err.Error() != "密码错误" {
		t.Fatalf("Err = %v, want 密码错误", outcome.Err)
	}
}

func TestLogout(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"成功", `jQuery1({"error":"ok"})`, false},
		{"失败", `jQuery1({"error":"failed"})`, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			account := &model.Account{Username: "alice", AccessToken: "token", Acid: 7}
			err := New(testConfig(srv.URL)).Logout(account)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if account.AccessToken != "" || account.Acid != 0 {
				t.Fatalf("account not cleared: %+v", account)
			}
		})
	}
}
