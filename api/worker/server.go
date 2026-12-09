package worker

import (
	"net/http"

	"github.com/JacobPotter/poke-db/api/queue"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func NewHTTPHandler(stream *queue.Stream) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if stream == nil || stream.Ping(r.Context()) != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("/metrics", metricsHandler(stream))
	return mux
}

func metricsHandler(stream *queue.Stream) http.Handler {
	if stream == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		})
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(queue.NewMetricsCollector(stream))
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}
