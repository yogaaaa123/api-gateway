package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/satria/api-gateway/internal/config"
)

// stubFinder is a RouteFinder returning a fixed route (or nil).
type stubFinder struct {
	route *config.Route
}

func (s stubFinder) Find(string) *config.Route { return s.route }

func authedRoute() *config.Route {
	return &config.Route{Prefix: "/api/users", Upstream: "http://upstream", Auth: true}
}

func publicRoute() *config.Route {
	return &config.Route{Prefix: "/public", Upstream: "http://upstream", Auth: false}
}

func TestAuthRejectsMissingKey(t *testing.T) {
	handler := Auth([]string{"secret"}, stubFinder{authedRoute()}, okHandler())
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/users", nil))

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
	if body := w.Body.String(); body != `{"error":"invalid or missing API key"}`+"\n" {
		t.Errorf("body = %q, want invalid or missing API key JSON", body)
	}
}

func TestAuthRejectsWrongKey(t *testing.T) {
	handler := Auth([]string{"secret"}, stubFinder{authedRoute()}, okHandler())
	req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	req.Header.Set(HeaderAPIKey, "wrong")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
}

func TestAuthAcceptsValidKey(t *testing.T) {
	handler := Auth([]string{"secret"}, stubFinder{authedRoute()}, okHandler())
	req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	req.Header.Set(HeaderAPIKey, "secret")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
}

func TestAuthSkipsPublicRoute(t *testing.T) {
	handler := Auth([]string{"secret"}, stubFinder{publicRoute()}, okHandler())
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/public", nil))

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 (auth disabled on route)", w.Code)
	}
}

func TestAuthPassesUnknownPathThrough(t *testing.T) {
	handler := Auth([]string{"secret"}, stubFinder{nil}, okHandler())
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/unknown", nil))

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 (unknown path deferred to router's 404)", w.Code)
	}
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}
