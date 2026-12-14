// Command adc-console is the console server: REST API, static UI and the
// in-console manifest generator (docs/04 §3.2, §3.6).
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log, os.Args[1:]); err != nil {
		log.Error("adc-console stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("adc-console", flag.ContinueOnError)
	var (
		configPath = fs.String("config", "/etc/adc/config/values.yaml", "configuration file (the Helm values the console reads)")
		namespace  = fs.String("namespace", "", "console namespace (default: consoleNamespace of the configuration, else $POD_NAMESPACE)")
		cloneDir   = fs.String("clone-dir", "", "directory of the local GitOps clone (default: <mounts.workDir>/repo)")
		tokenFile  = fs.String("git-token-file", "", "file holding the GitOps token (default: mounts.gitopsToken)")
		uiDir      = fs.String("ui-dir", "", "directory of the built console UI (empty: no UI)")
		addr       = fs.String("listen", ":8080", "address of the API and UI")
		healthAddr = fs.String("health-listen", ":8081", "address of /healthz and /readyz")
		secretFile = fs.String("oidc-client-secret-file", "", "file holding auth.oidc.clientSecret (default: mounts.oidcClientSecret)")
		adminsFile = fs.String("admin-subjects-file", "", "admin subject list, ConfigMap adc-admins key subjects (default: mounts.adminSubjects)")
		sessionKey = fs.String("session-key-file", "", "file holding the session cookie key (at least 32 bytes; empty: random per process)")
		devFakes   = fs.Bool("dev-fakes", false, "DEVELOPMENT ONLY: placeholder runtime manifests")
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	// The image's entrypoint passes --ui-dir before the arguments of the
	// container, so a subcommand follows the global flags.
	if fs.Arg(0) == "models-check" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return modelsCheck(ctx, os.Stdout, fs.Args()[1:], nil)
	}
	cfg, err := LoadConfig(*configPath)
	if err != nil {
		return err
	}
	o := Options{Namespace: *namespace, CloneDir: *cloneDir, GitTokenFile: *tokenFile, DevFakes: *devFakes, Logger: log,
		OIDCClientSecretFile: *secretFile, AdminSubjectsFile: *adminsFile, SessionKeyFile: *sessionKey}
	o.fromConfig(cfg, os.Getenv("POD_NAMESPACE"))
	if *uiDir != "" {
		o.UI = os.DirFS(*uiDir)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := Compose(ctx, cfg, o)
	if err != nil {
		return err
	}

	var ready atomic.Bool
	health := &http.Server{Addr: *healthAddr, Handler: healthHandler(&ready), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := health.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("health listener", slog.String("error", err.Error()))
		}
	}()
	if err := c.Start(ctx); err != nil {
		return err
	}
	srv := &http.Server{Addr: *addr, Handler: c.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	ready.Store(true)
	log.Info("adc-console serving", slog.String("listen", *addr))
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	ready.Store(false)
	sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = health.Shutdown(sctx)
	return srv.Shutdown(sctx)
}

// healthHandler serves /healthz (the process is up) and /readyz (the GitOps
// clone is open and the API is serving).
func healthHandler(ready *atomic.Bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return mux
}
