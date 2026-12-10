// Command teamflare runs the Teamflare console: the web app and its API in
// one binary.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	// Report time zones load anywhere, even without the system's zoneinfo.
	_ "time/tzdata"

	"github.com/modelflare-ai/teamflare/internal/channel"
	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/core"
	"github.com/modelflare-ai/teamflare/internal/hosted"
	"github.com/modelflare-ai/teamflare/internal/httpapi"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/source/demo"
	"github.com/modelflare-ai/teamflare/internal/store"
	"github.com/modelflare-ai/teamflare/internal/webassets"
	costadvisor "github.com/modelflare-ai/teamflare/plugins/cost-advisor/server"
	usageinsights "github.com/modelflare-ai/teamflare/plugins/usage-insights/server"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// plugins is the list of installed plugins, in menu order. To install a
// plugin, put its directory under plugins/ and add it here and to
// web/src/plugins/registry.ts.
func plugins() []plugin.Plugin {
	return []plugin.Plugin{
		core.New(),
		usageinsights.New(),
		costadvisor.New(),
	}
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	addr := envOr("TEAMFLARE_ADDR", ":8080")
	modelflare.UserAgent = "Teamflare/" + version
	connector.UserAgent = "Teamflare/" + version
	opts := httpapi.Options{
		Demo:          demo.New(),
		Plugins:       plugins(),
		Web:           webassets.FS(),
		Version:       version,
		ModelflareURL: envOr("TEAMFLARE_MODELFLARE_URL", modelflare.DefaultURL),
		PublicURL:     os.Getenv("TEAMFLARE_PUBLIC_URL"),
		InstanceName:  os.Getenv("TEAMFLARE_INSTANCE_NAME"),
		DemoOnly:      os.Getenv("TEAMFLARE_DEMO_ONLY") == "true",
	}
	var handler http.Handler
	switch {
	case opts.DemoOnly:
		srv, err := httpapi.New(opts)
		if err != nil {
			slog.Error("starting failed", "err", err)
			os.Exit(1)
		}
		handler = srv
	default:
		dataDir := envOr("TEAMFLARE_DATA_DIR", "data")
		keys, err := secret.Load(dataDir, os.Getenv("TEAMFLARE_SECRET_KEY"))
		if err != nil {
			slog.Error("loading the instance secret failed", "err", err)
			os.Exit(1)
		}
		if os.Getenv("TEAMFLARE_HOSTED") == "true" {
			// Modelflare's own deployment: every enterprise's console, at
			// teamflare.dev/console and inside modelflare.dev/org.
			h, err := hosted.New(hosted.Config{
				Template:      opts,
				DataDir:       dataDir,
				Keys:          keys,
				PublicURL:     opts.PublicURL,
				ModelflareURL: opts.ModelflareURL,
				HostedKey:     os.Getenv("TEAMFLARE_HOSTED_KEY"),
				ClientID:      os.Getenv("TEAMFLARE_OIDC_CLIENT_ID"),
				ClientSecret:  os.Getenv("TEAMFLARE_OIDC_CLIENT_SECRET"),
			})
			if err != nil {
				slog.Error("starting failed", "err", err)
				os.Exit(1)
			}
			handler = h
			break
		}
		opts.Keys = keys
		opts.Store = store.New(dataDir, keys)
		opts.Settings = store.NewSealed[connector.Settings](dataDir, "settings.enc", keys)
		opts.State = store.NewSealed[httpapi.State](dataDir, "state.enc", keys)
		opts.Channels = channel.NewManager(dataDir, keys)
		srv, err := httpapi.New(opts)
		if err != nil {
			slog.Error("starting failed", "err", err)
			os.Exit(1)
		}
		handler = srv
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		slog.Info("teamflare listening", "addr", addr, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		slog.Error("shutdown", "err", err)
	}
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
