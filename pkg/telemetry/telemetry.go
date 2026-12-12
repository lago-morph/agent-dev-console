package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Config is the telemetry configuration of one binary.
type Config struct {
	// ServiceName is the service.name resource attribute: "adc-console" or
	// "adc-inbound-proxy". Required.
	ServiceName string
	// ServiceVersion is the service.version resource attribute; empty leaves
	// the attribute out.
	ServiceVersion string
	// OTLPEndpoint is the OTLP gRPC endpoint for traces and metrics (chart
	// value telemetry.otlp.endpoint), for example
	// "http://otel-collector.observability.svc:4317": scheme http (plaintext)
	// or https (TLS), host and port, nothing else. Required.
	OTLPEndpoint string
	// ResourceAttributes are further resource attributes (chart value
	// telemetry.resourceAttributes), for example deployment.environment.
	ResourceAttributes map[string]string
}

// Setup wires the telemetry of a binary. It installs, process-wide:
//   - a tracer provider and a meter provider that export over OTLP gRPC to
//     cfg.OTLPEndpoint, with the resource attributes from cfg;
//   - the W3C tracecontext and baggage propagators;
//   - a default slog logger that writes JSON lines to standard output through
//     NewLogHandler.
//
// The returned function flushes and stops the exporters; call it before the
// process exits.
func Setup(ctx context.Context, cfg Config) (shutdown func(context.Context) error, err error) {
	if cfg.ServiceName == "" {
		return nil, errors.New("telemetry: Config.ServiceName is empty")
	}
	if err := checkEndpoint(cfg.OTLPEndpoint); err != nil {
		return nil, err
	}

	attrs := make([]attribute.KeyValue, 0, len(cfg.ResourceAttributes)+2)
	for k, v := range cfg.ResourceAttributes {
		attrs = append(attrs, attribute.String(k, v))
	}
	attrs = append(attrs, attribute.String("service.name", cfg.ServiceName))
	if cfg.ServiceVersion != "" {
		attrs = append(attrs, attribute.String("service.version", cfg.ServiceVersion))
	}
	res := resource.NewSchemaless(attrs...)

	traceExporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpointURL(cfg.OTLPEndpoint))
	if err != nil {
		return nil, err
	}
	metricExporter, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithEndpointURL(cfg.OTLPEndpoint))
	if err != nil {
		return nil, errors.Join(err, traceExporter.Shutdown(ctx))
	}

	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(queryFreeExporter{traceExporter}),
		sdktrace.WithResource(res),
	)
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
		sdkmetric.WithResource(res),
	)

	otel.SetTracerProvider(tracerProvider)
	otel.SetMeterProvider(meterProvider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	slog.SetDefault(slog.New(NewLogHandler(os.Stdout)))

	return func(ctx context.Context) error {
		return errors.Join(tracerProvider.Shutdown(ctx), meterProvider.Shutdown(ctx))
	}, nil
}

// checkEndpoint accepts only "http://host:port" and "https://host:port".
func checkEndpoint(endpoint string) error {
	// The value is not echoed in the errors: a mistyped one may hold userinfo.
	const form = "telemetry: Config.OTLPEndpoint is not of the form http://host:port or https://host:port"
	u, err := url.Parse(endpoint)
	if err != nil {
		return errors.New(form)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.Port() == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New(form)
	}
	return nil
}

// Meter returns the meter a component registers its metrics with. name is the
// import path of the calling package. The metrics are exported by the meter
// provider that Setup installs.
func Meter(name string) metric.Meter {
	return otel.Meter(name)
}
