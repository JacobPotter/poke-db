package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestLogsCarryTraceIDs(t *testing.T) {
	if _, err := Setup(t.Context(), func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	log := SetupLogging(&buf).With("component", "test")

	log.InfoContext(Extract(context.Background(), traceparent), "with span")
	log.InfoContext(context.Background(), "without span")

	lines := bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("got %d log lines", len(lines))
	}
	var with, without map[string]any
	if err := json.Unmarshal(lines[0], &with); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(lines[1], &without); err != nil {
		t.Fatal(err)
	}
	if with["trace_id"] != "4bf92f3577b34da6a3ce929d0e0e4736" || with["span_id"] != "00f067aa0ba902b7" {
		t.Errorf("trace fields = %v, %v", with["trace_id"], with["span_id"])
	}
	if with["component"] != "test" {
		t.Errorf("WithAttrs lost: %v", with)
	}
	if _, ok := without["trace_id"]; ok {
		t.Errorf("trace_id without a span: %v", without)
	}
}

// The traceparent a publisher injects is the one a worker extracts, which is
// how tasks.Message carries a trace from the dispatcher to the worker.
func TestInjectExtractRoundTrip(t *testing.T) {
	if _, err := Setup(t.Context(), func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	if got := Inject(context.Background()); got != "" {
		t.Errorf("Inject without a span = %q", got)
	}
	if got := Inject(Extract(context.Background(), traceparent)); got != traceparent {
		t.Errorf("round trip = %q", got)
	}
	if sc := trace.SpanContextFromContext(Extract(context.Background(), "")); sc.IsValid() {
		t.Error("empty traceparent produced a span context")
	}
}

func TestSetupExportsSpans(t *testing.T) {
	var exports atomic.Int32
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/traces" {
			exports.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	t.Setenv("OTEL_SERVICE_NAME", "telemetry-test")

	shutdown, err := Setup(t.Context(), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(t.Context(), "work")
	span.End()
	if err := shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if exports.Load() == 0 {
		t.Error("no spans exported to the collector")
	}
}
