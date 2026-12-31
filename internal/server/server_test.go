package server

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/satria/api-gateway/internal/config"
)

// discardLogger drops log output so tests stay quiet.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newGateway starts a test server for the given config and returns its URL.
func newGateway(t *testing.T, cfg *config.Config) string {
	t.Helper()
	return newGatewayWithLogger(t, cfg, discardLogger())
}

func newGatewayWithLogger(t *testing.T, cfg *config.Config, logger *slog.Logger) string {
	t.Helper()
	h, err := New(cfg, logger)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts.URL
}

func testConfig(usersURL, ordersURL string, rl config.RateLimit) *config.Config {
	return &config.Config{
		Listen: "127.0.0.1:0",
		Routes: []config.Route{
			{Prefix: "/api/users", Upstream: usersURL, Auth: true},
			{Prefix: "/api/orders", Upstream: ordersURL, Auth: false},
		},
		APIKeys:   []string{"secret-key"},
		RateLimit: rl,
	}
}

func TestGatewayRouting(t *testing.T) {
	users := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"upstream":"users","path":"`+r.URL.Path+`"}`)
	}))
	defer users.Close()
	orders := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"upstream":"orders","path":"`+r.URL.Path+`"}`)
	}))
	defer orders.Close()

	tsURL := newGateway(t, testConfig(users.URL, orders.URL, config.RateLimit{RPS: 1000, Burst: 1000}))

	tests := []struct {
		name       string
		path       string
		apiKey     string
		wantStatus int
		wantBody   string
	}{
		{"route auth dengan API key", "/api/users/42", "secret-key", http.StatusOK, `"upstream":"users","path":"/api/users/42"`},
		{"route publik tanpa API key", "/api/orders", "", http.StatusOK, `"upstream":"orders","path":"/api/orders"`},
		{"route auth tanpa API key", "/api/users/42", "", http.StatusUnauthorized, "invalid or missing API key"},
		{"route auth dengan API key salah", "/api/users/42", "salah", http.StatusUnauthorized, "invalid or missing API key"},
		{"path tak dikenal", "/tidak-ada", "", http.StatusNotFound, "route not found"},
		{"healthz tanpa auth", "/healthz", "", http.StatusOK, `{"status":"ok"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, tsURL+tt.path, nil)
			if tt.apiKey != "" {
				req.Header.Set("X-API-Key", tt.apiKey)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)

			if resp.StatusCode != tt.wantStatus {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if !strings.Contains(string(body), tt.wantBody) {
				t.Errorf("body = %s, want it to contain %s", body, tt.wantBody)
			}
			if id := resp.Header.Get("X-Request-ID"); id == "" {
				t.Error("X-Request-ID missing from response")
			}
		})
	}
}

func TestGatewayRateLimit(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	// rps 0.1 with burst 2: the third rapid request must be rejected.
	cfg := testConfig(upstream.URL, upstream.URL, config.RateLimit{RPS: 0.1, Burst: 2})
	tsURL := newGateway(t, cfg)

	do := func() int {
		req, _ := http.NewRequest(http.MethodGet, tsURL+"/api/orders", nil)
		req.Header.Set("X-API-Key", "rl-client") // isolate this test's bucket
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	for i := 1; i <= 2; i++ {
		if code := do(); code != http.StatusOK {
			t.Errorf("request %d: status = %d, want 200", i, code)
		}
	}
	if code := do(); code != http.StatusTooManyRequests {
		t.Errorf("third request: status = %d, want 429", code)
	}
}

func TestGatewayRequestIDAlwaysPresent(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	tsURL := newGateway(t, testConfig(upstream.URL, upstream.URL, config.RateLimit{RPS: 1000, Burst: 1000}))

	// Every response, including error responses, must carry X-Request-ID.
	paths := []string{"/api/users/1", "/api/orders", "/healthz", "/unknown"}
	for _, path := range paths {
		req, _ := http.NewRequest(http.MethodGet, tsURL+path, nil)
		req.Header.Set("X-API-Key", "secret-key")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: request: %v", path, err)
		}
		resp.Body.Close()
		if id := resp.Header.Get("X-Request-ID"); id == "" {
			t.Errorf("%s: X-Request-ID missing", path)
		}
	}
}

func TestGatewayPreservesIncomingRequestID(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	tsURL := newGateway(t, testConfig(upstream.URL, upstream.URL, config.RateLimit{RPS: 1000, Burst: 1000}))

	req, _ := http.NewRequest(http.MethodGet, tsURL+"/api/orders", nil)
	req.Header.Set("X-Request-ID", "client-id-123")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("X-Request-ID"); got != "client-id-123" {
		t.Errorf("X-Request-ID = %q, want incoming client-id-123 preserved", got)
	}
}

func TestHealthzLogCarriesRequestID(t *testing.T) {
	// Regression: the healthz chain must have RequestID outermost so the
	// logging middleware can read the ID from the request context.
	var buf bytes.Buffer
	cfg := &config.Config{Listen: "127.0.0.1:0"}
	tsURL := newGatewayWithLogger(t, cfg, slog.New(slog.NewTextHandler(&buf, nil)))

	resp, err := http.Get(tsURL + "/healthz")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()

	log := buf.String()
	if !regexp.MustCompile(`request_id=\S+`).MatchString(log) || strings.Contains(log, `request_id=""`) {
		t.Errorf("healthz log %q does not carry a request_id", log)
	}
}
