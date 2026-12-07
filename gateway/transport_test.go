package gateway

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("callback") == "" {
			t.Error("missing callback parameter")
		}
		if r.URL.Query().Get("_") == "" {
			t.Error("missing cache-busting parameter")
		}
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>bad gateway</html>"))
	}))
	defer srv.Close()

	resp, err := Fetch(srv.URL, url.Values{"x": {"1"}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("StatusCode = %d, want %d", resp.StatusCode, http.StatusBadGateway)
	}
	if string(resp.Body) != "<html>bad gateway</html>" {
		t.Fatalf("Body = %q", string(resp.Body))
	}
	if resp.URL == "" {
		t.Fatal("URL should not be empty")
	}
}

func TestFetchNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.Close()

	if _, err := Fetch(srv.URL, nil); err == nil {
		t.Fatal("want network error, got nil")
	}
}

func TestGetJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`jQuery1({"challenge":"abc","client_ip":"10.0.0.1"})`))
	}))
	defer srv.Close()

	var got struct {
		Challenge string `json:"challenge"`
	}
	if err := GetJSON(srv.URL, nil, &got); err != nil {
		t.Fatal(err)
	}
	if got.Challenge != "abc" {
		t.Fatalf("Challenge = %q, want abc", got.Challenge)
	}
}

func TestGetJSONNonJSONP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><script>foo(bar)</script></html>`))
	}))
	defer srv.Close()

	var got struct{}
	if err := GetJSON(srv.URL, nil, &got); err == nil {
		t.Fatal("want error for non-JSONP response, got nil")
	}
}
