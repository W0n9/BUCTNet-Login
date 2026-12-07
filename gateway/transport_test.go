package gateway

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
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
	t.Cleanup(srv.Close)

	resp, err := NewClient(time.Second).Fetch(srv.URL, url.Values{"x": {"1"}})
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

	if _, err := NewClient(time.Second).Fetch(srv.URL, nil); err == nil {
		t.Fatal("want network error, got nil")
	}
}

func TestGetJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`jQuery1({"challenge":"abc","client_ip":"10.0.0.1"})`))
	}))
	t.Cleanup(srv.Close)

	var got struct {
		Challenge string `json:"challenge"`
	}
	if err := NewClient(time.Second).GetJSON(srv.URL, nil, &got); err != nil {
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
	t.Cleanup(srv.Close)

	var got struct{}
	if err := NewClient(time.Second).GetJSON(srv.URL, nil, &got); err == nil {
		t.Fatal("want error for non-JSONP response, got nil")
	}
}

func TestLocationDoesNotFollowRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/next")
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(srv.Close)

	status, location, err := NewNoRedirectClient(time.Second).Location(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusFound {
		t.Fatalf("status = %d, want %d", status, http.StatusFound)
	}
	if location != "/next" {
		t.Fatalf("location = %q, want /next", location)
	}
}

func TestClientFollowsRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/final", http.StatusFound)
	})
	mux.HandleFunc("/final", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	resp, err := NewClient(time.Second).Fetch(srv.URL+"/redirect", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(resp.URL, "/final") {
		t.Fatalf("URL = %q, want suffix /final", resp.URL)
	}
	if string(resp.Body) != "ok" {
		t.Fatalf("Body = %q, want ok", string(resp.Body))
	}
}
