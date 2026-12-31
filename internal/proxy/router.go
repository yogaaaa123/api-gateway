// Package proxy routes requests to upstream services by path prefix.
package proxy

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strings"

	"github.com/satria/api-gateway/internal/config"
	"github.com/satria/api-gateway/internal/respond"
)

// Router forwards requests to the upstream whose path prefix matches the
// request path; the longest matching prefix wins.
type Router struct {
	routes []*route
}

type route struct {
	cfg   config.Route
	proxy *httputil.ReverseProxy
}

// New builds a Router from the configured routes.
func New(routes []config.Route) (*Router, error) {
	built := make([]*route, 0, len(routes))
	for _, cfg := range routes {
		target, err := url.Parse(cfg.Upstream)
		if err != nil {
			return nil, fmt.Errorf("parse upstream %q: %w", cfg.Upstream, err)
		}
		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			respond.Errorf(w, http.StatusBadGateway, "upstream %s unavailable", cfg.Upstream)
		}
		built = append(built, &route{cfg: cfg, proxy: proxy})
	}
	// Longest prefix first so the most specific route wins.
	sort.SliceStable(built, func(i, j int) bool {
		return len(built[i].cfg.Prefix) > len(built[j].cfg.Prefix)
	})
	return &Router{routes: built}, nil
}

// Find returns the configuration of the route matching path, or nil when no
// route matches. It satisfies middleware.RouteFinder.
func (r *Router) Find(path string) *config.Route {
	if rt := r.find(path); rt != nil {
		cfg := rt.cfg // copy so callers cannot mutate internal state
		return &cfg
	}
	return nil
}

// ServeHTTP forwards the request to the matched upstream, or replies 404.
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if rt := r.find(req.URL.Path); rt != nil {
		rt.proxy.ServeHTTP(w, req)
		return
	}
	respond.Error(w, http.StatusNotFound, "route not found")
}

func (r *Router) find(path string) *route {
	for _, rt := range r.routes {
		if matchPrefix(path, rt.cfg.Prefix) {
			return rt
		}
	}
	return nil
}

// matchPrefix reports whether path falls under prefix. Matching is
// segment-aware: "/api" matches "/api" and "/api/x", but not "/apix".
func matchPrefix(path, prefix string) bool {
	if path == prefix {
		return true
	}
	return strings.HasPrefix(path, strings.TrimSuffix(prefix, "/")+"/")
}
