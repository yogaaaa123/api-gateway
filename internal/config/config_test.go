package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validYAML = `
listen: "127.0.0.1:9999"
routes:
  - prefix: "/api/users"
    upstream: "http://localhost:9001"
    auth: true
  - prefix: "/public"
    upstream: "http://localhost:9002"
    auth: false
api_keys:
  - "key-one"
  - "key-two"
rate_limit:
  rps: 5.5
  burst: 10
`

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestLoad(t *testing.T) {
	cfg, err := Load(writeTemp(t, validYAML))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:9999" {
		t.Errorf("Listen = %q, want %q", cfg.Listen, "127.0.0.1:9999")
	}
	if len(cfg.Routes) != 2 {
		t.Fatalf("len(Routes) = %d, want 2", len(cfg.Routes))
	}
	if cfg.Routes[0].Prefix != "/api/users" || cfg.Routes[0].Upstream != "http://localhost:9001" || !cfg.Routes[0].Auth {
		t.Errorf("Routes[0] = %+v, want prefix /api/users, upstream http://localhost:9001, auth true", cfg.Routes[0])
	}
	if cfg.Routes[1].Auth {
		t.Errorf("Routes[1].Auth = true, want false")
	}
	if len(cfg.APIKeys) != 2 || cfg.APIKeys[0] != "key-one" {
		t.Errorf("APIKeys = %v, want [key-one key-two]", cfg.APIKeys)
	}
	if cfg.RateLimit.RPS != 5.5 || cfg.RateLimit.Burst != 10 {
		t.Errorf("RateLimit = %+v, want rps 5.5, burst 10", cfg.RateLimit)
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(writeTemp(t, `
routes:
  - prefix: "/api"
    upstream: "http://localhost:9001"
rate_limit:
  rps: 3.2
`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != ":8080" {
		t.Errorf("Listen = %q, want default %q", cfg.Listen, ":8080")
	}
	if cfg.RateLimit.Burst != 4 {
		t.Errorf("Burst = %d, want ceil(3.2) = 4", cfg.RateLimit.Burst)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name:    "prefix tanpa slash",
			yaml:    "routes:\n  - prefix: \"api\"\n    upstream: \"http://localhost:9001\"\n",
			wantErr: "must start with '/'",
		},
		{
			name:    "upstream bukan URL absolut",
			yaml:    "routes:\n  - prefix: \"/api\"\n    upstream: \"localhost:9001\"\n",
			wantErr: "must be an absolute URL",
		},
		{
			name:    "upstream skema ftp",
			yaml:    "routes:\n  - prefix: \"/api\"\n    upstream: \"ftp://localhost:9001\"\n",
			wantErr: "must use http or https",
		},
		{
			name:    "api key kosong",
			yaml:    "api_keys:\n  - \"\"\n",
			wantErr: "key must not be empty",
		},
		{
			name:    "rps negatif",
			yaml:    "rate_limit:\n  rps: -1\n",
			wantErr: "rate_limit.rps must be >= 0",
		},
		{
			name:    "burst tanpa rps",
			yaml:    "rate_limit:\n  burst: 5\n",
			wantErr: "requires rate_limit.rps > 0",
		},
		{
			name:    "yaml invalid",
			yaml:    "routes: [",
			wantErr: "parse config",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeTemp(t, tt.yaml))
			if err == nil {
				t.Fatalf("Load succeeded, want error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "tidak-ada.yaml"))
	if err == nil {
		t.Fatal("Load succeeded, want error")
	}
}
