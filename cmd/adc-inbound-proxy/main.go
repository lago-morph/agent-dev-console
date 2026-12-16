// Command adc-inbound-proxy is the Inbound Auth Proxy (docs/04 §3.17): one
// instance of inbound.proxy.instances[], serving one listener per side and
// the ops port (/healthz, /readyz).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/telemetry"
)

type config struct {
	namespace    string
	configMap    string
	sides        map[string]int // side → port
	opsPort      int
	keyFile      string
	identityTTL  time.Duration
	secretWait   time.Duration
	streaming    inbound.StreamConfig
	otlpEndpoint string
	resAttrs     map[string]string
}

func parseFlags(args []string) (config, error) {
	fs := flag.NewFlagSet("adc-inbound-proxy", flag.ContinueOnError)
	var c config
	var sides, attrs string
	fs.StringVar(&c.namespace, "namespace", os.Getenv("POD_NAMESPACE"), "console namespace (routing table and credential Secrets)")
	fs.StringVar(&c.configMap, "routes-configmap", inbound.RouteTableConfigMap, "routing-table ConfigMap")
	fs.StringVar(&sides, "sides", "internal=8080,external=8081", "sides this instance serves and their ports, side=port,...")
	fs.IntVar(&c.opsPort, "ops-port", 9090, "port of /healthz and /readyz")
	fs.StringVar(&c.keyFile, "identity-key-file", "", "file holding the identity JWT signing key")
	fs.DurationVar(&c.identityTTL, "identity-ttl", inbound.DefaultIdentityTTL, "lifetime of the identity JWT")
	fs.DurationVar(&c.secretWait, "config-secret-wait", 10*time.Second, "bounded wait for newly referenced Secrets before a table swap")
	fs.DurationVar(&c.streaming.IdleTimeout, "stream-idle-timeout", inbound.DefaultStreamIdleTimeout, "close an SSE stream whose upstream sent nothing for this long (0: never)")
	fs.DurationVar(&c.streaming.KeepAliveInterval, "stream-keepalive-interval", inbound.DefaultStreamKeepAliveInterval, "send an SSE keep-alive comment on a stream silent for this long (0: never)")
	fs.StringVar(&c.otlpEndpoint, "otlp-endpoint", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), "OTLP gRPC endpoint http(s)://host:port")
	fs.StringVar(&attrs, "resource-attributes", "", "further resource attributes, k=v,...")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if c.namespace == "" {
		return c, errors.New("-namespace (or POD_NAMESPACE) is required")
	}
	if c.keyFile == "" {
		return c, errors.New("-identity-key-file is required")
	}
	if c.otlpEndpoint == "" {
		return c, errors.New("-otlp-endpoint (or OTEL_EXPORTER_OTLP_ENDPOINT) is required")
	}
	if c.streaming.IdleTimeout < 0 || c.streaming.KeepAliveInterval < 0 {
		return c, errors.New("-stream-idle-timeout and -stream-keepalive-interval must not be negative")
	}
	c.sides = map[string]int{}
	for _, kv := range strings.Split(sides, ",") {
		side, port, ok := strings.Cut(kv, "=")
		p, err := strconv.Atoi(port)
		if !ok || err != nil || (side != inbound.SideInternal && side != inbound.SideExternal) || c.sides[side] != 0 {
			return c, fmt.Errorf("-sides: bad entry %q", kv)
		}
		c.sides[side] = p
	}
	c.resAttrs = map[string]string{}
	if attrs != "" {
		for _, kv := range strings.Split(attrs, ",") {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return c, fmt.Errorf("-resource-attributes: bad entry %q", kv)
			}
			c.resAttrs[k] = v
		}
	}
	return c, nil
}

func main() {
	cfg, err := parseFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		slog.Error("adc-inbound-proxy", "error", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config) error {
	shutdown, err := telemetry.Setup(ctx, telemetry.Config{
		ServiceName:        "adc-inbound-proxy",
		OTLPEndpoint:       cfg.otlpEndpoint,
		ResourceAttributes: cfg.resAttrs,
	})
	if err != nil {
		return err
	}
	defer func() { _ = shutdown(context.Background()) }()

	rc, err := rest.InClusterConfig()
	if err != nil {
		return err
	}
	client, err := kubernetes.NewForConfig(rc)
	if err != nil {
		return err
	}
	loadErrors, err := telemetry.Meter("github.com/lago-morph/agent-dev-console/cmd/adc-inbound-proxy").
		Int64Counter("adc_inbound_routes_load_errors_total")
	if err != nil {
		return err
	}
	sides := make([]string, 0, len(cfg.sides))
	for s := range cfg.sides {
		sides = append(sides, s)
	}
	src := inbound.NewSource(inbound.SourceConfig{
		Client: client, Namespace: cfg.namespace, ConfigMap: cfg.configMap,
		Sides: sides, SecretWait: cfg.secretWait, LoadErrors: loadErrors,
	})
	return serve(ctx, cfg, src, src.Run, http.DefaultTransport.(*http.Transport).Clone())
}

// serve runs the source, the side listeners and the ops listener until ctx
// ends or one of them fails.
func serve(ctx context.Context, cfg config, src *inbound.Source, runSource func(context.Context) error, transport http.RoundTripper) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errc := make(chan error, len(cfg.sides)+2)
	go func() { errc <- runSource(ctx) }()

	var servers []*http.Server
	for side, port := range cfg.sides {
		h := inbound.NewHandler(inbound.HandlerConfig{
			Side:           side,
			Table:          src.Table,
			Secret:         src.Secret,
			Authenticators: inbound.Authenticators(),
			Filter:         inbound.StripFilter{},
			Identity: inbound.JWTForwarder{
				TTL: cfg.identityTTL,
				Key: func() ([]byte, error) { return os.ReadFile(cfg.keyFile) },
			},
			Transport: transport,
			Streaming: cfg.streaming,
			// adc-eye.1: provider API calls of the pull request filter.
			PRFilter: inbound.PRFilter{Client: &http.Client{
				Timeout:   10 * time.Second,
				Transport: telemetry.Transport(http.DefaultTransport.(*http.Transport).Clone()),
			}},
		})
		servers = append(servers, &http.Server{Addr: ":" + strconv.Itoa(port), Handler: telemetry.Handler(h)})
	}
	servers = append(servers, &http.Server{Addr: ":" + strconv.Itoa(cfg.opsPort), Handler: opsHandler(src)})
	for _, s := range servers {
		ln, err := net.Listen("tcp", s.Addr)
		if err != nil {
			return err
		}
		go func() { errc <- s.Serve(ln) }()
	}
	slog.Info("adc-inbound-proxy started", "namespace", cfg.namespace, "sides", fmt.Sprint(cfg.sides))

	var err error
	select {
	case <-ctx.Done():
	case err = <-errc:
	}
	cancel()
	sctx, scancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer scancel()
	for _, s := range servers {
		_ = s.Shutdown(sctx)
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// opsHandler serves /healthz (the process runs) and /readyz (a routing
// table is loaded).
func opsHandler(src *inbound.Source) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !src.Ready() {
			http.Error(w, "no routing table loaded", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	return mux
}
