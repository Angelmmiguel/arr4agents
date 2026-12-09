// Package config loads the arr4agents configuration from a TOML file and
// environment variables.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// EnvPrefix is the prefix of every environment variable read by arr4agents.
const EnvPrefix = "ARR4AGENTS_"

// Transports supported by the server.
const (
	TransportHTTP  = "http"
	TransportStdio = "stdio"
)

const defaultTimeout = 30 * time.Second

// Config is the complete arr4agents configuration.
type Config struct {
	Server      Server   `toml:"server"`
	Radarr      *Service `toml:"radarr"`
	Sonarr      *Service `toml:"sonarr"`
	Lidarr      *Service `toml:"lidarr"`
	Prowlarr    *Service `toml:"prowlarr"`
	QBittorrent *Service `toml:"qbittorrent"`
}

// Server configures the MCP server.
type Server struct {
	// Transport is "http" (default) or "stdio".
	Transport string `toml:"transport"`
	// Listen is the address for the HTTP transport.
	Listen string `toml:"listen"`
	// AuthToken is the bearer token clients must send to the HTTP transport.
	// It is optional when every service is read-only.
	AuthToken string `toml:"auth_token"`
	// LogLevel is one of debug, info, warn, error.
	LogLevel string `toml:"log_level"`
}

// Service configures the connection to one service.
type Service struct {
	URL    string `toml:"url"`
	APIKey string `toml:"api_key"`
	// Username and Password log in to qBittorrent versions without API
	// keys (before 5.2). Other services don't use them.
	Username string        `toml:"username"`
	Password string        `toml:"password"`
	ReadOnly bool          `toml:"read_only"`
	Timeout  time.Duration `toml:"timeout"`
}

