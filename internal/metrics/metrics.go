// Package metrics defines the gateway's Prometheus instrumentation.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
)

// LatencyBuckets covers 5ms..60s, dense in the sub-second range where TTFT
// SLOs live.
var LatencyBuckets = []float64{
	.005, .01, .025, .05, .075, .1, .15, .2, .3, .4, .5, .75,
	1, 1.5, 2, 3, 5, 7.5, 10, 15, 20, 30, 60,
}

// Metrics holds every gateway collector.
type Metrics struct {
	Registry *prometheus.Registry

	Requests      *prometheus.CounterVec
	TTFT          *prometheus.HistogramVec
	Duration      *prometheus.HistogramVec
	Cancellations *prometheus.CounterVec
	Retries       prometheus.Counter
	Shed          *prometheus.CounterVec
	AdmissionWait prometheus.Histogram
	Warmups       *prometheus.CounterVec
	WarmupTime    prometheus.Histogram
}

// New creates and registers all collectors. pools is used to export
// per-backend gauges at scrape time.
func New(pools func() []*backend.Pool) *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{
		Registry: reg,
		Requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gateway_requests_total",
			Help: "Requests completed, by pool, backend and status code (499 = client went away).",
		}, []string{"pool", "backend", "code"}),
		TTFT: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "gateway_ttft_seconds",
			Help:    "Time from request arrival at the gateway to the first streamed byte from the backend.",
			Buckets: LatencyBuckets,
		}, []string{"pool"}),
		Duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "gateway_request_duration_seconds",
			Help:    "End-to-end request duration.",
			Buckets: LatencyBuckets,
		}, []string{"pool"}),
		Cancellations: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gateway_upstream_cancellations_total",
			Help: "Upstream requests cancelled before completion, by reason (client_disconnect, deadline).",
		}, []string{"pool", "reason"}),
		Retries: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "gateway_retries_total",
			Help: "Requests retried on another backend after a connection failure.",
		}),
	}
	m.Shed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_shed_total",
		Help: "Requests rejected by admission control, by reason (queue_full, queue_timeout, no_capacity).",
	}, []string{"reason"})
	m.AdmissionWait = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "gateway_admission_wait_seconds",
		Help:    "Time admitted requests spent in the admission queue.",
		Buckets: LatencyBuckets,
	})
	m.Warmups = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_backend_warmups_total",
		Help: "Backend warm-up probe attempts by result.",
	}, []string{"pool", "result"})
	m.WarmupTime = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "gateway_backend_warmup_seconds",
		Help:    "Duration of backend warm-up probes.",
		Buckets: LatencyBuckets,
	})
	reg.MustRegister(
		m.Warmups, m.WarmupTime,
		m.Shed, m.AdmissionWait,
		m.Requests, m.TTFT, m.Duration, m.Cancellations, m.Retries,
		&backendCollector{pools: pools},
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// RegisterAdmission exports admission controller gauges read at scrape time.
func (m *Metrics) RegisterAdmission(stats func() (limit, inflight, queued int)) {
	gauge := func(name, help string, pick func(l, i, q int) int) prometheus.Collector {
		return prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, func() float64 {
			l, i, q := stats()
			return float64(pick(l, i, q))
		})
	}
	m.Registry.MustRegister(
		gauge("gateway_admission_limit", "Current gateway-wide concurrency limit.", func(l, _, _ int) int { return l }),
		gauge("gateway_admission_inflight", "Requests currently admitted.", func(_, i, _ int) int { return i }),
		gauge("gateway_admission_queue_depth", "Requests waiting for admission.", func(_, _, q int) int { return q }),
	)
}

// RegisterCanary exports canary rollout gauges read at scrape time.
func (m *Metrics) RegisterCanary(weight func() float64, state func() string) {
	states := []string{"idle", "progressing", "promoted", "rolled_back"}
	m.Registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "gateway_canary_weight", Help: "Fraction of traffic routed to the canary pool.",
	}, weight))
	for _, s := range states {
		st := s
		m.Registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name:        "gateway_canary_state",
			Help:        "1 for the current canary rollout state.",
			ConstLabels: prometheus.Labels{"state": st},
		}, func() float64 {
			if state() == st {
				return 1
			}
			return 0
		}))
	}
}

