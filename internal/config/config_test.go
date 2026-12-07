package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func envMap(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFile(t *testing.T) {
	path := writeFile(t, `
[server]
transport = "http"
listen = "127.0.0.1:9000"
auth_token = "secret"

[radarr]
url = "http://radarr:7878/"
api_key = "key"
read_only = true
timeout = "10s"
`)
	cfg, err := Load(path, true, envMap(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Listen != "127.0.0.1:9000" || cfg.Server.AuthToken != "secret" {
		t.Errorf("server = %+v", cfg.Server)
	}
	r := cfg.Radarr
	if r.URL != "http://radarr:7878" || r.APIKey != "key" || !r.ReadOnly || r.Timeout != 10*time.Second {
		t.Errorf("radarr = %+v", r)
	}
	if cfg.Server.LogLevel != "info" {
		t.Errorf("log level default = %q", cfg.Server.LogLevel)
	}
}

func TestLoadEnvOnly(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"), false, envMap(map[string]string{
		"ARR4AGENTS_SERVER_AUTH_TOKEN": "tok",
		"ARR4AGENTS_RADARR_URL":        "https://radarr.example.com",
		"ARR4AGENTS_RADARR_API_KEY":    "key",
		"ARR4AGENTS_RADARR_READ_ONLY":  "true",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Transport != TransportHTTP || cfg.Server.Listen != "0.0.0.0:8080" {
		t.Errorf("defaults not applied: %+v", cfg.Server)
	}
	if cfg.Radarr == nil || !cfg.Radarr.ReadOnly || cfg.Radarr.Timeout != defaultTimeout {
		t.Errorf("radarr = %+v", cfg.Radarr)
	}
}

func TestEnvOverridesFile(t *testing.T) {
	path := writeFile(t, `
[server]
transport = "stdio"
[radarr]
url = "http://radarr:7878"
api_key = "from-file"
`)
	cfg, err := Load(path, true, envMap(map[string]string{"ARR4AGENTS_RADARR_API_KEY": "from-env"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Radarr.APIKey != "from-env" {
		t.Errorf("api key = %q", cfg.Radarr.APIKey)
	}
}

func TestEmptyEnvIsUnset(t *testing.T) {
	path := writeFile(t, `
[server]
auth_token = "from-file"
[radarr]
url = "http://radarr:7878"
api_key = "key"
`)
	cfg, err := Load(path, true, envMap(map[string]string{
		"ARR4AGENTS_SERVER_AUTH_TOKEN": "",
		"ARR4AGENTS_RADARR_URL":        "",
		"ARR4AGENTS_RADARR_READ_ONLY":  "",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.AuthToken != "from-file" || cfg.Radarr.URL != "http://radarr:7878" {
		t.Errorf("empty env overrode the file: %+v %+v", cfg.Server, cfg.Radarr)
	}

	// A service whose variables are all empty is not enabled.
	_, err = Load("", false, envMap(map[string]string{
		"ARR4AGENTS_SERVER_TRANSPORT": "stdio",
		"ARR4AGENTS_RADARR_URL":       "",
		"ARR4AGENTS_RADARR_API_KEY":   "",
	}))
	if err == nil || !strings.Contains(err.Error(), "no services configured") {
		t.Errorf("err = %v", err)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name, file string
		env        map[string]string
		want       []string
	}{
		{
			name: "unknown key",
			file: "[radarr]\nurl = \"http://r\"\napi-key = \"x\"\n",
			want: []string{"unknown keys: radarr.api-key"},
		},
		{
			name: "missing token and key",
			file: "[radarr]\nurl = \"http://r\"\n",
			want: []string{"auth_token is required", "radarr: api_key is required"},
		},
		{
			name: "no services",
			file: "[server]\ntransport = \"stdio\"\n",
			want: []string{"no services configured"},
		},
		{
			name: "bad url and transport",
			file: "[server]\ntransport = \"sse\"\n[radarr]\nurl = \"radarr:7878\"\napi_key = \"k\"\n",
			want: []string{"server.transport must be", "url must be an http(s) URL"},
		},
		{
			name: "bad env bool",
			file: "[server]\ntransport = \"stdio\"\n",
			env:  map[string]string{"ARR4AGENTS_RADARR_READ_ONLY": "maybe"},
			want: []string{"READ_ONLY: \"maybe\" is not a boolean"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeFile(t, tt.file), true, envMap(tt.env))
			if err == nil {
				t.Fatal("expected error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

func TestTokenOptionalWhenReadOnly(t *testing.T) {
	file := "[radarr]\nurl = \"http://r\"\napi_key = \"k\"\nread_only = true\n"
	cfg, err := Load(writeFile(t, file), true, envMap(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.AuthToken != "" || cfg.HasWritable() {
		t.Errorf("server = %+v, writable = %v", cfg.Server, cfg.HasWritable())
	}

	// Making the service writable requires the token again.
	_, err = Load(writeFile(t, file), true, envMap(map[string]string{"ARR4AGENTS_RADARR_READ_ONLY": "false"}))
	if err == nil || !strings.Contains(err.Error(), "auth_token is required") {
		t.Errorf("writable without token: err = %v", err)
	}
}

func TestRequiredFileMissing(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.toml"), true, envMap(nil))
	if err == nil || !strings.Contains(err.Error(), "missing.toml") {
		t.Fatalf("err = %v", err)
	}
}

func TestEveryServiceFromEnv(t *testing.T) {
	env := map[string]string{"ARR4AGENTS_SERVER_TRANSPORT": "stdio"}
	for _, name := range []string{"RADARR", "SONARR", "LIDARR", "PROWLARR"} {
		env["ARR4AGENTS_"+name+"_URL"] = "http://" + strings.ToLower(name)
		env["ARR4AGENTS_"+name+"_API_KEY"] = "key"
	}
	cfg, err := Load("", false, envMap(env))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(cfg.Services()); got != 4 {
		t.Errorf("services = %v", cfg.Services())
	}
	if cfg.Sonarr == nil || cfg.Sonarr.URL != "http://sonarr" || cfg.Sonarr.Timeout != defaultTimeout {
		t.Errorf("sonarr = %+v", cfg.Sonarr)
	}
}
