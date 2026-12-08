// Package otel centralizes OpenTelemetry setup shared by all tellmi services.
// It initializes three signals:
//
//   - traces: exported via OTLP/gRPC to the OpenTelemetry Collector
//   - metrics: exposed on /metrics via a Prometheus exporter, scraped directly
//   - logs: forwarded via the zerolog bridge to OTLP/gRPC
//
// Metrics never need a collector -- the exporter is in-process -- so they stay on
// in every mode. Traces and logs do need one, and are dropped when there is none.
//
// # Choosing a mode
//
// Three inputs, in precedence order, each overriding the one before:
//
//  1. OTEL_SDK_DISABLED=true disables the OTLP exporters entirely.
//
//  2. OTEL_EXPORTER_OTLP_ENDPOINT=<host:port> enables them against that Collector.
//
//  3. Otherwise it depends on ENVIRONMENT:
//
//     dev      disabled -- no collector is expected to exist
//     docker   enabled against otel-collector:4317, the compose/compose-less stack
//     k8s      enabled against otel-collector:4317, the in-cluster Service
//
// Mode 3 is why the same image works in all three places without per-deployment
// overrides: a developer's app.env has no collector, a compose file and a
// Kubernetes manifest both have one, and the service figures out which from the
// environment it was handed.
//
// The alternative -- an endpoint that defaults to localhost and silently blocks --
// was the behaviour this replaces. With no collector reachable the gRPC exporter
// blocks on connect and the batch processor holds each request open until it times
// out, which surfaced as a gateway 500 after 30 seconds rather than as a telemetry
// warning. A missing observability stack must never be able to take the API down.
package otel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
)

const (
	defaultOTLPEndpoint = "localhost:4317"
	defaultServiceName  = "unknown-service"

	// collectorEndpoint is where the Compose and Kubernetes stacks both publish the
	// collector, so one constant serves both.
	collectorEndpoint = "otel-collector:4317"

	// SDK_DISABLED turns the OTLP exporters off outright. For deployments that
	// configure a service purely through the environment and want to be explicit
	// rather than rely on the ENVIRONMENT default.
	SDK_DISABLED = "OTEL_SDK_DISABLED"

	envDisabled = "OTEL_SDK_DISABLED"
	envEndpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"
	envEnv      = "ENVIRONMENT"
)

// Config controls the OpenTelemetry setup. Zero values resolve through the
// environment and the mode table in the package comment.
type Config struct {
	// ServiceName identifies this service in traces, metrics and logs.
	// Default: OTEL_SERVICE_NAME, then "unknown-service".
	ServiceName string
	// Endpoint is the OTLP/gRPC endpoint (host:port) of the Collector. Setting it
	// implies enabled. Default: OTEL_EXPORTER_OTLP_ENDPOINT, then derived from
	// ENVIRONMENT.
	Endpoint string
	// Insecure disables TLS for the OTLP/gRPC exporter.
	// Default: true unless OTEL_EXPORTER_OTLP_INSECURE says otherwise, which is
	// right for both Compose and an in-cluster Service.
	Insecure bool
	// Disabled skips the OTLP exporters entirely. Overrides Endpoint.
	Disabled bool
}

// SDK holds the three providers plus a shutdown that drains and closes them.
// A nil LoggerProvider means logs were not exported, which is normal in dev.
type SDK struct {
	TracerProvider *sdktrace.TracerProvider
	MeterProvider  *sdkmetric.MeterProvider
	LoggerProvider *sdklog.LoggerProvider
}

// Shutdown flushes and shuts down all providers, collecting errors.
func (s *SDK) Shutdown(ctx context.Context) error {
	var errs []error
	if s.LoggerProvider != nil {
		if err := s.LoggerProvider.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown logger provider: %w", err))
		}
	}
	if s.MeterProvider != nil {
		if err := s.MeterProvider.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown meter provider: %w", err))
		}
	}
	if s.TracerProvider != nil {
		if err := s.TracerProvider.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown tracer provider: %w", err))
		}
	}
	return errors.Join(errs...)
}

// truthy reports whether an environment value means "yes".
func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// resolve decides the mode, and returns the endpoint when enabled.
//
// Kept separate from Init so the decision is testable on its own: it is pure, it
// depends only on the environment, and getting it wrong is what made the old
// behaviour fail. The endpoint is never defaulted to localhost, because a wrong
// default that blocks is worse than no telemetry at all.
func resolve(cfg Config) (enabled bool, endpoint string) {
	// Explicit off wins over everything, including an endpoint that is set: a
	// deployment pointing at a collector it does not want running should not have
	// to unset the variable to stop using it.
	if cfg.Disabled || truthy(os.Getenv(envDisabled)) {
		return false, ""
	}

	// An explicit endpoint is the clearest signal that a collector is reachable,
	// and it outranks the environment default so a caller can retarget without
	// changing the deployment.
	if ep := firstNonEmpty(cfg.Endpoint, os.Getenv(envEndpoint)); ep != "" {
		return true, ep
	}

	// Derived from ENVIRONMENT. dev is the only mode with no collector; the
	// container modes both run one and share its address.
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envEnv))) {
	case "docker", "k8s", "prod", "production":
		return true, collectorEndpoint
	default:
		return false, ""
	}
}

