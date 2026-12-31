package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/satria/api-gateway/internal/ratelimit"
)

func TestRateLimitAllowsWithinBudget(t *testing.T) {
	limiter, _ := ratelimit.NewLimiter(1, 2)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := RateLimit(limiter, next)

	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set(HeaderAPIKey, "key-a")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, w.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderAPIKey, "key-a")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, "rate limit exceeded") {
		t.Errorf("body = %q, want rate limit exceeded", body)
	}
	if ra := w.Header().Get("Retry-After"); ra == "" {
		t.Error("Retry-After header missing on 429 response")
	}
}

func TestRateLimitKeysByAPIKey(t *testing.T) {
	limiter, _ := ratelimit.NewLimiter(1, 1)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := RateLimit(limiter, next)

	// Drain the bucket for key-a.
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderAPIKey, "key-a")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	// key-a is now exhausted...
	req = httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderAPIKey, "key-a")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("key-a: status = %d, want 429", w.Code)
	}

	// ...but key-b has its own bucket.
	req = httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderAPIKey, "key-b")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("key-b: status = %d, want 200", w.Code)
	}
}

func TestRateLimitFallsBackToIP(t *testing.T) {
	limiter, _ := ratelimit.NewLimiter(1, 1)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := RateLimit(limiter, next)

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "203.0.113.7:54321"
	handler.ServeHTTP(httptest.NewRecorder(), req)

	req = httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "203.0.113.7:9999" // same host, different port
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429 (bucket keyed by IP, not host:port)", w.Code)
	}
}
