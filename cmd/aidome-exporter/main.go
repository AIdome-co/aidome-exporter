// Command aidome-exporter serves AIdome telemetry totals to Prometheus.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"github.com/alecthomas/kingpin/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/common/promslog"
	"github.com/prometheus/common/promslog/flag"
	"github.com/prometheus/exporter-toolkit/web"
	"github.com/prometheus/exporter-toolkit/web/kingpinflag"

	"github.com/AIdome-co/aidome-exporter/internal/client"
	"github.com/AIdome-co/aidome-exporter/internal/collector"
	"github.com/AIdome-co/aidome-exporter/internal/config"
	"github.com/AIdome-co/aidome-exporter/internal/poller"
)

// version is set at build time with -ldflags.
var version = "dev"

const defaultListenAddress = ":9877"

// revision is the commit the binary was built from.
func revision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	return "unknown"
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stderr)
	stop()
	os.Exit(code)
}

type options struct {
	config    config.Options
	caFile    string
	interval  time.Duration
	timeout   time.Duration
	staleness time.Duration
	health    string
}

func run(ctx context.Context, args []string, stderr io.Writer) int {
	var o options
	app := kingpin.New("aidome-exporter", "Prometheus exporter for the AIdome Telemetry API.")
	app.Version(fmt.Sprintf("%s (revision %s)", version, revision())).HelpFlag.Short('h')
	// --help and --version ask to exit from inside Parse.
	exited := false
	app.UsageWriter(stderr).ErrorWriter(stderr).Terminate(func(int) { exited = true })

	serveCmd := app.Command("serve", "Read AIdome and serve /metrics.").Default()
	app.Flag("config.file", "Configuration file, for several organizations or a metric allowlist.").
		Envar("AIDOME_CONFIG_FILE").StringVar(&o.config.File)
	app.Flag("aidome.url", "AIdome base URL.").Envar("AIDOME_URL").StringVar(&o.config.URL)
	app.Flag("aidome.key-file", "File holding the organization key. Without it, AIDOME_KEY is read.").
		Envar("AIDOME_KEY_FILE").StringVar(&o.config.KeyFile)
	app.Flag("aidome.ca-file", "Extra certificate authority to trust for AIdome.").
		Envar("AIDOME_CA_FILE").StringVar(&o.caFile)
	app.Flag("aidome.allow-http", "Allow sending the key over plain HTTP.").BoolVar(&o.config.AllowHTTP)
	app.Flag("poll.interval", "How often to read AIdome.").Default("60s").DurationVar(&o.interval)
	app.Flag("poll.timeout", "Time limit for one read.").Default("10s").DurationVar(&o.timeout)
	app.Flag("poll.staleness-limit", "How old values may be before they are no longer served.").
		Default("5m").DurationVar(&o.staleness)
	app.Flag("health.listen-address", "Also serve /-/healthy and /-/ready here, without TLS or a password. Use a loopback address.").
		StringVar(&o.health)
	webFlags := kingpinflag.AddFlags(app, defaultListenAddress)

	checkCmd := app.Command("check-config", "Check the configuration, keys and CA file, then exit.")

	healthCmd := app.Command("healthcheck", "Exit 0 if a running exporter answers. For container health checks.")
	healthURL := healthCmd.Flag("url", "Health URL to call.").String()

	logConfig := &promslog.Config{Writer: stderr}
	flag.AddFlags(app, logConfig)

	command, err := app.Parse(args)
	if exited {
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "aidome-exporter:", err)
		return 2
	}
	logger := promslog.New(logConfig)

	switch command {
	case checkCmd.FullCommand():
		if _, _, err := load(o); err != nil {
			_, _ = fmt.Fprintln(stderr, "aidome-exporter:", err)
			return 1
		}
		_, _ = fmt.Fprintln(stderr, "configuration OK")
		return 0
	case healthCmd.FullCommand():
		if err := healthcheck(ctx, *healthURL, *webFlags.WebListenAddresses); err != nil {
			_, _ = fmt.Fprintln(stderr, "unhealthy:", err)
			return 1
		}
		return 0
	case serveCmd.FullCommand():
		if err := serve(ctx, o, webFlags, logger); err != nil {
			logger.Error("Stopping", "err", err)
			return 1
		}
		return 0
	}
	return 0
}