// ObserveShed records a shed request.
func (m *Metrics) ObserveShed(reason string) {
	if m == nil {
		return
	}
	m.Shed.WithLabelValues(reason).Inc()
}

// ObserveAdmissionWait records queueing time of an admitted request.
func (m *Metrics) ObserveAdmissionWait(d time.Duration) {
	if m == nil {
		return
	}
	m.AdmissionWait.Observe(d.Seconds())
}

// Handler serves the registry.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}

// ObserveRequest records a finished request.
func (m *Metrics) ObserveRequest(pool, be string, code int, ttft, total time.Duration) {
	if m == nil {
		return
	}
	m.Requests.WithLabelValues(pool, be, strconv.Itoa(code)).Inc()
	m.Duration.WithLabelValues(pool).Observe(total.Seconds())
	if ttft > 0 {
		m.TTFT.WithLabelValues(pool).Observe(ttft.Seconds())
	}
}

// ObserveCancel records an upstream cancellation.
func (m *Metrics) ObserveCancel(pool, reason string) {
	if m == nil {
		return
	}
	m.Cancellations.WithLabelValues(pool, reason).Inc()
}

// ObserveRetry records a retry.
func (m *Metrics) ObserveRetry() {
	if m == nil {
		return
	}
	m.Retries.Inc()
}

// ObserveWarmup records a backend warm-up attempt.
func (m *Metrics) ObserveWarmup(pool string, d time.Duration, err error) {
	if m == nil {
		return
	}
	result := "success"
	if err != nil {
		result = "failure"
	}
	m.Warmups.WithLabelValues(pool, result).Inc()
	m.WarmupTime.Observe(d.Seconds())
}

var (
	descInflight = prometheus.NewDesc("gateway_backend_inflight_requests",
		"Requests the gateway currently has open against the backend.", []string{"pool", "backend"}, nil)
	descUp = prometheus.NewDesc("gateway_backend_routable",
		"1 if the backend currently receives traffic.", []string{"pool", "backend"}, nil)
	descWaiting = prometheus.NewDesc("gateway_backend_vllm_waiting",
		"Last scraped vllm:num_requests_waiting.", []string{"pool", "backend"}, nil)
	descWarm = prometheus.NewDesc("gateway_backend_warm",
		"1 if the backend has passed its warm-up probe.", []string{"pool", "backend"}, nil)
	descRunning = prometheus.NewDesc("gateway_backend_vllm_running",
		"Last scraped vllm:num_requests_running.", []string{"pool", "backend"}, nil)
)

// backendCollector exports live per-backend state at scrape time.
type backendCollector struct{ pools func() []*backend.Pool }

func (c *backendCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- descInflight
	ch <- descUp
	ch <- descWaiting
	ch <- descRunning
	ch <- descWarm
}

func (c *backendCollector) Collect(ch chan<- prometheus.Metric) {
	for _, p := range c.pools() {
		for _, b := range p.All() {
			up := 0.0
			if b.Routable() {
				up = 1
			}
			ch <- prometheus.MustNewConstMetric(descInflight, prometheus.GaugeValue, float64(b.Inflight()), p.Name, b.Name)
			ch <- prometheus.MustNewConstMetric(descUp, prometheus.GaugeValue, up, p.Name, b.Name)
			warm := 0.0
			if b.Warm() {
				warm = 1
			}
			ch <- prometheus.MustNewConstMetric(descWarm, prometheus.GaugeValue, warm, p.Name, b.Name)
			if st, ok := b.EngineStats(time.Hour); ok {
				ch <- prometheus.MustNewConstMetric(descWaiting, prometheus.GaugeValue, st.Waiting, p.Name, b.Name)
				ch <- prometheus.MustNewConstMetric(descRunning, prometheus.GaugeValue, st.Running, p.Name, b.Name)
			}
		}
	}
}
