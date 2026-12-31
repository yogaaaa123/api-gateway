package middleware

import (
	"net/http"

	"github.com/satria/api-gateway/internal/config"
	"github.com/satria/api-gateway/internal/respond"
)

// RouteFinder looks up the route configuration for a request path.
type RouteFinder interface {
	Find(path string) *config.Route
}

// Auth enforces the API key requirement on routes with auth enabled.
// Requests to routes with auth disabled, and requests whose path matches no
// route (the router will answer 404), pass through untouched.
func Auth(keys []string, finder RouteFinder, next http.Handler) http.Handler {
	valid := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		valid[key] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := finder.Find(r.URL.Path)
		if route == nil || !route.Auth {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := valid[r.Header.Get(HeaderAPIKey)]; !ok {
			respond.Error(w, http.StatusUnauthorized, "invalid or missing API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}
