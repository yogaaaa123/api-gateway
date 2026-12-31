// Package config loads and validates the gateway's YAML configuration.
package config

import (
	"fmt"
	"math"
	"net/url"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Route maps a path prefix to an upstream service.
type Route struct {
	Prefix   string `yaml:"prefix"`
	Upstream string `yaml:"upstream"`
	// Auth requires a valid API key on requests to this route.
	Auth bool `yaml:"auth"`
}

// RateLimit configures the per-client token bucket limiter.
type RateLimit struct {
	// RPS is the sustained refill rate in requests per client per second.
	RPS float64 `yaml:"rps"`
	// Burst is the bucket capacity; 0 means it defaults to ceil(RPS).
	Burst int `yaml:"burst"`
}

// Config is the full gateway configuration.
type Config struct {
	Listen    string     `yaml:"listen"`
	Routes    []Route    `yaml:"routes"`
	APIKeys   []string   `yaml:"api_keys"`
	RateLimit RateLimit  `yaml:"rate_limit"`
}

// Load reads, parses, validates, and defaults the YAML file at path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	cfg.applyDefaults()
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Listen == "" {
		c.Listen = ":8080"
	}
	if c.RateLimit.Burst == 0 {
		c.RateLimit.Burst = int(math.Ceil(c.RateLimit.RPS))
	}
}

func (c *Config) validate() error {
	if c.RateLimit.RPS < 0 {
		return fmt.Errorf("rate_limit.rps must be >= 0, got %v", c.RateLimit.RPS)
	}
	if c.RateLimit.RPS == 0 && c.RateLimit.Burst != 0 {
		return fmt.Errorf("rate_limit.burst requires rate_limit.rps > 0")
	}
	for i, r := range c.Routes {
		if err := validateRoute(i, r); err != nil {
			return err
		}
	}
	for i, key := range c.APIKeys {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("api_keys[%d]: key must not be empty", i)
		}
	}
	return nil
}

func validateRoute(i int, r Route) error {
	if !strings.HasPrefix(r.Prefix, "/") {
		return fmt.Errorf("routes[%d]: prefix %q must start with '/'", i, r.Prefix)
	}
	u, err := url.Parse(r.Upstream)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("routes[%d]: upstream %q must be an absolute URL", i, r.Upstream)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("routes[%d]: upstream %q must use http or https", i, r.Upstream)
	}
	return nil
}
