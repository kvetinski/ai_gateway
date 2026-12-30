package telemetry

import (
	"context"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	"os"
	"strconv"
	"time"
)

func Init(ctx context.Context) (func(), error) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return func() {}, nil
	}
	exp, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, err
	}
	tp := trace.NewTracerProvider(trace.WithBatcher(exp), trace.WithResource(resource.NewSchemaless(attribute.String("service.name", "gateway"))))
	otel.SetTracerProvider(tp)
	return func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		tp.Shutdown(c)
	}, nil
}
func counter(name string, labels ...string) *prometheus.CounterVec {
	return promauto.NewCounterVec(prometheus.CounterOpts{Name: "gateway_" + name, Help: name}, labels)
}
func hist(name string, labels ...string) *prometheus.HistogramVec {
	return promauto.NewHistogramVec(prometheus.HistogramOpts{Name: "gateway_" + name + "_seconds", Help: name, Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2, 5, 10, 30, 60}}, labels)
}

var (
	Tracer    = otel.Tracer("aigateway")
	Active    = promauto.NewGauge(prometheus.GaugeOpts{Name: "gateway_active", Help: "Active chat requests"})
	Circuit   = promauto.NewGaugeVec(prometheus.GaugeOpts{Name: "gateway_circuit_open", Help: "Provider circuit is open"}, []string{"provider"})
	Latency   = hist("request", "status")
	Upstream  = hist("upstream", "provider", "status")
	Stage     = hist("stage", "stage")
	Tokens    = counter("tokens_total", "provider", "direction")
	Cost      = counter("estimated_usd_total", "provider")
	Unknown   = counter("unknown_usage_total", "provider")
	PII       = counter("detections_total", "entity")
	Retries   = counter("retries_total", "provider")
	Failovers = counter("failovers_total", "provider")
)

func Observe(name string, start time.Time) {
	Stage.WithLabelValues(name).Observe(time.Since(start).Seconds())
}
func Status(code int) string { return strconv.Itoa(code) }
