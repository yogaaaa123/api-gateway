package middleware

import (
	"net"
	"net/http"

	"github.com/satria/api-gateway/internal/ratelimit"
	"github.com/satria/api-gateway/internal/respond"
)

// HeaderAPIKey is the header carrying the client's API key.
const HeaderAPIKey = "X-API-Key"

// RateLimit rejects requests that exceed the per-client token bucket budget.
// A client is identified by its API key, falling back to its IP address.
func RateLimit(limiter *ratelimit.Limiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(HeaderAPIKey)
		if key == "" {
			key = clientIP(r)
		}
		if !limiter.Allow(key) {
			w.Header().Set("Retry-After", "1")
			respond.Error(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP extracts the host part of the peer address.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
