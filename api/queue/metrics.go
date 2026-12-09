package queue

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// MetricsCollector exports Redis Stream and consumer group state.
type MetricsCollector struct {
	stream    *Stream
	length    *prometheus.Desc
	pending   *prometheus.Desc
	lag       *prometheus.Desc
	consumers *prometheus.Desc
	dlqLength *prometheus.Desc
}

func NewMetricsCollector(stream *Stream) *MetricsCollector {
	labels := []string{"stream", "group"}
	return &MetricsCollector{
		stream:    stream,
		length:    prometheus.NewDesc("poke_task_stream_length", "Number of entries in the ingestion task stream.", labels, nil),
		pending:   prometheus.NewDesc("poke_task_pending", "Number of delivered but unacknowledged tasks.", labels, nil),
		lag:       prometheus.NewDesc("poke_task_lag", "Number of tasks not yet delivered to the consumer group.", labels, nil),
		consumers: prometheus.NewDesc("poke_task_consumers", "Number of consumers in the task consumer group.", labels, nil),
		dlqLength: prometheus.NewDesc("poke_task_dlq_length", "Number of dead-lettered tasks.", nil, nil),
	}
}

func (c *MetricsCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.length
	ch <- c.pending
	ch <- c.lag
	ch <- c.consumers
	ch <- c.dlqLength
}

func (c *MetricsCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stats, err := c.stream.Stats(ctx)
	if err != nil {
		ch <- prometheus.NewInvalidMetric(c.length, err)
		return
	}
	labels := []string{c.stream.StreamName(), c.stream.GroupName()}
	ch <- prometheus.MustNewConstMetric(c.length, prometheus.GaugeValue, float64(stats.StreamLength), labels...)
	ch <- prometheus.MustNewConstMetric(c.pending, prometheus.GaugeValue, float64(stats.Pending), labels...)
	ch <- prometheus.MustNewConstMetric(c.lag, prometheus.GaugeValue, float64(stats.Lag), labels...)
	ch <- prometheus.MustNewConstMetric(c.consumers, prometheus.GaugeValue, float64(stats.Consumers), labels...)
	ch <- prometheus.MustNewConstMetric(c.dlqLength, prometheus.GaugeValue, float64(stats.DLQLength))
}