// load validates the settings and reads what they name.
func load(o options) (*config.Config, *http.Client, error) {
	if o.interval < time.Second || o.timeout <= 0 {
		return nil, nil, errors.New("--poll.interval must be at least 1s and --poll.timeout above 0")
	}
	if o.staleness <= o.interval {
		return nil, nil, errors.New("--poll.staleness-limit must be longer than --poll.interval")
	}
	cfg, err := config.Load(o.config)
	if err != nil {
		return nil, nil, err
	}
	httpClient, err := client.NewHTTPClient(o.caFile, o.timeout)
	if err != nil {
		return nil, nil, err
	}
	return cfg, httpClient, nil
}

func serve(ctx context.Context, o options, flags *web.FlagConfig, logger *slog.Logger) error {
	cfg, httpClient, err := load(o)
	if err != nil {
		return err
	}

	pollers := make([]*poller.Poller, 0, len(cfg.Targets))
	states := make([]func() poller.State, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		key := func() (string, error) { return target.Key(os.Getenv) }
		c, err := client.New(target.URL, key, httpClient, "aidome-exporter/"+version)
		if err != nil {
			return fmt.Errorf("target %q: %w", target.Name, err)
		}
		p := poller.New(poller.Options{
			Target: target.Name, Fetcher: c, Interval: o.interval, Staleness: o.staleness, Logger: logger,
		})
		pollers = append(pollers, p)
		states = append(states, p.State)
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collector.New(states, cfg.Metrics.Allow, version, revision(), logger),
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	mux, err := handler(registry, states, logger)
	if err != nil {
		return err
	}
	server := newServer(mux)

	// A probe cannot sign in, so health checks get their own listener.
	var healthServer *http.Server
	var healthListener net.Listener
	if o.health != "" {
		healthListener, err = (&net.ListenConfig{}).Listen(ctx, "tcp", o.health)
		if err != nil {
			return fmt.Errorf("--health.listen-address: %w", err)
		}
		healthMux := http.NewServeMux()
		handleHealth(healthMux, states)
		healthServer = newServer(healthMux)
	}

	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for _, p := range pollers {
		wg.Go(func() { p.Run(ctx) })
	}
	defer func() {
		cancel()
		wg.Wait()
	}()

	serverErr := make(chan error, 2)
	go func() { serverErr <- web.ListenAndServe(server, flags, logger) }()
	if healthServer != nil {
		go func() { serverErr <- healthServer.Serve(healthListener) }()
		defer func() { _ = healthServer.Close() }()
	}
	logger.Info("Started", "version", version, "targets", len(pollers), "interval", o.interval)

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		shutdownCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		return server.Shutdown(shutdownCtx)
	}
}

func newServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}

func handler(registry *prometheus.Registry, states []func() poller.State, logger *slog.Logger) (*http.ServeMux, error) {
	landing, err := web.NewLandingPage(web.LandingConfig{
		Name:        "AIdome Exporter",
		Description: "Prometheus exporter for the AIdome Telemetry API.",
		Version:     version,
		Profiling:   "false",
		Links:       []web.LandingLinks{{Address: "/metrics", Text: "Metrics"}},
	})
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", landing)
	// Instrumented so that failed or partial scrapes can be alerted on.
	mux.Handle("GET /metrics", promhttp.InstrumentMetricHandler(registry, promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		ErrorHandling: promhttp.ContinueOnError,
		ErrorLog:      slog.NewLogLogger(logger.Handler(), slog.LevelError),
		Registry:      registry,
	})))
	handleHealth(mux, states)
	return mux, nil
}

func handleHealth(mux *http.ServeMux, states []func() poller.State) {
	mux.HandleFunc("GET /-/healthy", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok\n")
	})
	// Ready once every target has been tried. A failed read still counts, so
	// that up=0 can be scraped.
	mux.HandleFunc("GET /-/ready", func(w http.ResponseWriter, _ *http.Request) {
		for _, state := range states {
			if !state().Attempted {
				http.Error(w, "waiting for the first read", http.StatusServiceUnavailable)
				return
			}
		}
		_, _ = io.WriteString(w, "ok\n")
	})
}
