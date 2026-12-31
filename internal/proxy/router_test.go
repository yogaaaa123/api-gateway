package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/satria/api-gateway/internal/config"
)

func newTestRouter(t *testing.T, routes ...config.Route) *Router {
	t.Helper()
	r, err := New(routes)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return r
}

func TestFindLongestPrefix(t *testing.T) {
	r := newTestRouter(t,
		config.Route{Prefix: "/api", Upstream: "http://api.example"},
		config.Route{Prefix: "/api/users", Upstream: "http://users.example"},
	)
	tests := []struct {
		path string
		want string // matched prefix, "" for no match
	}{
		{"/api/users/42", "/api/users"},
		{"/api/users", "/api/users"},
		{"/api/orders", "/api"},
		{"/api", "/api"},
		{"/apix", ""},
		{"/healthz", ""},
		{"/", ""},
	}
	for _, tt := range tests {
		got := r.Find(tt.path)
		if tt.want == "" {
			if got != nil {
				t.Errorf("Find(%q) = %+v, want nil", tt.path, got)
			}
			continue
		}
		if got == nil {
			t.Errorf("Find(%q) = nil, want prefix %q", tt.path, tt.want)
		} else if got.Prefix != tt.want {
			t.Errorf("Find(%q) = prefix %q, want %q", tt.path, got.Prefix, tt.want)
		}
	}
}

func TestServeHTTPForwardsToUpstream(t *testing.T) {
	var gotPath, gotMethod, gotForwardedFor string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.String()
		gotMethod = r.Method
		gotForwardedFor = r.Header.Get("X-Forwarded-For")
		io.WriteString(w, "upstream response")
	}))
	defer upstream.Close()

	r := newTestRouter(t, config.Route{Prefix: "/api", Upstream: upstream.URL})

	req := httptest.NewRequest(http.MethodPost, "/api/users?verbose=1", strings.NewReader(`{"a":1}`))
	req.Header.Set("X-API-Key", "secret")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("upstream method = %q, want POST", gotMethod)
	}
	if gotPath != "/api/users?verbose=1" {
		t.Errorf("upstream path = %q, want %q", gotPath, "/api/users?verbose=1")
	}
	if gotForwardedFor == "" {
		t.Error("X-Forwarded-For not set on forwarded request")
	}
	if body := w.Body.String(); body != "upstream response" {
		t.Errorf("body = %q, want upstream response", body)
	}
}

func TestServeHTTPUnknownRoute(t *testing.T) {
	r := newTestRouter(t, config.Route{Prefix: "/api", Upstream: "http://api.example"})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/tidak-ada", nil))

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
	if got := w.Body.String(); got != `{"error":"route not found"}`+"\n" {
		t.Errorf("body = %q, want route not found JSON", got)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
}

func TestUpstreamUnavailable(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	upstreamURL := upstream.URL
	upstream.Close() // port now refuses connections

	r := newTestRouter(t, config.Route{Prefix: "/api", Upstream: upstreamURL})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/x", nil))

	if w.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, "unavailable") {
		t.Errorf("body = %q, want it to mention unavailable upstream", body)
	}
}
