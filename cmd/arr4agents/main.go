// Command arr4agents is an MCP server to manage a self-hosted *arr stack.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/Angelmmiguel/arr4agents/guides"
	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/lidarr"
	"github.com/Angelmmiguel/arr4agents/internal/prowlarr"
	"github.com/Angelmmiguel/arr4agents/internal/qbittorrent"
	"github.com/Angelmmiguel/arr4agents/internal/radarr"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
	"github.com/Angelmmiguel/arr4agents/internal/server"
	"github.com/Angelmmiguel/arr4agents/internal/sonarr"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = ""

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "arr4agents:", err)
		os.Exit(1)
	}
}

func run() error {
	defaultConfig := "config.toml"
	if v, ok := os.LookupEnv(config.EnvPrefix + "CONFIG"); ok {
		defaultConfig = v
	}

	var (
		configPath  = flag.String("config", defaultConfig, "path to the TOML configuration file (env "+config.EnvPrefix+"CONFIG)")
		transport   = flag.String("transport", "", "override server.transport: http or stdio")
		showVersion = flag.Bool("version", false, "print the version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(getVersion())
		return nil
	}

	// The file is required only when given with --config, so a container can
	// be configured with environment variables alone.
	explicit := false
	flag.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "config" })

	lookupEnv := os.LookupEnv
	if *transport != "" {
		lookupEnv = func(k string) (string, bool) {
			if k == config.EnvPrefix+"SERVER_TRANSPORT" {
				return *transport, true
			}
			return os.LookupEnv(k)
		}
	}
	cfg, err := config.Load(*configPath, explicit, lookupEnv)
	if err != nil {
		return err
	}

	// Logs go to stderr: stdout carries the protocol with the stdio transport.
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.Server.LogLevel))
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	userAgent := "arr4agents/" + getVersion()
	var services []*registry.Service
	for _, s := range []struct {
		cfg *config.Service
		new func(*config.Service, string) *registry.Service
	}{
		{cfg.Radarr, radarr.NewService},
		{cfg.Sonarr, sonarr.NewService},
		{cfg.Lidarr, lidarr.NewService},
		{cfg.Prowlarr, prowlarr.NewService},
		{cfg.QBittorrent, qbittorrent.NewService},
	} {
		if s.cfg != nil {
			services = append(services, s.new(s.cfg, userAgent))
		}
	}
	reg := registry.New(services...)

	gs, err := guides.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	checkServices(ctx, logger, services)

	srv := server.New(reg, gs, getVersion(), logger)
	logger.Info("starting arr4agents", "version", getVersion(), "transport", cfg.Server.Transport, "services", reg.Names())
	if cfg.Server.Transport == config.TransportStdio {
		return srv.ServeStdio(ctx)
	}
	if cfg.Server.AuthToken == "" {
		logger.Warn("no auth_token set: every service is read-only, so the MCP endpoint is open to anyone who can reach it")
	}
	return srv.ServeHTTP(ctx, cfg.Server.Listen, cfg.Server.AuthToken)
}

// checkServices logs whether each service is reachable. Failures are not
// fatal: the service may come up later.
func checkServices(ctx context.Context, logger *slog.Logger, services []*registry.Service) {
	for _, svc := range services {
		if svc.Check == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := svc.Check(ctx)
		cancel()
		if err != nil {
			logger.Warn("service not reachable", "service", svc.Name, "error", err)
		} else {
			logger.Info("service reachable", "service", svc.Name, "read_only", svc.ReadOnly)
		}
	}
}

func getVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