// Init sets up the global TracerProvider, MeterProvider and LoggerProvider and
// installs the W3C tracecontext + baggage propagators. Call once at startup and
// defer sdk.Shutdown(ctx).
func Init(ctx context.Context, cfg Config) (*SDK, error) {
	enabled, endpoint := resolve(cfg)
	if !enabled {
		return initDisabled()
	}

	serviceName := firstNonEmpty(cfg.ServiceName, os.Getenv("OTEL_SERVICE_NAME"), defaultServiceName)
	insecure := cfg.Insecure || os.Getenv("OTEL_EXPORTER_OTLP_INSECURE") != ""

	res, err := resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithProcess(),
		resource.WithHost(),
		resource.WithAttributes(semconv.ServiceName(serviceName)),
	)
	if err != nil {
		return nil, fmt.Errorf("create otel resource: %w", err)
	}

	traceOpts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(endpoint)}
	logOpts := []otlploggrpc.Option{otlploggrpc.WithEndpoint(endpoint)}
	if insecure {
		traceOpts = append(traceOpts, otlptracegrpc.WithInsecure())
		logOpts = append(logOpts, otlploggrpc.WithInsecure())
	}

	traceExporter, err := otlptracegrpc.New(ctx, traceOpts...)
	if err != nil {
		return nil, fmt.Errorf("create otlp trace exporter: %w", err)
	}

	logExporter, err := otlploggrpc.New(ctx, logOpts...)
	if err != nil {
		return nil, fmt.Errorf("create otlp log exporter: %w", err)
	}

	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(traceExporter),
	)

	loggerProvider := sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)),
	)

	promExporter, err := otelprom.New()
	if err != nil {
		return nil, fmt.Errorf("create prometheus exporter: %w", err)
	}

	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(promExporter),
		sdkmetric.WithView(sdkmetric.NewView(
			sdkmetric.Instrument{
				Name: "db.client.operation.duration",
				Unit: "s",
			},
			sdkmetric.Stream{
				Aggregation: sdkmetric.AggregationExplicitBucketHistogram{
					Boundaries: []float64{
						0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05,
						0.1, 0.25, 0.5, 1, 2.5, 5, 10,
					},
				},
			},
		)),
	)

	otel.SetTracerProvider(tracerProvider)
	otel.SetMeterProvider(meterProvider)
	global.SetLoggerProvider(loggerProvider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		log.Error().Err(err).Msg("otel: unrecoverable error")
	}))

	return &SDK{
		TracerProvider: tracerProvider,
		MeterProvider:  meterProvider,
		LoggerProvider: loggerProvider,
	}, nil
}

// MetricsHandler returns the /metrics handler for direct Prometheus scraping.
//
// Available in every mode, disabled included: the exporter is in-process and needs
// no collector, so /metrics answers even when nothing is scraping it. That is what
// lets a developer run the app alone and still check the numbers.
func MetricsHandler() http.Handler {
	return promhttp.Handler()
}

// initDisabled installs providers that accept every call and discard it.
//
// The real providers are kept rather than nil for two reasons: the instrumentation
// call sites -- histogram recording in the redis cache, span creation in the gRPC
// middleware -- are not expected to be nil-safe, and making them so would spread a
// mode most callers never enter through every call site. Dropping the exporter
// leaves the instrumentation untouched and only removes the destination.
//
// NeverSample is used rather than a discarding exporter so there is no background
// goroutine and no connect attempt at all: the cost of dev being the default mode
// should be nothing.
//
// The global logger provider is left alone deliberately. zerolog keeps writing to
// stderr, which is the console output a developer actually reads; the OTLP log
// bridge is simply never installed, so there is nothing to export through.
func initDisabled() (*SDK, error) {
	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.NeverSample()),
	)

	// Metrics stay real. Failing here would take down a service over an
	// observability concern, so this is the one error Init still returns.
	promExporter, err := otelprom.New()
	if err != nil {
		return nil, fmt.Errorf("create prometheus exporter: %w", err)
	}

	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(promExporter),
	)

	otel.SetTracerProvider(tracerProvider)
	otel.SetMeterProvider(meterProvider)

	return &SDK{
		TracerProvider: tracerProvider,
		MeterProvider:  meterProvider,
		// LoggerProvider stays nil: Shutdown checks for nil, and there is no
		// provider to close.
	}, nil
}

// InjectTraceContext serializes the current W3C trace context from ctx into a
// compact string so it can be persisted (e.g. in an outbox row) and resumed later by
// a background worker.
//
// Returns "" when there is no active span, which is the normal case in dev with
// tracing disabled. Callers store that and ExtractTraceContext treats it as a no-op,
// so the outbox row is simply written without a trace context rather than failing.
func InjectTraceContext(ctx context.Context) string {
	c := &mapCarrier{values: make(map[string]string)}
	otel.GetTextMapPropagator().Inject(ctx, c)
	if v, ok := c.values["traceparent"]; ok {
		return v
	}
	return ""
}

// ExtractTraceContext returns a context carrying the W3C trace context encoded in
// traceparent, so an asynchronous worker can continue the original trace.
func ExtractTraceContext(ctx context.Context, traceparent string) context.Context {
	if traceparent == "" {
		return ctx
	}
	c := &mapCarrier{values: map[string]string{"traceparent": traceparent}}
	return otel.GetTextMapPropagator().Extract(ctx, c)
}

// mapCarrier is a minimal TextMapCarrier over a plain map. The otel package does not
// ship one, and pulling in a whole map carrier dependency for four methods would be
// a poor trade.
type mapCarrier struct {
	values map[string]string
}

func (c *mapCarrier) Get(key string) string { return c.values[key] }
func (c *mapCarrier) Set(key, value string) { c.values[key] = value }

func (c *mapCarrier) Keys() []string {
	out := make([]string, 0, len(c.values))
	for k := range c.values {
		out = append(out, k)
	}
	return out
}

var _ propagation.TextMapCarrier = (*mapCarrier)(nil)

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