// Load reads the configuration. The file at path is optional unless
// required is true: a missing file means the configuration comes only from
// environment variables. lookupEnv is usually os.LookupEnv.
func Load(path string, required bool, lookupEnv func(string) (string, bool)) (*Config, error) {
	cfg := &Config{}

	if path != "" {
		md, err := toml.DecodeFile(path, cfg)
		switch {
		case errors.Is(err, fs.ErrNotExist) && !required:
			// Environment-only configuration.
		case err != nil:
			return nil, fmt.Errorf("reading %s: %w", path, err)
		default:
			if undecoded := md.Undecoded(); len(undecoded) > 0 {
				keys := make([]string, len(undecoded))
				for i, k := range undecoded {
					keys[i] = k.String()
				}
				return nil, fmt.Errorf("reading %s: unknown keys: %s", path, strings.Join(keys, ", "))
			}
		}
	}

	if err := cfg.applyEnv(lookupEnv); err != nil {
		return nil, err
	}
	cfg.applyDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadFromOS is Load with the process environment.
func LoadFromOS(path string, required bool) (*Config, error) {
	return Load(path, required, os.LookupEnv)
}

func (c *Config) applyEnv(lookupEnv func(string) (string, bool)) error {
	// Empty variables count as unset: container UIs like Unraid's pass
	// every variable of a template, even the ones left empty.
	env := func(key string) (string, bool) {
		v, ok := lookupEnv(EnvPrefix + key)
		return v, ok && v != ""
	}

	for key, dst := range map[string]*string{
		"SERVER_TRANSPORT":  &c.Server.Transport,
		"SERVER_LISTEN":     &c.Server.Listen,
		"SERVER_AUTH_TOKEN": &c.Server.AuthToken,
		"SERVER_LOG_LEVEL":  &c.Server.LogLevel,
	} {
		if v, ok := env(key); ok {
			*dst = v
		}
	}

	for _, s := range c.slots() {
		svc, err := serviceFromEnv(*s.svc, strings.ToUpper(s.name), env)
		if err != nil {
			return err
		}
		*s.svc = svc
	}
	return nil
}

// serviceFromEnv overrides svc with environment variables. A service that is
// not in the file is created when any of its variables is set.
func serviceFromEnv(svc *Service, name string, env func(string) (string, bool)) (*Service, error) {
	get := func(key string) (string, bool) { return env(name + "_" + key) }

	url, hasURL := get("URL")
	key, hasKey := get("API_KEY")
	user, hasUser := get("USERNAME")
	pass, hasPass := get("PASSWORD")
	readOnly, hasReadOnly := get("READ_ONLY")
	timeout, hasTimeout := get("TIMEOUT")
	if svc == nil {
		if !hasURL && !hasKey && !hasUser && !hasPass && !hasReadOnly && !hasTimeout {
			return nil, nil
		}
		svc = &Service{}
	}

	if hasURL {
		svc.URL = url
	}
	if hasKey {
		svc.APIKey = key
	}
	if hasUser {
		svc.Username = user
	}
	if hasPass {
		svc.Password = pass
	}
	if hasReadOnly {
		v, err := strconv.ParseBool(readOnly)
		if err != nil {
			return nil, fmt.Errorf("%s%s_READ_ONLY: %q is not a boolean", EnvPrefix, name, readOnly)
		}
		svc.ReadOnly = v
	}
	if hasTimeout {
		v, err := time.ParseDuration(timeout)
		if err != nil {
			return nil, fmt.Errorf("%s%s_TIMEOUT: %q is not a duration (e.g. 30s)", EnvPrefix, name, timeout)
		}
		svc.Timeout = v
	}
	return svc, nil
}

func (c *Config) applyDefaults() {
	if c.Server.Transport == "" {
		c.Server.Transport = TransportHTTP
	}
	if c.Server.Listen == "" {
		c.Server.Listen = "0.0.0.0:8080"
	}
	if c.Server.LogLevel == "" {
		c.Server.LogLevel = "info"
	}
	for _, svc := range c.Services() {
		if svc.Timeout == 0 {
			svc.Timeout = defaultTimeout
		}
		svc.URL = strings.TrimRight(svc.URL, "/")
	}
}

func (c *Config) validate() error {
	var errs []error

	switch c.Server.Transport {
	case TransportHTTP:
		if c.Server.AuthToken == "" && c.HasWritable() {
			errs = append(errs, errors.New("server.auth_token is required for the http transport unless every service is read_only"))
		}
	case TransportStdio:
	default:
		errs = append(errs, fmt.Errorf("server.transport must be %q or %q, got %q", TransportHTTP, TransportStdio, c.Server.Transport))
	}

	if !slices.Contains([]string{"debug", "info", "warn", "error"}, c.Server.LogLevel) {
		errs = append(errs, fmt.Errorf("server.log_level must be debug, info, warn or error, got %q", c.Server.LogLevel))
	}

	services := c.Services()
	if len(services) == 0 {
		errs = append(errs, errors.New("no services configured: add a section like [radarr], or set variables like "+EnvPrefix+"RADARR_URL and "+EnvPrefix+"RADARR_API_KEY"))
	}
	for name, svc := range services {
		if err := svc.validate(name); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}

	return errors.Join(errs...)
}

func (s *Service) validate(name string) error {
	var errs []error
	u, err := url.Parse(s.URL)
	switch {
	case s.URL == "":
		errs = append(errs, errors.New("url is required"))
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		errs = append(errs, fmt.Errorf("url must be an http(s) URL like http://host:port, got %q", s.URL))
	}
	if name == "qbittorrent" {
		// No credentials is valid: qBittorrent can skip authentication for
		// clients in a whitelisted subnet.
		switch {
		case s.APIKey != "" && s.Username != "":
			errs = append(errs, errors.New("set api_key or username and password, not both"))
		case s.Username != "" && s.Password == "":
			errs = append(errs, errors.New("password is required with username"))
		case s.Username == "" && s.Password != "":
			errs = append(errs, errors.New("username is required with password"))
		}
	} else {
		if s.APIKey == "" {
			errs = append(errs, errors.New("api_key is required"))
		}
		if s.Username != "" || s.Password != "" {
			errs = append(errs, errors.New("username and password are only used by qbittorrent: use api_key"))
		}
	}
	if s.Timeout < 0 {
		errs = append(errs, errors.New("timeout must be positive"))
	}
	return errors.Join(errs...)
}

// HasWritable reports whether any service allows write actions.
func (c *Config) HasWritable() bool {
	for _, svc := range c.Services() {
		if !svc.ReadOnly {
			return true
		}
	}
	return false
}

type slot struct {
	name string
	svc  **Service
}

// slots returns every service field by name, configured or not.
func (c *Config) slots() []slot {
	return []slot{
		{"radarr", &c.Radarr},
		{"sonarr", &c.Sonarr},
		{"lidarr", &c.Lidarr},
		{"prowlarr", &c.Prowlarr},
		{"qbittorrent", &c.QBittorrent},
	}
}

// Services returns the configured services by name.
func (c *Config) Services() map[string]*Service {
	services := map[string]*Service{}
	for _, s := range c.slots() {
		if *s.svc != nil {
			services[s.name] = *s.svc
		}
	}
	return services
}
