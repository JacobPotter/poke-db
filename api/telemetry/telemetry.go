// Package telemetry sets up OpenTelemetry tracing and trace-aware JSON logging
// for the API, worker and dispatcher.
//
// It is configured with the standard OpenTelemetry environment variables:
//
//   - OTEL_EXPORTER_OTLP_ENDPOINT, for example http://alloy-gateway.monitoring:4318.
//     When it is unset, nothing is exported and the tracer is a no-op.
//   - OTEL_SERVICE_NAME, for example poke-db-api.
//   - OTEL_RESOURCE_ATTRIBUTES, for example deployment.environment=prod.
package telemetry

import (
	"context"
	"io"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// --- Setup: tracer provider and trace-context propagation ---

// Version is set at build time (-ldflags "-X .../telemetry.Version=...") from
// the VERSION build argument and reported as service.version.
var Version = "dev"

// Setup installs the global tracer provider and W3C trace-context propagation.
// The returned function flushes and stops the exporter; call it on shutdown.
func Setup(ctx context.Context, getenv func(string) string) (func(context.Context) error, error) {
	// Propagation works even without an exporter, so trace IDs from Envoy
	// still reach the logs.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))

	if getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		return func(context.Context) error { return nil }, nil
	}

	res, err := resource.Merge(resource.Default(), resource.NewSchemaless(attribute.String("service.version", Version)))
	if err != nil {
		return nil, err
	}
	// WithFromEnv reads OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES.
	envRes, err := resource.New(ctx, resource.WithFromEnv())
	if err != nil {
		return nil, err
	}
	if res, err = resource.Merge(res, envRes); err != nil {
		return nil, err
	}

	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		// Keep the caller's decision (Envoy samples at the edge); sample
		// everything that starts here.
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())),
	)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

// --- Setup: logging ---

// SetupLogging makes slog (and the standard log package, which writes through
// slog's default) emit JSON with trace_id and span_id to w.
func SetupLogging(w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	logger := slog.New(LogHandler(slog.NewJSONHandler(w, nil)))
	slog.SetDefault(logger)
	return logger
}

// --- Observability: trace IDs on log records ---

// LogHandler adds trace_id and span_id from the context to every record, so
// Grafana can jump from a log line to its trace.
func LogHandler(h slog.Handler) slog.Handler {
	return traceHandler{h}
}

type traceHandler struct{ slog.Handler }

func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.Handler.Handle(ctx, r)
}

func (h traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(attrs)}
}

func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{h.Handler.WithGroup(name)}
}

// --- Transport: trace context across the task queue ---

// Inject returns the W3C traceparent of the span in ctx, or "" without one.
func Inject(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	return carrier.Get("traceparent")
}

// Extract returns ctx carrying the remote span described by traceparent.
func Extract(ctx context.Context, traceparent string) context.Context {
	if traceparent == "" {
		return ctx
	}
	return otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier{"traceparent": traceparent})
}

// --- Setup: flush on shutdown ---

// Shutdown flushes telemetry with its own deadline and logs any failure.
func Shutdown(ctx context.Context, shutdown func(context.Context) error) {
	if shutdown == nil {
		return
	}
	if err := shutdown(ctx); err != nil {
		slog.Warn("flushing telemetry", "error", err)
	}
}
